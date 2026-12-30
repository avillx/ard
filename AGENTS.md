# ARD: Agent Runtime Daemon

Write simple, robust, human-readable code.
Avoid overengineering, hacks, tricks and implicit.
Maintain high code quality.
This project is written in Go — follow Go idioms, do not break them.


# Rules

- Avoid writing comments whenever possible — code should be self-documented through meaningful, descriptive names.
- When comments are necessary, keep them short and idiomatic to Go. (e.g `// Run blocks until ctx is done`)
- All errors must be handled. Errors are part of business logic and must always be accounted for — never ignore them, util is a `Must` pattern.
- Every map lookup must be checked for a missing key. (e.g. `result, ok := x["some string"]`) never miss ok until is `Must` pattern
- Every type assertion must be checked. (e.g. `casted, ok := some.(int)`) never miss ok.
- Never use `panic()` or `recover()`. This pattern is reserved for the user only — do not touch it if it's already in use.
- If you write something with a lifecycle that's accessed from multiple goroutines, always protect it with a mutex.
- Avoid types with multiple responsibilities. (e.g `GetOrCreate` or `MayBeStore`) every logical operation should has only single Responsibility.
- Never add external packages unless the user explicitly mentions them.
- Follow the existing code style and patterns already used in the project.
- Never use a service locator, global variables, or hidden dependencies. Expose all requirements explicitly as arguments via dependency injection.
- The project is under active, dynamic development and has no stable test suite yet — do not write tests unless the user explicitly asks for them.
- Tests should live in a separate test package, (e.g. `service.go` and test in `service_test.go`)
- Go natively supports a separate test package `package somepackage_test` Always use the same package name as the one being tested, with a `_test` suffix, to keep the package namespace clean.


# Structure

The project follows clean architecture.

File structure:
- [server entrypoint](./cmd/serve/main.go)
- [migratuin entrypoint](./cmd/migrate/main.go)
- [data](./data/) — contains the application's data (a database). Never read it unless you're directly working with data. Never read `.env` or `.secrets`. 
- [core domain](./internal/agent) The core domain of the entire app. It can't import any external packages or packages from other domains — only pure Go and the standard library.
- [session domain](./internal/session) The "tier 2" domain for sessions.
- [tasks](./internal/task) Tasks for autonomous calls that happen without a direct user request.
- [chat service](./internal/chat) Orchestrator for the common agent call flow. Launches a completion by `sessionID`, `agentID`, and request.
- [agent runtime](./internal/runtime) Not the app's runtime — the core of the agent's reasoning engine.
- [activity](./internal/activity) — Service for buffers messages, then periodically makes a model call to produce a human-readable activity log. [model service](./internal/model)
- [tools](./internal/tools) Tools for the agent, plus the tool registry `ToolService`. Contain tool servers: `call_agent`, `fetch`, `fs`, `shell`, `todo`. Every tool is a thin interface providing safe agent usage on top of an `agent.Tool` implementation.
- [mcp](./internal/mcp) MCP (Model Context Protocol) integration: connects external MCP servers (HTTP or process) and registers their tools in the tool registry under the server id.
- [secrets](./internal/secrets) Agent sercrets service.
- [hooks](./internal/hooks) Agent safety hooks applied by the runtime loop.
- [sentinel](./internal/sentinel) Watches config files with `fsnotify` and triggers debounced reload actions (`.toml` hot reload).
- [files database](./internal/files) The file-based database for the entire application (kept simple on purpose).
- [migrations](./internal/migrations) Applies step-by-step migrations to the data folder. The only entry point is `Apply`, called once from the server wiring.
- [open ai](./internal/openai) Implementation of `agent.Model` using the OpenAI API, built on the `openai-go` SDK. Works with any OpenAI-compatible endpoint.
- [prompts](./internal/prompt) The prompt package holds prompts embedded from `.md` templates using Go's templating.
Never read the raw prompt templates in [templates](./internal/prompt/templates). If you just need to confirm a prompt exists, read [embeds](./internal/prompt/prompt.go) instead.
- [api](./internal/api) The HTTP (REST) API server that all services are exposed through.
- [subagent](./internal/subagent) Lets an agent safely call another agent as a subagent (used only by the `call_agent` tool).
