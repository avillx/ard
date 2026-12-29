# Operations

Routine operational facts: starting, stopping, logs, cleanup and maintenance.


## Starting and stopping

The system is a single HTTP server process:

| Action | Detail |
|--------|--------|
| Start | Run the binary; the server serves the API on `ARD_PORT` (default 8080). All runtime parameters come from environment variables — see [environment-variables.md](environment-variables.md) |
| First start | The data directory is created and initialized ([configuration.md](configuration.md)) |
| Stop | `Ctrl-C` or `SIGTERM`: the process shuts down gracefully within a 10-second timeout and exits |


## Logs

Two destinations:

| Destination | Detail |
|-------------|--------|
| Console | The process output. Plain text by default (`ARD_LOG_JSON=true` switches to JSON lines); the level is controlled by `ARD_LOG_LEVEL` (default `error`) |
| Agent log | `sys.log` inside the data directory. It is meant to be readable by the agent itself, so it is the only log the agent may read. During maintenance it is trimmed to the last `ARD_MAX_LOGLINES` lines (default 1000) |


## Routine maintenance

A maintenance pass runs on a **fixed internal schedule** (every 2 hours between 12:00 and 22:00). Each pass:

| Action | Detail |
|--------|--------|
| Expired sessions | Deletes sessions whose last update is older than `ARD_SESSION_RETENTION` hours (default 240, i.e. 10 days); see [sessions.md](sessions.md) |
| Broken sessions | Deletes conversation files whose metadata cannot be read |
| Log trimming | Trims `sys.log` to `ARD_MAX_LOGLINES` |

Additionally, the temporary directory (`tmp/`, used for file staging) clears its entries **10 minutes after they are created** — files placed there do not need manual cleanup.


## Config changes

All configuration files in `conf/` are hot-reloaded: `models.toml`, `secrets.toml`, `mcp.toml`, `activity.toml`, `profiles.toml`, `tasks.toml`. A change is applied automatically; if it is invalid, the change is **rejected and the last valid state stays active** (see [configuration.md](configuration.md)). Prefer editing configs through the API; manual edits made while the service runs may be overwritten by API writes.


## Data directory

The data directory is the whole state of the system: configuration, profiles, sessions, skills, memory, activity, secrets. **Back it up regularly**, and back it up before version upgrades. Never edit its files while the service runs (except through the API) — the agent treats some of them (its own log, the sessions folder, `conf/profiles.toml`) as read-only or fully blocked and may overwrite manual changes.

The embedded documentation is re-seeded read-only into `docs/` on every start, so the agent can always consult the current docs from inside the system.


## Health checks

| Check | Meaning |
|-------|---------|
| `GET /health` returns `200` | The HTTP layer is up |
| `GET /providers`, `GET /mcp` | Connected state of external integrations at a glance |
| Logs | Config errors (e.g. an unreachable model provider) are logged and reported via the API error format rather than crashing the process — a running process is not necessarily a healthy one; check the logs |
