# Container Layout



```
/data
 ├─ config.yaml           # See also configuration reference
 ├─ config-backups/       # Timestamped config.yaml backups (last 100 retained)
 ├─ logs/                 # Rolling logs for agent, every data flow, Redpanda …
 ├─ redpanda/             # Redpanda data & WALs (backup-worthy)
 ├─ services/             # S6 service directories (only when S6_PERSIST_DIRECTORY=true)
 └─ hwid                  # Device fingerprint sent to the console

/tmp/umh-core-services/   # S6 service directories (default, cleared on restart)

/run/service/             # S6 scan directory (contains symlinks to service directories)
```

Mount **one persistent volume** (e.g. `umh-core-data`) to `/data` and you're done.

#### Advanced: Custom Data Location

If you need control over the exact data location (e.g., for compliance or backup requirements), you can use a custom folder instead of a Docker volume:

```bash
mkdir -p /path/to/umh-core-data
# Ensure container user has write access
chown -R 1000:1000 /path/to/umh-core-data
docker run -d --name umh-core -v /path/to/umh-core-data:/data:z ...
```

On SELinux systems (RHEL, Rocky), the `:z` flag allows Docker to relabel the directory. It's harmlessly ignored on other systems.

#### Upgrading Custom Folders to v0.44+

Version 0.44+ runs as a non-root user. If upgrading from an older version with a custom data folder, fix permissions first:

```bash
docker stop umh-core
docker rm umh-core

# Fix permissions for non-root container
sudo chown -R 1000:1000 /path/to/umh-core-data

docker run -d \
  --name umh-core \
  --restart unless-stopped \
  -v /path/to/umh-core-data:/data:z \
  management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
```

#### Migrating to Docker Volumes (Optional)

If you want to switch from a custom folder to a Docker volume:

```bash
docker stop umh-core
docker rm umh-core

# Create volume and copy data
docker volume create umh-core-data
docker run --rm \
  -v /path/to/umh-core-data:/source:ro,z \
  -v umh-core-data:/target \
  alpine sh -c "cp -av /source/. /target/"

# Fix permissions and start
docker run --rm -v umh-core-data:/data alpine chown -R 1000:1000 /data

docker run -d \
  --name umh-core \
  --restart unless-stopped \
  -v umh-core-data:/data \
  management.umh.app/oci/united-manufacturing-hub/umh-core:<VERSION>
```

Keep your old folder as backup for 24-48 hours before deleting.

### /config.yaml

See also [configuration-reference.md](configuration-reference.md "mention")

### /logs

Every process that S6 supervises writes to its own directory, `/data/logs/<service>/`. The agent writes to `/data/logs/umh-core/`. The read flow of a bridge writes to `/data/logs/benthos-dataflow-read-protocolconverter-<bridge name>/`. Each log line starts with an ISO 8601 timestamp in the container's local time.

After the timestamp, the agent's own lines follow the pattern `[LEVEL] [file:line] [Component] message - key=value`. A line that names a value ends with the key and the value, for example:

```
[INFO]   [actions/set-config-file.go:72]          [Communicator]                                Parsing SetConfigFile payload - user=jane@example.com
```

When someone runs an action from the Management Console, every line the action processing writes names that user. For each action the agent also writes audit records under the component name `[Audit]`: one when the action arrives and one when it finishes. They name the user, the action type, the action UUID and the outcome, so you can answer who did what, when. You read them where you already read the agent log: in the Management Console, the **Logs** button on the instance's Agent card opens it. The examples below use the terminal, the fallback for the same files:

```
[INFO]   [actions/actions.go:129]                 [Audit]                                       action received - user=jane@example.com, action_type=set-config-file, action_uuid=88dbe0d5-3373-50c7-945c-5d7d11d45da8
[INFO]   [actions/actions.go:206]                 [Audit]                                       action finished - user=jane@example.com, action_type=set-config-file, action_uuid=88dbe0d5-3373-50c7-945c-5d7d11d45da8, result=success
```

Audit records are never dropped by the log sampler, and they are written even when `LOGGING_LEVEL` is raised; `LOGGING_DISABLED=true` turns them off with every other log line. They stay in the same rotating log as every other line, so after a rotation the older ones are in the `@<timestamp>.s` archives. To see only them:

```bash
# the current log
grep '\[Audit\]' /data/logs/umh-core/current

# the rotated archives too
grep '\[Audit\]' /data/logs/umh-core/@*.s
```

| File/dir                                 | What it is for                                                                                 | When it appears                                                                                                     |
| ---------------------------------------- | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| **`current`**                            | The file S6 is _actively_ appending log lines to. Keep an eye on this one with `tail -f`.      | Always – it is recreated immediately after every rotation. ([Skarnet](https://skarnet.org/software/s6/s6-log.html)) |
| **`previous`**                           | A temporary name used _during_ a rotation; disappears once rotation completes.                 | Only while a rotation is in flight. ([Skarnet](https://skarnet.org/software/s6/s6-log.html))                        |
| **`@<timestamp>.s`**                     | An archived log that was rotated _cleanly_. The timestamp is the moment the rotation occurred, in TAI64N format. | After every successful rotation. ([Skarnet](https://skarnet.org/software/s6/s6-log.html))                           |
| **`@<timestamp>.u`**                     | A “unfinished” archive – it was the `current` file when the container was killed.              | Only after an un-clean shutdown. ([Skarnet](https://skarnet.org/software/s6/s6-log.html))                           |
| `lock`, `state`, `processed`, `newstate` | Book-keeping files S6-log uses while rotating or while a post-processor runs.                  | Internal – you normally ignore them. ([Skarnet](https://skarnet.org/software/s6/s6-log.html))                       |

#### The life-cycle in practice

1. **Normal running** – all services write to their own `current` file.
2. **Size hits the limit** – S6 atomically renames `current` to `@<timestamp>.s`, then immediately creates a fresh empty `current`. The agent's log rotates at 10 MB. Other services rotate at a size umh-core sets per service, or at s6-log's default of 99,999 bytes. ([Skarnet](https://skarnet.org/software/s6/s6-log.html))
3. **Prune** – S6 deletes the oldest archives. The agent keeps the newest 5, and every other service keeps the newest 20. ([Skarnet](https://skarnet.org/software/s6/s6-log.html))
4.  **You read logs** – use:

    ```bash
    # live stream
    tail -f /data/logs/<service>/current

    # inspect an old file (the '@…s' ones are plain text)
    less /data/logs/<service>/@<timestamp>.s
    ```

### /redpanda

The Redpanda data directory.

### HWID

A unique identifier for that UMH Core installation. Useful for troubleshooting.

### S6 Service Directories

UMH Core uses S6 overlay for service supervision. Service directories contain the runtime state and configuration for each managed service (Benthos, Redpanda, monitors, etc.).

By default, these directories are created in `/tmp/umh-core-services/` which is **cleared on container restart**, ensuring a clean state. This prevents issues from stale supervisor state files.

For debugging purposes, you can set `S6_PERSIST_DIRECTORY=true` to use `/data/services/` instead, which persists across container restarts. This allows inspection of S6 supervisor state files when troubleshooting service startup issues.

The `/run/service/` directory contains symlinks pointing to the actual service directories, which S6's scanner monitors for changes.

See the [Environment Variables](environment-variables.md) reference for more details on `S6_PERSIST_DIRECTORY`.
