# Getting Started

This page walks you from an empty install to the first message sent to an assistant. It assumes the service is running — see [installation.md](installation.md).


## 1. Make sure the service is up

```sh
curl http://localhost:8080/health
```

A `200` response means the HTTP layer is alive. The system always has one built-in profile available under the reserved ids `default` / `base`: it carries a default system prompt but no model, no tools and no memory yet.


## 2. Configure a model and a key

An assistant can only use models that are explicitly declared. For an OpenAI-compatible API you need:

1. an **API key** in `conf/secrets.toml` ([secrets.md](secrets.md)):

   ```toml
   OPENAI_API_KEY = 'sk-...'
   ```

2. a **provider** pointing at the endpoint and the key ([models.md](models.md)):

   ```toml
   [open_ai]
   api_type = 'openai'
   base_url = 'https://api.openai.com/v1'
   key_ref = 'OPENAI_API_KEY'
   ```

3. at least one **model** under it:

   ```toml
   [open_ai.models.'gpt-4o-mini']
   context_limit = 128000
   ```

Config files are hot-reloaded, so no restart is needed. You can do the same through the API instead if you prefer (see [api.md](api.md)).


## 3. Create a profile

A profile gives the assistant its identity — model, prompt, tools ([profiles.md](profiles.md)):

```sh
curl -X POST http://localhost:8080/profile/my-bot \
  -H "Content-Type: application/json" \
  -d '{
    "model": "open_ai/gpt-4o-mini",
    "description": "A helpful assistant",
    "tool_servers": ["filesystem", "shell"]
  }'
```

The save is validated: unknown models or tool servers are rejected. If the profile has no system prompt of its own, the built-in default prompt is used automatically — an assistant with just a model works out of the box.


## 4. Create a session

A chat always happens inside a session ([sessions.md](sessions.md)):

```sh
curl -X POST http://localhost:8080/session \
  -H "Content-Type: application/json" \
  -d '{"profile_id": "my-bot"}'
# -> { "id": "cvfanjg..." }
```


## 5. Send the first message

```sh
curl -N -X POST http://localhost:8080/chat/cvfanjg... \
  -H "Content-Type: application/json" \
  -d '{
    "user_request": [ { "text": "Say hello and list the files you can see." } ]
  }'
```

The response is a stream of events ([chat.md](chat.md)): the assistant's answers, its tool calls and results. A final `data: [DONE]` frame marks the end of the turn. The conversation stays in the session — send the next message to the same session id and the assistant remembers the context.


## What next

| Document | Covers |
|----------|---------|
| [profiles.md](profiles.md) | Creating and configuring assistants |
| [models.md](models.md) | Providers, models, context limits |
| [chat.md](chat.md) | The full chat protocol, events and provided tools |
| [tools.md](tools.md) | What the built-in tools can do and access rules |
| [skills.md](skills.md) | Bundled skills and writing your own |
