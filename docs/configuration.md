# Configuration

The assistant is configured through files on disk — there is no separate admin database or configuration service. Everything lives inside a single directory called the **data directory**, set with the `ARD_DATAPATH` environment variable (see [environment-variables.md](environment-variables.md)).


## Data directory layout

| Folder / file | Purpose |
|---------------|---------|
| `conf/` | All TOML configuration files listed below |
| `docs/` | Embedded documentation, read-only, re-seeded on every start — never edit it |
| `repos/` | Empty writable folder for the agent's working copies |
| `memory/` | Persistent memory files ([memory.md](memory.md)) |
| `activity/` | Activity journal, one file per day ([memory.md](memory.md)) |
| `skills/` | Shared skills plus the read-only `ard-sys` system skills ([skills.md](skills.md)) |
| `sessions/` | Conversation history — blocked from the agent at the OS level |
| `tmp/` | Staging area; entries expire 10 minutes after creation |
| `sys.log` | The agent-visible log file ([operations.md](operations.md)) |

You normally touch only the configuration files in `conf/`. Never edit the internal data files by hand.


## Configuration files

All configuration files use the [TOML](https://toml.io) format and are created automatically on first start if they do not exist.

| File | Purpose | Documented in |
|------|---------|---------------|
| `conf/models.toml` | LLM providers and the models available to agents | [models.md](models.md) |
| `conf/secrets.toml` | API keys and other secret values | [secrets.md](secrets.md) |
| `conf/mcp.toml` | Connections to external MCP servers | [mcp.md](mcp.md) |
| `conf/activity.toml` | Activity logging settings | [memory.md](memory.md) |
| `conf/profiles.toml` | Assistant profiles (hidden from the agent) | [profiles.md](profiles.md) |
| `conf/tasks.toml` | Autonomous tasks executed on a cron schedule | [tasks.md](tasks.md) |

Example of a minimal `conf/models.toml`:

```toml
[open_ai]
api_type = 'openai'
key_ref = 'OPENAI_API_KEY'
base_url = 'https://api.openai.com/v1'

[open_ai.models.'gpt-4o']
context_limit = 200000
modalities = ['text', 'image']
```

There is no `memory.toml` — the legacy consolidation config was removed; consolidation now runs as a scheduled task driven by a bundled skill ([memory.md](memory.md)).


## Self-documenting files

Every configuration file starts with a comment block that explains the available settings, with commented-out examples for each option. The header ends with a `# Do not touch this comment!` marker. When a configuration is changed through the HTTP API, the system rewrites the file and restores this header automatically.


## Hot reload

Configuration files are watched while the system is running. When you save a change, it is applied automatically within a moment — no restart needed. This applies to all six files above, and also to new skills and skill content, which are picked up as they appear (see [skills.md](skills.md)).

Rules to keep in mind:

| Rule | Detail |
|------|--------|
| Bulk editing | Supported; consecutive quick saves are collapsed into one applied change |
| Invalid changes | Rejected: the system keeps working with the last valid state and writes an error to the log. Your edit will not take effect until fixed — see [operations.md](operations.md) |
| Validity | Keep the whole file valid at every save — the reload happens on save, not on close |


## Changing configuration

You have three equivalent ways to change configuration, and they all write the same files:

| Way | How |
|-----|-----|
| Edit the file by hand | The change is hot-reloaded |
| Use the HTTP API | The system updates the file for you, keeps the header intact and applies the change immediately — see [api.md](api.md) |
| Ask the agent | Any agent with access to configs can manage them itself |
