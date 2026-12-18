> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](../examples/README.md) instead.

# Integration Example — Wire a Service to Trust Tokens

This is the big integration: a real service (LiteLLM, Termix, MCPHub, etc.) validates Zitadel tokens before answering requests.

We'll show:
1. Generic middleware (Go) that any service can use
2. How to wire it into a real service
3. How to test it end-to-end

---

## High-Level: What Happens

```
Claude (with ~/.zitadel/session)
  ↓
  $ curl -H "Authorization: Bearer $TOKEN" http://localhost:4000/models
  ↓
LiteLLM Service
  ✓ Receives request
  ✓ Extracts token from Authorization header
  ✓ Validates signature with Zitadel's public key
  ✓ Checks expiration
  ✓ Checks "litellm:query" in scopes
  ✓ Logs event: { actor: "claude@agents.local", action: "models.list", ... }
  ✓ Processes request
  ✓ Returns 200 with results
```

---

## Part 1: Generic Token Validation Middleware

### **Go Implementation**

Here's a reusable middleware. Any Go service can drop this in.

**File: `examples/zitadel-middleware.go`**

```go
package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TokenClaims represents the JWT claims Zitadel issues
type TokenClaims struct {
	Subject    string   `json:"sub"`     // e.g., "claude@agents.local"
	Name       string   `json:"name"`    // e.g., "Claude"
	Issuer     string   `json:"iss"`     // e.g., "http://localhost:8080"
	Audience   []string `json:"aud"`     // e.g., ["api.skogai.se"]
	Scopes     []string `json:"scopes"`  // e.g., ["litellm:query"]
	IssuedAt   int64    `json:"iat"`
	ExpiresAt  int64    `json:"exp"`
	ActorID    string   `json:"actor"`          // delegation: who is acting
	OnBehalfOf string   `json:"on_behalf_of"`  // delegation: who it's for
	GrantedBy  string   `json:"granted_by"`    // delegation: who authorized it
	GrantedAt  int64    `json:"granted_at"`    // delegation: when
	jwt.RegisteredClaims
}

// ZitadelValidator handles token validation
type ZitadelValidator struct {
	issuer            string            // e.g., "http://localhost:8080"
	expectedAudience  string            // e.g., "api.skogai.se"
	publicKeysURL     string            // e.g., "http://localhost:8080/oauth/v2/keys"
	publicKeys        map[string][]byte // cached public keys
	keysCacheDuration time.Duration
	lastKeysFetch     time.Time
}

// NewZitadelValidator creates a new validator
func NewZitadelValidator(issuer, expectedAudience, publicKeysURL string) *ZitadelValidator {
	return &ZitadelValidator{
		issuer:            issuer,
		expectedAudience:  expectedAudience,
		publicKeysURL:     publicKeysURL,
		publicKeys:        make(map[string][]byte),
		keysCacheDuration: 1 * time.Hour,
	}
}

// ValidateToken checks if the token is valid
func (z *ZitadelValidator) ValidateToken(tokenString string) (*TokenClaims, error) {
	// Parse the token without verification first (to get the kid)
	token, _, err := new(jwt.Parser).ParseUnverified(tokenString, &TokenClaims{})
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	claims := token.Claims.(*TokenClaims)

	// 1. Check expiration
	if time.Now().Unix() > claims.ExpiresAt {
		return nil, fmt.Errorf("token expired at %v", time.Unix(claims.ExpiresAt, 0))
	}

	// 2. Check issuer
	if claims.Issuer != z.issuer {
		return nil, fmt.Errorf("invalid issuer: got %s, expected %s", claims.Issuer, z.issuer)
	}

	// 3. Check audience (may be array or string)
	audienceValid := false
	for _, aud := range claims.Audience {
		if aud == z.expectedAudience || aud == "*" {
			audienceValid = true
			break
		}
	}
	if !audienceValid && len(claims.Audience) > 0 {
		return nil, fmt.Errorf("invalid audience: got %v, expected %s", claims.Audience, z.expectedAudience)
	}

	// 4. Get the public key (fetch if needed)
	if time.Since(z.lastKeysFetch) > z.keysCacheDuration {
		if err := z.fetchPublicKeys(); err != nil {
			return nil, fmt.Errorf("failed to fetch public keys: %w", err)
		}
	}

	// 5. Get the key ID from the token header
	kid, ok := token.Header["kid"].(string)
	if !ok {
		return nil, fmt.Errorf("token header missing kid (key ID)")
	}

	publicKey, ok := z.publicKeys[kid]
	if !ok {
		return nil, fmt.Errorf("public key not found for kid: %s", kid)
	}

	// 6. Verify the signature
	pubKey, err := jwt.ParseRSAPublicKeyFromPEM(publicKey)
	if err != nil {
		return nil, fmt.Errorf("failed to parse public key: %w", err)
	}

	token, err = jwt.ParseWithClaims(tokenString, &TokenClaims{}, func(token *jwt.Token) (interface{}, error) {
		return pubKey, nil
	})
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("invalid token signature: %w", err)
	}

	return token.Claims.(*TokenClaims), nil
}

// fetchPublicKeys retrieves public keys from Zitadel
func (z *ZitadelValidator) fetchPublicKeys() error {
	resp, err := http.Get(z.publicKeysURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	// Parse JWKS response
	var jwks struct {
		Keys []struct {
			Kid string `json:"kid"`
			Key string `json:"key"`
			Pem string `json:"pem"`
		} `json:"keys"`
	}

	if err := json.Unmarshal(body, &jwks); err != nil {
		return err
	}

	for _, key := range jwks.Keys {
		// Store both "pem" and "key" formats
		pem := key.Pem
		if pem == "" {
			pem = key.Key
		}
		if pem != "" {
			z.publicKeys[key.Kid] = []byte(pem)
		}
	}

	z.lastKeysFetch = time.Now()
	return nil
}

// HasScope checks if the token has a specific scope
func (claims *TokenClaims) HasScope(requiredScope string) bool {
	for _, scope := range claims.Scopes {
		// Exact match
		if scope == requiredScope {
			return true
		}
		// Wildcard match: "litellm:*" covers "litellm:query"
		if strings.HasSuffix(scope, ":*") {
			prefix := scope[:len(scope)-2]
			if strings.HasPrefix(requiredScope, prefix+":") || requiredScope == prefix {
				return true
			}
		}
	}
	return false
}

// Middleware returns an HTTP middleware function
func (z *ZitadelValidator) Middleware(requiredScope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 1. Extract token from Authorization header
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, "missing authorization header", http.StatusUnauthorized)
				return
			}

			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" {
				http.Error(w, "invalid authorization header format", http.StatusUnauthorized)
				return
			}

			tokenString := parts[1]

			// 2. Validate the token
			claims, err := z.ValidateToken(tokenString)
			if err != nil {
				http.Error(w, fmt.Sprintf("invalid token: %v", err), http.StatusUnauthorized)
				return
			}

			// 3. Check scope
			if requiredScope != "" && !claims.HasScope(requiredScope) {
				http.Error(w, fmt.Sprintf("token lacks required scope: %s", requiredScope), http.StatusForbidden)
				return
			}

			// 4. Add claims to context
			ctx := context.WithValue(r.Context(), "zitadel_claims", claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetClaimsFromContext retrieves the token claims from request context
func GetClaimsFromContext(r *http.Request) *TokenClaims {
	claims, ok := r.Context().Value("zitadel_claims").(*TokenClaims)
	if !ok {
		return nil
	}
	return claims
}
```

### **How to Use This**

```go
import (
	"net/http"
	"your-service/middleware"
)

func main() {
	// Create validator
	validator := middleware.NewZitadelValidator(
		"http://localhost:8080",           // Zitadel issuer
		"api.skogai.se",                   // Expected audience
		"http://localhost:8080/oauth/v2/keys",  // Public keys endpoint
	)

	// Create a handler
	mux := http.NewServeMux()

	// Protected endpoint: requires "litellm:query" scope
	mux.Handle("/api/models", 
		validator.Middleware("litellm:query")(
			http.HandlerFunc(handleListModels),
		),
	)

	// Protected endpoint: requires "litellm:models:delete" scope
	mux.Handle("/api/models/delete",
		validator.Middleware("litellm:models:delete")(
			http.HandlerFunc(handleDeleteModel),
		),
	)

	// Public endpoint: no token required
	mux.HandleFunc("/health", handleHealth)

	http.ListenAndServe(":4000", mux)
}

func handleListModels(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetClaimsFromContext(r)
	
	// Log the access
	log.Printf("API access: actor=%s, action=models.list\n", claims.Subject)
	
	// Return models
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"models": ["model-1", "model-2"]}`))
}

func handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetClaimsFromContext(r)
	
	log.Printf("API access: actor=%s, action=models.delete\n", claims.Subject)
	
	// Delete model...
	w.WriteHeader(http.StatusOK)
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status": "ok"}`))
}
```

---

## Part 2: Testing End-to-End

### **Setup**

Before running tests, you should have:
1. ✓ Zitadel running (from `03-containers.md`)
2. ✓ Claude signed in (token in `~/.zitadel/session`)
3. ✓ Scopes granted to Claude (via `zitadel agent grant`)

### **Test 1: Get the Token**

```bash
TOKEN=$(cat ~/.zitadel/session)
echo "Token: $TOKEN"
```

### **Test 2: Inspect the Token**

```bash
PAYLOAD=$(echo "$TOKEN" | cut -d. -f2)
echo "$PAYLOAD=" | base64 -d | jq '.scopes'

# Output:
# ["litellm:query"]
```

### **Test 3: Call a Protected Endpoint**

```bash
# This should work (Claude has litellm:query scope)
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:4000/api/models

# Output:
# {"models": ["model-1", "model-2"]}
```

### **Test 4: Call an Endpoint Claude Doesn't Have Access To**

```bash
# This should fail (Claude doesn't have litellm:models:delete scope)
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:4000/api/models/delete

# Output:
# token lacks required scope: litellm:models:delete
```

### **Test 5: Call Without a Token**

```bash
# This should fail
curl http://localhost:4000/api/models

# Output:
# missing authorization header
```

### **Test 6: Call With an Expired Token**

```bash
# Wait for token to expire (or use a manually-expired JWT)
sleep 86400  # or less, depending on token TTL

curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:4000/api/models

# Output:
# token expired at ...
```

---

## Part 3: Integration with Real Services

### **LiteLLM Example**

If you're integrating with LiteLLM:

1. **Patch LiteLLM's FastAPI app** to use the middleware

```python
# In litellm/main.py or similar
from fastapi import Request, HTTPException
from fastapi.security import HTTPBearer

security = HTTPBearer()

@app.middleware("http")
async def validate_token(request: Request, call_next):
    if request.url.path in ["/health", "/docs"]:
        return await call_next(request)
    
    # Validate token
    token = None
    if "authorization" in request.headers:
        auth_header = request.headers["authorization"]
        if auth_header.startswith("Bearer "):
            token = auth_header[7:]
    
    if not token:
        raise HTTPException(status_code=401, detail="missing token")
    
    # Call the Go validator (over HTTP or compiled as a library)
    # For now, assume you have a validate_token function
    claims = validate_zitadel_token(token)
    
    request.state.claims = claims
    
    return await call_next(request)
```

2. **Guard specific endpoints**

```python
@app.post("/v1/completions")
async def create_completion(request: Request, body: CompletionRequest):
    if not request.state.claims.has_scope("litellm:query"):
        raise HTTPException(status_code=403, detail="insufficient scopes")
    
    # Process request
    ...
```

### **Termix Example**

If you're integrating with Termix:

1. **Add middleware to Termix's HTTP server**

```go
// In termix server code
router.Use(validator.Middleware("termix:exec"))  // global middleware

// Or per-route
router.POST("/exec", validator.Middleware("termix:exec:*")(handleExec))
```

2. **Log with delegation info**

```go
func handleExec(w http.ResponseWriter, r *http.Request) {
    claims := middleware.GetClaimsFromContext(r)
    
    // Log includes delegation chain if present
    log.Printf("exec: actor=%s, on_behalf_of=%s, host=%s",
        claims.Subject,
        claims.OnBehalfOf,
        getHostFromRequest(r),
    )
    
    // Process exec...
}
```

---

## Part 4: Logging and Audit

### **Event Structure**

Each service should log events like:

```json
{
  "timestamp": "2026-12-18T14:32:00Z",
  "event_type": "api.access",
  "service": "litellm",
  "action": "models.query",
  "actor": "claude@agents.local",
  "on_behalf_of": "emil@skogai.se",
  "granted_by": "emil@skogai.se",
  "granted_at": "2026-12-18T00:00:00Z",
  "scopes_in_token": ["litellm:query"],
  "scopes_used": ["litellm:query"],
  "result": "success",
  "request_id": "uuid-here"
}
```

### **Logging Implementation**

```go
func logAccess(claims *TokenClaims, action string, result string) {
	event := map[string]any{
		"timestamp":      time.Now().Format(time.RFC3339),
		"event_type":     "api.access",
		"action":         action,
		"actor":          claims.Subject,
		"on_behalf_of":   claims.OnBehalfOf,
		"granted_by":     claims.GrantedBy,
		"granted_at":     time.Unix(claims.GrantedAt, 0).Format(time.RFC3339),
		"scopes_in_token": claims.Scopes,
		"result":         result,
	}

	eventJSON, _ := json.Marshal(event)
	log.Println(string(eventJSON))  // or send to ELK, Datadog, etc.
}
```

---

## Checklist: Integrating a Service

- [ ] Add token validation middleware to service
- [ ] Guard endpoints with required scopes
- [ ] Fetch and cache Zitadel's public keys
- [ ] Log access with delegation info
- [ ] Test with valid token
- [ ] Test with invalid token
- [ ] Test with expired token
- [ ] Test with insufficient scopes
- [ ] Test without token
- [ ] Update service documentation
- [ ] Add Zitadel URL and audience to config
- [ ] Store Zitadel public keys in a shared location (`/skogai/.public-keys/`)

---

## Read Next

→ [`05-playground.md`](05-playground.md) — Full end-to-end local setup. Sign in, get token, call a service, see the audit trail.

