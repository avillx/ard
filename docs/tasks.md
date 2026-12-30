# Tasks

A **task** is an autonomous request that the system sends to one profile on a cron schedule — for example, a daily digest, a periodic health check, or a nightly report. Tasks run without any user interaction: when the schedule fires, the request is delivered to the profile, and it works on it autonomously.

Tasks are declared in `conf/tasks.toml` ([configuration.md](configuration.md)):

```toml
[weekly-report]
description = 'Send a weekly summary of project activity'
profile = 'analyst'
schedule = '0 9 * * 1'
request = """
Look at the memory and activity of the last week and prepare a short report.
Save the report to ./shared/reports/weekly.md and confirm the result.
"""
```


## Task settings

| Setting | Meaning |
|---------|---------|
| task name | Table name — unique task id |
| `description` | Short one-line description |
| `profile` | The profile that receives the request; it must exist (see [profiles.md](profiles.md)) |
| `schedule` | Cron expression defining when the task fires — 5 fields: minute, hour, day-of-month, month, day-of-week |
| `request` | The request text the profile works on; prefer the multiline `"""..."""` form |
| `oneshot` | One-shot task: after the first run, scheduling stops automatically (the entry remains in the config) |

There is no `active` flag — a defined task is scheduled. To pause work, delete the task or set `oneshot = true` if it should run exactly once more.


## Validation

A task is validated when added through the API and when the file is loaded:

| Rule | Detail |
|------|--------|
| Non-empty fields | `name`, `description`, `profile`, `request` must be non-empty |
| Existing profile | The referenced profile must exist |
| Valid cron | `schedule` must be a valid cron expression — an invalid expression is rejected |


## Behaviour

| Fact | Detail |
|------|--------|
| Fresh session per run | Each run creates a fresh session for the profile and sends the request there |
| Autonomy | The profile gets the request as its only message and uses its tools to complete it; the run is logged like a normal conversation |
| Hot reload | Task state is loaded on start and hot-reloaded: new tasks are scheduled, changed tasks are restarted with the new settings, removed tasks are stopped |


## Managing tasks via the API

| Method & path | Description |
|---------------|-------------|
| `GET /task` | List tasks |
| `POST /task/{name}` | Create a task; body is the task config (`name`, `description`, `profile`, `schedule`, `request`, `oneshot`) |
| `PATCH /task/{name}` | Partial update of a task |
| `DELETE /task/{name}` | Delete a task |

See [api.md](api.md). Agents can also manage tasks themselves through the bundled task-management skill ([skills.md](skills.md)).
