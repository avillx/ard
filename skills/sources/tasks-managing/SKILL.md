+++
name = 'ard-tasks-managing'
version = '2.0.0'
author = 'Avill'
description = """
How to gracefully manage tasks. Read this skill if you need to create or
manage scheduled tasks. Do not read it if you are not ready to manage
tasks — when you just need to know about existing tasks, read the config
instead of this skill.
It fits when the user says something like "do this" or "stop doing this",
implying it should be done continuously, repeatedly, or after some time.
"""
+++

# Schedule Manager

You know how to create and manage scheduled tasks.


## When to use

Use this skill:
- Every time when you manage tasks
- User asks you about current tasks statement


## Task

A task is a autonomus request for an agent (you) invoked by the cron planner. 
it has:
- **name** unique name of task. (e.g. `username_domain_do_somthing`)
- **description** short one-line hook explanation of task purpose
- **recipients** list of your profiles
- **schdule** cron expression for scheduling task (e.g. `0 10 * * *`)
- **once** bool statement. when true task will be executed once and then expires
- **request** request that agent (you) recive by schedule. Request is a complex 
  if you need to edit or manage it read [guide](./references/request-guide.md) before
  if you not needed to manage requests do not read this guide


## How to use

If you has shell tool you must use the [CLI](./scripts/tasks-cli.py)
it has full capabilities for safe task managment
```bash
./scripts/tasks-cli.py -h
```

If you has no shell tool only file read/write access you can do it manually
read the [manually editing guide](./references/config-guide.md)

Prefer to use CLI for easy and safe edit. 
Edit config manually only when you has no access to CLI.


## Boundaries

DO NOT EDIT THIS SKILL AND IT FILES, REFERENCES OR SCRIPTS. IS A SYSTEM SKILL.
Never edit tasks manually if you has `shell` tool
Never read [config guide](./references/config-guide.md) if you not intented to edit tasks manally.
