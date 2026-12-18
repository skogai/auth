// Hello is a hello-world app whose users, human or agent, are known by Zitadel.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const cookieName = "__Host-hello"

//go:embed page.html
var pageSource string
var page = template.Must(template.New("page").Parse(pageSource))

type right struct{ Name, Label string }

var rights = []right{
	{"greeting.read", "Read the greeting"},
	{"greeting.write", "Change the greeting"},
	{"visits.read", "See who has been here"},
}

type visit struct {
	Time                     time.Time
	Who, Via, Action, Result string
}

type app struct {
	zitadel  *zitadel
	policy   map[string][]string
	mu       sync.Mutex
	greeting string
	visits   []visit
}

type view struct {
	// Edge is a header Cloudflare sets. It is shown, never used to decide anything.
	Edge, User, Via, Greeting, Notice string
	Can                               map[string]bool
	Rights                            []right
	Visits                            []visit
}

func (a *app) record(who, via, action, result string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := visit{time.Now().UTC(), who, via, action, result}
	log.Printf("who=%s via=%s action=%s result=%s", v.Who, v.Via, v.Action, v.Result)
	a.visits = append([]visit{v}, a.visits[:min(len(a.visits), 19)]...)
}

func credential(r *http.Request) (http.Header, string) {
	if bearer := r.Header.Get("Authorization"); bearer != "" {
		return http.Header{"Authorization": {bearer}}, "agent token"
	}
	if c, err := r.Cookie(cookieName); err == nil {
		return http.Header{"Cookie": {"__Host-zitadel_session=" + c.Value}}, "browser sign-in"
	}
	return nil, ""
}

func (a *app) render(w http.ResponseWriter, status int, v view) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	w.WriteHeader(status)
	if err := page.Execute(w, v); err != nil {
		log.Print(err)
	}
}

// guard names the caller and checks one right; action "" only needs a known caller.
func (a *app) guard(w http.ResponseWriter, r *http.Request, action string) (view, bool) {
	v := view{Edge: r.Header.Get("Cf-Access-Authenticated-User-Email"), Rights: rights, Can: map[string]bool{}}
	cred, via := credential(r)
	if cred == nil {
		a.render(w, http.StatusOK, v)
		return v, false
	}
	user, err := a.zitadel.me(r.Context(), cred)
	if errors.Is(err, errRejected) {
		a.record("unknown", via, action, "refused")
		v.Notice = "Zitadel does not recognise that sign-in. Please sign in again."
		a.render(w, http.StatusUnauthorized, v)
		return v, false
	}
	if err != nil {
		log.Print(err)
		v.Notice = "Zitadel is not answering, so nobody is let in."
		a.render(w, http.StatusServiceUnavailable, v)
		return v, false
	}
	v.User, v.Via = user, via
	for _, name := range a.policy[user] {
		v.Can[name] = true
	}
	if action != "" && !slices.Contains(a.policy[user], action) {
		a.record(user, via, action, "denied")
		v.Notice = "Zitadel knows you, but this app does not let you do that (" + action + ")."
		a.show(w, http.StatusForbidden, v)
		return v, false
	}
	return v, true
}

func (a *app) show(w http.ResponseWriter, status int, v view) {
	a.mu.Lock()
	if v.Can["greeting.read"] {
		v.Greeting = a.greeting
	}
	if v.Can["visits.read"] {
		v.Visits = slices.Clone(a.visits)
	}
	a.mu.Unlock()
	a.render(w, status, v)
}

func (a *app) home(w http.ResponseWriter, r *http.Request) {
	if v, ok := a.guard(w, r, ""); ok {
		a.record(v.User, v.Via, "page.open", "ok")
		a.show(w, http.StatusOK, v)
	}
}

func (a *app) write(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	v, ok := a.guard(w, r, "greeting.write")
	if !ok {
		return
	}
	text := []rune(strings.TrimSpace(r.FormValue("greeting")))
	if len(text) == 0 || len(text) > 100 {
		v.Notice = "Write a greeting of 1 to 100 characters."
		a.show(w, http.StatusBadRequest, v)
		return
	}
	a.mu.Lock()
	a.greeting = string(text)
	a.mu.Unlock()
	a.record(v.User, v.Via, "greeting.write", "ok")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func setCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: age,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func (a *app) signIn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	session, err := a.zitadel.signIn(r.Context(), strings.TrimSpace(r.FormValue("email")), r.FormValue("password"))
	if err != nil {
		log.Print(err)
		v, status := view{Notice: "Zitadel is not answering. Try again soon."}, http.StatusServiceUnavailable
		if errors.Is(err, errRejected) {
			a.record("unknown", "browser sign-in", "sign-in", "refused")
			v.Notice, status = "Wrong email or password.", http.StatusUnauthorized
		}
		v.Edge = r.Header.Get("Cf-Access-Authenticated-User-Email")
		a.render(w, status, v)
		return
	}
	setCookie(w, session, 86400)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *app) signOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		session := http.Header{"Cookie": {"__Host-zitadel_session=" + c.Value}}
		if err := a.zitadel.signOut(r.Context(), session); err != nil {
			log.Print(err)
		}
	}
	setCookie(w, "", -1)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func main() {
	z, err := newZitadel(os.Getenv("ZITADEL_URL"), os.Getenv("ZITADEL_PUBLIC"))
	if err != nil {
		log.Fatal(err)
	}
	a := &app{zitadel: z, greeting: "Hello, world!"}
	raw, err := os.ReadFile("/policy.json")
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(raw, &a.policy); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.home)
	mux.HandleFunc("POST /greeting", a.write)
	mux.HandleFunc("POST /sign-in", a.signIn)
	mux.HandleFunc("POST /sign-out", a.signOut)
	server := &http.Server{Addr: ":8080", Handler: http.NewCrossOriginProtection().Handler(mux), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
