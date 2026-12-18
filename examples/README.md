# Agent identity playground

Runs nextgen Zitadel and a small gateway that only trusts agents Zitadel can name.

- https://hello-lab.skogai.se: hello world with a Zitadel sign-in; rights in `hello/policy.json`, checks in `hello/test.py`
- https://agents-lab.skogai.se: call the gateway as each agent
- https://zitadel-lab.skogai.se: the Zitadel console; `console/` sends the bare address there

All three go through tunnel `skognet-cloudflare`, behind the Access policy `skogai`.
On the machine itself: Zitadel `127.0.0.1:9080`, gateway `:9081`, demo page `:9082`, hello `:9083`, console front `:9084`.
Checked against nextgen `24e1b4036`.

```sh
./playground.py up      # build, start, sign the agents in, save their tokens
./playground.py demo    # seven checks; exits 1 if one fails
./playground.py events  # Zitadel's own record of agent tokens
./playground.py audit   # the gateway's record of who did what
./playground.py down    # stop, keep data
./playground.py reset   # delete data, passwords and tokens
```

Needs `podman`, `go`, the podman network `skognet-cloudflare` and the image `ghcr.io/zitadel/nextgen:local-dev`
(or set `NEXTGEN_IMAGE`). Run as one user; `.state/` is gitignored and holds secrets.

## How it works

1. `claude` and `dot` are ordinary user accounts in Zitadel's platform project.
2. Each signs in and creates a personal access token (`zpat_...`) with only `user.read`.
3. The gateway sends the token to `GET /api/v1/platform/users/me`. Zitadel answers who it is.
4. `gateway/policy.json` says what that user may do. Rebuild with `up` after editing it.

## Limits

- nextgen has no machine identity yet (ADR 095 section 8). Agents are users, so events
  say `actor_type: human`, and nothing records "on behalf of".
- Zitadel's scopes cover its own API. Rights such as `models.list` live in the gateway.
- A service that receives a token can use it as that agent until it expires, so
  keep the scope at `user.read`.
- The tokens are opaque, not JWTs: there is nothing to decode, and revoking one works at once.
