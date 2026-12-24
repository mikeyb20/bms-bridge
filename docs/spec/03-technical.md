bms-bridge · Stage 3 Technical · Status: draft (converted from rev 4.3) · Updated 2026-12-03 · Owner: Michael

# 03 · Technical

This file is the technical index. Detail lives in one file per subject under `design/` (one fact, one file). `contracts/` wins over prose wherever they differ.

## Architecture

```mermaid
flowchart LR
  subgraph EV["bms-bridge-evals (eval-owned, read-only to builder)"]
    ES[elevator-sim] --> FB[faultbox<br/>Modbus-aware TCP proxy]
    AS[ahu-sim] --> FB
    WT[webhook-tap<br/>HTTP proxy]
    FC[faultctl API]
    H[harness]
  end
  subgraph BR["bms-bridge (builder-owned)"]
    B[bridge: driver > planner > decoder > store > alarms > notifier]
    G[console + /status + /metrics + /api/v1/shelves]
    C[cmms-mock: Go + SQLite]
  end
  FB -->|FC 01-04 only| B
  B --> G
  B -->|HTTPS webhook + heartbeat| WT --> C
  FC -.-> FB
  FC -.-> ES
  FC -.-> WT
  H -.->|public APIs only| G
  H -.-> C
  H -.-> FC
```

| Component | Repo | Features | Design |
| --- | --- | --- | --- |
| Modbus driver + session | bms-bridge | F-01 | [02](design/02-architecture.md) |
| Read planner + poller | bms-bridge | F-02 | [02](design/02-architecture.md) |
| Config loader, decoder, `bridge validate` | bms-bridge | F-03, F-17 | [06](design/06-yaml-point-map.md), [15](design/15-site-operations.md) |
| PointStore + status API + metrics | bms-bridge | F-04, F-16 | [02](design/02-architecture.md) |
| Alarm engine, condition engine, suppression, chattering, comm loss, link health, shelve | bms-bridge | F-05 to F-08, F-11 to F-13, F-15 | [05](design/05-alarms.md), [15](design/15-site-operations.md) |
| Notifier (outbox, heartbeat, reconcile) | bms-bridge | F-09, F-14 | [07](design/07-webhook-and-cmms.md), [15](design/15-site-operations.md) |
| cmms-mock | bms-bridge | F-10 | [07](design/07-webhook-and-cmms.md) |
| Console | bms-bridge | F-18 | [14](design/14-gui.md) |
| Family plugins: elevator, ahu | bms-bridge | F-19 | [03](design/03-equipment-elevator.md), [04](design/04-equipment-ahu.md) |
| RUNBOOK, learning docs, README | bms-bridge | F-20 to F-22 | [10](design/10-runbook-format.md), [12](design/12-learning-docs.md) |
| Sims, faultbox, webhook-tap, faultctl, harness, scenario-lint, CI gate, planted-bug catalogue, nightly flake hunt | bms-bridge-evals | F-23, F-24 and every eval AC | [09](design/09-faults.md), [13](design/13-evals.md) |

Every Must feature maps to a component. Overview and scope context: [design/01](design/01-overview.md); standing assumptions: [design/00](design/00-assumptions.md).

## Stack

| Choice | Why | Alternatives rejected | Decision |
| --- | --- | --- | --- |
| Go, stdlib first | Static binary, cheap goroutine per device, easy cross-compile; common in infra tooling | Rust (slower to build for this scope), Python (packaging on locked-down sites) | [design/00](design/00-assumptions.md) A8 |
| Compile-time plugin registry | Works with static binaries | Go `plugin` (.so): needs cgo, exact toolchain match | [design/02](design/02-architecture.md) |
| SQLite via modernc.org/sqlite | No cgo, embedded, enough for a mock | Postgres (a server to run), cgo sqlite | [design/07](design/07-webhook-and-cmms.md) |
| Modbus client | Own read-only client, FC 01–04 only, so no write code exists in the binary (NF-01); simonvetter/modbus (MIT) only as a test peer | A full client library as a runtime dependency (it ships write functions) | [D-38](decisions.md), `bms-bridge/docs/adr/0002-modbus-client.md` |
| Condition engine | Own syntax; expr-lang/expr or cel-go behind `ConditionEngine` | Any-library choice per site (drift) | [D-27](decisions.md), [Q-05](open-questions.md) |
| Console: `html/template` + one JS file | No build step, server-rendered, fast on a phone | SPA framework (build chain, more to maintain) | [design/14](design/14-gui.md) |
| Docker Compose | One command for demo, evals and new devs | Kubernetes (overkill) | [design/00](design/00-assumptions.md) |
| GitHub Actions + GHCR | Same place as the code; required checks | External CI | [design/00](design/00-assumptions.md) A10 |
| OpenAPI 3.1 + JSON Schema 2020-12 | Machine-checkable contracts both agents share | Prose-only contracts | [D-24](decisions.md) |

## Data model and key types

- Point identity: `site/device/point`. Alarm key: `(site, device, point, alarm_type)`; `_link`, `_device` and `_bridge` are reserved point names.
- Go interfaces: `Driver`, `Session`, `Family`, `RuleKind`, `PointStore`, `Scheduler`, `Outbox`, `ConditionEngine`, `Store` ([design/02](design/02-architecture.md), [05](design/05-alarms.md), [07](design/07-webhook-and-cmms.md)).
- CMMS tables: `work_orders` (partial unique index on active), `webhook_receipts`, `work_order_events`, `events`, `bridges` ([design/07](design/07-webhook-and-cmms.md)).

## Interfaces

| Interface | Contract |
| --- | --- |
| Device map YAML | `contracts/device-map.schema.json` |
| Bridge-wide settings (`bridge.yaml`, optional) | `contracts/bridge-config.schema.json` (D-35) |
| Webhook body + headers | `contracts/webhook-event.schema.json` |
| cmms-mock API (incl. heartbeats, events) | `contracts/cmms-api.openapi.yaml` |
| Bridge status, health, debug, shelves | `contracts/bridge-status.openapi.yaml` |
| Fault injection | `contracts/faultctl.openapi.yaml` |
| Condition language | `contracts/condition-vectors.json` |
| Modbus TCP | FC 01–04 read only; zero-based addresses |
| BACnet/IP (M2a+) | Read-only client services ([design/08](design/08-bacnet.md)) |

## Non-functional requirements

| ID | Requirement | Verified by |
| --- | --- | --- |
| NF-01 | Read-only toward equipment: no Modbus write FCs or BACnet write services in the binary | AC-01 |
| NF-02 | Scale design target 50 sites × 2,000 points; v1 proves 1 site | F-35 (v2) |
| NF-03 | Comm loss detected within 3 poll cycles; recovery visible within 30 s of revert | AC-25, AC-27 |
| NF-04 | Alarm to webhook within `on_delay + 3 × poll interval + webhook budget` | Every eval's eventually-within timing |
| NF-05 | Endpoints on localhost or bearer token; shelves always token; secrets from env; outbound HTTPS only, proxy-aware | AC-37, AC-43 |
| NF-06 | No cgo; static binary; distroless image | CI build step |
| NF-07 | slog JSON logs with site/device/point; config hash in logs and `/status` | Manual + unit test |
| NF-08 | Evals deterministic: seeded, scripted, eventually-within; flake = evals-repo bug, gate stays required | AC-51, AC-52 |
| NF-09 | Metrics labelled by site and device only | AC-08 |
| NF-10 | Clean-machine `docker compose up` from the README | DoD, manual |
| NF-11 | Console usable at 1280 px and 400 px | AC-42 |
| NF-12 | Generic only: no vendor register maps, names or fault codes | Review |
| NF-13 | Silence is never "all good": every failure of the bridge or notify path surfaces outside the failed path | AC-30, AC-33 |

## Error handling and logging

Per-point quality (`good`, `comm_fail`, `decode_suspect`, `stale`, `bad`, `out_of_service`); webhook response handling and dead-letter ([design/07](design/07-webhook-and-cmms.md)); degraded `/healthz` ([design/15](design/15-site-operations.md)); slog JSON with site/device/point (NF-07).

## Test strategy

| Layer | Where | Covers |
| --- | --- | --- |
| Unit | bms-bridge (`go test`) | Read planner (AC-03, AC-04), decode, rule kinds, CMMS upsert and concurrency (AC-23), condition compile |
| Black-box scenario | bms-bridge-evals harness against compose | Every other AC; v1 coverage table in [design/13](design/13-evals.md) |
| Browser | evals repo, Playwright | AC-39, AC-41, AC-42 |
| Lint | bms-bridge CI | RUNBOOK headings (AC-44), learning pages (AC-45) |
| Mutation | bms-bridge-evals CI | Planted-bug catalogue: every mutant caught (AC-50) |
| Nightly | bms-bridge-evals CI | 5 random seeds per scenario (AC-51) |
| Manual | Michael | AC-46, NF-10 on a clean machine |

## Repo layout and conventions

```
bms-bridge/
  cmd/bridge, cmd/cmms-mock
  internal/driver/modbus, internal/planner, internal/config, internal/store,
  internal/alarm, internal/condition, internal/notify, internal/console, internal/family/{elevator,ahu}
  cmms/            (cmms-mock store + handlers)
  configs/demo/    (demo site files)
  docs/spec/ (this set minus contracts/), docs/learn/, docs/adr/
  RUNBOOK.md, docker-compose.yml, .github/workflows/ (CODEOWNERS: Michael)
bms-bridge-evals/
  contracts/, sims/{elevator,ahu}, faultbox/, webhook-tap/, faultctl/, harness/, scenarios/, sites/ (compressed-timer YAML)
```

Conventions: follow the `maintainable-change` and `reuse-before-write` practices (find the right home, no duplication, respect layers). One ADR per real choice in `docs/adr/`. A PR that changes a component updates its learning page.

## Exit checklist

- [x] Every F-xx maps to a component
- [x] No open question blocks M-01 (M-01 needs only contracts; [Q-04](open-questions.md) blocks M-04)
