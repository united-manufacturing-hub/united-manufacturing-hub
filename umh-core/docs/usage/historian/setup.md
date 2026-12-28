# Set Up the Historian

Each instance has one Historian connection, which every Historian bridge on the instance uses. This
page lists what the database needs and the fields of the connection form. To size the machine and
the disk, see [Historian Sizing](sizing.md). When a query reports a missing table, see
[Historian SQL Query Returns No Rows](historian-sql-query-returns-no-rows.md).

## Requirements

- TimescaleDB on PostgreSQL 16 or newer, reachable from the umh-core container. Older versions reject
  hyphens in location paths such as `line-1`.
- The `timescaledb` and `ltree` extensions.
- An existing database.
- A login role, created before the first Historian bridge starts. The bridge creates the `umh` schema
  as this role. A database-level grant is enough:

  ```sql
  CREATE ROLE umh_owner WITH LOGIN PASSWORD 'your_password';
  GRANT CREATE, CONNECT ON DATABASE umh TO umh_owner;
  ```

  If the database already has a `umh` schema, use the role that owns it. A role that cannot write to
  its tables fails when the bridge starts.

The [Recommended UMH Stack](../../production/deployment/docker-compose/additional-services/recommended-umh-stack.md),
called Getting Started Stack in the Management Console, meets these requirements and uses the
`postgres` user. To add only the database to a running instance, see
[TimescaleDB](../../production/deployment/docker-compose/additional-services/timescaledb.md).

## Connection form

The form opens from **Plugins** → **Add plugin** → **Historian**, or from **Edit Config** on the
Historian overview page. **Save & Deploy** stores the form in the `historian:` section of
`config.yaml`. With the values for the Getting Started Stack, the section is:

```yaml
historian:
  timescale:
    host: pgbouncer
    port: 5432
    database: umh
    username: postgres
    password: your_timescaledb_password
    sslmode: disable
```

| Field | Key under `historian.timescale` | Default | Notes |
|---|---|---|---|
| **Host** | `host` | required | Hostname or IP address, resolved from inside the umh-core container. In the Getting Started Stack, `pgbouncer` is the name of the PgBouncer service in `docker-compose.yaml`: containers in a Compose stack reach each other by service name. If you rename the service, enter the new name. |
| **Port** | `port` | `5432` | Point this at PgBouncer if you use one. |
| **Database** | `database` | `umh` | Must already exist. |
| **User** | `username` | `umh_owner` | The login role from the requirements. |
| **Password** | `password` | required | Hidden in the UI and redacted in logs. A literal value: environment variable references such as `${PGPASSWORD}` are not supported. In the [Getting Started Stack](../../production/deployment/docker-compose/additional-services/recommended-umh-stack.md), the value you set `TIMESCALEDB_PASSWORD` to. |
| **SSL Mode** | `sslmode` | `require` | `require` or `disable` in the form. |

`require` encrypts the connection without verifying the server certificate. Use `disable` only when
the database or PgBouncer has no TLS, as in the Getting Started Stack. To verify the certificate, set
`sslmode: verify-full` in `config.yaml` and give the certificate paths inside the container in
`sslrootcert`, `sslcert` and `sslkey`. These three keys are allowed only with `verify-full`.

A change applies without a restart: umh-core reloads `config.yaml` and restarts every Historian bridge
with the new values. Removing the section does not stop the Historian bridges: they keep running
with the last connection values, and umh-core logs a config error. To stop writing, stop the bridges.

## PgBouncer

Every Historian bridge opens its own database connections, and PostgreSQL accepts about 100 by
default. Put PgBouncer in front of the database and enter its host and port in the form. The Getting
Started Stack includes it.

## Editing and removing

Editing the connection updates every Historian bridge on the instance. Leave the password field
empty to keep the stored password.

**Delete** in the menu of the Historian card removes the connection. Historian bridges on the
instance keep running and writing with the last connection values until you stop or delete them. The
stored data stays in the database.
