# Sessions

A **session** is a single conversation between a user and an agent. It is bound to one profile, keeps the whole message history, and is the unit you address when sending messages (see [chat.md](chat.md)). Sessions are also created automatically: every scheduled task run and every subagent call opens a fresh session.


## Lifecycle

| Operation | Detail |
|-----------|--------|
| **Create** | `POST /session` with body `{"profile_id": "...", "instruction": "..."}` — `profile_id` is required and must exist (`default`/`base` always do); the optional `instruction` is added to that session's context as a standing instruction. Responds with `{"id": "..."}` |
| **Chat** | Messages are sent to an existing session by its id; the conversation continues accumulating in it |
| **List** | `GET /session` returns session headers: `session_id`, `input_tokens`, `output_tokens`, `created_at`, `updated_at`, `extras`, and `error` for broken sessions |
| **Read** | `GET /session/{id}` returns the header plus the full conversation: `messages` with `role`, `content` and `tool_calls` |
| **Delete** | `DELETE /session/{id}` removes the session and its history for good |


## Where sessions are stored

Session history lives in the data directory under `sessions/<session_id>.jsonl` ([configuration.md](configuration.md)).

The agent **cannot access session files**: the sessions folder is blocked at the OS level, so file tools cannot read or write conversation history at all. An agent sees only the current session's context, assembled for it — the rest of the history is off-limits by design.


## Retention and cleanup

Routine maintenance (see [operations.md](operations.md)) removes:

| Removed | Condition |
|----------|-----------|
| Expired sessions | Last update older than `ARD_SESSION_RETENTION` hours (default 240, i.e. 10 days; [environment-variables.md](environment-variables.md)) |
| Broken sessions | Files whose metadata cannot be read, which can happen if a file was edited by hand or corrupted |

Deleted sessions are gone permanently — there is no trash or recovery. Deleting a profile also deletes all of its sessions ([profiles.md](profiles.md)).


## Managing sessions via the API

See [api.md](api.md) and [chat.md](chat.md).
