package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"your-module/middleware"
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

	log.Printf("Test service listening on :4000")
	log.Fatal(http.ListenAndServe(":4000", mux))
}

func handleListModels(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetClaimsFromContext(r)

	// Log the access
	logAccess(claims, "models.list", "success")

	// Return models
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"models": []string{"model-1", "model-2", "model-3"},
	})
}

func handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetClaimsFromContext(r)

	logAccess(claims, "models.delete", "success")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Model deleted",
	})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
	})
}

func logAccess(claims *middleware.TokenClaims, action string, result string) {
	event := map[string]interface{}{
		"timestamp":       time.Now().Format(time.RFC3339),
		"event_type":      "api.access",
		"action":          action,
		"actor":           claims.Subject,
		"name":            claims.Name,
		"on_behalf_of":    claims.OnBehalfOf,
		"granted_by":      claims.GrantedBy,
		"granted_at":      time.Unix(claims.GrantedAt, 0).Format(time.RFC3339),
		"scopes_in_token": claims.Scopes,
		"result":          result,
	}

	eventJSON, _ := json.Marshal(event)
	fmt.Println(string(eventJSON))
}
