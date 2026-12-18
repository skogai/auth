// Demo is a web page for calling the gateway as one of the playground's agents.
package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

//go:embed index.html
var page []byte

var client = &http.Client{Timeout: 10 * time.Second}

func saved(agent string) (string, error) {
	raw, err := os.ReadFile("/tokens/" + agent + ".token")
	return strings.TrimSpace(string(raw)), err
}

func tokenFor(who, pasted string) (string, error) {
	switch who {
	case "claude", "dot":
		return saved(who)
	case "pasted":
		return strings.TrimSpace(pasted), nil
	case "forged":
		claude, err := saved("claude")
		if err != nil {
			return "", err
		}
		dot, err := saved("dot")
		if err != nil {
			return "", err
		}
		return claude[:strings.LastIndex(claude, "_")] + dot[strings.LastIndex(dot, "_"):], nil
	}
	return "", nil
}

func try(w http.ResponseWriter, r *http.Request) {
	var in struct{ Who, Action, Token string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	token, err := tokenFor(in.Who, in.Token)
	if err != nil {
		log.Print(err)
		http.Error(w, "agent token unavailable", http.StatusInternalServerError)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
		os.Getenv("GATEWAY_URL")+"/actions/"+url.PathEscape(in.Action), nil)
	if err != nil {
		http.Error(w, "bad action", http.StatusBadRequest)
		return
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		log.Print(err)
		http.Error(w, "gateway unavailable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("POST /try", try)
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
