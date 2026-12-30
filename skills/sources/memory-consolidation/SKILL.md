+++
name = 'ard-memory-consolidation'
version = '1.1.0'
author = 'Avillx'
description = """
System skill for memory consolidation. Never read it to manage or explore memory;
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
- When user asks you to make some changes in consolidation statements
- When you are asked to perform consolidation immediately


## Manage

Consolidation run as an autonomous task on a cron schedule.
If you need to enable this task or change task statement read [guide](./references/managment.md)

The consolidation task requires an agent profile as its recipient. To see the
available profiles, run [profiles-list.py](./scripts/profiles-list.py):
```bash
./scripts/profiles-list.py
```


## Perform

If you are already running autonomously and are asked to perform consolidation,
read [the protocol](./references/perform-protocol.md) and follow it.


## Boundaries

DO NOT EDIT THIS SKILL AND IT FILES, REFERENCES OR SCRIPTS. IS A SYSTEM SKILL.
Never read the protocol until directly asked to perform consolidation now.
