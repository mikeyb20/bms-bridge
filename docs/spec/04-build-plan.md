bms-bridge · Stage 4 Build plan · Status: draft · Updated 2026-12-03 · Owner: Michael

# 04 · Build plan

Each milestone is a vertical slice sized for one autonomous Claude Code run (about 30–60 min). Builder runs work in `bms-bridge`; eval runs work in `bms-bridge-evals` in a separate thread. Size: S fits easily, M is a full run, L may need two runs (split at the scenario list if so). The builder can never mark an eval-checked milestone done: the required check does.

**Target:** v1 by 2026-12-09, checkpoint at M-10 on 2026-12-06 ([01-brief](01-brief.md)). Spec approved for build 2026-12-03 ([D-33](decisions.md)); M-01 starts in the eval thread, M-02 in the builder thread.

## Milestones

| M-ID | Phase | Repo | Deliverable | Covers | Done when | Depends on | Size |
| --- | --- | --- | --- | --- | --- | --- | --- |
| M-01 | Scaffold | evals | Evals repo scaffold: MIT LICENSE, `contracts/` v0 from this set, empty Go harness module with the `go list -deps` guard, CI workflow skeleton, tag `v0.0.1` | F-23, AC-48 | CI green; guard fails a test commit that imports a fake bridge path | Scaffold approval | S |
| M-02 | Scaffold | bridge | Bridge repo scaffold: Go module, `cmd/bridge` and `cmd/cmms-mock` answering `/healthz`, compose with placeholder sims from the evals image, `docs/spec/`, `docs/learn/`, `docs/adr/`, CODEOWNERS, eval workflow at the pinned tag | F-23 | `docker compose up` all healthy on a clean runner; PR runs the eval workflow (0 scenarios) | M-01 | S |
| M-03 | Walking skeleton | evals | AHU sim v0: Modbus TCP server for the 6 AHU core points on a scripted, seeded timeline; publishes its register map; faultbox as a pass-through proxy | AC-07 (sim side) | A Modbus read of each core point through faultbox returns the scripted value | M-01 | M |
| M-04 | Walking skeleton | bridge | Modbus TCP client (per [Q-04](open-questions.md) ADR), read planner, config loader with schema validation, `bridge validate` | F-01, F-02, F-03, F-17 · AC-02 (bridge side), AC-03, AC-04, AC-06 | Unit tests for AC-03/04; `validate` exits 0 on demo files and non-zero on 3 broken ones; no network in validate | M-02, Q-04 | M |
| M-05 | Walking skeleton | bridge | **First end-to-end slice.** Poller, decoder, `PointStore` (mutex map), `/status`, `/status/devices/{id}`, `/metrics`, `/healthz` | F-03, F-04 · AC-08, AC-09 | AHU `sat` from the sim shows in `/status` with quality `good`; metrics carry no point label | M-03, M-04 | M |
| M-06 | Walking skeleton | bridge | cmms-mock core: schema, receipts, active-WO partial index upsert, `/work-orders`, `/work-orders/{id}/status`, `/stats`, `events` table and `/events`, HMAC + timestamp check | F-10 · AC-20, AC-21, AC-23, AC-24 | Unit tests incl. 20 concurrent webhooks → 1 WO; R-02 index test first | M-02 | M |
| M-07 | Walking skeleton | bridge | Alarm engine core: lifecycle, `state` + `mismatch` kinds, `Scheduler` (timer per alarm), endpoint-level `_link` comm loss with point-alarm suppression; rules `freeze_stat_trip`, `fan_fail`, `controller_fault` | F-05, F-11 (part) | Unit tests for lifecycle and delays; link drop in compose marks points `comm_fail` | M-05 | M |
| M-08 | Walking skeleton | bridge | Notifier: payload per schema, idempotency key with `boot_id`, per-key ordered queue with `seq`, HMAC, retry with backoff, dead-letter; event-only (`work_order:false`) | F-09 · AC-17, AC-18, AC-19 (bridge side) | Freeze trip in the sim opens 1 WO in cmms-mock; payload validates against the schema | M-06, M-07 | M |
| M-09 | Walking skeleton | evals | Elevator sim (gateway tier, scripted); webhook-tap pass-through + delivery log; harness v0; scenarios: link drop, no-write, event-only, pre-flight; wire into the required check | AC-01, AC-24, AC-25, AC-40, AC-48 | 4 scenarios run in CI against the bridge `main` image | M-03, M-08 | L |
| M-10 | Walking skeleton | bridge | Console screens 1, 2, 4 (read-only, polls every 2 s), disclaimer footer, README run section. **Walking-skeleton gate.** | F-18 (part), F-22 (part) | Screens render live compose data; M-09 scenarios green as a required check. **Checkpoint 2026-12-06** | M-08, M-09 | M |
| M-11 | v1 | bridge | Rule kinds threshold, deviation, range, rate; all v1 AHU and elevator points and rules; family default suppressions | F-05, F-07, F-19 · AC-10, AC-14 | Unit tests per kind; freeze trip → 1 WO in compose | M-10 | M |
| M-12 | v1 | bridge | `ConditionEngine` per [Q-05](open-questions.md) ADR; `<point>_for`; unknown on bad quality; entrapment and stopped-out-of-door-zone rules | F-06 · AC-12, AC-13, AC-15 | All condition vectors pass in unit tests; typo fails at startup | M-11, Q-05 | M |
| M-13 | v1 | bridge | Chattering; range and monotonic checks → `decode_suspect`; device `data_quality` alarm | F-08, F-13 · AC-16, AC-29 | Unit tests; storm and word-swap behave as specified against a local sim | M-11 | S |
| M-14 | v1 | bridge | Gateway rollup across devices, `endpoint.id`, never-reachable devices, `link_health` (bit and counter) | F-11, F-12 · AC-26, AC-27, AC-28 | Unit tests; two units behind one endpoint give one `_link` alarm | M-11 | M |
| M-15 | v1 | bridge | Heartbeat sender + cmms-mock `/heartbeats` (watchdog, `missing`, orphan notes), reconcile, degraded `/healthz`, notify banner | F-14 · AC-30 to AC-33 | Stopping the bridge in compose opens `monitoring_offline`; dead-letter shows degraded | M-10 | M |
| M-16 | v1 | bridge | Shelve API + `bridge shelve` CLI, `shelvable`, expiry, banner, shelve events | F-15 · AC-34 to AC-37 | Unit + compose check: shelved AHU opens 0 WOs; entrapment still opens 1 | M-12 | M |
| M-17 | v1 | bridge | Site `timezone`, local-time display, clock offset from heartbeat, `clock_skew` event/WO | F-16 · AC-38, AC-39 | Unit tests on thresholds; console shows zone abbreviation | M-15 | S |
| M-18 | v1 | bridge | cmms-mock recurrence, PM context, problem codes, close; console screens 3 and 5; `/debug/raw` behind token | F-10, F-18 · AC-22, AC-43 | Recurrence unit test; screens render; remote `/debug/raw` without token → 401 | M-10 | M |
| M-19 | v1 | evals | Sim fault hooks (word order, chatter, `link_health`, multi-unit endpoint, never-reachable), `scenario-lint`, webhook-tap replay/delay/drop, faultctl for all 4 v1 faults | F-23 (fault side) | faultctl injects and reverts each fault; lint rejects 3 seeded impossible timelines | M-09 | L |
| M-20 | v1 | evals | Normal-operation scenarios: soak, per-rule fire/clear, suppression, decode vectors, map agreement, condition vectors, endpoint exposure, Playwright console checks | AC-02, AC-05, AC-07, AC-10 to AC-12, AC-14, AC-15, AC-39, AC-41 to AC-43 | All green in CI against bridge `main`, or a filed bridge issue per red | M-19 | L |
| M-21 | v1 | evals | Failure scenarios: storm, word swap, downstream link, gateway rollup, never-reachable, restart, ordering, watchdog/reconcile, shelve, clock drift | AC-16 to AC-19, AC-25 to AC-38 | All green in CI, or a filed bridge issue per red | M-19 | L |
| M-22 | v1 | bridge | RUNBOOK entries for every v1 fault and WO alarm; M1 learning pages; ADRs; README (what this proves, monitoring-only, disclaimer); doc lints | F-20, F-21, F-22 · AC-44, AC-45, AC-46 (part) | Lints green | M-18 | M |
| M-24 | v1 | evals | Planted-bug catalogue (at least the 10 in design/13) as patches, CI job that builds each mutant and runs the suite; nightly flake hunt (5 random seeds per scenario, issue per failure) | F-24 · AC-50, AC-51, AC-52 | Every mutant caught, or a new eval written for each survivor; nightly job files a test issue for a seeded failure | M-20, M-21 | M |
| M-23 | v1 | Michael + Claude | Clean-machine run from the README; Claude drafts the 2-min demo script; Michael records; tag v1; release checklist | DoD, AC-46 | [05-release](05-release.md) checklist complete | M-22, M-24 | — |

**Michael's steps (not runs):** after M-02, set branch rules on `main` in both repos, make the eval workflow a required check bound to its app, and give the builder token read-only access to the evals repo. Verify AC-47 (a red eval blocks merge) and AC-49 (builder push to evals refused).

## Later phases (sliced when each starts)

| Phase | Features | Gate |
| --- | --- | --- |
| v1.x | F-30 diagnostic tier, F-31 commissioning report | Diagnostic-tier evals green; scenario-lint covers the new bits |
| M2a · BACnet read | F-32, F-36 | v2a evals green; R-01 spike done first ([Q-08](open-questions.md)) |
| M2b · BACnet events, v2 faults, scale | F-33, F-34, F-35, F-37, F-41 | All v2 faults and the scale eval green |
| M3 · Plugins + real CMMS | F-38, F-39 | Adapter evals green against the open-source CMMS in compose |
| M4 · Bench + v1.0 | F-40 | B0, B1, B2 bench runs pass; v1.0 tagged |

## Run prompts

Every prompt starts with: *Read `docs/spec/04-build-plan.md` (this milestone), the AC IDs listed in `02-product.md`, and `contracts/`. Open a `design/` file only when the prompt names it. Contracts win over prose; if they conflict, stop and report.*

### M-01 · Evals repo scaffold

```text
Milestone M-01 (Scaffold). Repo: bms-bridge-evals.
Read: design/13 (separation).
Goal: Create the evals repo skeleton. Copy `contracts/` from the spec set unchanged. Add an empty Go module `harness/` with a CI step that runs `go list -deps ./...` and fails if any path contains `bms-bridge/` (the bridge module). Add an MIT LICENSE, a README stating the repo's role, and a workflow that builds and tests. Tag `v0.0.1`.
ACs: AC-48
Done when: CI green; a throwaway commit importing a fake `github.com/mikeyb20/bms-bridge/x` path fails the guard (then revert it).
Depends on: Scaffold approval (confirm it is merged before starting).
Do not touch: Anything in bms-bridge.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-02 · Bridge repo scaffold

```text
Milestone M-02 (Scaffold). Repo: bms-bridge.
Read: 03-technical (repo layout), design/13.
Goal: Create the bridge repo skeleton per 03-technical repo layout. `cmd/bridge` and `cmd/cmms-mock` start and answer `GET /healthz` 200. `docker-compose.yml` runs bridge, cmms-mock and placeholder sims (image from the evals repo, pinned tag). Copy the spec set (minus `contracts/`) into `docs/spec/`. Add CODEOWNERS for `.github/workflows/**` and the evals pin (owner: mikeyb20). Add the eval workflow that checks out bms-bridge-evals at the pinned tag and runs the harness.
ACs: F-23
Done when: `docker compose up` reports all services healthy in CI; a PR triggers the eval workflow and it reports.
Depends on: M-01 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-03 · AHU sim v0

```text
Milestone M-03 (Walking skeleton). Repo: bms-bridge-evals.
Read: design/04, design/06, design/13 (deterministic sims).
Goal: Build `sims/ahu`: a Modbus TCP server exposing the 6 AHU core points (design/04 core rows, addresses per design/06 example). Values come from a scenario timeline file with a seed. Expose `GET /map` returning its register map in device-map form. Build `faultbox` as a transparent TCP proxy (no faults yet) between bridge and sims.
ACs: AC-07 (sim side)
Done when: A Modbus client reads each core point through faultbox and gets the scripted value; `/map` validates against `contracts/device-map.schema.json`.
Depends on: M-01 (confirm it is merged before starting).
Do not touch: bms-bridge.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-04 · Modbus TCP client (per [Q-04](open-questions.md) ADR), read planner, config loader with schema validation, `bridge validate`

```text
Milestone M-04 (Walking skeleton). Repo: bms-bridge.
Read: design/02, design/06, design/15 S9.
Goal: Implement `internal/driver/modbus` (read FC 01–04 only, no write code anywhere) using the library chosen in ADR 0002 (Q-04); one Session per endpoint with max_conns, min_request_gap, timeout. Implement `internal/planner` (merge by table up to `Limits()` and `max_gap`). Implement `internal/config`: load a directory of YAML, validate against `contracts/device-map.schema.json`, build typed maps. Implement `bridge validate <dir>`: same loader, prints per-endpoint devices, points, request count and largest request, exits non-zero on any error, opens no sockets.
ACs: AC-02 (bridge side), AC-03, AC-04, AC-06, AC-40 (bridge side)
Done when: `go test ./...` green incl. AC-03/AC-04 tables; `bridge validate configs/demo` exits 0; three broken fixtures exit non-zero naming file and field.
Depends on: M-02, Q-04 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-05 · First end-to-end slice. Poller, decoder, `PointStore` (mutex map), `/status`, `/status/devices/{id}`, `/metrics`, `/healthz`

```text
Milestone M-05 (Walking skeleton). Repo: bms-bridge.
Read: design/02, design/06.
Goal: Wire the first end-to-end path: per-device poller (jittered start), decoder (types, byte/word order, scale, offset, invert, states), `PointStore` as one `sync.RWMutex` map behind the interface, and the HTTP endpoints `/healthz`, `/status`, `/status/devices/{id}` (paginated), `/metrics` (labels site and device only) per `contracts/bridge-status.openapi.yaml`.
ACs: AC-08, AC-09
Done when: In compose, `/status/devices/site-001%2Fahu-1` shows `sat` with quality `good` and the sim's value; `/metrics` has no `point` label; responses validate against the OpenAPI.
Depends on: M-03, M-04 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-06 · cmms-mock core

```text
Milestone M-06 (Walking skeleton). Repo: bms-bridge.
Read: design/07.
Goal: Implement cmms-mock per design/07 and `contracts/cmms-api.openapi.yaml`: SQLite (modernc), WAL, one writer; tables work_orders (is_active + partial unique index), webhook_receipts, work_order_events, events; `POST /alarm-events` with HMAC + 5-min timestamp check; `GET /work-orders`, `POST /work-orders/{id}/status`, `/close`, `/stats`, `GET /events`. Write the partial-index upsert test FIRST (risk R-02); use the documented fallback if modernc refuses.
ACs: AC-20, AC-21, AC-23, AC-24
Done when: Unit tests: bad signature → 401; in_progress WO + new key → event_count+1; 20 concurrent webhooks → 1 WO; `work_order:false` → 0 WO, 1 event.
Depends on: M-02 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-07 · Alarm engine core

```text
Milestone M-07 (Walking skeleton). Repo: bms-bridge.
Read: design/05, design/15 S2.
Goal: Implement `internal/alarm`: lifecycle Normal→Pending→Active→Clearing→Normal with on/off delay and deadband; rule kinds `state` and `mismatch`; `Scheduler` with one `time.Timer` per pending alarm; endpoint-level `_link` comm_loss after 3 failed poll cycles, suppressing every point alarm behind it, points set to `comm_fail`. Family defaults for `freeze_stat_trip`, `fan_fail`, `controller_fault`.
ACs: F-05, F-11 (part)
Done when: Unit tests with a fake clock for every lifecycle edge; in compose, stopping the AHU sim sets its points to `comm_fail` and raises one `_link` alarm in `/status`.
Depends on: M-05 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-08 · Notifier

```text
Milestone M-08 (Walking skeleton). Repo: bms-bridge.
Read: design/07.
Goal: Implement `internal/notify`: build events per `contracts/webhook-event.schema.json`; idempotency key sha256(boot_id, site, device, point, alarm_type, occurrence, state); per-alarm-key ordered queue with `seq`; HMAC over X-Timestamp + '.' + body; one shared http.Client, in-flight cap 8, HTTPS_PROXY honoured; retry 429/5xx/timeout with jittered backoff max 10, then dead-letter; 400/401/422 dead-letter immediately; `work_order:false` for event-only rules.
ACs: AC-17 to AC-19 (bridge side)
Done when: In compose, a scripted freeze trip opens exactly 1 WO in cmms-mock; every sent body validates against the schema in a unit test.
Depends on: M-06, M-07 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-09 · Elevator sim (gateway tier, scripted); webhook-tap pass-through + delivery log; harness v0; scenarios

```text
Milestone M-09 (Walking skeleton). Repo: bms-bridge-evals.
Read: design/03, design/09, design/13.
Goal: Build `sims/elevator` (gateway-tier points from design/03, scripted timelines incl. fire service Phase I). Build `webhook-tap` as a pass-through HTTP proxy that logs every delivery. Build `harness` v0 (compose up per scenario with project name `eval-<scenario>-<seed>`, baseline checks, assertions with eventually-within timing, JUnit + JSON output). Scenarios: link drop (faultbox reset/blackhole), no-write (count FC 05/06/15/16), event-only, pre-flight (`bridge validate` exit codes). Make the workflow a required check.
ACs: AC-01, AC-24, AC-25, AC-40, AC-48
Done when: All 4 scenarios run in CI against the bridge `main` image; failures name the AC.
Depends on: M-03, M-08 (confirm it is merged before starting).
Do not touch: bms-bridge (read-only).
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-10 · Console screens 1, 2, 4 (read-only, polls every 2 s), disclaimer footer, README run section. Walking-skeleton gate.

```text
Milestone M-10 (Walking skeleton). Repo: bms-bridge.
Read: design/14, design/15 S8.
Goal: Build `internal/console`: Go `html/template`, one JS file polling every 2 s, no forms or non-GET requests. Screens 1 (site overview), 2 (elevator detail, diagnostic groups greyed) and 4 (alarms + WOs + event timeline) per design/14 wireframes. Footer carries the life-safety disclaimer from design/15 S8. Add a README section on running the slice.
ACs: F-18 (part), F-22 (part)
Done when: Screens render live compose data at 1280 and 400 px; the walking-skeleton scenarios (M-09) are green as a required check.
Depends on: M-08, M-09 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-11 · Rule kinds threshold, deviation, range, rate; all v1 AHU and elevator points and rules; family default suppressions

```text
Milestone M-11 (v1). Repo: bms-bridge.
Read: design/03, design/04, design/05.
Goal: Rule kinds threshold, deviation, range, rate; all v1 AHU and elevator points and rules; family default suppressions.
ACs: F-05, F-07, F-19 · AC-10, AC-14
Done when: Unit tests per kind; freeze trip → 1 WO in compose
Depends on: M-10 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-12 · `ConditionEngine` per [Q-05](open-questions.md) ADR; `<point>_for`; unknown on bad quality; entrapment and stopped-out-of-door-zone rules

```text
Milestone M-12 (v1). Repo: bms-bridge.
Read: design/05 (condition language), contracts/condition-vectors.json.
Goal: `ConditionEngine` per [Q-05](open-questions.md) ADR; `<point>_for`; unknown on bad quality; entrapment and stopped-out-of-door-zone rules.
ACs: F-06 · AC-12, AC-13, AC-15
Done when: All condition vectors pass in unit tests; typo fails at startup
Depends on: M-11, Q-05 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-13 · Chattering; range and monotonic checks → `decode_suspect`; device `data_quality` alarm

```text
Milestone M-13 (v1). Repo: bms-bridge.
Read: design/05 (chattering), design/09 (byte-order swap).
Goal: Chattering; range and monotonic checks → `decode_suspect`; device `data_quality` alarm.
ACs: F-08, F-13 · AC-16, AC-29
Done when: Unit tests; storm and word-swap behave as specified against a local sim
Depends on: M-11 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-14 · Gateway rollup across devices, `endpoint.id`, never-reachable devices, `link_health` (bit and counter)

```text
Milestone M-14 (v1). Repo: bms-bridge.
Read: design/15 S2, S3.
Goal: Gateway rollup across devices, `endpoint.id`, never-reachable devices, `link_health` (bit and counter).
ACs: F-11, F-12 · AC-26, AC-27, AC-28
Done when: Unit tests; two units behind one endpoint give one `_link` alarm
Depends on: M-11 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-15 · Heartbeat sender + cmms-mock `/heartbeats` (watchdog, `missing`, orphan notes), reconcile, degraded `/healthz`, notify banner

```text
Milestone M-15 (v1). Repo: bms-bridge.
Read: design/15 S1, S4, design/07.
Goal: Heartbeat sender + cmms-mock `/heartbeats` (watchdog, `missing`, orphan notes), reconcile, degraded `/healthz`, notify banner.
ACs: F-14 · AC-30 to AC-33
Done when: Stopping the bridge in compose opens `monitoring_offline`; dead-letter shows degraded
Depends on: M-10 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-16 · Shelve API + `bridge shelve` CLI, `shelvable`, expiry, banner, shelve events

```text
Milestone M-16 (v1). Repo: bms-bridge.
Read: design/15 S5.
Goal: Shelve API + `bridge shelve` CLI, `shelvable`, expiry, banner, shelve events.
ACs: F-15 · AC-34 to AC-37
Done when: Unit + compose check: shelved AHU opens 0 WOs; entrapment still opens 1
Depends on: M-12 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-17 · Site `timezone`, local-time display, clock offset from heartbeat, `clock_skew` event/WO

```text
Milestone M-17 (v1). Repo: bms-bridge.
Read: design/15 S7.
Goal: Site `timezone`, local-time display, clock offset from heartbeat, `clock_skew` event/WO.
ACs: F-16 · AC-38, AC-39
Done when: Unit tests on thresholds; console shows zone abbreviation
Depends on: M-15 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-18 · cmms-mock recurrence, PM context, problem codes, close; console screens 3 and 5; `/debug/raw` behind token

```text
Milestone M-18 (v1). Repo: bms-bridge.
Read: design/07, design/14.
Goal: cmms-mock recurrence, PM context, problem codes, close; console screens 3 and 5; `/debug/raw` behind token.
ACs: F-10, F-18 · AC-22, AC-43
Done when: Recurrence unit test; screens render; remote `/debug/raw` without token → 401
Depends on: M-10 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-19 · Sim fault hooks (word order, chatter, `link_health`, multi-unit endpoint, never-reachable), `scenario-lint`, webhook-tap replay/delay/drop, faultctl for all 4 v1 faults

```text
Milestone M-19 (v1). Repo: bms-bridge-evals.
Read: design/09, design/13, design/15.
Goal: Sim fault hooks (word order, chatter, `link_health`, multi-unit endpoint, never-reachable), `scenario-lint`, webhook-tap replay/delay/drop, faultctl for all 4 v1 faults.
ACs: F-23 (fault side)
Done when: faultctl injects and reverts each fault; lint rejects 3 seeded impossible timelines
Depends on: M-09 (confirm it is merged before starting).
Do not touch: Do not import bridge code; test only through public interfaces. Do not edit bms-bridge.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-20 · Normal-operation scenarios

```text
Milestone M-20 (v1). Repo: bms-bridge-evals.
Read: design/13 (coverage table).
Goal: Normal-operation scenarios: soak, per-rule fire/clear, suppression, decode vectors, map agreement, condition vectors, endpoint exposure, Playwright console checks.
ACs: AC-05, AC-07, AC-10 to AC-12, AC-14, AC-15, AC-39, AC-41 to AC-43
Done when: All green in CI against bridge `main`, or a filed bridge issue per red
Depends on: M-19 (confirm it is merged before starting).
Do not touch: Do not import bridge code; test only through public interfaces. Do not edit bms-bridge.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-21 · Failure scenarios

```text
Milestone M-21 (v1). Repo: bms-bridge-evals.
Read: design/09, design/13, design/15.
Goal: Failure scenarios: storm, word swap, downstream link, gateway rollup, never-reachable, restart, ordering, watchdog/reconcile, shelve, clock drift.
ACs: AC-16 to AC-19, AC-25 to AC-38
Done when: All green in CI, or a filed bridge issue per red
Depends on: M-19 (confirm it is merged before starting).
Do not touch: Do not import bridge code; test only through public interfaces. Do not edit bms-bridge.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-22 · RUNBOOK entries for every v1 fault and WO alarm; M1 learning pages; ADRs; README (what this proves, monitoring-only, disclaimer); doc lints

```text
Milestone M-22 (v1). Repo: bms-bridge.
Read: design/10, design/12, design/01 (README).
Goal: RUNBOOK entries for every v1 fault and WO alarm; M1 learning pages; ADRs; README (what this proves, monitoring-only, disclaimer); doc lints.
ACs: F-20, F-21, F-22 · AC-44, AC-45, AC-46 (part)
Done when: Lints green
Depends on: M-18 (confirm it is merged before starting).
Do not touch: Do not edit bms-bridge-evals, `contracts/`, `.github/workflows/` or the evals pin. If an eval looks wrong, open an issue in the evals repo and stop.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

### M-24 · Planted-bug catalogue and nightly flake hunt

```text
Milestone M-24 (v1). Repo: bms-bridge-evals.
Read: design/13 (eval integrity).
Goal: Add `mutants/` with one patch per planted bug from design/13 (at least 10), each applying cleanly to the bridge source at the commit under test. Add a CI job that, for each patch, builds the mutant bridge image and runs the full suite, and passes only if every mutant turns at least one eval red; it reports survivors by name. Add a nightly workflow that runs every scenario 5 times with fresh random seeds and opens an issue (with the seed) per failure.
ACs: AC-50, AC-51, AC-52
Done when: the mutant job is green (every mutant caught) or each survivor has a new eval merged; a deliberately seeded flaky scenario produces exactly one issue with its seed, then is removed.
Depends on: M-20, M-21 (confirm they are merged before starting).
Do not touch: Do not import bridge code into the harness; patches are applied to a copy of the bridge source only in CI. Do not edit bms-bridge.
Finish with: a PR whose description lists each AC ID and how it was checked; update the learning page and ADRs this change touches.
```

## Exit checklist

- [x] Every Must feature is covered by a milestone (incl. F-24 → M-24)
- [x] M-01 prompt is runnable once scaffold is approved
- [ ] Q-04 (Modbus library ADR) answered before M-04
