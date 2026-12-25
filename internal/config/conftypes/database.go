package conftypes

import (
	"context"

	"github.com/clevyr/kubedb/internal/command"
	"github.com/clevyr/kubedb/internal/database/sqlformat"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/clevyr/kubedb/internal/kubernetes/filter"
	corev1 "k8s.io/api/core/v1"
)

type Database interface {
	Name() string
	PrettyName() string
	PodFilters() filter.Filter
}

type DBAliaser interface {
	Aliases() []string
}

type DBOrderer interface {
	Priority() uint8
}

type DBDumper interface {
	Database
	DumpCommand(conf *Dump) *command.Builder
	DBFiler
}

// DBDumpFilterLimiter is implemented by dialects that do not support every table filter.
// It returns the names of the unsupported dump flags.
type DBDumpFilterLimiter interface {
	UnsupportedDumpFilters() []string
}

type DBExecer interface {
	Database
	ExecCommand(conf *Exec) *command.Builder
}

type DBRestorer interface {
	Database
	RestoreCommand(conf *Restore, inputFormat sqlformat.Format) *command.Builder
	DBFiler
}

type DBFilterer interface {
	FilterPods(ctx context.Context, client kubernetes.KubeClient, pods []corev1.Pod) ([]corev1.Pod, error)
}

// DBReplicaFilterer is implemented by dialects with read replicas.
// It returns the replicas that belong to the same cluster as the given primary.
type DBReplicaFilterer interface {
	FilterReplicaPods(ctx context.Context, client kubernetes.KubeClient, primary corev1.Pod) ([]corev1.Pod, error)
}

type DBFiler interface {
	Formats() map[sqlformat.Format]string
}

type DBHasUser interface {
	UserEnvs(conf *Global) kubernetes.ConfigLookups
	UserDefault() string
}

type DBHasPort interface {
	PortEnvs(conf *Global) kubernetes.ConfigLookups
	PortDefault() uint16
}

type DBHasPassword interface {
	PasswordEnvs(conf *Global) kubernetes.ConfigLookups
}

type DBHasDatabase interface {
	DatabaseEnvs(conf *Global) kubernetes.ConfigLookups
}

type DBDatabaseLister interface {
	DatabaseListQuery() string
}

type DBDatabaseDropper interface {
	DatabaseDropQuery(database string) string
}

type DBTableLister interface {
	TableListQuery() string
}

// DBTransactioner is implemented by dialects that restore plain SQL in a single transaction.
// The commit query is only sent once the entire input has been read successfully.
type DBTransactioner interface {
	BeginQuery() string
	CommitQuery() string
}

type DBAnalyzer interface {
	AnalyzeQuery() string
}

type DBCanDisableJob interface {
	DisableJob() bool
}
