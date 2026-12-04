# bms-bridge: rules for agents working here

- Builder-owned repo. `mikeyb20/bms-bridge-evals` is read-only from here: never push to it or open PRs there except issues. If an eval looks wrong, open an issue in the evals repo and stop.
- Never edit `.github/`, `.evals-version`, `scripts/check-evals-pin.sh` or the contracts (they live in the evals repo). Those belong to Michael.
- One milestone per PR, from `docs/spec/04-build-plan.md`. Read the milestone prompt, its ACs in `02-product.md` and the contracts first; design files only when the prompt names them. Contracts win over prose; on conflict stop and report.
- Read-only toward equipment: no Modbus write FCs (05, 06, 15, 16, 22, 23) anywhere in the binary; no BACnet write services. Never command a life-safety point.
- No fault mode, test flag or `EVAL_*` variable in the bridge. Faults happen outside it.
- Go, stdlib first, no cgo. Libraries sit behind interfaces.
- Every component has a `docs/learn/` page (template in design/12); every real choice has an ADR. A PR that changes a component updates its page.
- Done = evals green at the pinned version. A red eval is a real bug: never retry until green.
