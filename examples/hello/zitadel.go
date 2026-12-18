package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var errRejected = errors.New("rejected by zitadel")

type zitadel struct {
	internal string
	public   *url.URL
	client   *http.Client
}

func (z *zitadel) call(ctx context.Context, method, path string, header http.Header, in, out any) (*http.Response, error) {
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, z.internal+path, &body)
	if err != nil {
		return nil, err
	}
	for name, values := range header {
		req.Header[name] = values
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Host = z.public.Host
	req.Header.Set("Origin", z.public.String())
	req.Header.Set("X-Forwarded-Proto", z.public.Scheme)
	res, err := z.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode >= 500:
		return nil, fmt.Errorf("%s %s: %s", method, path, res.Status)
	case res.StatusCode >= 400:
		return nil, fmt.Errorf("%s %s: %s: %w", method, path, res.Status, errRejected)
	}
	if out != nil {
		return res, json.NewDecoder(res.Body).Decode(out)
	}
	return res, nil
}

// me asks Zitadel on every request, so a revoked token or ended session stops at once.
func (z *zitadel) me(ctx context.Context, credential http.Header) (string, error) {
	var user struct {
		ID string `json:"id"`
	}
	if _, err := z.call(ctx, "GET", "/api/v1/platform/users/me", credential, nil, &user); err != nil {
		return "", err
	}
	if user.ID == "" {
		return "", errors.New("zitadel answered without a user id")
	}
	return user.ID, nil
}

func (z *zitadel) signIn(ctx context.Context, email, password string) (string, error) {
	var runtime struct {
		Key string `json:"publishable_key"`
	}
	if _, err := z.call(ctx, "GET", "/console/runtime.json", nil, nil, &runtime); err != nil {
		return "", err
	}
	key := http.Header{"Authorization": {"Bearer " + runtime.Key}}
	var attempt struct {
		ID string `json:"attempt_id"`
	}
	const attempts = "/api/v1/platform/auth_attempts"
	if _, err := z.call(ctx, "POST", attempts, key, struct{}{}, &attempt); err != nil {
		return "", err
	}
	base := attempts + "/" + attempt.ID
	for _, factor := range []struct {
		method string
		proof  map[string]string
	}{
		{"identifier", map[string]string{"login_name": email}},
		{"password", map[string]string{"password": password}},
	} {
		var challenge struct {
			ID string `json:"challenge_id"`
		}
		if _, err := z.call(ctx, "POST", base+"/challenges", key, map[string]string{"method": factor.method}, &challenge); err != nil {
			return "", err
		}
		if _, err := z.call(ctx, "POST", base+"/challenges/"+challenge.ID+"/verify", key, factor.proof, nil); err != nil {
			return "", err
		}
	}
	var handoff struct {
		Token string `json:"handoff_token"`
	}
	if _, err := z.call(ctx, "POST", base+"/handoff", key, nil, &handoff); err != nil {
		return "", err
	}
	res, err := z.call(ctx, "POST", "/api/v1/platform/sessions/exchange", key, map[string]string{"handoff_token": handoff.Token}, nil)
	if err != nil {
		return "", err
	}
	for _, c := range res.Cookies() {
		if strings.HasSuffix(c.Name, "zitadel_session") {
			return c.Value, nil
		}
	}
	return "", errors.New("sign-in returned no session")
}

func (z *zitadel) signOut(ctx context.Context, session http.Header) error {
	var csrf struct {
		Token string `json:"csrf_token"`
	}
	if _, err := z.call(ctx, "GET", "/api/v1/platform/sessions/me/csrf", session, nil, &csrf); err != nil {
		return err
	}
	header := session.Clone()
	header.Set("X-Zitadel-CSRF", csrf.Token)
	_, err := z.call(ctx, "DELETE", "/api/v1/platform/sessions/me", header, nil, nil)
	return err
}

func newZitadel(internal, public string) (*zitadel, error) {
	u, err := url.Parse(public)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("bad ZITADEL_PUBLIC %q", public)
	}
	return &zitadel{internal: internal, public: u, client: &http.Client{Timeout: 10 * time.Second}}, nil
}
