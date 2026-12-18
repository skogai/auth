> **Not verified, partly wrong.** Written without checking nextgen's source: the `zitadel agent`/`user` commands,
> `ZITADEL_*` settings, `on_behalf_of` claims and Go middleware here do not exist. Use [examples/README.md](examples/README.md) instead.

# Roadmap — From Learning to Integration

This doc shows the path from understanding identity systems to integrating them into your stack.

---

## Phase 1: Learning ✓ (Complete)

**Goal:** Understand cryptographic identity, tokens, scopes, delegation.

### Documents

- ✓ `docs/00-intro.md` — Why this matters, big picture overview
- ✓ `docs/01-concepts.md` — Tokens, scopes, delegation, the three layers
- ✓ `docs/02-token-anatomy.md` — Inside a JWT, what services check
- ✓ `docs/03-containers.md` — Local Zitadel setup in a quadlet
- ✓ `docs/04-integration-example.md` — Go middleware, service integration

### Reading Path

1. Start: `docs/00-intro.md` (5 min)
2. Deep dive: `docs/01-concepts.md` (20 min)
3. Practical: `docs/02-token-anatomy.md` (10 min)
4. Hands-on: `docs/03-containers.md` (30 min setup + testing)
5. Integration: `docs/04-integration-example.md` (20 min + testing)

**Time investment:** ~90 minutes reading + setup + testing

**Outcome:** You can explain tokens, scopes, delegation; understand why each part matters; set up local Zitadel; wire a service to validate tokens.

---

## Phase 2: Local Playground 🏗️ (In Progress)

**Goal:** End-to-end working setup on your machine. Claude signs in → gets token → queries a service → audit trail appears.

### Tasks

- [ ] **Create a minimal service** (Go HTTP server with token validation)
  - Use middleware from `examples/zitadel-middleware.go`
  - Expose `/health` (no token), `/models` (requires `litellm:query`), `/models/delete` (requires `litellm:models:delete`)
  - Log events to stdout/JSON file

- [ ] **Write test script** (`examples/test-tokens.sh`)
  - Sign in as Claude
  - Get token
  - Test valid, invalid, expired, insufficient-scope requests
  - Verify audit trail

- [ ] **Document full flow** (`docs/05-playground.md`)
  - How to start Zitadel + test service locally
  - How to sign in
  - How to run tests
  - How to inspect audit log

### Success Criteria

- [ ] Run one shell script: `./setup-local-playground.sh`
- [ ] After 2 minutes: Zitadel + test service are running
- [ ] Sign in as Claude: `zitadel login --server http://localhost:8080`
- [ ] Query service with token: `curl -H "Authorization: Bearer ..." http://localhost:8080/models`
- [ ] Query fails without token or with insufficient scopes
- [ ] Audit log shows who accessed what, when, with what scopes

---

## Phase 3: Real Service Integration 📋 (Planned)

**Goal:** Integrate identity with your actual services (Termix, LiteLLM, MCPHub, etc.).

### Pick One Service First

Recommendation: **LiteLLM** (smallest change, isolated, good for first integration)

### Integration Steps (Per Service)

1. **Add dependency:** Zitadel Go client + middleware
2. **Patch entry point:** Wire middleware into HTTP server
3. **Guard endpoints:** Add scope checks to key routes
4. **Logging:** Add actor/delegation fields to events
5. **Configuration:** Add Zitadel URL, audience to config
6. **Testing:** Unit tests + integration tests
7. **Documentation:** Update service README

### Candidate Services (In Order)

| Service | Priority | Effort | Why |
| --- | --- | --- | --- |
| **LiteLLM** | 1 | Low | Isolated, FastAPI, good learning |
| **Termix** | 2 | Low | Existing API, natural fit |
| **MCPHub** | 3 | Medium | More complex, more audit impact |
| **Ollama** | 4 | Medium | Older codebase, more refactor |
| **Forgejo** | 5 | High | Larger surface, SSH access |

### For Each Service

Create a tracking issue/PR:
- [ ] Add Zitadel client dependency
- [ ] Wire middleware into server
- [ ] Guard protected endpoints
- [ ] Add event logging with delegation
- [ ] Write integration tests
- [ ] Document changes in README
- [ ] Test with Claude signing in and accessing service

---

## Phase 4: Operations & Audit 📋 (Planned)

**Goal:** Operational health, audit queries, incident response.

### Tasks

- [ ] **Audit log structure** — Define event schema (service, actor, action, timestamp, delegation, result, etc.)
- [ ] **Event storage** — Where do logs live? (file, database, centralized?)
- [ ] **Forensics queries** — Common questions: "Who accessed X?" "What did Claude do?" "Was scope exceeded?"
- [ ] **quadlet-health checks** — Can health checker verify token validity, key rotation?
- [ ] **Operational runbooks**
  - How to rotate agent credentials
  - How to revoke a token/agent
  - How to audit an incident
  - How to update scopes
- [ ] **Monitoring & alerts** — Track failed auth attempts, scope violations, etc.

---

## Phase 5: Federation & Delegation 📋 (Future)

**Goal:** Agents can delegate to other agents; full delegation chains; long-term planning.

### Ideas

- Agents can issue tokens on your behalf (with constraints)
- Multiple identity servers (local + Zitadel Cloud)
- Delegation chains: Emil → Claude → LLM-Agent-1 → LLM-Agent-2
- Cross-service delegation (Termix → LiteLLM on behalf of Emil)

This is exploratory; focus on phases 1-4 first.

---

## Integration Into Your Stack

Once a service is integrated:

1. **Add to quadlet repo**
   - Move service files from playground to `~/.config/containers/systemd/`
   - Follow networking guide (bridge to `skognet-cloudflare` if public, etc.)
   - Add to `quadlet-health` checks

2. **Wire into existing infrastructure**
   - Update tunnel rules (if service is public)
   - Update DNS records (if needed)
   - Add Zitadel URL to service config (via `fnox`)

3. **Test with real agents**
   - Sign in as Claude
   - Query service
   - Verify audit trail
   - Verify scope enforcement

4. **Document integration**
   - Update service README
   - Add to onboarding guide

---

## Milestones

### Milestone 1: "Claude Can Sign In" ✓ (Done)
- Read concepts
- Set up local Zitadel
- Get a token

### Milestone 2: "A Service Trusts Tokens" 🏗️ (Phase 2)
- Use middleware to validate tokens
- Enforce scopes
- Log access

### Milestone 3: "Real Service Integration" 📋 (Phase 3)
- Wire one real service (LiteLLM)
- Test end-to-end
- Audit trail works

### Milestone 4: "Full Fleet" 📋 (Phase 3-4)
- All services trust identity server
- Forensics queries answer questions
- Operational procedures in place

### Milestone 5: "Hardened & Monitored" 📋 (Phase 4-5)
- Key rotation automated
- Incident response workflows
- Delegation chains possible

---

## Questions to Answer Next

1. **Event storage:** Where should audit logs live?
   - In-database (Postgres)?
   - File-based (JSON lines in `/skogai/logs/`)?
   - Sent to centralized system (ELK, Datadog)?

2. **Service priority:** Which service should be first to integrate?
   - LiteLLM (simple, good learning)?
   - Termix (more critical)?
   - MCPHub (affects agents more)?

3. **Key distribution:** How do services get Zitadel's public keys?
   - Cached at startup?
   - Shared in `/skogai/.public-keys/`?
   - Fetched on-demand?

4. **Credential storage:** Where do agent secrets live?
   - In fnox (encrypted at rest)?
   - In systemd secrets (if available)?
   - In-container environment?

5. **Federation:** Should this be ready to integrate with Zitadel Cloud later?
   - Yes (design for it now)?
   - No (local-only for now)?

---

## Resources

- **Learning:** `docs/` (everything above)
- **Code:** `examples/` (middleware, test scripts, service examples)
- **Reference:** `nextgen/` (Zitadel architecture, storage layer, API spec)
- **Your stack:**
  - `~/.config/containers/systemd/SKOGAI.md` — Quadlet patterns
  - `~/.config/containers/systemd/docs/networking.md` — Bridging, tunnels
  - `~/.claude/memory/skogfences.md` — Structural security philosophy

---

## Who Does What

| Role | Responsibility |
| --- | --- |
| **You (Emil)** | Architecture decisions, approval, real integration testing |
| **Claude (AI agent)** | Research, documentation, code examples, testing automation |
| **This workspace** | Learning guide, reference implementation, decision docs |

---

## Success Criteria (End State)

You can answer these questions:

- [ ] "What is a JWT and why is it secure?"
- [ ] "How do scopes prevent Claude from doing things it shouldn't?"
- [ ] "If Claude accessed Termix, can I see proof that I authorized it?"
- [ ] "What happens if a token leaks?"
- [ ] "Can I add a new service to the identity system in < 1 hour?"
- [ ] "If something goes wrong, can I audit what happened?"

---

## Timeline Estimate

- **Phase 1 (Learning):** You are here. ~90 minutes total.
- **Phase 2 (Playground):** 1-2 weeks (part-time).
- **Phase 3 (First integration):** 1-2 weeks (pick LiteLLM as first service).
- **Phase 3 (Full fleet):** 2-4 weeks (do other services).
- **Phase 4 (Ops):** 1-2 weeks (runbooks, monitoring).
- **Phase 5 (Federation):** TBD (future exploration).

**Total to full integration:** ~2-3 months (part-time).

