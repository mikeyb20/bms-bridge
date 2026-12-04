bms-bridge · Stage 1 Brief · Status: approved (D-29) · Updated 2026-12-03 · Owner: Michael

# 01 · Brief

## Plain-language summary

1. bms-bridge watches building equipment (an elevator controller and an air handler) the way a building automation system does, over the protocols those systems actually use.
2. It decides which conditions are real faults and sends one maintenance work order per root cause instead of a flood of duplicates.
3. It can never send a command to the equipment. That is enforced in the code and proven on every test run.
4. A separate test system injects real field faults (dropped links, scrambled data, alarm storms) and checks the result from outside.
5. It is an open-source portfolio piece showing controls-software skill to integrators and building-automation vendors.

## Goal and success metric

**Goal:** a working, provably correct v1 that Michael can demo and explain in a controls-software interview.

| Metric | Type | Target | Date | Source |
| --- | --- | --- | --- | --- |
| v1 shipped: every Must AC ([02-product](02-product.md)) green as a required CI check; demo video published; a stranger runs it from the README on a clean machine in under 15 min | Primary (output) | All three true | **2026-12-09** (Michael). Checkpoint: walking skeleton (M-10) green by 2026-12-06, else move the v1 date, never cut evals | Michael 2026-12-03, [D-31](decisions.md) |
| Used in the job search: attached to N applications, and at least one interviewer engages with it | Signal (outcome) | N = 10 applications; job-posting check passes (≥ half the listed skills shown) | Before the first application | [Q-01](open-questions.md) |

## Scope

| In (v1) | Out (v1) — where it goes |
| --- | --- |
| Modbus TCP read path (FC 01–04) | BACnet/IP → M2a/M2b (F-32, F-33) |
| Generic elevator controller (gateway tier) and generic AHU | Elevator diagnostic tier → v1.x (F-30); hydraulic elevator → v2 |
| YAML point maps, decode, quality, `bridge validate` | Vendor register maps → never |
| Alarm engine: lifecycle, rule kinds, condition rules, suppression, chattering | v2 AHU rules (hunting, short cycling, stuck damper…) → v2 (F-37) |
| Webhook to cmms-mock with dedup, recurrence, events | Real CMMS adapters → M3 (F-39); durable outbox → v2 (F-34) |
| Site operations: comm loss rollup, link health, heartbeat/reconcile, shelve, site time | Site-level outage rollup → v2 |
| Read-only operator console, screens 1–5 | Commissioning report → v1.x (F-31); BACnet discovery screen → M2a |
| 4 v1 faults + full eval coverage as a required CI gate | Remaining fault roadmap → v2+ ([design/09](design/09-faults.md)) |
| RUNBOOK, learning docs, README, demo video | Installers, real-hardware bench → M4 (F-40) |
| — | Writing to equipment, life-safety control, alarm ack to devices → **never** |

## Constraints

| Constraint | Detail |
| --- | --- |
| Time | Sporadic sessions. Milestones close on eval gates, not dates or hour budgets ([D-20](decisions.md)). |
| Money | Software only through M3. M4 bench hardware: B1 desk PLC about USD 532 [VERIFY prices, CAD and duty at purchase], B2 Raspberry Pi gateway about USD 110 (estimate). |
| Platform | Go, stdlib first, no cgo; Docker Compose; GitHub Actions; two public MIT repos ([D-02](decisions.md), [D-03](decisions.md), [D-08](decisions.md)). |
| Regs / safety | Monitoring only. Never commands an elevator or any life-safety function. Disclaimer per [F-22](02-product.md). CSA B44 clause and the edition TSSA enforces in Ontario [VERIFY] before any citation ([Q-06](open-questions.md)). |
| Separation | Evals live in a separate repo, read-only to the builder ([D-01](decisions.md), [D-02](decisions.md)). |

## Risks

| ID | Risk | Likelihood / impact | Mitigation |
| --- | --- | --- | --- |
| R-01 | Go BACnet client libraries may be immature [VERIFY] | Med / High for M2a | Spike before M2a ([Q-08](open-questions.md)); fallback: our own client for the small read-only service subset |
| R-02 | SQLite (modernc) may refuse the partial unique index on a generated column [VERIFY] | Med / Med | First cmms-mock unit test (M-06); fallback: spelled-out status list in the index, or insert-then-update in one transaction |
| R-03 | Modbus client bugs (word order, gaps, exceptions) | Med / High | Library ADR before M-04 ([Q-04](open-questions.md)); decode-vector evals (AC-05) |
| R-04 | Flaky evals get ignored, or evals pass without being able to fail | Med / High | Seeded scripted sims, eventually-within timing, nightly flake hunt, flake rule, planted-bug check (F-24, [D-32](decisions.md)) |
| R-05 | Spec drift across many files and agents | High / Med | Fixed IDs, contracts win over prose, every change through [decisions.md](decisions.md) |
| R-06 | Someone treats an entrapment WO as an emergency response | Low / High | Read-only by construction, life-safety disclaimer (F-22), entrapment never shelvable |
| R-07 | Builder agent weakens or edits the gate | Med / High | Separate repo, CODEOWNERS on workflows and pin, required check bound to the evals app (AC-44) |
| R-08 | Sims behave unlike real gateways | Med / Med | Map agreement (AC-07), scenario-lint, B0 virtual PLC (M2), real bench (M4) |
| R-09 | Condition-language behaviour changes with the library | Low / Med | Own syntax, `ConditionEngine` interface, eval vectors (AC-12) ([D-27](decisions.md)) |
| R-10 | Sporadic time stalls the project | Med / Med | Run-sized milestones ([04-build-plan](04-build-plan.md)); park after 6 weeks idle |
| R-11 | v1 date (2026-12-09) is tight: about 22 build runs plus a demo and release, scaffold not yet approved | High / Med | Checkpoint 2026-12-06 on the M-10 gate; slip the date, not the evals |

## Rough effort

Counted in build runs (one autonomous session of about 30–60 min), not hours ([D-20](decisions.md)).

| Phase | Milestones | Runs |
| --- | --- | --- |
| Scaffold | M-01, M-02 | 2 (+ Michael's GitHub settings) |
| Walking skeleton | M-03 to M-10 | 8 |
| v1 | M-11 to M-24 | 13 (+ demo video and release, M-23) |
| v1.x, v2, M3, M4 | Sliced when each phase starts | — |

## Definition of done for v1

1. Every **Must** feature in [02-product](02-product.md) has all its ACs passing as a required CI check at the pinned evals tag, and every planted bug is caught (AC-50).
2. `docker compose up` works on a clean machine from the README.
3. RUNBOOK entries for all 4 v1 faults; M1 learning pages; README with "what this proves", the monitoring-only statement and the life-safety disclaimer.
4. Demo video published and linked.
5. Primary success metric met ([Q-01](open-questions.md) sets the date).

## Decision

**GO** (2026-12-03, [D-29](decisions.md)). ([D-01](decisions.md) was already used by an earlier decision; IDs are never renumbered.)

## Exit checklist

- [x] Goal stated
- [x] Success metric with number and date
- [x] Scope in/out
- [x] Constraints
- [x] Risks with mitigations
- [x] Rough effort
- [x] Definition of done
- [x] Kill criteria ([00-intake](00-intake.md))
- [x] Decision D-29: GO
