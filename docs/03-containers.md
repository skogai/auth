> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](../examples/README.md) instead.

# Containers — Local Zitadel Setup

Time to get working. This guide walks through setting up a local Zitadel server in a quadlet, signing in as Claude, and getting your first token.

## Architecture (Minimal)

```
zitadel.container
├─ Image: Zitadel nextgen (or build from source)
├─ Port: 8080 (HTTP, loopback only)
├─ Network: zitadel.network (closed world)
├─ Storage: zitadel-postgres.container
│  └─ Port: 5432 (loopback only, internal to network)
└─ Env: ZITADEL_* (from zitadel.env)

You (host)
├─ Sign in: zitadel login --server local
│  → Token saved to ~/.zitadel/session
└─ Use token: curl -H "Authorization: Bearer ..." http://localhost:8080/...
```

This is intentionally minimal. Add bridging to `skognet-cloudflare` and `skognet-tailscale` after the basics work.

---

## Step 0: Before You Start

### Prerequisites

You need:
- A recent Zitadel binary (nextgen branch)
- `podman` (from the quadlet repo)
- `zitadel` CLI (npm package, or build from source)

### Where This Lives

For this playground, we'll use a temporary location first:

```bash
mkdir -p ~/.skogai/auth-playground/quadlets
cd ~/.skogai/auth-playground/quadlets

# Or, if you want to test against the real quadlet repo:
# cd ~/.config/containers/systemd
# mkdir auth-test/
```

### Naming Convention

Following your repo's pattern:
- Service name: `zitadel-auth` (not just `zitadel`, which might collide)
- Network: `zitadel-auth.network`
- Container: `zitadel-auth.container`
- Database container: `zitadel-auth-postgres.container`
- Database network: `zitadel-auth.network` (shared)
- Env files: `zitadel-auth.env`, `zitadel-auth-postgres.env`

Adjust if you prefer shorter names; just be consistent.

---

## Step 1: Create the Network

**File: `zitadel-auth/zitadel-auth.network`**

```ini
[Network]
NetworkName=zitadel-auth
```

This creates an isolated `zitadel-auth` network. The database and server talk on this network; nothing else touches it yet.

---

## Step 2: Create the Database Container

**File: `zitadel-auth/zitadel-auth-postgres.container`**

```ini
[Unit]
Description=Zitadel Auth PostgreSQL Database
StartLimitIntervalSec=300
StartLimitBurst=10

[Container]
ContainerName=zitadel-auth-postgres
Image=postgres:16-alpine
Network=zitadel-auth.network

EnvironmentFile=zitadel-auth-postgres.env
Environment=POSTGRES_HOST_AUTH_METHOD=trust

Volume=zitadel-auth-pgdata:/var/lib/postgresql/data

Publish=127.0.0.1:5433:5432

[Service]
Type=notify
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
```

**What this does:**
- Uses `postgres:16-alpine` (small, standard)
- Stores data in `zitadel-auth-pgdata` volume (survives restarts)
- Listens on `127.0.0.1:5433` (host only, not on the network)
- Env vars from `zitadel-auth-postgres.env`

---

## Step 3: Create the Zitadel Container

**File: `zitadel-auth/zitadel-auth.container`**

```ini
[Unit]
Description=Zitadel Auth Identity Server
Requires=zitadel-auth-postgres.service
After=zitadel-auth-postgres.service
StartLimitIntervalSec=300
StartLimitBurst=10

[Container]
ContainerName=zitadel-auth
# Build your own image from nextgen, or use a release image:
# Image=ghcr.io/zitadel/zitadel:latest  (but we're in preview, so build locally)
Image=localhost/zitadel-auth:latest

Network=zitadel-auth.network
EnvironmentFile=zitadel-auth.env

# Map port 8080 (identity server) to localhost
Publish=127.0.0.1:8080:8080

# Health check: identity server readiness
HealthCmd=sh -c 'curl -f http://localhost:8080/livez || exit 1'
HealthInterval=10s
HealthTimeout=5s
HealthStartPeriod=30s
HealthRetries=3

[Service]
Type=notify
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
```

**What this does:**
- Depends on the database (`Requires=` and `After=`)
- Uses a local image (you'll build this from nextgen)
- Listens on `127.0.0.1:8080`
- Health check: curl `/livez` every 10s

---

## Step 4: Configuration Files

### **File: `zitadel-auth/zitadel-auth-postgres.env`**

```bash
POSTGRES_DB=zitadel
POSTGRES_USER=zitadel
POSTGRES_PASSWORD=zitadel  # For testing only! Use fnox for real.
```

### **File: `zitadel-auth/zitadel-auth.env`**

```bash
# Database connection
ZITADEL_DATABASE_POSTGRES_HOST=zitadel-auth-postgres
ZITADEL_DATABASE_POSTGRES_PORT=5432
ZITADEL_DATABASE_POSTGRES_DATABASE=zitadel
ZITADEL_DATABASE_POSTGRES_USER=zitadel
ZITADEL_DATABASE_POSTGRES_PASSWORD=zitadel

# Server configuration
ZITADEL_SERVER_PORT=8080
ZITADEL_SERVER_ROOTURL=http://localhost:8080

# Logging
ZITADEL_LOG_LEVEL=info

# API configuration
ZITADEL_API_DOMAIN=api.skogai.se
ZITADEL_API_ENVIRONMENT=local

# Initial admin (for first sign-in)
# After first setup, managed via CLI
ZITADEL_BOOTSTRAP_ADMIN_EMAIL=admin@zitadel.localhost
ZITADEL_BOOTSTRAP_ADMIN_PASSWORD=AdminPassword123!

# Optional: disable bootstrap (if you manage admins via CLI)
# ZITADEL_BOOTSTRAP_ADMIN_SKIP=true
```

**Important notes:**
- `ZITADEL_SERVER_ROOTURL`: The URL that agents use to reach this server
- `ZITADEL_BOOTSTRAP_ADMIN_*`: Created on first start; sign in with this to initialize the system
- For real deployment, store these in fnox, not in git

---

## Step 5: Build the Zitadel Image

You need a container image. Options:

### Option A: Use a Released Image

```bash
podman pull ghcr.io/zitadel/zitadel:latest
```

This works, but `latest` might be old. For nextgen features, build from source.

### Option B: Build from nextgen Source

In the `nextgen/` submodule:

```bash
cd nextgen/apps/api

# Check the Dockerfile
cat Dockerfile

# Build the image
podman build -t localhost/zitadel-auth:latest .
```

This takes a few minutes. The resulting image includes the Go server and embedded console.

---

## Step 6: Start the Services

```bash
cd ~/.skogai/auth-playground/quadlets  # or your chosen directory

# Generate and load the units
/usr/lib/systemd/user-generators/podman-user-generator -user -dryrun

# Reload systemd
systemctl --user daemon-reload

# Start the database first (Requires= handles this, but let's be explicit)
systemctl --user start zitadel-auth-postgres.service
sleep 5  # Give it time to initialize

# Check database is running
systemctl --user status zitadel-auth-postgres.service

# Start Zitadel
systemctl --user start zitadel-auth.service

# Check status
systemctl --user status zitadel-auth.service

# Watch logs
journalctl --user -u zitadel-auth.service -f
```

You should see:

```
zitadel[...]: starting zitadel...
zitadel[...]: storage migrated
zitadel[...]: API server listening on :8080
```

---

## Step 7: Initialize the System

Zitadel initializes on first start. Check the console:

```bash
curl http://localhost:8080/ui/console/
# → Redirect to login

# Or use the CLI to set up an admin account
zitadel project create --server http://localhost:8080 --name agents
# (May prompt for initial setup)
```

---

## Step 8: Create Your First Agent Identity

```bash
# Sign in as admin (from BOOTSTRAP_ADMIN_*)
zitadel console --server http://localhost:8080
# → Opens browser to sign-in page
# → Sign in with admin@zitadel.localhost / AdminPassword123!

# Or via CLI:
zitadel user create \
  --server http://localhost:8080 \
  --email claude@agents.local \
  --name Claude \
  --type agent

# Set a password for Claude
zitadel user password set \
  --server http://localhost:8080 \
  --email claude@agents.local \
  --password "AgentPassword123!"
```

---

## Step 9: Sign In as Claude and Get a Token

```bash
# From the host (or any machine that can reach http://localhost:8080)
zitadel login \
  --server http://localhost:8080 \
  --email claude@agents.local \
  --password "AgentPassword123!"

# Token saved to ~/.zitadel/session
cat ~/.zitadel/session
# eyJhbGc...xyz789==
```

---

## Step 10: Inspect Your First Token

```bash
TOKEN=$(cat ~/.zitadel/session)

# Decode the payload
PAYLOAD=$(echo "$TOKEN" | cut -d. -f2)
echo "$PAYLOAD=" | base64 -d | jq .

# Output:
# {
#   "sub": "claude@agents.local",
#   "name": "Claude",
#   "aud": "api.skogai.se",
#   "iss": "http://localhost:8080",
#   "scopes": [...],
#   "iat": 1703080800,
#   "exp": 1703167200
# }
```

---

## Step 11: Grant Scopes

Claude's token right now probably has minimal scopes. Grant it permissions:

```bash
# Grant Claude read access to LiteLLM
zitadel agent grant claude@agents.local \
  --scope litellm:query \
  --server http://localhost:8080

# Grant Claude exec on Termix host 4
zitadel agent grant claude@agents.local \
  --scope termix:exec:host-4 \
  --server http://localhost:8080

# Check what scopes Claude has
zitadel agent get claude@agents.local \
  --server http://localhost:8080
```

---

## Step 12: Health Check

Add Zitadel to your health checks:

```bash
# In ~/.config/containers/systemd/bin/quadlet-health
# Add a "zitadel:" section that checks:
# - Container is running
# - /livez endpoint responds
# - Public keys are fetchable
```

---

## Troubleshooting

### Container won't start

```bash
journalctl --user -u zitadel-auth.service -n 50
# Check for database connection errors, port conflicts, etc.
```

### Database connection fails

```bash
# Check database is running
systemctl --user status zitadel-auth-postgres.service

# Test connection from host
psql -h 127.0.0.1 -p 5433 -U zitadel -d zitadel
# (Use password from .env)
```

### Token creation fails

```bash
# Check Zitadel is running
curl http://localhost:8080/livez

# Check admin user was created
# (Watch logs during first startup)

# Try signing in via console
curl -L http://localhost:8080/ui/console/
```

---

## Volumes and Cleanup

### Keep Your Data

```bash
systemctl --user stop zitadel-auth.service zitadel-auth-postgres.service
# Data persists in zitadel-auth-pgdata volume
```

### Reset Everything

```bash
systemctl --user stop zitadel-auth.service zitadel-auth-postgres.service
podman volume rm zitadel-auth-pgdata
# Next start will initialize from scratch
```

---

## Read Next

→ [`04-integration-example.md`](04-integration-example.md) — Wire a service (LiteLLM or Termix) to validate Zitadel tokens. This is the first big integration.

