> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](../examples/README.md) instead.

# Identity for Agent Fleets — Interactive Guide

> You own the experience. The system guards the state.
> 
> When an agent acts, the audit log names the agent, the scope it held, the human who authorized it, and the timestamp. This is structural, not aspirational.

## Why You're Here

Your infrastructure has 10 years of lessons learned:

- **Structural security** (skogfences): agents are real Unix users, not sandboxes. Security is `chmod`, not promises.
- **Bridging patterns** (networking guide): containers live in closed worlds, joined only by tunnels. Names resolve only where needed.
- **Event-based verification** (quadlet-health): the system itself checks what works, every hour, and fails loudly.

**What's missing:** when Claude signs into Termix, how does Termix know it's Claude, not some other agent? When Claude queries LiteLLM, how do you later answer "who did that, and was it authorized?" Today: scattered tokens, no connection, no delegation chain.

This guide builds that missing piece: a **cryptographic identity system where agents are verifiable, scopes are enforced, and every action is auditable.**

## The Big Picture (60 seconds)

```
┌─────────────────────────────────────────────┐
│ Agent (Claude)                              │
│ Runs as user `claude` on host               │
│ Owns ~/.zitadel/session (JWT token)         │
└─────────────────────────────────────────────┘
                    ↓
            (Authorization header)
                    ↓
┌─────────────────────────────────────────────┐
│ Identity Server (Zitadel in zitadel.container)
│ ✓ Has the agent's private identity           │
│ ✓ Issues signed tokens (JWT)                 │
│ ✓ Logs "Claude signed in" as event           │
└─────────────────────────────────────────────┘
                    ↓
            (Signed token)
                    ↓
┌─────────────────────────────────────────────┐
│ Service (Termix, LiteLLM, etc.)             │
│ ✓ Receives JWT in Authorization header      │
│ ✓ Validates signature (public key)           │
│ ✓ Checks expiration                          │
│ ✓ Checks scopes ("termix:exec:host-4")       │
│ ✓ Logs "Claude accessed X" as event          │
└─────────────────────────────────────────────┘
                    ↓
            (Audit trail)
                    ↓
┌─────────────────────────────────────────────┐
│ Events Database                              │
│ {                                            │
│   "timestamp": "2026-12-18T14:32:00Z",      │
│   "event": "authentication.success",         │
│   "actor": "claude@agents.local",            │
│   "on_behalf_of": "emil@skogai.se",         │
│   "scopes": ["termix:exec:host-4"]           │
│ }                                            │
└─────────────────────────────────────────────┘

Result: "Claude accessed Termix host 4 at 2:32 PM on behalf of Emil, with exec scope."
```

## Three Key Ideas

### 1. **Tokens Are Cryptographic Proof**

A JWT is three Base64 blobs separated by dots:

```
eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.
eyJzdWIiOiJjbGF1ZGVAYWdlbnRzLmxvY2FsIiwic2NvcGVzIjpbInRlcm1peDpleGMiXX0.
SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c
```

Three parts:
1. **Header** — which algorithm signed this? (usually RS256: RSA + SHA256)
2. **Payload** — who is this for? What scopes? When does it expire?
3. **Signature** — proof that only the identity server could have created this

The signature is the magic: LiteLLM receives the token, checks the signature with the identity server's public key (which never changes), and knows the token is real.

### 2. **Scopes Prevent Scope Creep**

Each token lists what it's allowed to do:

```json
{
  "sub": "claude@agents.local",
  "scopes": ["litellm:query", "litellm:models:list"],
  "exp": 1703016720
}
```

If Claude has `litellm:query` but not `litellm:models:delete`, LiteLLM refuses `DELETE /models/my-model`. The scope is checked before any other logic runs.

### 3. **Delegation Chains Answer "Who Actually Did This?"**

When Claude acts on your behalf, the token includes a delegation chain:

```json
{
  "sub": "claude@agents.local",
  "actor": "claude",
  "on_behalf_of": "emil@skogai.se",
  "granted_by": "emil@skogai.se",
  "granted_at": 1703000000,
  "scopes": ["termix:exec:host-4"]
}
```

The audit log says: "Claude (the actor) did this on behalf of Emil (the principal), because Emil granted it, with these scopes, at this time."

No impersonation. No "Claude promises to only use this for good." Pure cryptography and databases.

---

## This Workspace, Four Steps

### Step 1: Concepts (you are here)
- What tokens are, structurally
- How scopes work
- Delegation chains
- Why each part matters for audit

### Step 2: Containers (next)
- Spin up a local Zitadel server in a quadlet
- Create agent principals
- Issue your first token
- Inspect what's inside

### Step 3: Integration (then)
- Pick one real service (Termix or LiteLLM)
- Wire it to validate Zitadel tokens
- Test with curl
- See the audit trail

### Step 4: Playground (after)
- Full local setup: identity server + a service + Claude signing in
- End-to-end: "Claude signs in → gets token → queries service → event logged"
- Ready to extend to your other services

---

## Your Stack's Fit

| Your Principle | How Identity Extends It |
| --- | --- |
| **Agents are real Unix users** | Yes: `claude` user gets `~/.zitadel/session` (600, no other users can read it) |
| **Security is structural (chmod)** | Yes: tokens are cryptographically signed; services reject bad signatures |
| **Shared spaces are group-owned** | Yes: `/skogai` can hold shared public keys; fnox stores agent credentials |
| **Humans unlock secrets** | Yes: signing in requires a passphrase; the token is only valid for the agent's session |
| **Bridges only where names resolve** | Yes: identity server only on `zitadel.network`; services trust tokens, not direct connections |
| **Verification is continuous** | Yes: `quadlet-health` can check that tokens are verifiable and not expired |

---

## Read Next

→ [`01-concepts.md`](01-concepts.md) — The anatomy of identity in your stack. Tokens, claims, scopes, delegation. No code, just clarity.

