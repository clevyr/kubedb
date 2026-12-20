## kubedb restore

Restore a sql file to a database

### Synopsis

Restore a sql file to a database.

Supported Databases:
  postgres, mariadb, mongodb, meilisearch

File Path:
  - Raw sql file. Typically with a ".sql" file extension
  - Gzipped sql file. Typically with a ".sql.gz" file extension
  - For Postgres: custom dump file. Typically with a ".dmp" file extension

Cloud Download:
  - Use "s3://" for S3, "gs://" for GCS, or "b2://" for Backblaze B2.
  - Cloud config is loaded from the environment (similar to the aws and gcloud tools).

```
kubedb restore filename [flags]
```

### Options

```
      --analyze[=true|false]                 Run an analyze query after restore (default true)
  -c, --clean[=true|false]                   Clean (drop) database objects before recreating (default true)
      --create-job[=true|false]              Create a job that will run the database client (default true)
      --create-network-policy[=true|false]   Creates a network policy allowing the KubeDB job to talk to the database. (default true)
  -d, --dbname string                        Database name to use (default discovered)
  -f, --force[=true|false]                   Do not prompt before restore
  -F, --format string                        Output file format (one of gzip, custom, plain) (default "gzip")
      --halt-on-error[=true|false]           Halt on error (Postgres only) (default true)
  -h, --help[=true|false]                    help for restore
  -i, --input string                         Input file path (can also be set using a positional arg)
      --job-pod-labels stringToString        Pod labels to add to the job (default [])
  -O, --no-owner[=true|false]                Skip restoration of object ownership in plain-text format (default true)
      --opts string                          Additional options to pass to the database client command
  -p, --password string                      Database password (default discovered)
      --port uint16                          Database port (default discovered)
      --progress[=true|false]                Enables the progress bar (default true)
  -q, --quiet[=true|false]                   Silence remote log output
      --remote-gzip[=true|false]             Compress data over the wire. Results in lower bandwidth usage, but higher database load. May improve speed on slow connections. (default true)
  -1, --single-transaction[=true|false]      Restore as a single transaction (default true)
  -U, --username string                      Database username (default discovered)
```

### Options inherited from parent commands

```
      --config string                  Path to the config file (default "$HOME/.config/kubedb/config.yaml")
      --context string                 Kubernetes context name
      --dialect string                 Database dialect. (one of postgres, mariadb, mongodb, redis, meilisearch) (default discovered)
      --healthchecks-ping-url string   Notification handler URL
      --kubeconfig string              Paths to the kubeconfig file (default "$HOME/.kube/config")
      --log-format string              Log format (one of auto, color, plain, json) (default "auto")
      --log-level string               Log level (one of trace, debug, info, warn, error) (default "info")
  -n, --namespace string               Kubernetes namespace
      --pod string                     Perform detection from a pod instead of searching the namespace
```

### SEE ALSO

* [kubedb](kubedb.md)	 - Painlessly work with databases in Kubernetes.

