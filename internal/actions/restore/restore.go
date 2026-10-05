package restore

import (
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"gabe565.com/utils/bytefmt"
	"gabe565.com/utils/slogx"
	"github.com/clevyr/kubedb/internal/command"
	"github.com/clevyr/kubedb/internal/config/conftypes"
	"github.com/clevyr/kubedb/internal/database/sqlformat"
	"github.com/clevyr/kubedb/internal/finalizer"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/clevyr/kubedb/internal/notifier"
	"github.com/clevyr/kubedb/internal/progressbar"
	"github.com/clevyr/kubedb/internal/storage"
	"github.com/clevyr/kubedb/internal/tui"
	"github.com/clevyr/kubedb/internal/util"
	"golang.org/x/sync/errgroup"
)

type Restore struct {
	conftypes.Restore `koanf:",squash"`

	Analyze bool
}

func (action Restore) Run(ctx context.Context) error { //nolint:gocognit
	errGroup, ctx := errgroup.WithContext(ctx)

	var f io.ReadCloser
	switch {
	case action.Input == "-":
		f = os.Stdin
	case storage.IsCloud(action.Input):
		client, err := storage.NewClient(ctx, action.Input)
		if err != nil {
			return err
		}

		f, err = client.GetObject(ctx, action.Input)
		if err != nil {
			return err
		}
		defer func(f io.ReadCloser) {
			_ = f.Close()
		}(f)
	default:
		var err error
		if f, err = os.Open(action.Input); err != nil {
			return err
		}
		defer func(f io.ReadCloser) {
			_ = f.Close()
		}(f)
	}

	actionLog := slog.With(
		"file", action.Input,
		"namespace", action.Client.Namespace,
		"pod", action.DBPod.Name,
	)

	actionLog.Debug("Ready to restore database")

	startTime := time.Now()
	bar := progressbar.New(os.Stderr, -1, "uploading", action.Progress, action.Spinner)
	defer bar.Close()

	pr, pw := io.Pipe()
	errGroup.Go(func() error {
		// Connect to pod and begin piping from io.PipeReader
		defer func(pr io.ReadCloser) {
			_ = pr.Close()
		}(pr)
		return action.runInDatabasePod(ctx, pr, bar.Logger(), bar.Logger(), action.Format)
	})

	var written atomic.Int64
	errGroup.Go(func() error {
		defer func(pw io.WriteCloser) {
			_ = pw.Close()
		}(pw)

		w := io.MultiWriter(pw, bar)

		// psql commits at EOF, so a truncated input would be partially restored.
		// Instead, the transaction is only committed once the entire input is read.
		tx, ok := action.Dialect.(conftypes.DBTransactioner)
		if !ok || !action.SingleTransaction || action.Format == sqlformat.Custom {
			tx = nil
		}
		if tx != nil {
			n, err := action.copy(w, strings.NewReader(tx.BeginQuery()))
			written.Add(n)
			if err != nil {
				return err
			}
		}

		// Clean database
		if action.Clean && action.Format != sqlformat.Custom {
			if db, ok := action.Dialect.(conftypes.DBDatabaseDropper); ok {
				dropQuery := db.DatabaseDropQuery(action.Database)
				actionLog.Info("Cleaning existing data")
				n, err := action.copy(w, strings.NewReader(dropQuery))
				written.Add(n)
				if err != nil {
					return err
				}
			}
		}

		// Main restore
		actionLog.Info("Restoring database")
		n, err := action.copyInput(w, f)
		written.Add(n)
		if err != nil {
			return err
		}

		if tx != nil {
			n, err := action.copy(w, strings.NewReader(tx.CommitQuery()))
			written.Add(n)
			if err != nil {
				return err
			}
		}

		// Analyze query
		if action.Analyze {
			if db, ok := action.Dialect.(conftypes.DBAnalyzer); ok {
				analyzeQuery := db.AnalyzeQuery()
				if action.Format == sqlformat.Custom {
					defer func() {
						pr, pw := io.Pipe()

						errGroup.Go(func() error {
							defer func(pr io.ReadCloser) {
								_ = pr.Close()
							}(pr)
							return action.runInDatabasePod(ctx, pr, bar.Logger(), bar.Logger(), sqlformat.Gzip)
						})

						errGroup.Go(func() error {
							defer func() {
								_ = pw.Close()
							}()
							n, err := action.copy(pw, strings.NewReader(analyzeQuery))
							written.Add(n)
							return err
						})
					}()
				} else {
					n, err := action.copy(w, strings.NewReader(analyzeQuery))
					written.Add(n)
					if err != nil {
						return err
					}
				}
			}
		}

		if err := pw.Close(); err != nil {
			return err
		}

		bar.Describe("uploaded")
		return nil
	})

	finalizer.Add(func(err error) {
		action.printSummary(err, time.Since(startTime).Truncate(10*time.Millisecond), written.Load())
	})

	if err := errGroup.Wait(); err != nil {
		return err
	}

	_ = bar.Finish()

	actionLog.Info("Restore complete",
		"took", time.Since(startTime).Truncate(10*time.Millisecond),
		"size", bytefmt.Encode(written.Load()),
	)

	if handler, ok := notifier.FromContext(ctx); ok {
		if logger, ok := handler.(notifier.Logs); ok {
			logger.SetLog(
				action.summary(nil, time.Since(startTime).Truncate(10*time.Millisecond), written.Load(), true),
			)
		}
	}
	return nil
}

func (action Restore) buildCommand(inputFormat sqlformat.Format) (*command.Builder, error) {
	db, ok := action.Dialect.(conftypes.DBRestorer)
	if !ok {
		return nil, fmt.Errorf("%w: %s", util.ErrNoRestore, action.Dialect.Name())
	}

	cmd := db.RestoreCommand(&action.Restore, inputFormat)
	if action.Opts != "" {
		cmd.PushOpts(command.Split(action.Opts))
	}
	cmd.Unshift(command.Raw("{"))
	cmd.Push(command.Raw("|| { cat >/dev/null; kill $$; }; }"))

	if action.RemoteGzip {
		cmd.Unshift("gunzip", "--force", command.Pipe)
	}
	slogx.Trace("Finished building command", "cmd", cmd)
	return cmd, nil
}

func (action Restore) copy(w io.Writer, r io.Reader) (int64, error) {
	if action.RemoteGzip {
		gzw := gzip.NewWriter(w)
		n, err := io.Copy(gzw, r)
		if err != nil {
			return n, err
		}
		return n, gzw.Close()
	}

	n, err := io.Copy(w, r)
	return n, err
}

// copyInput copies the input file to w, handling decompression based on the format.
func (action Restore) copyInput(w io.Writer, f io.Reader) (int64, error) {
	switch action.Format {
	case sqlformat.Gzip, sqlformat.Unknown:
		if action.RemoteGzip {
			return copyVerifiedGzip(w, f)
		}
		gzr, err := gzip.NewReader(f)
		if err != nil {
			return 0, err
		}
		defer func() {
			_ = gzr.Close()
		}()
		return io.Copy(w, gzr) //nolint:gosec
	case sqlformat.Plain, sqlformat.Custom:
		return action.copy(w, f)
	default:
		return 0, nil
	}
}

// copyVerifiedGzip copies compressed data from r to w as-is,
// returning an error if it does not decompress cleanly.
// The bytes are written as the decompressor reads them, similar to hashing with a TeeReader.
func copyVerifiedGzip(w io.Writer, r io.Reader) (int64, error) {
	cw := &countWriter{w: w}
	// Without a larger buffer, gzip.NewReader reads (and w receives) 4 KiB at a time
	gzr, err := gzip.NewReader(bufio.NewReaderSize(io.TeeReader(r, cw), 32<<10))
	if err != nil {
		return cw.n, err
	}
	_, err = io.Copy(io.Discard, gzr) //nolint:gosec
	return cw.n, err
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func (action Restore) runInDatabasePod(
	ctx context.Context,
	r *io.PipeReader,
	stdout, stderr io.Writer,
	inputFormat sqlformat.Format,
) error {
	defer func(r *io.PipeReader) {
		_ = r.Close()
	}(r)

	cmd, err := action.buildCommand(inputFormat)
	if err != nil {
		return err
	}

	if err := action.Client.Exec(ctx, kubernetes.ExecOptions{
		Pod:    action.JobPod,
		Cmd:    cmd.String(),
		Stdin:  r,
		Stdout: stdout,
		Stderr: stderr,
	}); err != nil {
		return err
	}

	return nil
}

func (action Restore) Table() *tui.Table {
	return tui.MinimalTable().
		RowIfNotEmpty("Context", action.Context).
		Row("Namespace", tui.NamespaceStyle(action.NamespaceColors, action.Namespace).Render()).
		Row("Pod", action.DBPod.Name).
		RowIfNotEmpty("Username", action.Username).
		RowIfNotEmpty("Database", action.Database)
}

func (action Restore) Confirm() (bool, error) {
	table := action.Table()
	var description string
	if action.Input != "-" && !strings.Contains(action.Input, action.Namespace) {
		warnStyle := tui.WarnStyle()
		table.Row("File", warnStyle.Render(tui.InPath(action.Input)))

		description = lipgloss.JoinVertical(lipgloss.Left,
			table.Render(),
			warnStyle.Render("WARNING: ")+
				tui.TextStyle().Render("Filename does not contain the current namespace."),
			"Please verify you are restoring to the correct namespace.",
		)
	} else {
		description = table.Row("File", tui.InPath(action.Input)).Render()
	}

	theme := huh.ThemeFunc(func(isDark bool) *huh.Styles {
		styles := huh.ThemeCharm(isDark)
		styles.Focused.Description = tui.TextStyle()
		return styles
	})

	var response bool
	err := tui.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("Ready to restore?").
			Description(description).
			Value(&response),
	)).WithTheme(theme).Run()
	return response, err
}

func (action Restore) summary(err error, took time.Duration, written int64, plain bool) string {
	t := action.Table().
		Row("File", tui.InPath(action.Input)).
		Row("Took", took.String())
	if err != nil {
		t.Row("Error", tui.ErrStyle().Render(err.Error()))
	} else {
		t.Row("Size", bytefmt.Encode(written))
	}

	if plain {
		t.Border(lipgloss.NormalBorder())
	}

	summary := lipgloss.JoinVertical(lipgloss.Center,
		tui.HeaderStyle().Render("Restore Summary"),
		t.Render(),
	)
	if plain {
		summary = tui.Plain(summary)
	}
	return summary
}

func (action Restore) printSummary(err error, took time.Duration, written int64) {
	out := os.Stdout
	if action.Input == "-" {
		out = os.Stderr
	}
	_, _ = io.WriteString(tui.NewWriter(out), "\n"+action.summary(err, took, written, false)+"\n")
}
