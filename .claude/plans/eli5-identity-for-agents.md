# Plan: Advanced ELI5 — Identity Systems for Agent Fleets

## Context

The goal is to build an **educational workspace** that explains how to design and implement a cryptographic identity system for agents in a home infrastructure setup. This isn't just "run Zitadel locally" — it's understanding the principles, containers, tokens, delegation, and audit that make it work.

The user's existing stack (quadlets, networking guide, skogfences philosophy) is the foundation. We're extending it with identity. The workspace should:
- Explain concepts from first principles
- Show working container examples
- Build toward a testable local deployment
- Document the "why" behind architectural choices

## Recommended Approach

**Progressive documentation structure:**

1. **Concepts (no code yet)**
   - What is identity? (crypto, tokens, signatures)
   - Why agents need identity (audit, delegation, scope)
   - How it differs from traditional auth
   - Your stack's existing security model (skogfences + quadlet rules)

2. **Building blocks (containers, one at a time)**
   - Single Zitadel container + Postgres (simplest case)
   - How tokens flow
   - Local testing setup
   - Integration with existing quadlet patterns

3. **Agent lifecycle (the practical tour)**
   - Agent sign-up (create principals for claude@agents, etc.)
   - Token issuance (JWT structure, what's in it)
   - Delegation grant (how to authorize "Claude acting for Emil")
   - Scope definition (what can each agent do)
   - Token validation (how services check tokens)

4. **Integration examples (wire a service to trust tokens)**
   - Termix learns to validate Zitadel tokens
   - LiteLLM checks scopes before exposing endpoints
   - Event logging (who accessed what, on whose behalf)

5. **Local playground (testable end-to-end)**
   - Minimal quadlet setup (zitadel.container, zitadel-postgres.container, example-service.container)
   - Simple curl tests
   - Inspection tools

## Critical Files to Create

- `docs/01-concepts.md` — What identity means in your stack
- `docs/02-token-anatomy.md` — Inside a JWT, what claims matter
- `docs/03-delegation-chain.md` — How "acting on behalf of" works
- `docs/04-container-setup.md` — Quadlet files for local Zitadel
- `docs/05-agent-lifecycle.md` — From sign-up to token verification
- `examples/zitadel.container` — Minimal container file
- `examples/zitadel-postgres.container` — Its database
- `examples/zitadel.network` — Network definition
- `examples/zitadel.env.example` — Configuration template
- `examples/service-token-validation.go` — How to check tokens (generic Go example)
- `README.md` — Roadmap and quick-start

## Reusable Assets

- Zitadel nextgen repo (submodule at `nextgen/`) — reference for:
  - API contract (`apps/api/api/openapi/`)
  - Token structure (JWT claims in `internal/service/`)
  - Storage/delegation model (`apps/api/internal/storage/`)
  - CLI examples (`apps/cli/skills/zitadel-cli/SKILL.md`)

- Existing stack docs:
  - `docs/networking.md` (quadlet patterns, bridging, restart caps)
  - `SKOGAI.md` (project structure, naming conventions)
  - `skogfences` philosophy (structural security, user/group isolation)

## Verification

Each section is complete when:
1. Concepts documented with clear diagrams / examples
2. Container files tested locally (systemctl start zitadel, health checks pass)
3. At least one integration example has working curl commands
4. A newcomer (you, revisiting) can follow the path without prior context

## Open Questions for User

- **Scope:** Should this cover _only_ local/self-hosted, or also Zitadel Cloud integration?
- **SDKs:** Prioritize any framework SDKs (the tour mentioned Next/React/Nuxt), or focus on HTTP/JWT fundamentals first?
- **Threat model:** What specific agent scenarios concern you most? (1) rogue agents claiming to be others (2) agents exceeding their scope (3) token leakage (4) audit trail gaps?
- **Practical target:** Is the first "win" you want: (a) a local test where `claude` CLI tool signs in and gets a token, (b) a service that validates those tokens, or (c) a full audit log of agent actions?
