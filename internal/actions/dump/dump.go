package dump

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"charm.land/lipgloss/v2"
	"gabe565.com/utils/bytefmt"
	"gabe565.com/utils/slogx"
	"github.com/clevyr/kubedb/internal/command"
	"github.com/clevyr/kubedb/internal/config/conftypes"
	"github.com/clevyr/kubedb/internal/consts"
	"github.com/clevyr/kubedb/internal/database/sqlformat"
	"github.com/clevyr/kubedb/internal/finalizer"
	"github.com/clevyr/kubedb/internal/github"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/clevyr/kubedb/internal/log/mask"
	"github.com/clevyr/kubedb/internal/notifier"
	"github.com/clevyr/kubedb/internal/progressbar"
	"github.com/clevyr/kubedb/internal/storage"
	"github.com/clevyr/kubedb/internal/tui"
	"github.com/clevyr/kubedb/internal/util"
	"golang.org/x/sync/errgroup"
)

type Dump struct {
	conftypes.Dump `koanf:",squash"`
}

var errIncomplete = errors.New("dump did not complete")

//nolint:funlen
func (action Dump) Run(ctx context.Context) error {
	errGroup, ctx := errgroup.WithContext(ctx)

	var f io.WriteCloser
	var rename bool
	switch {
	case action.Output == "-":
		f = os.Stdout
	case storage.IsCloud(action.Output):
		client, err := storage.NewClient(ctx, action.Output)
		if err != nil {
			return err
		}

		pr, pw := io.Pipe()
		f = pw
		defer func() {
			// No-op if the dump completed, since the writer is already closed
			_ = pw.CloseWithError(errIncomplete)
		}()

		errGroup.Go(func() error {
			err := client.PutObject(ctx, pr, action.Output)
			_ = pr.CloseWithError(err)
			return err
		})
	default:
		dir := filepath.Dir(action.Output)
		if err := os.MkdirAll(dir, 0o755); err != nil && !os.IsExist(err) {
			return err
		}

		tmp, err := os.CreateTemp(dir, filepath.Base(action.Output)+"-*")
		if err != nil {
			return err
		}
		defer func() {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}()

		f = tmp
		rename = true
	}

	actionLog := slog.With(
		"namespace", action.Client.Namespace,
		"pod", action.DBPod.Name,
		"file", action.Output,
	)

	actionLog.Info("Exporting database")

	if err := github.SetOutput("filename", action.Output); err != nil {
		return err
	}

	startTime := time.Now()
	bar := progressbar.New(os.Stderr, -1, "downloading", action.Progress, action.Spinner)
	defer bar.Close()

	pr, pw := io.Pipe()
	errGroup.Go(func() (err error) {
		// Begin database export
		defer func() {
			// Readers must see the failure instead of EOF, otherwise a truncated dump would be uploaded
			_ = pw.CloseWithError(err)
		}()

		cmd, err := action.buildCommand()
		if err != nil {
			return err
		}

		return action.Client.Exec(ctx, kubernetes.ExecOptions{
			Pod:    action.JobPod,
			Cmd:    cmd.String(),
			Stdin:  os.Stdin,
			Stdout: pw,
			Stderr: bar.Logger(),
		})
	})

	if !action.RemoteGzip && action.Format == sqlformat.Gzip {
		// Gzip locally
		gzPipeReader, gzPipeWriter := io.Pipe()
		plainReader := pr
		errGroup.Go(func() (err error) {
			defer func() {
				_ = gzPipeWriter.CloseWithError(err)
				_ = plainReader.CloseWithError(err)
			}()

			gzw := gzip.NewWriter(gzPipeWriter)
			if _, err := io.Copy(gzw, plainReader); err != nil {
				return err
			}
			return gzw.Close()
		})
		pr = gzPipeReader
	}

	var written atomic.Int64
	errGroup.Go(func() (err error) {
		// Begin copying export to local file
		defer func() {
			_ = pr.CloseWithError(err)
			if pw, ok := f.(*io.PipeWriter); ok {
				_ = pw.CloseWithError(err)
			}
		}()

		r := io.Reader(pr)
		if action.RemoteGzip {
			if action.Format == sqlformat.Plain {
				var err error
				if r, err = gzip.NewReader(r); err != nil {
					return err
				}
			}
		}

		n, err := io.Copy(io.MultiWriter(f, bar), r) //nolint:gosec
		written.Add(n)
		if err != nil {
			return err
		}
		return f.Close()
	})

	finalizer.Add(func(err error) {
		action.printSummary(err, time.Since(startTime).Truncate(10*time.Millisecond), written.Load())
	})

	if err := errGroup.Wait(); err != nil {
		return err
	}

	_ = bar.Finish()

	if rename {
		if f, ok := f.(*os.File); ok {
			if err := os.Rename(f.Name(), action.Output); err != nil {
				return err
			}
		}
	}

	actionLog.Info("Dump complete",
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

// CheckFilters returns an error if a table filter is set that the dialect would ignore,
// since the dump would contain data that was meant to be left out.
func (action Dump) CheckFilters() error {
	db, ok := action.Dialect.(conftypes.DBDumpFilterLimiter)
	if !ok {
		return nil
	}

	filters := map[string][]string{
		consts.FlagTable:            action.Table,
		consts.FlagExcludeTable:     action.ExcludeTable,
		consts.FlagExcludeTableData: action.ExcludeTableData,
	}
	for _, name := range db.UnsupportedDumpFilters() {
		if len(filters[name]) != 0 {
			return fmt.Errorf("%w: %s: --%s", util.ErrNoDumpFilter, action.Dialect.Name(), name)
		}
	}
	return nil
}

func (action Dump) buildCommand() (*command.Builder, error) {
	db, ok := action.Dialect.(conftypes.DBDumper)
	if !ok {
		return nil, fmt.Errorf("%w: %s", util.ErrNoDump, action.Dialect.Name())
	}

	cmd := db.DumpCommand(&action.Dump)
	if action.Opts != "" {
		cmd.PushOpts(command.Split(action.Opts))
	}
	if action.RemoteGzip && action.Format != sqlformat.Custom {
		// sh has no pipefail, so kill the shell if the dump fails to avoid returning gzip's exit code
		cmd.Unshift(command.Raw("{"))
		cmd.Push(command.Raw("|| kill $$; }"), command.Pipe, "gzip", "--force")
	}
	slogx.Trace("Finished building command", "cmd", cmd)
	return cmd, nil
}

func (action Dump) summary(err error, took time.Duration, written int64, plain bool) string {
	t := tui.MinimalTable().
		RowIfNotEmpty("Context", action.Context).
		Row("Namespace", tui.NamespaceStyle(action.Global.NamespaceColors, action.Namespace).Render()).
		Row("Pod", action.DBPod.Name).
		RowIfNotEmpty("Username", action.Username).
		RowIfNotEmpty("Database", action.Database).
		Row("File", tui.OutPath(action.Output)).
		Row("Took", took.String())
	if err != nil {
		t.Row("Error", tui.ErrStyle().Render(mask.String(err.Error())))
	} else {
		t.Row("Size", bytefmt.Encode(written))
	}

	if plain {
		t.Border(lipgloss.NormalBorder())
	}

	summary := lipgloss.JoinVertical(lipgloss.Center,
		tui.HeaderStyle().Render("Dump Summary"),
		t.Render(),
	)
	if plain {
		return tui.Plain(summary)
	}
	return summary
}

func (action Dump) printSummary(err error, took time.Duration, written int64) {
	out := os.Stdout
	if action.Output == "-" {
		out = os.Stderr
	}
	_, _ = io.WriteString(tui.NewWriter(out), "\n"+action.summary(err, took, written, false)+"\n")
}
