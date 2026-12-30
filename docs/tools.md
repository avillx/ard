# Tools

An agent acts through **tools** — small, well-defined operations it can invoke in the middle of a conversation (read a file, run a command, delegate a task). Tools are grouped into named **tool servers**; an agent is attached to a tool server as a whole, not to individual tools. The list of servers attached to an agent is set in its `tool_servers` setting (see [profiles.md](profiles.md)).

Tools are declared to the model with their names, parameter schemas and descriptions; the agent chooses when and how to call them.


## Built-in tool servers

The names below are available out of the box. External MCP servers register their tools under their own server id (see [mcp.md](mcp.md)), and a client can provide additional servers for a single request (see [chat.md](chat.md)).


### `filesystem` — file access

Work with files inside the data directory ([configuration.md](configuration.md)):

| Tool | What it does |
|------|--------------|
| `read` | Read a text or image file; read a directory listing (2 levels deep); read a line range of a text file |
| `write` | Write content to a file, creating parent directories; overwrite or append mode |
| `edit` | Replace a unique string in a file; the `old` value must match exactly once |
| `move` | Move or rename a file or a directory |
| `find` | Glob-based path search; with a regex, searches file contents and returns matching lines |


### `edit` — precise edits

| Tool | What it does |
|------|--------------|
| `edit` | Replace a unique string in a file; the `old` value must match exactly once |

Unlike `filesystem`, this server is not confined to the data directory — it edits files directly on the file system. It exists for agents that already drive `shell`; the intended setup is `shell` + `edit` + `view`.


### `view` — image viewing

| Tool | What it does |
|------|--------------|
| `view` | Return an image file (png, jpeg, webp, bmp) to the model as image content |

Not confined to the data directory either; completes the same `shell` + `edit` + `view` setup.


### `shell` — shell commands

Run shell commands inside the data directory:

| Tool | What it does |
|------|--------------|
| `shell` | Execute a one-liner command with arguments `command`, `cwd`, `timeout` |

Behaviour details:

| Fact | Detail |
|------|--------|
| Fresh process | Every call runs in a fresh shell session — no state persists between calls; combine operations with pipes or write files instead |
| Timeout | Default 30 seconds; longer operations need an explicit `timeout` (in seconds, up to 15 minutes) |
| Environment | Secrets are passed as environment variables (see [secrets.md](secrets.md)), plus `ARD_AGENT_PROFILE_ID` and `ARD_AGENT_SESSION_ID` |
| Shell | Default `/bin/sh -c`; override with `ARD_SHELL` / `ARD_SHELL_ATTRIBUTES` (the Docker image uses `/bin/bash`) |
| Output | Commands return combined stdout/stderr and the exit status; a timed-out command is terminated and reported as such |


### `todo` — task planning

A lightweight per-session harness: a to-do list the agent uses to plan multi-step work.

| Tool | What it does |
|------|--------------|
| `todo_create` | Create one or more todos |
| `todo_update` | Change a todo's status by id |
| `todo_list` | List todos of the current session |

Statuses: `pending`, `in_progress`, `done`, `declined`. The list is scoped to the current session and kept in memory — it does not survive restarts. If an agent tries to stop without closing all tasks, it gets a caution about the undone points.


### `agent` — delegation

| Tool | What it does |
|------|--------------|
| `sub_agent` | Ask a question or delegate a task to another profile by name |

Delegation runs in a fresh session of the target profile (or continues an existing one); the caller receives the answer as a tool result. See [subagents.md](subagents.md) for details.


## Access restrictions

Filesystem access is governed by OS-level permissions applied to the data directory:

| Path | Agent access |
|------|--------------|
| `sessions/` | Completely blocked — the agent cannot read or write conversation history |
| `conf/profiles.toml` | Blocked — profiles are managed through the API or by the operator |
| `activity/` | Read-only |
| `sys.log` | Read-only |
| `docs/`, `skills/ard-sys/` | Read-only — system-managed content |
| Everything else | Writable |

Independent of these rules, secret values are masked from everything the agent reads (see [secrets.md](secrets.md)), and tool results larger than 24 KB are truncated before they reach the model.


## Inspecting tools

There is no dedicated tools endpoint; the tools each profile can use follow from its `tool_servers` setting — see `GET /profile/{id}` ([api.md](api.md)).
