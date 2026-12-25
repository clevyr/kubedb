package dump

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/clevyr/kubedb/internal/command"
	"github.com/clevyr/kubedb/internal/config/conftypes"
	"github.com/clevyr/kubedb/internal/database/mariadb"
	"github.com/clevyr/kubedb/internal/database/meilisearch"
	"github.com/clevyr/kubedb/internal/database/mongodb"
	"github.com/clevyr/kubedb/internal/database/postgres"
	"github.com/clevyr/kubedb/internal/database/sqlformat"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/clevyr/kubedb/internal/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	k8s "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func Test_buildCommand(t *testing.T) {
	type args struct {
		conf Dump
	}
	tests := []struct {
		name    string
		args    args
		want    *command.Builder
		wantErr require.ErrorAssertionFunc
	}{
		{
			"postgres-gzip",
			args{
				Dump{
					Global: &conftypes.Global{
						Dialect:    postgres.Postgres{},
						Host:       "1.1.1.1",
						Database:   "d",
						Username:   "u",
						RemoteGzip: true,
					},
				},
			},
			command.NewBuilder(
				command.Raw("{"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--verbose",
				command.Raw("|| kill $$; }"),
				command.Pipe,
				"gzip",
				"--force",
			),
			require.NoError,
		},
		{
			"postgres-gzip-no-compression",
			args{
				Dump{
					Global: &conftypes.Global{
						Dialect:  postgres.Postgres{},
						Host:     "1.1.1.1",
						Database: "d",
						Username: "u",
					},
				},
			},
			command.NewBuilder(
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--verbose",
			),
			require.NoError,
		},
		{
			"postgres-plain",
			args{
				Dump{
					Format: sqlformat.Plain,
					Global: &conftypes.Global{
						Dialect:    postgres.Postgres{},
						Host:       "1.1.1.1",
						Database:   "d",
						Username:   "u",
						RemoteGzip: true,
					},
				},
			},
			command.NewBuilder(
				command.Raw("{"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--verbose",
				command.Raw("|| kill $$; }"),
				command.Pipe,
				"gzip",
				"--force",
			),
			require.NoError,
		},
		{
			"postgres-custom",
			args{
				Dump{
					Format: sqlformat.Custom,
					Global: &conftypes.Global{
						Dialect:    postgres.Postgres{},
						Host:       "1.1.1.1",
						Database:   "d",
						Username:   "u",
						RemoteGzip: true,
					},
				},
			},
			command.NewBuilder(
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--format=custom",
				"--verbose",
			),
			require.NoError,
		},
		{
			"mariadb-gzip",
			args{
				Dump{
					Format: sqlformat.Gzip,
					Global: &conftypes.Global{
						Dialect:    mariadb.MariaDB{},
						Host:       "1.1.1.1",
						Database:   "d",
						Username:   "u",
						RemoteGzip: true,
					},
				},
			},
			command.NewBuilder(
				command.Raw("{"),
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--verbose",
				command.EndOfOpts,
				"d",
				command.Raw("|| kill $$; }"),
				command.Pipe,
				"gzip",
				"--force",
			),
			require.NoError,
		},
		{
			"mariadb-opts",
			args{
				Dump{
					Format: sqlformat.Plain,
					Global: &conftypes.Global{
						Dialect:  mariadb.MariaDB{},
						Host:     "1.1.1.1",
						Database: "d",
						Username: "u",
						Opts:     "--single-transaction",
					},
				},
			},
			command.NewBuilder(
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--verbose",
				command.Split("--single-transaction"),
				command.EndOfOpts,
				"d",
			),
			require.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.args.conf.buildCommand()
			tt.wantErr(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDump_Run_failedExecDoesNotUpload(t *testing.T) {
	for _, format := range []sqlformat.Format{sqlformat.Plain, sqlformat.Gzip} {
		t.Run(format.String(), func(t *testing.T) {
			kube := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer kube.Close()

			var uploads atomic.Int32
			gcs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					return
				}
				uploads.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"bucket":"bucket","name":"dump.sql"}`)
			}))
			t.Setenv("STORAGE_EMULATOR_HOST", gcs.URL)
			t.Setenv("GITHUB_OUTPUT", "")

			conf := &rest.Config{Host: kube.URL}
			clientSet, err := k8s.NewForConfig(conf)
			require.NoError(t, err)

			action := Dump{
				Global: &conftypes.Global{
					Client:  kubernetes.KubeClient{ClientSet: clientSet, ClientConfig: conf, Namespace: "test"},
					Dialect: postgres.Postgres{},
				},
				Output: "gs://bucket/dump.sql",
				Format: format,
			}
			require.Error(t, action.Run(t.Context()))

			// Wait for pending requests before checking
			gcs.Close()
			assert.Zero(t, uploads.Load())
		})
	}
}

func TestDump_CheckFilters(t *testing.T) {
	tables := []string{"table1"}

	tests := []struct {
		name    string
		dialect conftypes.Database
		conf    conftypes.Dump
		wantErr error
	}{
		{"meilisearch none", meilisearch.Meilisearch{}, conftypes.Dump{}, nil},
		{"meilisearch table", meilisearch.Meilisearch{}, conftypes.Dump{Table: tables}, util.ErrNoDumpFilter},
		{"meilisearch exclude", meilisearch.Meilisearch{}, conftypes.Dump{ExcludeTable: tables}, util.ErrNoDumpFilter},
		{
			"meilisearch exclude data",
			meilisearch.Meilisearch{},
			conftypes.Dump{ExcludeTableData: tables},
			util.ErrNoDumpFilter,
		},
		{"mongodb exclude", mongodb.MongoDB{}, conftypes.Dump{ExcludeTable: tables}, nil},
		{"mongodb exclude data", mongodb.MongoDB{}, conftypes.Dump{ExcludeTableData: tables}, util.ErrNoDumpFilter},
		{"mariadb exclude data", mariadb.MariaDB{}, conftypes.Dump{ExcludeTableData: tables}, nil},
		{"postgres exclude data", postgres.Postgres{}, conftypes.Dump{ExcludeTableData: tables}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			action := Dump{Dump: tt.conf}
			action.Global = &conftypes.Global{Dialect: tt.dialect}
			require.ErrorIs(t, action.CheckFilters(), tt.wantErr)
		})
	}
}
