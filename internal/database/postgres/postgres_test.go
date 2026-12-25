package postgres

import (
	"testing"

	"github.com/clevyr/kubedb/internal/command"
	"github.com/clevyr/kubedb/internal/config/conftypes"
	"github.com/clevyr/kubedb/internal/database/sqlformat"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
)

func newCNPGPod() corev1.Pod {
	return corev1.Pod{
		Name: "postgresql-1",
		Labels: map[string]string{
			"cnpg.io/cluster": "postgresql",
		},
	}
}

func TestPostgres_DumpCommand(t *testing.T) {
	type args struct {
		conf *conftypes.Dump
	}
	tests := []struct {
		name string
		args args
		want *command.Builder
	}{
		{
			"default",
			args{
				&conftypes.Dump{
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--verbose",
			),
		},
		{
			"clean",
			args{
				&conftypes.Dump{
					Clean:  true,
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--clean",
				"--verbose",
			),
		},
		{
			"no-owner",
			args{
				&conftypes.Dump{
					NoOwner: true,
					Global:  &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--no-owner",
				"--verbose",
			),
		},
		{
			"if-exists",
			args{
				&conftypes.Dump{
					Clean:    true,
					IfExists: true,
					Global:   &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--clean",
				"--if-exists",
				"--verbose",
			),
		},
		{
			"if-exists without clean",
			args{
				&conftypes.Dump{
					IfExists: true,
					Global:   &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--verbose",
			),
		},
		{
			"tables",
			args{
				&conftypes.Dump{
					Table:  []string{"table1", "table2"},
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				`--table="table1"`,
				`--table="table2"`,
				"--verbose",
			),
		},
		{
			"exclude-table",
			args{
				&conftypes.Dump{
					ExcludeTable: []string{"table1", "table2"},
					Global:       &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				`--exclude-table="table1"`,
				`--exclude-table="table2"`,
				"--verbose",
			),
		},
		{
			"exclude-table-data",
			args{
				&conftypes.Dump{
					ExcludeTableData: []string{"table1", "table2"},
					Global:           &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				`--exclude-table-data="table1"`,
				`--exclude-table-data="table2"`,
				"--verbose",
			),
		},
		{
			"custom",
			args{
				&conftypes.Dump{
					Format: sqlformat.Custom,
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"pg_dump",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--format=custom",
				"--verbose",
			),
		},
		{
			"port",
			args{&conftypes.Dump{Global: &conftypes.Global{Port: 1234}}},
			command.NewBuilder("pg_dump", "--port=1234", "--verbose"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := Postgres{}
			got := po.DumpCommand(tt.args.conf)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPostgres_ExecCommand(t *testing.T) {
	type args struct {
		conf *conftypes.Exec
	}
	tests := []struct {
		name string
		args args
		want *command.Builder
	}{
		{
			"default",
			args{
				&conftypes.Exec{
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"exec",
				"psql",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
			),
		},
		{
			"disable-headers",
			args{
				&conftypes.Exec{
					DisableHeaders: true,
					Global:         &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"exec",
				"psql",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--tuples-only",
			),
		},
		{
			"command",
			args{
				&conftypes.Exec{
					Command: "select true",
					Global:  &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("PGPASSWORD", "p"),
				"exec",
				"psql",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--command=select true",
			),
		},
		{
			"default",
			args{&conftypes.Exec{Global: &conftypes.Global{Port: 1234}}},
			command.NewBuilder("exec", "psql", "--port=1234"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := Postgres{}
			got := po.ExecCommand(tt.args.conf)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPostgres_FilterPods(t *testing.T) {
	primaryPod := corev1.Pod{
		Name: "postgresql-primary",
		Labels: map[string]string{
			"app.kubernetes.io/name":      "postgresql",
			"app.kubernetes.io/component": "primary",
		},
	}

	replicaPod := corev1.Pod{
		Name: "postgresql-replica",
		Labels: map[string]string{
			"app.kubernetes.io/name":      "postgresql",
			"app.kubernetes.io/component": "replica",
		},
	}

	type args struct {
		client kubernetes.KubeClient
		pods   []corev1.Pod
	}
	tests := []struct {
		name    string
		args    args
		want    []corev1.Pod
		wantErr require.ErrorAssertionFunc
	}{
		{
			"postgresql",
			args{
				kubernetes.KubeClient{},
				[]corev1.Pod{primaryPod},
			},
			[]corev1.Pod{primaryPod},
			require.NoError,
		},
		{
			"postgresql-mixed",
			args{
				kubernetes.KubeClient{},
				[]corev1.Pod{primaryPod, replicaPod},
			},
			[]corev1.Pod{primaryPod},
			require.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := Postgres{}
			got, err := po.FilterPods(t.Context(), tt.args.client, tt.args.pods)
			tt.wantErr(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPostgres_FilterReplicaPods(t *testing.T) {
	bitnamiPrimary := corev1.Pod{
		Name:      "postgresql-primary-0",
		Namespace: "default",
		Labels: map[string]string{
			"app.kubernetes.io/name":      "postgresql",
			"app.kubernetes.io/instance":  "postgresql",
			"app.kubernetes.io/component": "primary",
		},
	}
	bitnamiRead := corev1.Pod{
		Name:      "postgresql-read-0",
		Namespace: "default",
		Labels: map[string]string{
			"app.kubernetes.io/name":      "postgresql",
			"app.kubernetes.io/instance":  "postgresql",
			"app.kubernetes.io/component": "read",
		},
	}
	otherRead := corev1.Pod{
		Name:      "other-read-0",
		Namespace: "default",
		Labels: map[string]string{
			"app.kubernetes.io/name":      "postgresql",
			"app.kubernetes.io/instance":  "other",
			"app.kubernetes.io/component": "read",
		},
	}

	cnpgPod := func(name, cluster, role string) corev1.Pod {
		return corev1.Pod{
			Name:      name,
			Namespace: "default",
			Labels:    map[string]string{"cnpg.io/cluster": cluster, "cnpg.io/instanceRole": role},
		}
	}
	cnpgPrimary := cnpgPod("postgresql-1", "postgresql", "primary")
	cnpgReplica := cnpgPod("postgresql-2", "postgresql", "replica")
	cnpgOtherReplica := cnpgPod("other-2", "other", "replica")

	zalandoPod := func(name, cluster, role string) corev1.Pod {
		return corev1.Pod{
			Name:      name,
			Namespace: "default",
			Labels:    map[string]string{"application": "spilo", "cluster-name": cluster, "spilo-role": role},
		}
	}
	zalandoPrimary := zalandoPod("postgresql-0", "postgresql", "master")
	zalandoReplica := zalandoPod("postgresql-1", "postgresql", "replica")
	zalandoOtherReplica := zalandoPod("other-1", "other", "replica")

	newClient := func(pods ...corev1.Pod) kubernetes.KubeClient {
		objects := make([]runtime.Object, 0, len(pods))
		for _, pod := range pods {
			objects = append(objects, &pod)
		}
		return kubernetes.KubeClient{ClientSet: kubernetesfake.NewClientset(objects...), Namespace: "default"}
	}

	type args struct {
		client  kubernetes.KubeClient
		primary corev1.Pod
	}
	tests := []struct {
		name    string
		args    args
		want    []corev1.Pod
		wantErr require.ErrorAssertionFunc
	}{
		{
			"bitnami",
			args{newClient(bitnamiPrimary, bitnamiRead, otherRead), bitnamiPrimary},
			[]corev1.Pod{bitnamiRead},
			require.NoError,
		},
		{
			"cnpg",
			args{newClient(cnpgPrimary, cnpgReplica, cnpgOtherReplica), cnpgPrimary},
			[]corev1.Pod{cnpgReplica},
			require.NoError,
		},
		{
			"cnpg-no-replica",
			args{newClient(cnpgPrimary, cnpgOtherReplica), cnpgPrimary},
			[]corev1.Pod{},
			require.NoError,
		},
		{
			"zalando",
			args{newClient(zalandoPrimary, zalandoReplica, zalandoOtherReplica), zalandoPrimary},
			[]corev1.Pod{zalandoReplica},
			require.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Postgres{}.FilterReplicaPods(t.Context(), tt.args.client, tt.args.primary)
			tt.wantErr(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPostgres_PasswordEnvs(t *testing.T) {
	type args struct {
		c *conftypes.Global
	}
	tests := []struct {
		name string
		args args
		want kubernetes.ConfigLookups
	}{
		{
			"default",
			args{&conftypes.Global{}},
			kubernetes.ConfigLookups{
				kubernetes.LookupEnv{"POSTGRES_PASSWORD", "PGPOOL_POSTGRES_PASSWORD", "PGPASSWORD_SUPERUSER"},
			},
		},
		{
			"postgres",
			args{&conftypes.Global{Username: "postgres"}},
			kubernetes.ConfigLookups{
				kubernetes.LookupEnv{
					"POSTGRES_POSTGRES_PASSWORD",
					"POSTGRES_PASSWORD",
					"PGPOOL_POSTGRES_PASSWORD",
					"PGPASSWORD_SUPERUSER",
				},
			},
		},
		{"cnpg", args{&conftypes.Global{DBPod: newCNPGPod()}}, kubernetes.ConfigLookups{
			kubernetes.LookupNamedSecret{
				Name: "postgresql-app",
				Key:  "password",
			},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := Postgres{}
			got := db.PasswordEnvs(tt.args.c)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPostgres_RestoreCommand(t *testing.T) {
	pgpassword := command.NewEnv("PGPASSWORD", "p")

	type args struct {
		conf        *conftypes.Restore
		inputFormat sqlformat.Format
	}
	tests := []struct {
		name string
		args args
		want *command.Builder
	}{
		{
			"gzip",
			args{
				&conftypes.Restore{
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Gzip,
			},
			command.NewBuilder(pgpassword, "psql", "--host=1.1.1.1", "--username=u", "--dbname=d"),
		},
		{
			"plain",
			args{
				&conftypes.Restore{
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Plain,
			},
			command.NewBuilder(pgpassword, "psql", "--host=1.1.1.1", "--username=u", "--dbname=d"),
		},
		{
			"custom",
			args{
				&conftypes.Restore{
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Custom,
			},
			command.NewBuilder(
				pgpassword,
				"pg_restore",
				"--format=custom",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--verbose",
			),
		},
		{
			"custom-no-owner",
			args{
				&conftypes.Restore{
					NoOwner: true,
					Global:  &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Custom,
			},
			command.NewBuilder(
				pgpassword,
				"pg_restore",
				"--format=custom",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--no-owner",
				"--verbose",
			),
		},
		{
			"single-transaction",
			args{
				&conftypes.Restore{
					SingleTransaction: true,
					Global:            &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Custom,
			},
			command.NewBuilder(
				pgpassword,
				"pg_restore",
				"--format=custom",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--verbose",
				"--single-transaction",
			),
		},
		{
			"single-transaction-plain",
			args{
				&conftypes.Restore{
					SingleTransaction: true,
					Global:            &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Plain,
			},
			command.NewBuilder(pgpassword, "psql", "--host=1.1.1.1", "--username=u", "--dbname=d"),
		},
		{
			"custom clean",
			args{
				&conftypes.Restore{
					Clean:  true,
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Custom,
			},
			command.NewBuilder(
				pgpassword,
				"pg_restore",
				"--format=custom",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--clean",
				"--verbose",
			),
		},
		{
			"custom halt",
			args{
				&conftypes.Restore{
					HaltOnError: true,
					Global:      &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Custom,
			},
			command.NewBuilder(
				pgpassword,
				"pg_restore",
				"--format=custom",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--exit-on-error",
				"--verbose",
			),
		},
		{
			"sql-quiet",
			args{
				&conftypes.Restore{
					Global: &conftypes.Global{
						Host:     "1.1.1.1",
						Database: "d",
						Username: "u",
						Password: "p",
						Quiet:    true,
					},
				},
				sqlformat.Gzip,
			},
			command.NewBuilder(
				command.NewEnv("PGOPTIONS", "-c client_min_messages=WARNING"),
				pgpassword,
				"psql",
				"--host=1.1.1.1",
				"--username=u",
				"--dbname=d",
				"--quiet",
				"--output=/dev/null",
			),
		},
		{
			"port",
			args{&conftypes.Restore{Global: &conftypes.Global{Port: 1234}}, sqlformat.Plain},
			command.NewBuilder("psql", "--port=1234"),
		},
		{
			"halt_on_error",
			args{&conftypes.Restore{HaltOnError: true, Global: &conftypes.Global{}}, sqlformat.Plain},
			command.NewBuilder("psql", "--set=ON_ERROR_STOP=1"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := Postgres{}
			got := po.RestoreCommand(tt.args.conf, tt.args.inputFormat)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPostgres_quoteParam(t *testing.T) {
	type args struct {
		param string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{"simple", args{"table"}, `"table"`},
		{"capital", args{"Table"}, `"Table"`},
		{"wildcard-prefix", args{"*Table"}, `""*"Table"`},
		{"wildcard", args{"T*ble"}, `"T"*"ble"`},
		{"schema", args{"public.Table"}, `"public"."Table"`},
		{"schema wildcard", args{"public.T*"}, `"public"."T"*""`},
		{"quoted", args{`"public"."my.table"`}, `"public"."my.table"`},
		{"wildcard-suffix", args{"Table*"}, `"Table"*""`},
		{"wildcard-both", args{"*Table*"}, `""*"Table"*""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := Postgres{}
			got := po.quoteParam(tt.args.param)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPostgres_cnpgSecretName(t *testing.T) {
	type args struct {
		conf *conftypes.Global
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{"default", args{&conftypes.Global{DBPod: newCNPGPod()}}, "postgresql-app"},
		{"postgres", args{&conftypes.Global{Username: "postgres", DBPod: newCNPGPod()}}, "postgresql-superuser"},
		{"other", args{&conftypes.Global{}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := Postgres{}
			assert.Equal(t, tt.want, db.cnpgSecretName(tt.args.conf))
		})
	}
}

func TestPostgres_PortEnvs(t *testing.T) {
	type args struct {
		conf *conftypes.Global
	}
	tests := []struct {
		name string
		args args
		want kubernetes.ConfigLookups
	}{
		{
			"default",
			args{&conftypes.Global{}},
			kubernetes.ConfigLookups{kubernetes.LookupEnv{"POSTGRESQL_PORT_NUMBER"}},
		},
		{"cnpg", args{&conftypes.Global{DBPod: newCNPGPod()}}, kubernetes.ConfigLookups{
			kubernetes.LookupNamedSecret{
				Name: "postgresql-app",
				Key:  "port",
			},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := Postgres{}
			assert.Equal(t, tt.want, db.PortEnvs(tt.args.conf))
		})
	}
}

func TestPostgres_DatabaseEnvs(t *testing.T) {
	type args struct {
		conf *conftypes.Global
	}
	tests := []struct {
		name string
		args args
		want kubernetes.ConfigLookups
	}{
		{
			"default",
			args{&conftypes.Global{}},
			kubernetes.ConfigLookups{
				kubernetes.LookupEnv{"POSTGRES_DATABASE", "POSTGRES_DB"},
				kubernetes.LookupDefault("postgres"),
			},
		},
		{"cnpg", args{&conftypes.Global{DBPod: newCNPGPod()}}, kubernetes.ConfigLookups{
			kubernetes.LookupNamedSecret{
				Name: "postgresql-app",
				Key:  "dbname",
			},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := Postgres{}
			assert.Equal(t, tt.want, db.DatabaseEnvs(tt.args.conf))
		})
	}
}

func TestPostgres_UserEnvs(t *testing.T) {
	type args struct {
		conf *conftypes.Global
	}
	tests := []struct {
		name string
		args args
		want kubernetes.ConfigLookups
	}{
		{
			"default",
			args{&conftypes.Global{}},
			kubernetes.ConfigLookups{
				kubernetes.LookupEnv{"POSTGRES_USER", "PGPOOL_POSTGRES_USERNAME", "PGUSER_SUPERUSER"},
			},
		},
		{"cnpg", args{&conftypes.Global{DBPod: newCNPGPod()}}, kubernetes.ConfigLookups{
			kubernetes.LookupNamedSecret{
				Name: "postgresql-app",
				Key:  "username",
			},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := Postgres{}
			assert.Equal(t, tt.want, db.UserEnvs(tt.args.conf))
		})
	}
}
