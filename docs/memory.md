# Memory

Memory gives an agent a durable record of what it has done and learned. It consists of two mechanisms that work together: an **activity journal** and **persistent memory**. Both are only active for profiles that have memory enabled (`has_memory: true` in the profile patch, see [profiles.md](profiles.md)).


## Activity journal

While the agent works, conversation transcripts are buffered. Periodically the system asks a model to turn the buffered segment into a short human-readable summary — what happened and what was decided — and appends it to the activity journal.

| Fact | Detail |
|------|--------|
| Storage | Journal entries are stored per day: `activity/YYYY/MM/DD.md`, with a time header on each entry |
| Summarization model | Does not need tool support — a plain chat model works |
| Purpose | The journal is what memory consolidation reads from |

### Activity settings

```toml
[activity]
enabled = true
model = 'open_ai/gpt-4o-mini'
interval = 600
```

| Setting | Meaning |
|---------|---------|
| `enabled` | Switch the journal on and off |
| `model` | Model used to summarize journal segments; it must exist in `models.toml` |
| `interval` | How often buffered messages are flushed to the journal, in **seconds** (the template suggests 120–600) |

If the section is absent, activity logging is disabled. Settings live in `conf/activity.toml` and are managed through `GET/POST /activity/config`.


## Persistent memory

Persistent memory is a set of markdown files in the `memory/` folder. A memory file carries a `hook` field in its frontmatter:

```markdown
---
hook: Facts about project X the agent should remember
---

Project X uses architecture Y. ...
```

The `hook` value is a short description of what the file contains. Each session's system message then includes the memory index — the list of memory files with their hooks — so the agent knows what it knows and where; it reads the actual files with the filesystem tools when needed. If a memory file loses valid frontmatter, it is indexed as broken.


## Consolidation

Consolidation is the procedure that keeps memory consistent: gathering recent activity, updating memory files, adding new ones, eliminating contradictions and deleting deprecated information.

It is **not a built-in service** — it runs as a scheduled task driven by the bundled `ard-memory-consolidation` skill ([skills.md](skills.md)): the agent itself performs consolidation on a cron schedule, following the skill's protocol. To enable periodic consolidation:

| Step | Action |
|------|--------|
| 1 | Enable memory for the profile (`has_memory: true`) |
| 2 | Create a task targeting that profile with a consolidation request (see [tasks.md](tasks.md)) — the skill guides the agent through managing and performing it |

A legacy `memory.toml` config file may still exist in old data directories; its consolidation settings were removed automatically by migrations and have no effect.


## Managing memory via the API

| Method & path | Description |
|---------------|-------------|
| `GET /memory` | List the memory index (file → hook) |
| `GET /memory/{memory_name}` | Read a memory file |
| `GET /activity` | Read the activity journal for a date range; body `{"from": "...", "to": "..."}` (ISO timestamps), responds with `[{date, content}]` |
| `GET /activity/config` | Read activity settings |
| `POST /activity/config` | Update activity settings |

There is no consolidate endpoint and no memory config endpoint — consolidation is triggered by the scheduled task described above. See [api.md](api.md).
