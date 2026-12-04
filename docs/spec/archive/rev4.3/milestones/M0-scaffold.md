# M0: Scaffold

> Starts only when Michael approves the spec set. Status: waiting.

**Goal:** both repos exist in their final shape with nothing in them yet, and the CI gate already blocks merges.

| Repo | Deliverables |
| --- | --- |
| `bms-bridge-evals` (eval agent) | MIT LICENSE; `contracts/` v0 from this spec set; empty `harness/` Go module with a `go list -deps` guard; tagged `v0.0.1` |
| `bms-bridge` (builder) | MIT LICENSE; Go module; `cmd/bridge`, `cmd/cmms-mock` that start and answer `/healthz`; `docker-compose.yml` with placeholder sims from the evals image; `docs/spec/` (this set minus `contracts/`); `docs/learn/` and `docs/adr/` folders; CODEOWNERS on `.github/workflows/**` and the evals pin |
| GitHub (Michael) | Branch rules on `main` in both repos; the eval workflow is a required check bound to its app |

**Exit gate:** `docker compose up` comes up green on a clean machine; a PR to `bms-bridge` runs the eval workflow at the pinned tag and it reports (zero scenarios is fine); a builder-token push to `bms-bridge-evals` is refused.

**Out:** any bridge logic, any sim logic.

**Design links:** [13-evals.md](../design/13-evals.md) (separation controls), [01-overview.md](../design/01-overview.md) (components).
