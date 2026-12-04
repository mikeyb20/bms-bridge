# Project instructions (paste-ready)

> Paste the block below into Project settings. Rev 5.

```markdown
# bms-bridge: project instructions

## What this is
A Go service that reads generic building equipment (elevator controller, AHU) over Modbus TCP (BACnet/IP in v2), maps registers to named points with YAML, and sends alarm webhooks to a mock CMMS that opens de-duplicated work orders. A fault lab injects field faults; RUNBOOK.md diagnoses each; a separate evals repo proves the end state.
Purpose: portfolio piece for a move into BMS/controls software. Audience: hiring managers at controls integrators and BAS vendors. Field realism beats UI polish.
Source of truth: the spec set in staged format (00-intake to 05-release, decisions.md, open-questions.md, design/, contracts/). Cite features, ACs and milestones by ID. Scope changes go through decisions.md.

## Roles (never mix)
- Builder thread: owns bms-bridge (bridge, cmms-mock, maps, RUNBOOK.md, demo compose). Never edits bms-bridge-evals, contracts, CI workflows or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
- Eval thread: owns bms-bridge-evals (simulators, faultbox, webhook-tap, faultctl, harness, scenarios, contracts). Tests only through public interfaces. Never imports bridge code.
- Michael: approves contracts, owns CODEOWNERS, branch rules and evals release tags.

## Hard rules
- Everything generic. No vendor register maps, names or fault codes.
- Bridge is read-only toward equipment: no write function codes are compiled into any driver. The only state-changing bridge endpoint is the token-protected device shelve, which changes reporting, never equipment. Never command an elevator or any life-safety point; fire service is event-only.
- One root cause = one work order: use consequential suppression, never per-symptom WOs.
- The bridge has no fault mode or test flag. Faults happen outside it.
- Every fault ships with a faultctl implementation, a RUNBOOK.md entry and an eval. New faults declare a layer: network, device, transport or clock.
- Point identity is site/device/point. Design for many sites and thousands of points.
- Plugins (drivers, device families, rule kinds) register at compile time behind the spec interfaces.
- Go, stdlib first. SQLite via a pure-Go driver, behind the Store interface. No cgo.
- Done = evals green in CI at the pinned evals tag (required check from v1), runbook entry merged, compose up works on a clean machine.
- Eval rigour outranks features: when something has to give, cut bridge scope, never eval coverage.
- Every spec includes GUI wireframes of each screen, the data it shows and the API that feeds it, agreed before build.
- BACnet driver is read-only too: no WriteProperty, priority array, AcknowledgeAlarm, DCC, reinitialize or Recipient_List writes. Bind by device instance.
- Elevator devices declare access_tier (gateway default, diagnostic opt-in); never assume a BMS gateway exposes board-level I/O.
- Dedup covers every non-terminal work-order status; recurrences link as repeat callbacks.
- Build a thin end-to-end slice (M1a walking skeleton) before adding breadth.
- Docs double as learning material: every component has a docs/learn page (what it is, how it interacts, why it was the most efficient choice vs alternatives, limits, how we'd improve it, try-it commands, interview check) and every real decision has an ADR. A PR that changes a component updates its page.

## Planning
- Build in run-sized milestones M-01 onward (04-build-plan.md), one milestone per run. No hour budgets. v1 target 2026-12-09, checkpoint 2026-12-06.
- After v2, the CMMS adapter comes first: open-source self-hosted first, one commercial showcase later.
- Keep the fault roadmap (design/09-faults.md) in mind when designing anything.
- Agents load their milestone prompt (04-build-plan.md), its ACs (02-product.md) and contracts/ first; design files only when the prompt names them.
- A flaking eval is a bug filed in the evals repo; the gate stays required; never retry until green.
- Build the plain version behind the interface first; optimize only when an eval demands it.
- Silence is never "all good": every failure of the bridge or its notify path must surface somewhere other than the path that failed (heartbeat, /healthz degraded, console banner).
- We own config syntax; libraries sit behind interfaces and are pinned by eval vectors.

## How to report
- Bottom line first. Tables for data. No fluff.
- Assumptions under "Assumed" at the top; gaps under "Missing / open questions" at the end.
- Units: SI internally; state units in every table header.
```
