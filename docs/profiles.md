# Profiles

A **profile** defines an assistant persona: which model it uses, its system prompt, the tool servers it may attach to, and whether it keeps persistent memory. Everything else works for profiles — sessions belong to them, scheduled tasks target them, subagents are invoked by their id.


## What defines a profile

| Setting | Meaning |
|---------|---------|
| `id` | Unique name used in the API, session addresses and task configs |
| `description` | Short human-readable description (optional) |
| `model` | Model the profile uses, e.g. `open_ai/gpt-4o` (see [models.md](models.md)) |
| `system_prompt` | Free-form instructions that lead the profile's behaviour |
| `tool_servers` | Tool servers attached to the profile (see [tools.md](tools.md)) |
| `has_memory` | Whether the profile can use persistent memory (see [memory.md](memory.md)) |


## How profiles are assembled

Every profile is a **patch** layered over the `base` profile, so common settings are declared once and inherited everywhere.

| Rule | Behaviour |
|------|------------|
| `base` profile | Holds system-wide defaults: a built-in default system prompt, no model, no tool servers, memory off. A user patch with id `base` overrides these defaults for every profile |
| `default` id | Reserved alias for `base`: always exists, can never be saved or deleted as a separate profile |
| `system_prompt` | **Appended** to the inherited prompt, not replaced |
| `tool_servers` | **Added** to the inherited set (union), never removed by a patch |
| `description`, `model`, `has_memory` | Replace the inherited values |


## Where profiles live

Profiles are stored as TOML patches in `conf/profiles.toml` inside the data directory ([configuration.md](configuration.md)). The file is hidden from the agent — it has no access permission — so manage profiles through the HTTP API or edit the file by hand; both are equivalent and hot-reloaded without a restart.

```toml
[my-bot]
description = 'Support assistant'
model = 'open_ai/gpt-4o'
memory = true
tool_servers = ['filesystem', 'shell']
prompt = """
You are a support assistant. Be brief and precise. When you need
up-to-date information, use the shell tool.
"""
```


## Validation on save

Saving a profile is validated: the referenced model must exist in `models.toml` and every listed tool server must be connected at that moment. A save referencing an unknown model or tool server is rejected.


## Reserved names

| Name | Restriction |
|------|-------------|
| `default` | Cannot be created or deleted — reserved alias for `base` |
| `base` | Persistent unless defined as a user patch; only a user-defined base can be deleted |


## Managing profiles via the API

| Method & path | Description |
|---------------|-------------|
| `GET /profile` | List all stored patches |
| `GET /profile/{id}` | Read one fully assembled profile |
| `POST /profile/{id}` | Save a patch (`model`, `description`, `system_prompt`, `tool_servers`, `has_memory`) |
| `DELETE /profile/{id}` | Delete a profile |

Deleting a profile also deletes every session and task that references it. See [api.md](api.md) for request bodies.
