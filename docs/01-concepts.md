> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](../examples/README.md) instead.

# Concepts — The Three Layers

## Layer 1: Cryptographic Proof (The Token)

### What You Hand Around

When Claude signs in to the identity server, it gets back a **JWT** (JSON Web Token). It's the agent's proof of identity, issued by someone who knows Claude is real.

```
eyJhbGciOiJSUzI1NiIsImtpZCI6IjEifQ.
eyJzdWIiOiJjbGF1ZGVAYWdlbnRzLmxvY2FsIiwibmFtZSI6IkNsYXVkZSIsInR5cGUiOiJhZ2VudCIsInNjb3BlcyI6WyJsaXRlbGxtOnF1ZXJ5Il0sImV4cCI6MTcwMzE2NzIwMCwiaWF0IjoxNzAzMDgwODAwfQ.
c2lnbmF0dXJlLWJhc2U2NC1lbmNvZGVkLWhlcmU...
```

Three parts:

#### Header (What signed this?)
```json
{
  "alg": "RS256",      // RSA + SHA256
  "kid": "1"           // Key ID: which public key to use for verification?
}
```

#### Payload (Who and What?)
```json
{
  "sub": "claude@agents.local",           // subject: the agent's identity
  "name": "Claude",                       // human name
  "type": "agent",                        // not a human user
  "scopes": ["litellm:query", "termix:exec:host-4"],  // what this token allows
  "iat": 1703080800,                      // issued at (Unix timestamp)
  "exp": 1703167200,                      // expires at (1 day later, e.g.)
  "aud": "api.skogai.se"                  // audience: which service is this for?
}
```

#### Signature (Proof of authenticity)
```
<base64-encoded RSA signature of "header.payload">
```

Only the identity server has the private key. If the signature checks out with the public key, the token is real.

---

### Why This Matters

**Before (old way):**
```bash
curl -H "X-API-Key: super-secret-key-12345" https://litellm:4000/models

# LiteLLM: "Is X-API-Key in my whitelist?" → Yes → Allow
# Problem: Anyone with the key claims to be Claude
```

**After (identity way):**
```bash
TOKEN=$(zitadel token get)  # ~/.zitadel/session was verified when we signed in
curl -H "Authorization: Bearer $TOKEN" https://litellm:4000/models

# LiteLLM:
# 1. Extract signature, re-compute it with public key → matches? Real token.
# 2. Check expiration (exp field) → not expired? Good.
# 3. Check issuer (from token) → issued by our identity server? Good.
# 4. Check sub (subject) → "claude@agents.local" ✓ That's the agent.
# 5. Check scopes → "litellm:query" ✓ This token has that scope.
# 6. Allow request.
```

The difference: **cryptographic proof**, not a lookup table.

---

## Layer 2: Scopes (What Can You Do?)

### Scope Language

Scopes are hierarchical, dot-separated strings. Each service defines its own namespace:

```
termix:exec                  # Can execute on termix (all hosts)
termix:exec:host-4           # Can execute on termix host 4 only
termix:exec:host-4:write     # Can exec and write (more specific)

litellm:query                # Can query LiteLLM API
litellm:models:list          # Can list models (read-only)
litellm:models:delete        # Can delete models (dangerous)

mcphub:credential:read       # Can read user credentials
mcphub:credential:write      # Can create/update credentials
mcphub:credential:delete     # Can delete credentials
```

### How Services Use Scopes

Before processing a request, the service checks:

```go
// Pseudocode: LiteLLM DELETE /models/my-model
token := validateSignature(req.Header.Get("Authorization"))

if !token.HasScope("litellm:models:delete") {
  return 403 Forbidden  // Even if the token is real, it doesn't have permission
}

// Now we know:
// 1. This is really Claude (signature checked)
// 2. Claude is allowed to delete models (scope checked)
// So delete the model and log the event.
```

### Scope Grant Decisions

Who decides what scopes Claude gets?

**You do.**

```bash
# Example: Grant Claude full query access to LiteLLM
zitadel agent grant claude --scope litellm:query

# Example: Restrict Claude to only host 4 on Termix
zitadel agent grant claude --scope termix:exec:host-4

# Example: Claude can query models but not delete them
zitadel agent grant claude --scope litellm:models:list
# (Don't grant litellm:models:delete)
```

Scopes are your policy, expressed as code, reviewable in git.

---

## Layer 3: Delegation (Acting On Behalf Of)

### The Problem

Right now, tokens represent the agent itself:

```json
{
  "sub": "claude@agents.local",
  "scopes": ["litellm:query"]
}
```

When Claude queries LiteLLM, the service sees: "Claude did this."

But Claude is *your* agent, running scripts you wrote. When Claude makes a decision, is Claude responsible, or are you? The answer should be: **you authorized Claude to do this, so you're both responsible.**

### The Solution: Delegation Chain

A delegated token includes both the agent and the human:

```json
{
  "sub": "claude@agents.local",
  "actor": "claude",
  "on_behalf_of": "emil@skogai.se",
  "granted_by": "emil@skogai.se",
  "granted_at": 1703000000,
  "scopes": ["litellm:query"],
  "max_scopes": ["litellm:*"],        // Claude never gets more than this
  "exp": 1703167200
}
```

New fields:
- **actor**: The agent taking the action (Claude)
- **on_behalf_of**: The human the agent is acting for (you, Emil)
- **granted_by**: Who authorized this delegation (you, Emil)
- **granted_at**: When you authorized it
- **max_scopes**: The limit you set ("Claude can do anything with litellm, but nothing more")

### How Services Log This

```go
// LiteLLM receives token with delegation chain
if token.OnBehalfOf != "" {
  // Delegated token: log the full chain
  log.Event("api.query", map[string]any{
    "actor": token.Actor,                      // "claude"
    "on_behalf_of": token.OnBehalfOf,          // "emil@skogai.se"
    "granted_by": token.GrantedBy,             // "emil@skogai.se"
    "granted_at": token.GrantedAt,             // timestamp
    "scopes_used": "litellm:query",            // what was actually used
    "scopes_in_token": token.Scopes,           // what was available
    "action": "POST /models/query",
    "timestamp": now(),
  })
} else {
  // Direct token: agent acted as itself
  log.Event("api.query", map[string]any{
    "actor": token.Sub,
    "action": "...",
    "timestamp": now(),
  })
}
```

### What This Enables

**Forensics queries** become answerable:

```
Q: "Who accessed LiteLLM on 2026-12-18?"
A: SELECT * FROM events WHERE service='litellm' AND timestamp > '2026-12-18'
   → Claude (via your authorization), accessed models/query, with litellm:query scope

Q: "Did Claude stay within the scopes you granted it?"
A: Check events.scopes_used vs token.max_scopes
   → Yes, Claude never tried to access anything outside max_scopes

Q: "What did Claude do on your behalf in the last 24 hours?"
A: SELECT * FROM events WHERE on_behalf_of='emil@skogai.se' AND timestamp > now() - 1 day
   → 42 events: queries to litellm, execs on termix host 4, etc.
```

Accountability without impersonation.

---

## Layer 3.5: Token Exchange (Advanced)

Future goal: Claude itself issues tokens on your behalf.

```bash
# Today: You grant Claude a token
zitadel agent grant claude --delegation-for emil

# Future: Claude can trade that for a token with different scopes
# (Still in your name, still auditable, still within max_scopes)
zitadel token exchange \
  --actor claude \
  --principal emil \
  --scope litellm:query:only-public-models \
  --lifetime 1h
```

This lets Claude hold narrow, short-lived tokens for specific tasks, rather than one broad token for everything. But that's future design — focus on the basics first.

---

## Layer 4: Time and Expiration

### Why Tokens Expire

A token is a time-limited permission slip:

```json
{
  "iat": 1703080800,     // Issued at
  "exp": 1703167200      // Expires at (24 hours later)
}
```

If a token leaks, the damage is limited to the expiration window. After that, the token is useless; Claude needs to sign in again.

### Refresh Tokens (Optional)

For long-running agents, refresh tokens allow trading an old token for a new one without signing in:

```bash
# Initial token (access token) lasts 1 hour
# Refresh token (issued once at login) lasts 7 days

# After 1 hour: Claude is still running
zitadel token refresh --refresh-token $REFRESH_TOKEN
# → Get a new access token, good for another hour
```

The identity server keeps a list of valid refresh tokens. If one is compromised, it can be revoked immediately.

---

## Putting It Together: A Timeline

```
t=0:00    Claude signs in
          └─ Identity server: validates passphrase from ~/.zitadel/agent-secret
          └─ Generates JWT (sub=claude@agents.local)
          └─ Logs: "agent.authentication { actor: claude, timestamp: 0:00 }"
          └─ Returns token to Claude, saved in ~/.zitadel/session (600)

t=0:05    Claude queries LiteLLM
          curl -H "Authorization: Bearer $TOKEN" https://litellm:4000/models
          └─ LiteLLM: extracts token, checks signature ✓, checks expiration ✓
          └─ LiteLLM: checks scopes (litellm:query) ✓
          └─ LiteLLM: runs query, logs: "api.query { actor: claude, service: litellm, timestamp: 0:05 }"
          └─ LiteLLM: returns results

t=0:10    Claude execs on Termix (with delegation from you)
          curl -H "Authorization: Bearer $TOKEN" \
            -H "X-Delegation: on_behalf_of=emil@skogai.se" \
            https://termix:8080/api/exec/host-4
          └─ Termix: validates token, checks scopes (termix:exec:host-4) ✓
          └─ Termix: logs: "exec { actor: claude, on_behalf_of: emil, service: termix, host: 4, timestamp: 0:10 }"
          └─ Termix: runs exec, returns results

t=1:00    Token expires
          Claude tries to use token
          └─ Service: checks expiration ✓ EXPIRED
          └─ Service: returns 401 Unauthorized
          └─ Claude: needs to sign in again

Later:    You ask "What did Claude do?"
          SELECT * FROM events WHERE actor='claude' AND date(timestamp)='2026-12-18'
          → Full history with scopes, what services, timestamps, what was accessed
```

---

## In Your Stack

### Existing Patterns This Reuses

| Your Pattern | How Identity Fits |
| --- | --- |
| **Structural security** | Tokens are cryptographically signed; services can't fake them |
| **Bridging networks** | Identity server only on `zitadel.network`; each service gets public key cached locally |
| **Event-based health** | `quadlet-health` can check token validity and expiration |
| **Group-owned spaces** | Public keys can live in `/skogai/.public-keys/` (group-readable) |
| **Unix users for agents** | Tokens stored in `~claude/.zitadel/session`, owned by `claude` user, mode 600 |

### Where Decisions Live

| Decision | Owned By | Where |
| --- | --- | --- |
| **What agents exist** | Identity server (database) | `SELECT * FROM agents` |
| **What scopes each agent has** | You (admin) | `zitadel agent grant` → stored in database |
| **Which humans can delegate to which agents** | You (admin) | `zitadel delegation grant` → stored in database |
| **Which tokens are valid right now** | Services + cache | Local public key + expiration check |
| **What actually happened** | Audit log (append-only) | Events database |

---

## Read Next

→ [`02-token-anatomy.md`](02-token-anatomy.md) — The inside of a real JWT. Inspect actual tokens from a local server.

