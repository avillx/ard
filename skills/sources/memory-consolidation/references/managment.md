# How to manage consolidation

If the user directly asks you to consolidate your memory periodically, create a task for consolidation
The schedule (`cron`) should be defined by the user, so ask for it. Default: `'0 23 * * *'`.
No need to read `tasks.toml` and edit. You can run init [script](./scripts/init.py):
```bash
./scripts/init.py --cron "0 23 * * *" --profile default
```

CLI oprions:
```bash
-h, --help         show this help message and exit
--profile PROFILE  agent profile as recipient of consolidation task (default profile: 'default')
--cron CRON        valid cron expression (default: '0 23 * * *')
```

Profile should has filesystem tools, you can leave it default or ask user.

`init.py` also support editing. if you need to change profile or cron you can 
also run cli script (`init.py`) with diffirent profile or cron and it will updated
