> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](../examples/README.md) instead.

# Token Anatomy — Inside a Real JWT

This doc shows what an actual token looks like, what each field means, and how to inspect one locally.

## The Raw Token

Here's a real JWT (broken into lines for readability, but it's one line in practice):

```
eyJhbGciOiJSUzI1NiIsImtpZCI6IjAyIn0.
eyJzdWIiOiJjbGF1ZGVAYWdlbnRzLmxvY2FsIiwibmFtZSI6IkNsYXVkZSIsImF1ZCI6ImFwaS5za29nYWkuc2UiLCJpc3MiOiJodHRwczovL3ppdGFkZWwuc2tvZ2FpLnNlIiwic2NvcGVzIjpbImxpdGVsbG06cXVlcnkiLCJ0ZXJtaXg6ZXhlYzpob3N0LTQiXSwiaWF0IjoxNzAzMDgwODAwLCJleHAiOjE3MDMxNjcyMDB9.
aBC123...xyz789== (RSA signature)
```

## Decoded: Header

Base64-decode the first part:

```json
{
  "alg": "RS256",
  "kid": "02"
}
```

**What it says:**
- `alg: RS256` — Use RSA with SHA256 to verify this token
- `kid: "02"` — Use public key ID `02` from the identity server's key set

**Why it matters:** A service receiving this token will fetch the public key with ID `02` from the identity server and use it to verify the signature.

---

## Decoded: Payload

Base64-decode the second part:

```json
{
  "sub": "claude@agents.local",
  "name": "Claude",
  "aud": "api.skogai.se",
  "iss": "https://zitadel.skogai.se",
  "scopes": ["litellm:query", "termix:exec:host-4"],
  "iat": 1703080800,
  "exp": 1703167200
}
```

### Standard JWT Claims

| Claim | Meaning | Example |
| --- | --- | --- |
| `sub` (subject) | Who this token is for | `claude@agents.local` |
| `iss` (issuer) | Who created it | `https://zitadel.skogai.se` |
| `aud` (audience) | Who should use it | `api.skogai.se` |
| `iat` (issued at) | When it was created (Unix timestamp) | `1703080800` |
| `exp` (expires at) | When it stops being valid | `1703167200` |

### Custom Claims (For Your Platform)

| Claim | Meaning | Example |
| --- | --- | --- |
| `scopes` | What actions this token allows | `["litellm:query", "termix:exec:host-4"]` |
| `name` | Human-readable agent name | `Claude` |

---

## Decoded: Signature

The third part is the RSA signature. It's computed as:

```
signature = RSA_SIGN(
  private_key,
  SHA256(header_base64 + "." + payload_base64)
)
```

**How verification works:**

```go
// A service receives the token
token_string := "eyJhbGc...xyz789=="
parts := strings.Split(token_string, ".")  // 3 parts

// Extract the header and payload (before signature)
header_payload := parts[0] + "." + parts[1]  // "eyJhbGc...=="

// Compute what the signature should be
computed_hash := SHA256(header_payload)

// Get the identity server's public key (cached locally)
public_key := cache.Get("key-02")

// Verify: does the signature match?
verified := RSA_VERIFY(public_key, computed_hash, parts[2])

if verified {
  claims := JSON.parse(base64_decode(parts[1]))
  // Now we trust that claims.sub really is "claude@agents.local"
  // because only the identity server (which has the private key) could have signed it
} else {
  return 401 Unauthorized
}
```

---

## A Token With Delegation

When Claude acts on your behalf, the token includes extra fields:

```json
{
  "sub": "claude@agents.local",
  "name": "Claude",
  "aud": "api.skogai.se",
  "iss": "https://zitadel.skogai.se",
  "scopes": ["litellm:query", "termix:exec:host-4"],
  
  // Delegation fields:
  "actor": "claude",
  "on_behalf_of": "emil@skogai.se",
  "granted_by": "emil@skogai.se",
  "granted_at": 1703000000,
  "max_scopes": ["litellm:*", "termix:exec:*"],
  
  "iat": 1703080800,
  "exp": 1703167200
}
```

**New fields:**
- `actor` — The agent (Claude) doing the work
- `on_behalf_of` — The human (Emil) it's acting for
- `granted_by` — Who authorized this (also Emil)
- `granted_at` — When the authorization was given
- `max_scopes` — The maximum scopes you granted (Claude can't exceed this)

---

## Practical: Inspect a Token

### 1. Extract from the File

```bash
TOKEN=$(cat ~/.zitadel/session)
echo "$TOKEN"
# Output: eyJhbGc...xyz789==
```

### 2. Decode It Manually

```bash
# Extract the payload (second part)
PAYLOAD=$(echo "$TOKEN" | cut -d. -f2)

# Add padding (Base64 needs it)
PAYLOAD="${PAYLOAD}=="

# Decode
echo "$PAYLOAD" | base64 -d | jq .
```

Output:
```json
{
  "sub": "claude@agents.local",
  "name": "Claude",
  "scopes": ["litellm:query"],
  ...
}
```

### 3. Use a JWT Tool

```bash
# Install jwt-cli (or use https://jwt.io in a browser, but keep tokens private!)
cargo install jwt-cli

# Inspect the token
jwt decode ~/.zitadel/session
```

### 4. In Code

```go
import "github.com/golang-jwt/jwt"

tokenString := "eyJhbGc...xyz789=="
claims := jwt.MapClaims{}

token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
  // Load the identity server's public key
  return loadPublicKey("https://zitadel.skogai.se/keys/02")
})

if err != nil || !token.Valid {
  return 401
}

// Now we can read the claims
subject := claims["sub"]              // "claude@agents.local"
scopes := claims["scopes"].([]string) // ["litellm:query", ...]
```

---

## Checklist: What Services Check

When a service receives a token, it should verify (in order):

- [ ] **Header exists and says RS256** — Token uses RSA, not a weaker algorithm
- [ ] **Signature is valid** — Only identity server could have created this
- [ ] **Issuer matches** — Token came from `https://zitadel.skogai.se`, not someone impersonating
- [ ] **Audience matches** — Token is meant for `api.skogai.se` (or wildcard), not intended for a different service
- [ ] **Not expired** — `exp` timestamp is in the future
- [ ] **Subject exists** — `sub` field identifies the agent
- [ ] **Scopes cover the action** — Does the requested action match a scope in the token?

**Example: LiteLLM POST /models/query**

```go
func handleQuery(req *http.Request) error {
  // 1. Extract token from Authorization header
  token := extractToken(req.Header.Get("Authorization"))
  
  // 2-5. Validate token (Signature, Issuer, Audience, Expiration)
  claims, err := validateToken(token)
  if err != nil {
    return 401  // Invalid token
  }
  
  // 6. Subject check (implicit in validateToken)
  
  // 7. Scope check: does this token allow "litellm:query"?
  if !hasScope(claims, "litellm:query") {
    return 403  // Token is real, but doesn't have permission
  }
  
  // All checks passed: proceed with the request
  return handleQuery(claims, req.Body)
}
```

---

## Common Pitfalls

### ❌ Trusting the Token Without Verifying the Signature

```go
// WRONG:
claims := jwt.NewParser().ParseUnverified(tokenString, &Claims{})
// This decodes the token without checking the signature!
// An attacker could forge a token with any claims they want.
```

### ❌ Using HS256 (Shared Secret) in a Distributed System

```go
// WRONG for services running on separate machines:
jwt.SigningMethodHS256  // HMAC with shared secret
// Every service needs the secret. If one is compromised, all are.
```

**Right:** RS256 (RSA, asymmetric). Services only need the public key (safe to distribute). Only the identity server has the private key.

### ❌ Not Checking Expiration

```go
// WRONG:
if token.Valid {  // This checks the signature but not expiration!
  proceed()
}

// RIGHT:
if token.Valid && time.Now().Unix() < claims.ExpiresAt {
  proceed()
}
```

### ❌ Logging Token Values

```go
// WRONG:
log.Info("Token received", "token", token)
// You've printed the token to logs! If logs leak, tokens leak.

// RIGHT:
log.Info("Token received", "subject", claims.Subject)
// Log the claims, never the token itself.
```

---

## In Your Stack

### Where Tokens Live

```
~/.zitadel/session        ← Claude signs in, reads from here
                          ← Mode 600, only claude can read

~/.config/fnox/age.txt    ← If you encrypt tokens at rest
                          ← fnox can store long-lived secrets

/skogai/.public-keys/     ← Public keys shared across services
                          ← Group-readable, never changes
```

### How Services Get Public Keys

**Option A: Cached at startup**
```bash
# When zitadel.service starts, copy its public key
curl https://zitadel:8080/.well-known/openid-configuration | jq '.jwks_uri'
# → https://zitadel:8080/oauth/v2/keys

# Cache it in /skogai/.public-keys/zitadel-keys.json
# Services load it once and use it for verification
```

**Option B: Fetched on-demand (with caching)**
```go
// LiteLLM receives token with kid="02"
// First time: fetch from https://zitadel:8080/oauth/v2/keys and cache
// Next time: use cache (unless cache expires)
```

### How quadlet-health Checks This

Future enhancement:

```bash
# Check that tokens are verifiable
# (useful when keys rotate or identity server is down)

bin/quadlet-health  # Will include a "tokens:" check
# → Fetches public keys from identity server
# → Tries to verify a test token
# → Reports if verification fails
```

---

## Read Next

→ [`03-containers.md`](03-containers.md) — Spin up a local Zitadel server in a quadlet, sign in, get your first token.

