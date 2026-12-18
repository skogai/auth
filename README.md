> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](examples/README.md) instead.

# skogai/auth — Identity for Agent Fleets

A reference implementation and learning guide for building a cryptographic identity system for agents in a home infrastructure setup. This workspace explains concepts, provides working containers, and shows how to integrate with real services.

**Tagline:** You own the experience. The system guards the state.

---

## Why This Exists

Your infrastructure has 10 years of lessons learned:
- **Structural security** (skogfences): agents are real Unix users, not sandboxes
- **Bridging patterns** (networking): containers in closed worlds, joined only by tunnels
- **Event-based verification** (quadlet-health): continuous checks, loud failures

**What was missing:** When Claude signs into Termix, how does Termix know it's Claude? How do you answer "who accessed what on whose behalf?"

This workspace builds that missing piece: a cryptographic identity system where:
- ✓ Agents are verifiable (tokens are signed)
- ✓ Scopes are enforced (tokens list what they can do)
- ✓ Actions are auditable (every access is logged with full delegation chain)
- ✓ No promises required (structural security, backed by crypto)

---

## The Tour (Four Steps)

### **Step 1: Concepts** (`docs/00-intro.md` → `docs/01-concepts.md`)

Understanding tokens, scopes, delegation, and why each part matters for audit.

**Read if:** You want to understand what a JWT is, why asymmetric crypto matters, what "acting on behalf of" means.

**Key takeaway:** A token is cryptographic proof of identity. The signature is magic. Scopes prevent scope creep. Delegation chains answer "who actually did this?"

### **Step 2: Token Anatomy** (`docs/02-token-anatomy.md`)

What's inside a real JWT. How to decode it. What services check.

**Read if:** You want to see actual token contents, understand claims, inspect tokens you create.

**Hands-on:** Decode a token with `base64`, read the payload, understand each field.

### **Step 3: Containers** (`docs/03-containers.md`)

Spin up a local Zitadel server in a quadlet. Sign in as Claude. Get your first token.

**Read if:** You want a working playground. Follow the steps, then `systemctl start zitadel-auth`.

**Hands-on:** Sign in, get token, inspect it, grant scopes.

### **Step 4: Integration** (`docs/04-integration-example.md`)

Wire a real service (LiteLLM, Termix) to validate Zitadel tokens. This is the first big integration.

**Read if:** You want to see how a service checks tokens, enforces scopes, logs access.

**Hands-on:** Use the provided Go middleware, test with curl.

---

## Quick Start

```bash
# 1. Read the intro and concepts
cat docs/00-intro.md
cat docs/01-concepts.md

# 2. Set up local Zitadel (requires Docker/Podman + Go build)
cd docs
# Follow 03-containers.md step by step

# 3. Sign in and get a token
zitadel login --server http://localhost:8080
TOKEN=$(cat ~/.zitadel/session)

# 4. Inspect the token
PAYLOAD=$(echo "$TOKEN" | cut -d. -f2)
echo "$PAYLOAD=" | base64 -d | jq .

# 5. Test with a service
# (Follow 04-integration-example.md)
```

---

## File Structure

```
.
├── README.md                      ← You are here
├── docs/
│   ├── 00-intro.md               ← Start here: why, big picture
│   ├── 01-concepts.md            ← Tokens, scopes, delegation
│   ├── 02-token-anatomy.md       ← Inside a JWT, how to inspect
│   ├── 03-containers.md          ← Local Zitadel setup
│   ├── 04-integration-example.md ← Wire a service to trust tokens
│   └── 05-playground.md          ← [Future] End-to-end local demo
├── examples/
│   ├── zitadel-middleware.go     ← Generic token validation (Go)
│   ├── zitadel-auth.container    ← Quadlet file for Zitadel
│   ├── zitadel-auth-postgres.container
│   ├── zitadel-auth.network
│   ├── zitadel-auth.env.example
│   ├── service-with-tokens.go    ← Example service using middleware
│   └── test-tokens.sh            ← Curl tests
├── nextgen/                       ← Zitadel nextgen repo (submodule)
│   └── (reference for concepts, storage layer, API contracts)
└── .skogai/
    └── logs/
        └── event.jsonl            ← [Future] Sample audit log
```

---

## Key Concepts at a Glance

### **Token = Cryptographic Proof**

A JWT has three parts separated by dots:
1. **Header** — which algorithm signed this?
2. **Payload** — who is this for? what can they do? when does it expire?
3. **Signature** — only the identity server could have created this

```
eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJjbGF1ZGUifQ.signature123...
      ↑ Header          ↑ Payload              ↑ Signature
```

### **Scopes = What You Can Do**

Each token lists its permissions:

```
litellm:query              # Can query models
litellm:models:delete      # Can delete models
termix:exec:host-4         # Can exec on Termix host 4
```

A service checks: "Does this token have `litellm:query`?" If not, it refuses.

### **Delegation = Acting On Behalf Of**

When Claude acts for Emil, the token includes:

```json
{
  "actor": "claude",
  "on_behalf_of": "emil@skogai.se",
  "granted_by": "emil@skogai.se",
  "granted_at": 1703000000
}
```

The audit log says: "Claude did this on behalf of Emil, because Emil authorized it."

---

## Your Stack's Fit

This design extends your existing infrastructure:

| Your Principle | How Identity Fits |
| --- | --- |
| **Agents are real Unix users** | Tokens stored in `~/.zitadel/session` (600, only claude can read) |
| **Security is structural** | Tokens are cryptographically signed; services reject bad signatures |
| **Shared spaces are group-owned** | Public keys can live in `/skogai/.public-keys/` (group-readable) |
| **Humans unlock secrets** | Signing in requires a passphrase; fnox stores secrets |
| **Bridges only where needed** | Identity server on `zitadel.network`; services trust tokens, not direct connections |
| **Verification is continuous** | `quadlet-health` can check token validity, expiration |

---

## Example: End-to-End Flow

```
t=0:00    Claude signs in
          $ zitadel login --server http://localhost:8080
          → Token saved to ~/.zitadel/session (600, owned by claude)

t=0:05    Claude queries LiteLLM
          $ TOKEN=$(cat ~/.zitadel/session)
          $ curl -H "Authorization: Bearer $TOKEN" \
                  http://localhost:4000/api/models
          
          LiteLLM:
          1. Validates signature ✓
          2. Checks expiration ✓
          3. Checks "litellm:query" in scopes ✓
          4. Returns models

t=0:10    You ask: "Who accessed LiteLLM?"
          SELECT * FROM events WHERE service='litellm' 
          → Claude (via your authorization), accessed models/query
```

---

## Integration Checklist

When adding identity to a service (Termix, LiteLLM, MCPHub, etc.):

- [ ] Add token validation middleware
- [ ] Guard endpoints with scopes
- [ ] Fetch and cache Zitadel's public keys
- [ ] Log access with actor and delegation info
- [ ] Test with valid, invalid, expired, and insufficient-scope tokens
- [ ] Update service config (Zitadel URL, audience)
- [ ] Store public keys in `/skogai/.public-keys/`
- [ ] Add to `quadlet-health` checks
- [ ] Document in service README

---

## Implementation Status

- ✓ **Concepts documented** — Full guide from first principles
- ✓ **Token anatomy explained** — What's inside, how to inspect
- ✓ **Container setup guide** — Get Zitadel running locally
- ✓ **Integration example** — Reusable Go middleware + service example
- 🏗️ **Playground setup** — Full end-to-end local demo (in progress)
- 🏗️ **Real service integration** — Termix, LiteLLM (in progress)
- 📋 **Audit log structure** — Event schemas, forensics queries (planned)
- 📋 **Operational runbooks** — Troubleshooting, key rotation, etc. (planned)

---

## Next Steps

1. **Now:** Read `docs/00-intro.md` and `docs/01-concepts.md`
2. **Then:** Follow `docs/03-containers.md` to get Zitadel running locally
3. **Then:** Use `docs/04-integration-example.md` to wire a service
4. **Later:** Extend to your real services (Termix, LiteLLM, MCPHub, etc.)

---

## Questions & Troubleshooting

### "How do I know if my token is real?"

Check the signature with the identity server's public key. See `docs/02-token-anatomy.md`.

### "What if a token leaks?"

It's time-limited (expires in hours or days). The leaked token is useless after expiration. Revoke the agent's refresh token to force a re-login sooner.

### "How do I grant an agent more scopes?"

```bash
zitadel agent grant claude@agents.local \
  --scope new:scope:here \
  --server http://localhost:8080
```

### "How do I see who accessed what?"

Query the events table (audit log) where service, timestamp, actor, and delegation info are logged. See `docs/04-integration-example.md` for event schema.

---

## Further Reading

- **Zitadel Nextgen Repo:** `nextgen/` (submodule)
  - API contract: `nextgen/apps/api/api/openapi/`
  - Token structure: `nextgen/apps/api/internal/service/`
  - Storage layer: `nextgen/apps/api/internal/storage/`
- **Your Infrastructure:**
  - Networking guide: `~/.config/containers/systemd/docs/networking.md`
  - Skogfences philosophy: `~/.claude/memory/skogfences.md`
  - Quadlet patterns: `~/.config/containers/systemd/SKOGAI.md`

---

## License & Attribution

This workspace is a reference implementation and educational guide for your infrastructure. The concepts follow industry standards (OAuth 2.0, OpenID Connect, JWT). The examples are inspired by Zitadel nextgen's agent-native design.

Built as part of skogai home infrastructure hardening. This is a living document; expect refinement as you integrate real services.

