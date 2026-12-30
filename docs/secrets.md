# Secrets

Secrets are named values — API keys, tokens, passwords — that the agent needs to do its job but must not be able to read, remember or leak.


## Where secrets live

Secrets are declared in `conf/secrets.toml` ([configuration.md](configuration.md)), one key per line:

```toml
OPENAI_API_KEY = 'sk-...'
MY_MCP_TOKEN = 'abc123'
```

| Convention | Detail |
|------------|--------|
| Key names | Upper snake case (`SOME_VARIABLE`) |
| Uniqueness | Keys must be unique |
| Reload | Files are hot-reloaded: edit and save, the change applies immediately |

There is no secrets API — manage secrets by editing `conf/secrets.toml` directly.


## How secrets are used

| Consumer | Mechanism |
|----------|-----------|
| **Models** | A provider references its API key by name with `key_ref` ([models.md](models.md)) |
| **MCP servers** | An HTTP server takes a `token`; a stdio server receives secrets as environment variables via `{ env.KEY }` references ([mcp.md](mcp.md)) |
| **Shell** | Every command run through the `shell` tool gets all secrets as environment variables — a command can use them as `$OPENAI_API_KEY`. The shell also exports `ARD_AGENT_PROFILE_ID` and `ARD_AGENT_SESSION_ID` with the current profile and session ids |


## The agent never sees real values

Secret values are masked everywhere the agent can read text — this happens at the context level, not just in the secrets file:

| Surface | Masking |
|---------|---------|
| Assembled context | If a secret value appears in content assembled from files (for example, a tool returns a config file that contains a key), its occurrences are replaced with a placeholder |
| Completions | If the model types a secret into a completion, the typed value is replaced before the message is stored |
| Tool arguments | If the model puts a secret into a tool argument, it is replaced before the call is executed |

The placeholder format is `{ env.KEY }`. The agent sees `{ env.OPENAI_API_KEY }` instead of the key — enough to understand a value is referenced, but not the value itself.


## Practical limitations

Masking is a text-level replacement of exact values. A few consequences to keep in mind:

| Limitation | Detail |
|------------|--------|
| Empty values | A secret must never be an empty string — empty values are ignored |
| Substrings | If a secret is a substring of another secret, the longer one wins. Still, prefer long, unique values |
| Altered forms | Replacement happens on raw text: if the agent is told a secret through some other channel (a prompt, an MCP result) in an altered form — split, encoded, Base64 — masking cannot catch it |
| Model memory | The model is instructed that secrets belong to the operator. Treat the model's memory as untrusted: avoid repeating secret material in prompts and skills |


## Related protections

The profiles config (`conf/profiles.toml`) is hidden from the agent entirely — it has no access permission to read or modify it.
