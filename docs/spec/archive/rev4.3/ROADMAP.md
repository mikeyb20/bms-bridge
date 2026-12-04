# bms-bridge roadmap

> Rev 4.3 (2026-11-29). Milestones close on their exit gate, not a date. Status: **spec not approved; M0 not started.**

## The idea in one line

A Go service that reads real-world building equipment (elevators and air handlers) over the protocols building systems actually use, turns raw registers into named points, decides what is a real fault, and opens exactly one work order per root cause in a maintenance system. A separate evals repo breaks it on purpose and proves it still does the right thing.

## Milestones

| # | Milestone | What it adds | Exit gate (all must be true) | Brief | Status |
| --- | --- | --- | --- | --- | --- |
| M0 | Scaffold | Repos wired: LICENSE, contracts v0, empty compose, CI gate | Spec approved; contracts v0 merged in evals repo; `docker compose up` green with empty services; required eval check wired (zero scenarios) | [M0](milestones/M0-scaffold.md) | Waiting on approval |
| M1a | Walking skeleton | One AHU and one gateway-tier elevator, end to end, plus the event log and `bridge validate` | sim → faultbox → bridge → webhook → cmms-mock → GUI screens 1, 2, 4; link-drop, event-only and pre-flight evals green as required checks | [M1a](milestones/M1a-walking-skeleton.md) | Not started |
| M1 | v1 | Breadth: all v1 points, rules, suppression, 4 faults, 5 screens, runbook, learning pages, plus the site-operations set (heartbeat and reconcile, gateway comm loss, `link_health`, shelve, site time) | Every v1 eval in the coverage table green in CI; compose up on a clean machine; 2-min demo video | [M1](milestones/M1-v1.md) | Not started |
| v1.x | Diagnostic tier + checkout | Elevator board-level I/O (15 subsystems), `bridge checkout` report, screen 6 | Diagnostic-tier evals green; scenario-lint covers the new bits | In [M1](milestones/M1-v1.md) | Not started |
| M2a | BACnet read | BACnet/IP read path, discovery screen 8, stale data | Bind by instance, RPM with RP fallback, Status_Flags quality; v2a evals in the gate | [M2a](milestones/M2a-bacnet-read.md) | Not started |
| M2b | BACnet events + scale | COV with verify poll, GetEventInformation, Lift profile, v2 faults, scale eval | All v2 faults and the scale eval in the gate | [M2b](milestones/M2b-bacnet-events.md) | Not started |
| M3 | Plugins + CMMS adapter | Documented plugin API, second device family, open-source CMMS adapter, then a commercial one | Adapter evals green against the real CMMS in compose | [M3](milestones/M3-plugins-cmms.md) | Not started |
| M4 | Bench test + v1.0 | Real hardware bench, installers, tagged v1.0 | B0 + B1 + B2 bench runs pass; runbook updated from the bench; v1.0 tag | [M4](milestones/M4-bench-v1.0.md) | Not started |

## What changed in rev 4.2

| # | Change | Why | Where |
| --- | --- | --- | --- |
| 1 | v1 builds the plain store (mutex map) and plain timers behind the same interfaces. The lock-free sharded store and timer wheel wait for a v2 scale eval to demand them. | Less v1 code to get wrong; the eval decides when to optimize | [design/02-architecture.md](design/02-architecture.md), [design/09-faults.md](design/09-faults.md) |
| 2 | Elevator diagnostic tier (board-level I/O) moves to v1.x. v1 is gateway tier only. | Gateway tier is what a BMS really sees; the catalogue stays designed | [design/03-equipment-elevator.md](design/03-equipment-elevator.md) |
| 3 | v1 sims are scripted timelines plus a `scenario-lint` coherence check, not an elevator state machine | Same "no impossible states" guarantee, a fraction of the code | [design/13-evals.md](design/13-evals.md) |
| 4 | Contracts v0 (OpenAPI + JSON Schema) and a short M1a build brief written now | Builder and eval agents start from the same machine-checkable contract | [contracts/](contracts/), [M1a](milestones/M1a-walking-skeleton.md) |
| 5 | Hour budgets and horizons removed | Milestones close on gates; time estimates were noise | All files |
| 6 | Spec split into this file set | One subject per file stops drift between sections | This folder |

## What changed in rev 4.3

| # | Change | Why | Where |
| --- | --- | --- | --- |
| 7 | Eight site-operations items: heartbeat and reconcile, gateway-level comm loss, `link_health`, resync, device shelve, event log, site time zone and clock drift, life-safety disclaimer, plus `bridge validate` | Each one prevents a lost WO, a silent failure or a WO flood (site-tech review) | [design/15-site-operations.md](design/15-site-operations.md) |
| 8 | Condition language: we own the syntax; the library sits behind `ConditionEngine`; eval-owned test vectors | A library swap can't change what a site file means | [design/05-alarms.md](design/05-alarms.md), [contracts/condition-vectors.json](contracts/condition-vectors.json) |
| 9 | Fourth v1 fault: downstream link lost (gateway answers, controller dead) | Most common elevator gateway failure | [design/09-faults.md](design/09-faults.md) |

## Fault roadmap at a glance

| Version | Faults |
| --- | --- |
| v1 | Modbus link drop, downstream link lost, byte-order swap, duplicate alarm storm |
| v2 | Stale data, Modbus exceptions and partial reads, timeouts, webhook outage, plus 8 BACnet faults; scale eval |
| v3+ | Unit ID conflicts, clock skew, and the rest of [design/09-faults.md](design/09-faults.md) |

## Open items

| # | Item | Default | Decided by |
| --- | --- | --- | --- |
| 21 | Expression library behind `ConditionEngine`: expr-lang/expr or cel-go | ADR at M1a; low stakes now (decision 27) | Builder, reviewed by Michael |
| 23 | Approve rev 4.3 for scaffold | Wait | Michael |
