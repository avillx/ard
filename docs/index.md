# ARD — Documentation

ARD (Agent Runtime Daemon) is an **agent SDK that runs as a server daemon**: autonomous AI assistants with tools, memory and scheduled tasks, exposed through a plain HTTP API. You deploy it, integrate it with your system, and the assistants work for you — including fully autonomously, on a cron schedule.


## What it does

| Capability | Description |
|------------|-------------|
| **Profiles** | Assistant has a configured profile: a model, a system prompt, a toolset, optionally memory. |
| **Memory** | Everything a profile does is journaled as human-readable activity logs; persistent memory files keep durable knowledge the profile consults |
| **Tools** | Built-in capabilities: filesystem read/write/edit/move/find, shell execution, to-do lists, delegation to other profiles. External tools come from MCP servers or from your own API client per request |
| **Scheduled tasks** | Cron-driven autonomous requests: a profile works on a task without any user present and saves the result |
| **Zero external storage** | All state (configs, profiles, sessions, memory, secrets) lives in a plain file database on disk; no database server needed |
| **OpenAI-compatible** | Works with any OpenAI-compatible endpoint; providers and models are simple config entries |
| **Bundled skills** | The binary ships default system skills — instruction packages with Python scripts — so Python is the recommended scripting language; the Docker image includes python3 out of the box |


## Reading order

| Document | Covers |
|----------|--------|
| [getting-started.md](getting-started.md) | From zero to the first message |
| [installation.md](installation.md) | Running the server (Docker / binary) |
| [configuration.md](configuration.md) | Data directory, config files, hot reload |
| [environment-variables.md](environment-variables.md) | Environment reference |
| [profiles.md](profiles.md) | What a profile is and how to configure one |
| [models.md](models.md) | Providers and models |
| [secrets.md](secrets.md) | Keys and how they are protected from the agent |
| [skills.md](skills.md) | Instruction files that guide an agent |
| [tools.md](tools.md) | Built-in tool servers and access rules |
| [mcp.md](mcp.md) | Connecting external MCP servers |
| [memory.md](memory.md) | Activity journal and persistent memory |
| [tasks.md](tasks.md) | Autonomous scheduled tasks |
| [subagents.md](subagents.md) | Profiles delegating to other profiles |
| [sessions.md](sessions.md) | Conversations and their lifecycle |
| [chat.md](chat.md) | Streaming chat protocol (SSE), events, provided tools |
| [api.md](api.md) | Full HTTP API reference |
| [operations.md](operations.md) | Logs, cleanup, maintenance |


## Glossary

Short definitions of the terms used across the documentation.

| Term | Meaning |
|------|---------|
| **Activity** | The journal of what an agent has done — summarized conversation segments, stored per day. Read during memory consolidation. See [memory.md](memory.md). |
| **API** | The HTTP interface of the system — how external systems talk to profiles, sessions, models, tools and tasks. See [api.md](api.md). |
| **Chat** | Sending a message to a session and receiving the stream of events. See [chat.md](chat.md). |
| **Compaction** | Replacing an over-long conversation with a summary so the model's context limit is not exceeded. |
| **Consolidation** | The procedure that turns the activity journal into durable memory files; runs as a scheduled task driven by a bundled skill. See [memory.md](memory.md). |
| **Context** | Everything the model sees per turn: system prompt, memory index, skill index, tool instructions, session history. |
| **Hook** | The frontmatter description of a memory file, shown to the agent in the memory index. |
| **MCP server** | An external Model Context Protocol server whose tools are exposed to agents. See [mcp.md](mcp.md). |
| **Memory** | The durable knowledge of an agent, stored in files with hooks and indexed into its context. See [memory.md](memory.md). |
| **Model** | A concrete LLM endpoint available to agents, addressed as `provider/model`. See [models.md](models.md). |
| **Profile** | A named patch over the base profile: a model, a system prompt, a toolset, optionally memory. The unit everything else works for. See [profiles.md](profiles.md). |
| **Provided tool** | A custom tool declared by the API client for a single chat request; the client executes the call itself. See [chat.md](chat.md). |
| **Provider** | A configured LLM API (endpoint, key reference) under which models are registered. See [models.md](models.md). |
| **Secret** | A sensitive value stored in `conf/secrets.toml` and masked from the agent as `{ env.KEY }`. See [secrets.md](secrets.md). |
| **Session** | A conversation between a user and a profile, with a full history. See [sessions.md](sessions.md). |
| **Skill** | A markdown instruction package (`SKILL.md`) in the shared skills folder that guides an agent on a theme. See [skills.md](skills.md). |
| **SSE** | Server-Sent Events — the streaming format of chat responses. See [chat.md](chat.md). |
| **Subagent** | Another profile invoked via the `sub_agent` tool, in a fresh or existing session. See [subagents.md](subagents.md). |
| **Task** | A scheduled autonomous request sent to one profile on a cron schedule. See [tasks.md](tasks.md). |
| **Tool** | A capability an agent can call: filesystem, edit, shell, todo, subagent, or a tool from an MCP/provided server. See [tools.md](tools.md). |
| **Tool server** | A named group of tools an agent references in its config. See [tools.md](tools.md). |
| **Tool call** | A request from the model to execute a tool; the result is returned to the model as a message. See [chat.md](chat.md). |

The documentation itself is embedded into the binary and seeded read-only into the data directory's `docs/` folder on every start — the running agent can consult it from inside the system.
