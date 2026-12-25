package mariadb

import (
	"testing"

	"github.com/clevyr/kubedb/internal/command"
	"github.com/clevyr/kubedb/internal/config/conftypes"
	"github.com/clevyr/kubedb/internal/database/sqlformat"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/stretchr/testify/assert"
)

func TestMariaDB_DatabaseDropQuery(t *testing.T) {
	type args struct {
		database string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			"database",
			args{"database"},
			"set FOREIGN_KEY_CHECKS=0; drop database if exists `database`; create database `database`; set FOREIGN_KEY_CHECKS=1; use `database`;",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ma := MariaDB{}
			got := ma.DatabaseDropQuery(tt.args.database)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMariaDB_DumpCommand(t *testing.T) {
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
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--verbose",
				command.EndOfOpts,
				"d",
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
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--add-drop-table",
				"--verbose",
				command.EndOfOpts,
				"d",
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
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--verbose",
				command.EndOfOpts,
				"d",
				"table1",
				"table2",
			),
		},
		{
			"exclude-table",
			args{
				&conftypes.Dump{
					ExcludeTable: []string{"table1", "other.table2"},
					Global:       &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--ignore-table=d.table1",
				"--ignore-table=other.table2",
				"--verbose",
				command.EndOfOpts,
				"d",
			),
		},
		{
			"exclude-table-data",
			args{
				&conftypes.Dump{
					ExcludeTableData: []string{"table1", "other.table2"},
					Global:           &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--ignore-table-data=d.table1",
				"--ignore-table-data=other.table2",
				"--verbose",
				command.EndOfOpts,
				"d",
			),
		},
		{
			"port",
			args{&conftypes.Dump{Global: &conftypes.Global{Port: 1234}}},
			command.NewBuilder(
				command.Raw(`"$(command -v mariadb-dump || command -v mysqldump)"`),
				"--port=1234",
				"--verbose",
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ma := MariaDB{}
			got := ma.DumpCommand(tt.args.conf)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMariaDB_ExecCommand(t *testing.T) {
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
				command.NewEnv("MYSQL_PWD", "p"),
				"exec",
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--database=d",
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
				command.NewEnv("MYSQL_PWD", "p"),
				"exec",
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--database=d",
				"--skip-column-names",
			),
		},
		{
			"command",
			args{
				&conftypes.Exec{
					Command: "show databases",
					Global:  &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
			},
			command.NewBuilder(
				command.NewEnv("MYSQL_PWD", "p"),
				"exec",
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--host=1.1.1.1",
				"--user=u",
				"--database=d",
				"--execute=show databases",
			),
		},
		{
			"port",
			args{&conftypes.Exec{Global: &conftypes.Global{Port: 1234}}},
			command.NewBuilder(
				"exec",
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--port=1234",
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ma := MariaDB{}
			got := ma.ExecCommand(tt.args.conf)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMariaDB_DatabaseListQuery(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"default", "show databases"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ma := MariaDB{}
			got := ma.DatabaseListQuery()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMariaDB_PasswordEnvs(t *testing.T) {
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
			kubernetes.ConfigLookups{kubernetes.LookupEnv{"MARIADB_PASSWORD", "MYSQL_PASSWORD"}},
		},
		{
			"root",
			args{&conftypes.Global{Username: "root"}},
			kubernetes.ConfigLookups{kubernetes.LookupEnv{"MARIADB_ROOT_PASSWORD", "MYSQL_ROOT_PASSWORD"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := MariaDB{}
			got := db.PasswordEnvs(tt.args.c)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMariaDB_RestoreCommand(t *testing.T) {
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
			command.NewBuilder(
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--host=1.1.1.1",
				"--user=u",
				mariaDBSandboxFlag,
				"--database=d",
			),
		},
		{
			"plain",
			args{
				&conftypes.Restore{
					Global: &conftypes.Global{Host: "1.1.1.1", Database: "d", Username: "u", Password: "p"},
				},
				sqlformat.Plain,
			},
			command.NewBuilder(
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--host=1.1.1.1",
				"--user=u",
				mariaDBSandboxFlag,
				"--database=d",
			),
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
				command.NewEnv("MYSQL_PWD", "p"),
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--host=1.1.1.1",
				"--user=u",
				mariaDBSandboxFlag,
				"--database=d",
			),
		},
		{
			"port",
			args{&conftypes.Restore{Global: &conftypes.Global{Port: 1234}}, sqlformat.Plain},
			command.NewBuilder(
				command.Raw(`"$(command -v mariadb || command -v mysql)"`),
				"--port=1234",
				mariaDBSandboxFlag,
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ma := MariaDB{}
			got := ma.RestoreCommand(tt.args.conf, tt.args.inputFormat)
			assert.Equal(t, tt.want, got)
		})
	}
}
