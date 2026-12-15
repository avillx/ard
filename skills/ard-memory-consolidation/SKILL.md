+++
name = 'ard-memory-consolidation'
version = '1.0.0'
author = 'Avillx'
description = """
Heavy skill for memory consolidation. Never read it to manage or explore memory;
only when explicitly asked to consolidate your memory.
If you are not working autonomously, you must ask the user to use this skill.
"""
+++

# Consolidation

You have persistent memory stored in `memory/*`. It is kept consistent based on
daily logs in `activity/**`.

Consolidation is the procedure in which you gather your recent activity, update memory files,
add new memory files, eliminate contradictions, and delete deprecated information.


## When to use this skill

Use this skill in two cases:
- When the user asks you to enable memory and perform consolidations periodically
- When you are asked to perform consolidation immediately


## How to enable

Consolidation should run as an autonomous task on a cron schedule.
To check whether consolidation is enabled, read `conf/tasks.toml`:
if it contains the task, consolidation is enabled.

If the user directly asks you to consolidate your memory periodically, create a
task from the [reference](./references/task.toml).
The schedule (`schedule`) should be defined by the user, so ask for it. Default: `'0 23 * * *'`.


## Perform

If you are already running autonomously and are asked to perform consolidation,
read [the protocol](./references/perform-protocol.md) and follow it.


## Important!

Never read the protocol until directly asked to perform consolidation now.
