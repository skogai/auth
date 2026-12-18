// Gateway is an example service that lets Zitadel decide who is calling.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

var errRejected = errors.New("token rejected by zitadel")

type gateway struct {
	zitadel string
	policy  map[string][]string
	client  *http.Client
	audit   *json.Encoder
}

type auditLine struct {
	Time    time.Time `json:"time"`
	Actor   string    `json:"actor,omitempty"`
	TokenID string    `json:"token_id,omitempty"`
	Action  string    `json:"action"`
	Result  string    `json:"result"`
}

// identify asks Zitadel on every request, so a revoked token stops at once.
func (g *gateway) identify(ctx context.Context, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.zitadel+"/api/v1/platform/users/me", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := g.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return "", errRejected
	default:
		return "", errors.New("zitadel answered " + res.Status)
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		return "", err
	}
	if user.ID == "" {
		return "", errors.New("zitadel answered without a user id")
	}
	return user.ID, nil
}

// tokenID turns zpat_<id>_<secret> into the tkn_<id> that Zitadel's events carry.
func tokenID(token string) string {
	parts := strings.Split(token, "_")
	if len(parts) != 3 || parts[0] != "zpat" {
		return ""
	}
	return "tkn_" + parts[1]
}

func (g *gateway) act(w http.ResponseWriter, r *http.Request) {
	line := auditLine{Time: time.Now().UTC(), Action: r.PathValue("action")}
	finish := func(status int, result string) {
		line.Result = result
		if err := g.audit.Encode(line); err != nil {
			log.Printf("audit write failed: %v", err)
			status, line.Result = http.StatusInternalServerError, "audit_failed"
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(line)
	}

	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(token, "zpat_") {
		finish(http.StatusUnauthorized, "no_token")
		return
	}
	actor, err := g.identify(r.Context(), token)
	if errors.Is(err, errRejected) {
		finish(http.StatusUnauthorized, "token_rejected")
		return
	}
	if err != nil {
		log.Printf("identify: %v", err)
		finish(http.StatusServiceUnavailable, "identity_unavailable")
		return
	}
	line.Actor, line.TokenID = actor, tokenID(token)
	if !slices.Contains(g.policy[actor], line.Action) {
		finish(http.StatusForbidden, "denied")
		return
	}
	finish(http.StatusOK, "allowed")
}

func main() {
	raw, err := os.ReadFile("/policy.json")
	if err != nil {
		log.Fatal(err)
	}
	g := &gateway{
		zitadel: os.Getenv("ZITADEL_URL"),
		client:  &http.Client{Timeout: 5 * time.Second},
		audit:   json.NewEncoder(os.Stdout),
	}
	if err := json.Unmarshal(raw, &g.policy); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /actions/{action}", g.act)
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
