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
