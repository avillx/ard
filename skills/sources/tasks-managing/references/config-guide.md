## Tasks Config

Config is a `toml` file in your `CWD`: [Config]({your_cwd}/conf/tasks.toml).
It contains all tasks for all agents in the system.

Fields:
- `name` a unique identifier in snake_case for the task in the config
  (a toml `object` key).
- `description` a short, one-line hook description.
- `recipients` an array of agent profile ids. All agents in this array receive the
  request on schedule.
- `schedule` a cron expression that plans the scheduled invocation.
- `active` true/false task state. If the task is inactive, it is never
  invoked.
- `once` true/false. If a task has `once=true`, it is disabled after its
  first execution and `active` is set to false. Use it for one-shot
  invocations, reminders, etc.
- `request` the text for the recipient. Use the multiline `"""..."""` format over the single-line `'...'`
  format.

> all fields if required

Example:
```toml
[server_health]
description="Daily check server health"
recipients=["default"]
schedule="0 17 * * *"
active=true
once=false
request="""
# Check server health

- Check the logs from the last 24h; use a sub-agent to explore the logs.
- Check free space. It should be greater than 100gb.
- Run RKhunter.

> NEVER try to clean up space yourself!

If something goes wrong or you detect problems, contact the user using
  [notify](../notify/SKILL.md).

If you can't contact anyone, create a README.md file describing the issues
about the server and the problems reaching the user.

1. Run a sub-agent with the list of logs to check and have it summarize the results.
2. If there are issues, investigate them yourself.
3. Send the user an alert about the problems.
"""
```


## Verify

After you edit the config, the system automatically picks up the
changes. Check the logs for issues — if `sys.log` contains errors in
the tasks group, that means you made a mistake.


## Workflow

1. Read the config.
2. Edit the config.
3. Verify the tasks activated successfully.
