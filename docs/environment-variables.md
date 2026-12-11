# Environment Variables

The system is configured entirely through environment variables — there is no
`.env` file, no config flags. All variables are namespaced with the `ARD_`
prefix and are optional, except `ARD_DATAPATH` which is required.

## Reference

| Variable | Allowed values | Default | What it controls |
|----------|----------------|:-------:|------------------|
| `ARD_DATAPATH` | absolute filesystem path | — (required) | Directory that holds all configuration files and data (see [configuration.md](configuration.md)) |
| `ARD_PORT` | port number | `8080` | Port the HTTP API listens on |
| `ARD_LOG_LEVEL` | `debug`, `info`, `warn`, `error` | `error` | Minimum severity written to the console log |
| `ARD_LOG_JSON` | `true`, `false` | `false` | Write console log in JSON format instead of plain text |
| `ARD_LOG_INDENTED` | `true`, `false` | `false` | Pretty-print multi-line log values |
| `ARD_LOG_SOURCE` | `true`, `false` | `false` | Include the source location (file and line) in every log record |
| `ARD_CLEAN_UP_INTERVAL` | integer, hours | `12` | How often routine cleanup runs (temporary files, expired sessions, log trimming) |
| `ARD_SESSION_RETENTION` | integer, hours | `240` | How long a session lives before it is considered stale and removed (see [sessions.md](sessions.md)) |
| `ARD_MAX_LOGLINES` | integer | `1000` | Maximum number of lines kept in the agent-visible log file; the oldest lines are trimmed (see [operations.md](operations.md)) |
| `ARD_SHELL` | any shell | `/bin/sh` | Overrides the agent shell used by the shell tool |
| `ARD_SHELL_ATTRIBUTES` | space-separated shell flags | `-c` | Overrides the default shell attributes; mostly needed when `ARD_SHELL` is overridden |


## Units

`ARD_CLEAN_UP_INTERVAL` and `ARD_SESSION_RETENTION` are always expressed in **hours**.

## Examples

```bash
# Use a dedicated data directory and a non-default port
ARD_DATAPATH=/var/lib/ard ARD_PORT=9000 ./ard

# Verbose, structured logging for troubleshooting
ARD_DATAPATH=/var/lib/ard ARD_LOG_LEVEL=debug ARD_LOG_JSON=true ARD_LOG_SOURCE=true ./ard

# More aggressive cleanup and longer session retention
ARD_DATAPATH=/var/lib/ard ARD_CLEAN_UP_INTERVAL=4 ARD_SESSION_RETENTION=720 ./ard
```

With Docker:

```bash
docker run -e ARD_DATAPATH=/agents -e ARD_PORT=8080 -p 8080:8080 -v agents:/agents ghcr.io/ard/ard
```

## Notes

- `ARD_DATAPATH` must be set and must be an absolute path; the process refuses
  to start without it.
- A variable set to an empty string is treated as unset and the default applies.
- If a variable has an invalid value (for example `ARD_LOG_LEVEL=trace`), the
  process refuses to start and reports the problem.
- Changing variables requires a restart — unlike configuration files, they are
  not hot-reloaded.
