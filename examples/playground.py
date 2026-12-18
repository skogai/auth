#!/usr/bin/env python3
"""Local playground: nextgen Zitadel, agent accounts and a gateway that trusts their tokens."""
import base64, datetime, hashlib, json, os, pathlib, secrets, subprocess, sys, time
import urllib.error, urllib.request

HERE = pathlib.Path(__file__).resolve().parent
STATE = HERE / ".state"
NAME = "auth-playground"
TUNNEL = "skognet-cloudflare"
ZITADEL, GATEWAY = "http://localhost:9080", "http://localhost:9081"
IMAGE = os.environ.get("NEXTGEN_IMAGE", "ghcr.io/zitadel/nextgen:local-dev")
PUBLIC = os.environ.get("PUBLIC_BASE", "https://zitadel-lab.skogai.se")
API = ZITADEL + "/api/v1/platform"
OPERATOR, AGENTS = "skogix", ["claude", "dot"]


def podman(*args, check=True, capture=False):
    return subprocess.run(["podman", *args], check=check, text=True, capture_output=capture)


def call(method, url, body=None, token=None, cookie=None, csrf=None):
    headers = {"Origin": PUBLIC}
    if url.startswith(ZITADEL):
        headers |= {"Host": PUBLIC.split("//")[1], "X-Forwarded-Proto": PUBLIC.split(":")[0]}
    if body is not None:
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = "Bearer " + token
    if cookie:
        headers["Cookie"] = cookie
    if csrf:
        headers["X-Zitadel-CSRF"] = csrf
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(url, data, headers, method=method)
    try:
        res = urllib.request.urlopen(req, timeout=10)
    except urllib.error.HTTPError as err:
        res = err
    raw = res.read()
    try:
        parsed = json.loads(raw) if raw else {}
    except ValueError:
        parsed = {"raw": raw.decode(errors="replace")}
    return res.status, parsed, res.headers


def must(method, url, *args, **kwargs):
    status, body, headers = call(method, url, *args, **kwargs)
    if status >= 400:
        sys.exit(f"{method} {url} answered {status}: {json.dumps(body)}")
    return body, headers


def write_private(path, text):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w") as f:
        f.write(text)


def passwords():
    path = STATE / "passwords.json"
    if not path.exists():
        STATE.mkdir(mode=0o700, exist_ok=True)
        write_private(path, json.dumps({n: secrets.token_urlsafe(24) for n in [OPERATOR, *AGENTS]}))
    return json.loads(path.read_text())


def user_file(name, password):
    ab64 = lambda b: base64.b64encode(b).decode().rstrip("=").replace("+", ".")
    salt, rounds = secrets.token_bytes(16), 210_000
    digest = hashlib.pbkdf2_hmac("sha256", password.encode(), salt, rounds)
    email = f"{name}@agents.localhost"
    path = STATE / f"user-{name}.json"
    path.write_text(json.dumps({
        "header": {"project_id": "proj_platform", "id": f"user_{name}",
                   "schema_url": "https://zitadel.com/schemas/v1/default-human-user.json"},
        "attributes": {"username": email, "email": email,
                       "zitadel.source": "cli", "zitadel.default_user": True},
        "authenticators": {"password": {
            "encoded_hash": f"$pbkdf2-sha256${rounds}${ab64(salt)}${ab64(digest)}",
            "change_required": False}},
    }))
    path.chmod(0o644)
    return path


def session(name):
    runtime, _ = must("GET", ZITADEL + "/console/runtime.json")
    key = runtime["publishable_key"]
    attempt, _ = must("POST", API + "/auth_attempts", {}, token=key)
    base = f"{API}/auth_attempts/{attempt['attempt_id']}"
    for method, proof in (("identifier", {"login_name": f"{name}@agents.localhost"}),
                          ("password", {"password": passwords()[name]})):
        challenge, _ = must("POST", base + "/challenges", {"method": method}, token=key)
        must("POST", f"{base}/challenges/{challenge['challenge_id']}/verify", proof, token=key)
    handoff, _ = must("POST", base + "/handoff", token=key)
    _, headers = must("POST", API + "/sessions/exchange",
                      {"handoff_token": handoff["handoff_token"]}, token=key)
    for value in headers.get_all("Set-Cookie") or []:
        if "zitadel_session=" in value.split(";")[0]:
            return value.split(";")[0]
    sys.exit("sign-in returned no session cookie")


def csrf_write(method, url, cookie, body=None):
    answer, _ = must("GET", API + "/sessions/me/csrf", cookie=cookie)
    return must(method, url, body, cookie=cookie, csrf=answer["csrf_token"])[0]


def issue(name, days=7):
    expires = datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(days=days)
    pat = csrf_write("POST", API + "/users/me/personal_access_tokens", session(name), {
        "name": f"{name} playground", "scopes": ["user.read"],
        "expires_at": expires.strftime("%Y-%m-%dT%H:%M:%SZ")})
    write_private(STATE / f"{name}.token", pat["token"])
    return pat


def revoke(name, token_id):
    csrf_write("DELETE", f"{API}/users/me/personal_access_tokens/{token_id}", session(name))


def up():
    pw = passwords()
    for part in ("gateway", "demo", "hello", "console"):
        subprocess.run(["go", "build", "-o", part, "."], cwd=HERE / part, check=True,
                       env={**os.environ, "CGO_ENABLED": "0"})
        podman("build", "-q", "-t", f"localhost/{NAME}-{part}", str(HERE / part))
    podman("network", "create", "--ignore", NAME)
    mounts, flags = [], []
    for name in [OPERATOR, *AGENTS]:
        mounts += ["-v", f"{user_file(name, pw[name])}:/bootstrap/{name}.json:ro"]
        flags += ["--user-file", f"/bootstrap/{name}.json"]
    podman("run", "-d", "--replace", "--name", f"{NAME}-zitadel", "--network", NAME,
           "--network", TUNNEL,
           "-p", "127.0.0.1:9080:8080", "-v", f"{NAME}-data:/var/lib/zitadel/nextgen-data", *mounts,
           "-e", f"NEXTGEN_SERVER_PUBLIC_BASE={PUBLIC}",
           "-e", "NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=true",
           "-e", f"NEXTGEN_PLATFORM_OPERATORS=user_{OPERATOR}",
           "-e", "NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED=true",
           "-e", "NEXTGEN_CONSOLE_ANALYTICS_ENABLED=false",
           IMAGE, "--migrate", *flags)
    podman("run", "-d", "--replace", "--name", f"{NAME}-gateway", "--network", NAME,
           "-p", "127.0.0.1:9081:8080", "-e", f"ZITADEL_URL=http://{NAME}-zitadel:8080",
           f"localhost/{NAME}-gateway")
    for _ in range(60):
        try:
            if call("GET", ZITADEL + "/readyz")[0] == 200:
                break
        except OSError:
            pass
        time.sleep(0.5)
    else:
        sys.exit(f"Zitadel did not become ready: podman logs {NAME}-zitadel")
    for name in AGENTS:
        print(f"{name}: {issue(name)['id']} saved to {STATE / (name + '.token')}")
    podman("run", "-d", "--replace", "--name", f"{NAME}-demo", "--network", NAME,
           "--network", TUNNEL, "--user", "0:0", "--cap-drop", "all", "--read-only",
           "-p", "127.0.0.1:9082:8080",
           *[a for n in AGENTS for a in ("-v", f"{STATE}/{n}.token:/tokens/{n}.token:ro")],
           "-e", f"GATEWAY_URL=http://{NAME}-gateway:8080", f"localhost/{NAME}-demo")
    podman("run", "-d", "--replace", "--name", f"{NAME}-hello", "--network", NAME,
           "--network", TUNNEL, "--cap-drop", "all", "--read-only", "-p", "127.0.0.1:9083:8080",
           "-e", f"ZITADEL_URL=http://{NAME}-zitadel:8080", "-e", f"ZITADEL_PUBLIC={PUBLIC}",
           f"localhost/{NAME}-hello")
    podman("run", "-d", "--replace", "--name", f"{NAME}-console", "--network", NAME,
           "--network", TUNNEL, "--cap-drop", "all", "--read-only", "-p", "127.0.0.1:9084:8080",
           "-e", f"ZITADEL_URL=http://{NAME}-zitadel:8080", f"localhost/{NAME}-console")
    print(f"hello https://hello-lab.skogai.se  Zitadel {PUBLIC}  demo https://agents-lab.skogai.se")


def act(action, token=None):
    status, body, _ = call("POST", f"{GATEWAY}/actions/{action}", token=token)
    return status, body


def demo():
    failures = 0

    def expect(label, got, status, **fields):
        nonlocal failures
        ok = got[0] == status and all(got[1].get(k) == v for k, v in fields.items())
        failures += not ok
        print(f"{'ok  ' if ok else 'FAIL'} {label}: {got[0]} {json.dumps(got[1])}")

    claude = (STATE / "claude.token").read_text()
    dot = (STATE / "dot.token").read_text()
    claude_id = "tkn_" + claude.split("_")[1]
    expect("claude may list models", act("models.list", claude), 200,
           actor="user_claude", token_id=claude_id)
    expect("claude may not delete models", act("models.delete", claude), 403, actor="user_claude")
    expect("dot is known but has no rights", act("models.list", dot), 403, actor="user_dot")
    expect("no token", act("models.list"), 401, result="no_token")
    forged = "_".join(["zpat", claude.split("_")[1], dot.split("_")[2]])
    expect("dot's secret under claude's token id", act("models.list", forged), 401,
           result="token_rejected")
    extra = issue_temporary("claude")
    expect("a second claude token works", act("models.list", extra["token"]), 200,
           token_id=extra["id"])
    revoke("claude", extra["id"])
    expect("and stops on the call after it is revoked", act("models.list", extra["token"]), 401,
           result="token_rejected")
    sys.exit(1 if failures else 0)


def issue_temporary(name):
    saved = (STATE / f"{name}.token").read_text()
    pat = issue(name, days=1)
    write_private(STATE / f"{name}.token", saved)
    return pat


def events():
    page, _ = must("GET", API + "/events?limit=100", cookie=session(OPERATOR))
    for e in reversed(page["events"]):
        payload = e.get("payload") or {}
        if e.get("delegation_type") == "pat_shared" or payload.get("type") == "personal_access_token":
            token = e["token_id"] if e.get("delegation_type") == "pat_shared" else e.get("entity_id")
            print(e["occurred_at"], e["event_type"], e.get("actor_id"), token,
                  payload.get("operation_id", ""))


def audit():
    podman("logs", f"{NAME}-gateway")


def down():
    podman("rm", "-f", "--ignore", f"{NAME}-console", f"{NAME}-hello", f"{NAME}-demo", f"{NAME}-gateway", f"{NAME}-zitadel")


def reset():
    down()
    podman("volume", "rm", "-f", f"{NAME}-data")
    podman("network", "rm", "-f", NAME)
    for path in STATE.glob("*"):
        path.unlink()


COMMANDS = {f.__name__: f for f in (up, demo, events, audit, down, reset)}
if len(sys.argv) != 2 or sys.argv[1] not in COMMANDS:
    sys.exit(f"usage: {sys.argv[0]} {{{'|'.join(COMMANDS)}}}")
COMMANDS[sys.argv[1]]()
