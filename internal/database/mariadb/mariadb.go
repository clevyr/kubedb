package mariadb

import (
	"strconv"
	"strings"

	"github.com/clevyr/kubedb/internal/command"
	"github.com/clevyr/kubedb/internal/config/conftypes"
	"github.com/clevyr/kubedb/internal/database/sqlformat"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/clevyr/kubedb/internal/kubernetes/filter"
	"k8s.io/apimachinery/pkg/selection"
)

var (
	_ conftypes.DBAliaser         = MariaDB{}
	_ conftypes.DBOrderer         = MariaDB{}
	_ conftypes.DBDumper          = MariaDB{}
	_ conftypes.DBExecer          = MariaDB{}
	_ conftypes.DBRestorer        = MariaDB{}
	_ conftypes.DBHasUser         = MariaDB{}
	_ conftypes.DBHasPort         = MariaDB{}
	_ conftypes.DBHasPassword     = MariaDB{}
	_ conftypes.DBHasDatabase     = MariaDB{}
	_ conftypes.DBDatabaseLister  = MariaDB{}
	_ conftypes.DBDatabaseDropper = MariaDB{}
	_ conftypes.DBTableLister     = MariaDB{}
)

type MariaDB struct{}

const (
	dialectMariaDB = "mariadb"
	dialectMySQL   = "mysql"
)

func (MariaDB) Name() string { return dialectMariaDB }

func (MariaDB) PrettyName() string { return "MariaDB" }

func (MariaDB) Aliases() []string { return []string{"maria", dialectMySQL} }

func (MariaDB) Priority() uint8 { return 255 }

func (MariaDB) PortEnvs(_ *conftypes.Global) kubernetes.ConfigLookups {
	return kubernetes.ConfigLookups{kubernetes.LookupEnv{"MARIADB_PORT_NUMBER", "MYSQL_PORT_NUMBER"}}
}

func (MariaDB) PortDefault() uint16 {
	return 3306
}

func (MariaDB) DatabaseEnvs(_ *conftypes.Global) kubernetes.ConfigLookups {
	return kubernetes.ConfigLookups{kubernetes.LookupEnv{"MARIADB_DATABASE", "MYSQL_DATABASE"}}
}

func (MariaDB) DatabaseListQuery() string { return "show databases" }

func (MariaDB) TableListQuery() string { return "show tables" }

func (MariaDB) UserEnvs(_ *conftypes.Global) kubernetes.ConfigLookups {
	return kubernetes.ConfigLookups{kubernetes.LookupEnv{"MARIADB_USER", "MYSQL_USER"}}
}

func (MariaDB) UserDefault() string { return "root" }

func (db MariaDB) DatabaseDropQuery(database string) string {
	database = db.quoteIdentifier(database)
	// MySQL does not support "create or replace database"
	return "set FOREIGN_KEY_CHECKS=0; drop database if exists " + database + "; create database " + database + "; set FOREIGN_KEY_CHECKS=1; use " + database + ";"
}

func (MariaDB) PodFilters() filter.Filter {
	return filter.Or{
		filter.And{
			filter.Label{
				Name:     "app.kubernetes.io/name",
				Operator: selection.In,
				Values:   []string{dialectMariaDB, dialectMySQL},
			},
			filter.Label{
				Name:     "app.kubernetes.io/component",
				Operator: selection.NotEquals,
				Value:    "secondary",
			},
		},
		filter.Label{Name: "app.kubernetes.io/name", Value: "mariadb-galera"},
		filter.Label{
			Name:     "app",
			Operator: selection.In,
			Values:   []string{dialectMariaDB, dialectMySQL},
		},
	}
}

func (db MariaDB) PasswordEnvs(c *conftypes.Global) kubernetes.ConfigLookups {
	if c.Username == db.UserDefault() {
		return kubernetes.ConfigLookups{
			kubernetes.LookupEnv{"MARIADB_ROOT_PASSWORD", "MYSQL_ROOT_PASSWORD"},
		}
	}
	return kubernetes.ConfigLookups{
		kubernetes.LookupEnv{"MARIADB_PASSWORD", "MYSQL_PASSWORD"},
	}
}

func (MariaDB) newCmd(conf *conftypes.Global, p ...any) *command.Builder {
	cmd := command.NewBuilder(p...)
	if conf.Host != "" {
		cmd.Push("--host=" + conf.Host)
	}
	if conf.Port != 0 {
		cmd.Push("--port=" + strconv.Itoa(int(conf.Port)))
	}
	if conf.Username != "" {
		cmd.Push("--user=" + conf.Username)
	}
	if conf.Password != "" {
		cmd.Unshift(conf.PasswordArg("MYSQL_PWD"))
	}
	return cmd
}

const mariaDBCmd command.Raw = `"$(command -v mariadb || command -v mysql)"`

func (db MariaDB) ExecCommand(conf *conftypes.Exec) *command.Builder {
	cmd := db.newCmd(conf.Global, "exec", mariaDBCmd)
	if conf.Database != "" {
		cmd.Push("--database=" + conf.Database)
	}
	if conf.DisableHeaders {
		cmd.Push("--skip-column-names")
	}
	if conf.Command != "" {
		cmd.Push("--execute=" + conf.Command)
	}
	return cmd
}

const mariaDBDumpCmd command.Raw = `"$(command -v mariadb-dump || command -v mysqldump)"`

// qualifyTable adds the database name to a table, which is required by the ignore flags.
func (MariaDB) qualifyTable(database, table string) string {
	if database == "" || strings.Contains(table, ".") {
		return table
	}
	return database + "." + table
}

func (db MariaDB) DumpCommand(conf *conftypes.Dump) *command.Builder {
	cmd := db.newCmd(conf.Global, mariaDBDumpCmd)
	if conf.Clean {
		cmd.Push("--add-drop-table")
	}
	for _, table := range conf.ExcludeTable {
		cmd.Push("--ignore-table=" + db.qualifyTable(conf.Database, table))
	}
	for _, table := range conf.ExcludeTableData {
		// Only supported by MariaDB. mysqldump exits with an error.
		cmd.Push("--ignore-table-data=" + db.qualifyTable(conf.Database, table))
	}
	if !conf.Quiet {
		cmd.Push("--verbose")
	}
	if conf.Database != "" || len(conf.Table) != 0 {
		cmd.Push(command.EndOfOpts)
		if conf.Database != "" {
			cmd.Push(conf.Database)
		}
		for _, table := range conf.Table {
			cmd.Push(table)
		}
	}
	return cmd
}

// mariaDBSandboxFlag expands to the flag that stops the client from running shell commands (`\!`)
// found in a dump. MariaDB and MySQL use different flags, and older clients support neither,
// so the client's help output is checked. Expands to nothing if unsupported.
const mariaDBSandboxFlag = `$(` + mariaDBCmd +
	` --help 2>/dev/null </dev/null | grep -oEm1 -e '--sandbox|--skip-system-command')`

func (db MariaDB) RestoreCommand(conf *conftypes.Restore, _ sqlformat.Format) *command.Builder {
	cmd := db.newCmd(conf.Global, mariaDBCmd)
	cmd.Push(mariaDBSandboxFlag)
	if conf.Database != "" {
		cmd.Push("--database=" + conf.Database)
	}
	return cmd
}

func (MariaDB) Formats() map[sqlformat.Format]string {
	return map[sqlformat.Format]string{
		sqlformat.Plain: ".sql",
		sqlformat.Gzip:  ".sql.gz",
	}
}

func (db MariaDB) quoteIdentifier(param string) string {
	param = strings.ReplaceAll(param, "`", "``")
	param = "`" + param + "`"
	return param
}
