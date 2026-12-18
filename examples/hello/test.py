#!/usr/bin/env python3
"""Checks the running hello app; needs `./playground.py up` first."""
import http.client, json, pathlib, sys, urllib.parse

STATE = pathlib.Path(__file__).resolve().parents[1] / ".state"
failures = 0


def send(method, path, form=None, **headers):
    c = http.client.HTTPConnection("127.0.0.1", 9083, timeout=15)
    if form:
        headers["Content-Type"] = "application/x-www-form-urlencoded"
    c.request(method, path, urllib.parse.urlencode(form or {}), headers)
    r = c.getresponse()
    return r.status, r.read().decode(), r.getheader("Set-Cookie") or ""


def check(label, ok):
    global failures
    failures += not ok
    print("ok  " if ok else "FAIL", label)


passwords = json.loads((STATE / "passwords.json").read_text())
bearer = lambda n: {"Authorization": "Bearer " + (STATE / f"{n}.token").read_text()}

s, b, _ = send("GET", "/")
check("stranger sees the sign-in form and no greeting", s == 200 and "Sign in with Zitadel" in b and "Hello, stranger" in b)
s, b, c = send("POST", "/sign-in", {"email": "skogix@agents.localhost", "password": "wrong"})
check("wrong password is refused without a session", s == 401 and not c)
s, _, c = send("POST", "/sign-in", {"email": "skogix@agents.localhost", "password": passwords["skogix"]})
check("skogix signs in", s == 303 and "HttpOnly" in c and "Secure" in c)
me = {"Cookie": c.split(";")[0]}
s, _, _ = send("POST", "/greeting", {"greeting": "<b>Hi</b>"}, **me)
check("skogix changes the greeting", s == 303)
s, b, _ = send("GET", "/", **bearer("claude"))
check("claude reads it, escaped, and sees no visits", s == 200 and "&lt;b&gt;Hi" in b and "user_claude" in b and "Who has been" not in b)
s, b, _ = send("POST", "/greeting", {"greeting": "claude was here"}, **bearer("claude"))
check("claude may not change it", s == 403)
s, b, _ = send("GET", "/", **bearer("dot"))
check("dot is known but sees no greeting", s == 200 and "user_dot" in b and "&lt;b&gt;Hi" not in b)
s, _, _ = send("GET", "/", Authorization="Bearer zpat_made_up")
check("an invented token is refused", s == 401)
s, _, _ = send("POST", "/greeting", {"greeting": "x"}, **me, **{"Sec-Fetch-Site": "cross-site"})
check("another website cannot act for skogix", s == 403)
send("POST", "/greeting", {"greeting": "Hello, world!"}, **me)
s, b, _ = send("GET", "/", **me)
check("skogix sees claude's denied attempt", "user_claude" in b and "denied" in b)
send("POST", "/sign-out", **me)
s, _, _ = send("GET", "/", **me)
check("the old session is dead after sign-out", s == 401)
sys.exit(bool(failures))
