> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](examples/README.md) instead.

# Index — What You Have

## The Workspace: `/home/skogix/.local/src/auth`

This is a **learning workspace** for cryptographic identity systems. It includes:

### 📚 Documentation (Read in Order)

```
docs/
├── 00-intro.md              ← Start here (5 min)
│   Big picture: why you need this, the problem/solution
│
├── 01-concepts.md           ← Deep dive (20 min)
│   Tokens, scopes, delegation, expiration
│   Layer 1: Cryptographic proof
│   Layer 2: Scopes (what can you do?)
│   Layer 3: Delegation (acting on behalf of)
│   Layer 4: Time (why tokens expire)
│
├── 02-token-anatomy.md      ← Inspection guide (10 min)
│   What's inside a JWT: header, payload, signature
│   How to decode and inspect
│   What services check
│   Common pitfalls
│
├── 03-containers.md         ← Local setup (30 min + testing)
│   Architecture: Zitadel + Postgres in quadlet
│   Step-by-step: start, initialize, sign in, get token
│   Troubleshooting
│
└── 04-integration-example.md ← Real integration (20 min + testing)
    Generic Go middleware (copy & paste ready)
    How to wire a service (LiteLLM, Termix, etc.)
    Testing: curl commands for every scenario
    Logging: event structure with actor/delegation
```

### 💾 Ready-to-Use Code

```
examples/
├── zitadel-middleware.go           ← Production-grade Go middleware
│   • Token validation (signature, expiration, issuer, audience, scopes)
│   • Scope checking (hierarchical, wildcard support)
│   • Context injection (make claims available to handlers)
│   • Reusable: drop into any Go service
│
├── test-service.go                 ← Example service using middleware
│   • Shows how to wire middleware
│   • Guards endpoints with different scopes
│   • Logs access events with delegation info
│   • Ready to run and test
│
├── zitadel-auth.container          ← Quadlet: Identity server
│   • Database dependency management
│   • Health checks (curl /livez)
│   • Restart caps (300s interval, burst 10)
│   • Port mapping (127.0.0.1:8080)
│
├── zitadel-auth-postgres.container ← Quadlet: Database
│   • PostgreSQL 16 Alpine
│   • Volume for persistence
│   • Port 5433 (host), 5432 (network)
│
├── zitadel-auth.network            ← Quadlet: Network
│   • Isolated container network
│   • Nothing else joins unless bridged
│
└── zitadel-auth*.env.example       ← Configuration templates
    • Server config (database, logging, bootstrap)
    • Database credentials
```

### 📋 Planning & Roadmap

```
README.md                   ← Workspace overview & quick start
  • Why this matters
  • The 4-step tour
  • Key concepts at a glance
  • Integration checklist
  • Status (what's done, what's planned)

ROADMAP.md                  ← Full phases & milestones
  • Phase 1: Learning ✓
  • Phase 2: Playground 🏗️
  • Phase 3: Real integration 📋
  • Phase 4: Ops & audit 📋
  • Phase 5: Delegation & federation 📋
  • Timeline estimates

TOUR.md                     ← This tour (what's here, how to use it)
  • File-by-file guide
  • Reading paths (learning, local testing, integration)
  • Next steps by goal
  • Verification checklist

.claude/plans/eli5-identity-for-agents.md ← Plan file (archived context)
```

### 🔗 Reference Material

```
nextgen/                    ← Zitadel nextgen repo (submodule)
  ├── apps/api/api/openapi/     ← API contract (single source of truth)
  ├── apps/api/internal/service/ ← Token structure, storage
  ├── apps/api/internal/storage/ ← Delegation model, database schema
  ├── VISION.md                  ← Product direction (agent-native, 4 pillars)
  └── AGENTS.md                  ← Repo guidelines & agent instructions
```

---

## Reading Paths

### Path 1: Learning Only (~30 min)
```
00-intro.md
↓
01-concepts.md
↓
(skim) 02-token-anatomy.md
↓
✓ You understand tokens, scopes, delegation
```

### Path 2: Local Playground (~1.5 hours)
```
00-intro.md
↓
01-concepts.md
↓
02-token-anatomy.md
↓
03-containers.md (step-by-step)
↓
✓ Zitadel running locally
✓ Claude can sign in and get tokens
✓ You've inspected a real token
```

### Path 3: Service Integration (~3 hours)
```
All of Path 2 (↑)
↓
04-integration-example.md
↓
Copy middleware into service
↓
Wire up endpoints
↓
Test with curl
↓
✓ Service validates tokens
✓ Scopes enforced
✓ Events logged
```

### Path 4: Full Picture (~half day)
```
README.md (overview)
↓
All docs (00-04)
↓
ROADMAP.md (phases)
↓
Examples code review
↓
Plan first real integration
↓
✓ Complete understanding
✓ Ready to integrate into actual stack
```

---

## Key Files by Purpose

### "I want to understand tokens"
→ `docs/01-concepts.md` → "Layer 1: Cryptographic Proof"

### "I want to see what's inside a token"
→ `docs/02-token-anatomy.md` → "Decoded: Payload"

### "I want a local Zitadel running"
→ `docs/03-containers.md` → "Step 1-12"

### "I want to wire a service"
→ `docs/04-integration-example.md` → "Part 1: Generic Middleware"
→ `examples/zitadel-middleware.go` (copy this)

### "I want example quadlet files"
→ `examples/zitadel-auth*.container`
→ `examples/zitadel-auth.network`

### "I want to test locally"
→ `examples/test-service.go` (run this)
→ `docs/04-integration-example.md` → "Part 2: Testing"

### "I want to know the full plan"
→ `ROADMAP.md`

### "I want to know what's available"
→ `TOUR.md` (you are reading it)

---

## Status

| Item | Status |
| --- | --- |
| **Concepts documented** | ✓ Complete |
| **Token anatomy explained** | ✓ Complete |
| **Local setup guide** | ✓ Complete |
| **Integration examples** | ✓ Complete |
| **Go middleware** | ✓ Production-grade |
| **Quadlet files** | ✓ Ready to use |
| **Local playground** | 🏗️ In progress (Phase 2) |
| **Real service integration** | 📋 Planned (Phase 3) |
| **Ops & audit runbooks** | 📋 Planned (Phase 4) |
| **Delegation & federation** | 📋 Future (Phase 5) |

---

## Quick Links

- **Start here:** `docs/00-intro.md`
- **Go deep:** `docs/01-concepts.md`
- **Code ready:** `examples/zitadel-middleware.go`
- **Full plan:** `ROADMAP.md`
- **This tour:** `TOUR.md`
- **Reference:** `nextgen/VISION.md`

---

## In Your Infrastructure

This workspace is designed to fit into your existing stack:

```
Your infrastructure
  ├── Quadlets (containers, networking, restart policies)
  ├── Skogfences (agents as real Unix users, structural security)
  ├── Networking guide (bridging, tunnels)
  │
  └── → This workspace ← (identity layer for agents)
      ├── Concepts (why, what, how)
      ├── Code (middleware, test service)
      ├── Containers (Zitadel in quadlet format)
      └── Path to integration (Termix, LiteLLM, MCPHub, etc.)
```

When you integrate:

1. Copy quadlet files to `~/.config/containers/systemd/`
2. Use middleware in your services
3. Add public keys to `/skogai/.public-keys/`
4. Services validate tokens and log access
5. Audit trail shows who accessed what on whose behalf

---

Done. Pick a reading path above and begin. 🚀
