# Skills

A **skill** is a package of instructions that teaches an agent how to do something specific — a procedure, a workflow, background knowledge. Skills are plain markdown files, so they are easy to write, version and share.


## Skill anatomy

A skill is a folder containing a `SKILL.md` file. The folder name is arbitrary; folders may be nested. The file has a small frontmatter block and the actual skill text below:

```markdown
---
name: code-review
description: Review a pull request: check diff, run tests, report findings
---

# Code review

1. Check out the branch.
2. Run the test suite and note failures.
3. Read the diff and look for the problems listed in ...
```

| Frontmatter field | Meaning |
|-------------------|---------|
| `description` | One or two sentences describing what the skill does. This is what the agent sees in its skill index — make it informative |
| `name` | Short skill name (optional) |

The body of the file is the skill itself: a step-by-step instruction the agent follows when it uses the skill. A file with broken frontmatter is indexed as broken and effectively unusable.


## Where skills live

| Location | Visibility |
|----------|------------|
| `skills/` in the data directory | Shared skills — visible to **all** agents |
| `skills/ard-sys/` | System skills shipped inside the binary — read-only, re-seeded (overwritten) on every start |

There are no per-agent private skill folders; everything under `skills/` is shared.


## Bundled system skills

The binary ships default system skills in `skills/ard-sys/`: memory consolidation, skill creation and task management guides. Two facts matter to you:

| Fact | Detail |
|------|--------|
| Do not customise them | Everything in `ard-sys` is overwritten on every restart — never store your own skills there |
| Python is recommended | The bundled skills ship Python scripts (`scripts/*.py`) that the agent executes through the shell tool, so Python is the natural scripting language for skills. The Docker image includes python3 out of the box ([installation.md](installation.md)) |


## How skills reach the agent

When a session starts, the agent's system message includes a **skill index** — the list of available skills with their paths and descriptions. The agent sees something like:

```
- (skills/code-review/SKILL.md) Review a pull request: ...
```

To actually use a skill, the agent opens its `SKILL.md` file with the filesystem tools and follows the instructions. Skills are picked up without a restart — create a `SKILL.md`, and it appears in new sessions. The system message is cached for about 30 minutes, so a skill created in the middle of an ongoing session shows up after the cache expires or in a new session.

> Make sure the agent that should use a skill has the `filesystem` tool server attached (see [tools.md](tools.md)) — otherwise it can see the skill index but cannot read the files.
