# API

The assistant is controlled through a REST HTTP API. The server listens on `ARD_PORT` ([environment-variables.md](environment-variables.md)); all endpoints below are relative to `http://<host>:<port>`.


## Conventions

| Convention | Detail |
|------------|--------|
| Bodies | JSON, unless stated otherwise |
| Bad request | `400` with a human-readable message (`{"message": "..."}`) |
| Not found | `404` |
| Internal failure | `500`; the cause is logged server-side, not returned to the client |
| Schemas | A machine-readable OpenAPI specification lives at `api/openapi.yml` in the repository — it is the source of truth for exact schemas |


## Health

| Method & path | Description |
|---------------|-------------|
| `GET /health` | Liveness probe; `200` when the HTTP layer is up |


## Profiles

Manage assistant definitions — see [profiles.md](profiles.md).

| Method & path | Description |
|---------------|-------------|
| `GET /profile` | List all stored patches |
| `GET /profile/{id}` | Read one fully assembled profile |
| `POST /profile/{id}` | Save a patch |
| `DELETE /profile/{id}` | Delete a profile (also deletes its sessions and tasks) |

Patch body: `model`, `description`, `system_prompt`, `tool_servers` (array of server names) and `has_memory` (bool). Saving is validated: unknown models or tool servers are rejected.


## Sessions

| Method & path | Description |
|---------------|-------------|
| `POST /session` | Create a session; body `{"profile_id": "...", "instruction": "..."}` — `profile_id` required, `instruction` optional standing instruction |
| `GET /session` | List session headers (timestamps, token usage) |
| `GET /session/{session}` | Read the full conversation |
| `DELETE /session/{session}` | Delete a session |

See [sessions.md](sessions.md) and [chat.md](chat.md).


## Chat

| Method & path | Description |
|---------------|-------------|
| `POST /chat/{session}` | Send a message; responds with an SSE event stream |
| `POST /chat/{session}/interrupt` | Stop the running completion (`202 Accepted`) |

The chat endpoint and its events, including provided tools and the `/toolresult` round-trip, are documented in [chat.md](chat.md).


## Tool results

| Method & path | Description |
|---------------|-------------|
| `POST /toolresult/{id}` | Return the result of a provided tool call; body `{"result": [...]}` or `{"error_message": "..."}` |


## MCP servers

| Method & path | Description |
|---------------|-------------|
| `GET /mcp` | List connected servers, their configs and tools |
| `POST /mcp/{mcp}` | Connect or replace a server; body is `{"http_gateway": {...}}` or `{"command_gateway": {...}}` |
| `DELETE /mcp/{mcp}` | Disconnect and remove a server |

See [mcp.md](mcp.md).


## Memory and activity

| Method & path | Description |
|---------------|-------------|
| `GET /memory` | List the memory index (file → hook) |
| `GET /memory/{memory_name}` | Read a memory file |
| `GET /activity` | Read the activity journal; query params `from` (required) and `to` (optional, unbounded when omitted) (RFC3339 timestamps) |
| `GET /activity/config` | Read activity settings |
| `POST /activity/config` | Update activity settings (`enabled`, `interval`, `model`) |

See [memory.md](memory.md).


## Models and providers

| Method & path | Description |
|---------------|-------------|
| `GET /providers` | List providers and their models |
| `GET /providers/{name}` | Read one provider |
| `POST /providers` | Add a provider (`name`, `base_url`, `key_ref`, `api_type`, `models`) |
| `PATCH /providers/{name}` | Update a provider |
| `DELETE /providers/{name}` | Delete a provider |
| `POST /providers/{name}/models/{model}` | Add or replace a model |
| `DELETE /providers/{name}/models/{model}` | Delete a model |

The model name is **base64url-encoded** in the path (it can contain slashes). See [models.md](models.md).


## Tasks

| Method & path | Description |
|---------------|-------------|
| `GET /task` | List tasks |
| `POST /task/{name}` | Create a task; body is the task config (`name`, `description`, `profile`, `schedule`, `request`, `oneshot`) |
| `PATCH /task/{name}` | Partial update of a task |
| `DELETE /task/{name}` | Delete a task |

See [tasks.md](tasks.md).


## Streaming responses

The chat endpoint streams (`/chat/...`). It uses the SSE format: JSON events as `data:` lines and a closing `data: [DONE]`. See [chat.md](chat.md) for the event shapes.
