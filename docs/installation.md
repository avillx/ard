# Installation

The assistant runs as a single HTTP server process. Two ways to run it: a pre-built **container image** or a **compiled binary**.

The API has no authentication and is meant to run inside a trusted network or behind your gateway.


## Option A — Docker (recommended)

A ready image is published to GitHub Container Registry:

```
ghcr.io/avillx/ard:latest
```

The image runs as a non-root user, stores all data under `/agent`, and ships with Python 3, git, curl, jq, gh and shellcheck preinstalled — the bundled system skills use Python scripts, so everything needed is already there.

Run it directly:

```sh
docker run -d \
  -p 8080:8080 \
  -v ard-data:/agent \
  ghcr.io/avillx/ard:latest
```

Or with Docker Compose:

```yaml
services:
  ard:
    image: ghcr.io/avillx/ard:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - ard-data:/agent
    environment:
      - ARD_PORT=8080
      - ARD_LOG_LEVEL=info

volumes:
  ard-data:
```

| Fact | Detail |
|------|--------|
| Data directory | The volume mounted at `/agent` holds all configuration, profiles, sessions and memory. Back it up; without it the system starts empty |
| Shell | The entrypoint defaults the agent shell to `/bin/bash -c`; override with `ARD_SHELL` / `ARD_SHELL_ATTRIBUTES` |
| Environment | Any variable from [environment-variables.md](environment-variables.md) can be passed in the same way; `ARD_PORT` changes the listen port |


## Option B — compiled binary

Build from the repository root (Go 1.27+):

```sh
go build -o ard .
ARD_DATAPATH=/var/lib/ard ./ard
```

With no configuration the server requires `ARD_DATAPATH` — an absolute path to the data directory — and listens on port `8080` (override with `ARD_PORT`). The very first start creates the data directory, seeds the config files, the embedded documentation and the system skills. Nothing else is required to boot.


## Network placement and security

**The HTTP API has no authentication.** Anyone who can reach the port can read and change profiles, secrets, sessions and execute chats. That is intentional — it is designed to be used:

| Placement | Why it works |
|-----------|--------------|
| Private/trusted network only | No untrusted party can reach the port |
| Behind a gateway you control | The gateway does the authentication and forwards requests to the API |

Do not expose the port to the public internet — the data directory also holds your model API keys and secrets ([secrets.md](secrets.md)).

Next step: [getting-started.md](getting-started.md).
