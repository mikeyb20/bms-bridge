# bms-bridge: rules for agents working here

- Builder-owned repo. `mikeyb20/bms-bridge-evals` is read-only from here: never push to it or open PRs there except issues. If an eval looks wrong, open an issue in the evals repo and stop.
- Never edit `.github/`, `.evals-version`, `scripts/check-evals-pin.sh` or the contracts (they live in the evals repo). Those belong to Michael; a `[gate]` PR he asked for is the only exception.
- One milestone per PR, from `docs/spec/04-build-plan.md`. Read the milestone prompt, its ACs in `02-product.md` and the contracts first; design files only when the prompt names them. Contracts win over prose; on conflict stop and report.
- Read-only toward equipment: no Modbus write FCs (05, 06, 15, 16, 22, 23) anywhere in the binary; no BACnet write services. Never command a life-safety point.
- No fault mode, test flag or `EVAL_*` variable in the bridge. Faults happen outside it.
- Go, stdlib first, no cgo. Libraries sit behind interfaces.
- Every component has a `docs/learn/` page (template in design/12); every real choice has an ADR. A PR that changes a component updates its page.
- Done = evals green at the pinned version. A red eval is a real bug: never retry until green.

## Commands
The account skills write `just <name>`; here each one is `scripts/dev <name>` (no install; needs `go`, `git`, `gh`). `scripts/dev help` lists them, [docs/learn/dev-workflow.md](docs/learn/dev-workflow.md) explains them.

| Skill says | Run | Notes |
|---|---|---|
| `just preflight` | `scripts/dev preflight` | |
| `just build` | `scripts/dev build` | Binaries in `.out/bin` |
| `just test-fast` | `scripts/dev test-fast` | Every unit test, about 6 s |
| `just test` | `scripts/dev test` | gofmt, vet, static build, race detector |
| `just test-slow` | `scripts/dev test-slow` | Demo stack in Docker, simulators only |
| `just verify <ID>` | `scripts/dev verify <ID>` | Name a test after its ID without the dash: `TestW012_…`, `TestAC04…` |
| `just fence-check` | `scripts/dev fence-check` | `.fences/<ID>`: a `size:` line, then one path or narrow glob per line |
| `just ci` | `scripts/dev ci` | `test`, then every guard: fence, simulators only, ratchet, proof, diff coverage |
| `just risk-tier <PR>` | `scripts/dev risk-tier <PR>` | T0 to T3 and why |
| `just merge <PR>` | `scripts/dev merge <PR>` | The only way to merge; `--rebase` for a small batch |
| `just wt-new`, `wt-done`, `wt-prune` | `scripts/dev wt-new <ID>` and so on | Local sessions only |
| `just screen-check` | not yet | Arrives with the console (W-006, M-10) |

## Session protocol
- Tests, the harness and screen checks use simulators or fakes only. Never connect to, scan or write to a real BACnet or Modbus device or a building network.
- Skills live in my claude.ai account; this repo's `.claude/skills/` holds only project-specific ones (none today).
- Start: `scripts/dev preflight`, read `NEXT.md`, work the top Queue item (or the ID I name) with work-run.
- Every item: reproduce first, fence in `.fences/<ID>`, reuse before writing, prove with `scripts/dev verify <ID>`.
- Before fencing, list every route and state that reaches the same failure or feature; each gets a test or a "not verified" line.
- A change a user can see: run `screen-check` with a step for this item, and commit the step. Until it exists, say so under "not verified".
- Don't start a new round while the last one is still waiting for me to try it, unless I say so.
- M: plan in `.claude/plans/<ID>.md`, reviewed by a fresh context. A milestone whose plan follows `docs/spec` needs no second approval from me (D-45); any departure from the spec does. L goes to project-spec; a smaller feature gets a one-page feature spec first.
- Review every code diff before the PR: `/code-review medium` for XS and S, the review skill for M.
- Worktrees only via `scripts/dev wt-new` / `wt-done`. Output only in `.out/`.
- Never without my OK: deploys, data migrations, publishing, dependency or toolchain changes.
- Merge only with `scripts/dev merge <PR>`, never GitHub's Merge button. T0 (docs) and T1 (routine) merge once checks are green; T2 and T3 wait for my `michael-ok` label. Claude never adds or removes that label.
- T2 is anything in `.github/sensitive-paths`, size M, or a waiver in the fence (`waive: proof|coverage|ratchet - reason`); T3 is dependencies, toolchain and images. Why: [ADR 0007](docs/adr/0007-merge-gate.md).
- Things found mid-task go in the PR's For Backlog section, never fixed in passing.
- End: one docs-only close-out PR per round: merged items to Done, `NEXT.md` Handoff (done / half-done / next).
- `docs/spec` is the master copy of the spec (D-42). It changes only through a new D-ID in `docs/spec/decisions.md`.
