# M1a: Walking skeleton (builder brief)

> Read this, ROADMAP.md and `contracts/`. Open a design file only when this brief links it. If something here contradicts `contracts/`, the contract wins: stop and flag it.

## Goal

One thin path that works end to end, so every later feature has somewhere to plug in:

```
ahu-sim / elevator-sim  ->  faultbox  ->  bridge  ->  webhook-tap  ->  cmms-mock
                                            |
                                            +-> GUI screens 1, 2, 4  (+ /status, /metrics)
```

Breadth comes after this works. Do not build anything that is not on this page.

## In scope

| Area | Build | Notes |
| --- | --- | --- |
| Driver | Modbus TCP read only: FC 01, 02, 03, 04. One session per endpoint. | No write function codes in the binary. [design/02](../design/02-architecture.md) |
| Read planner | Merge contiguous addresses up to the driver limit and `max_gap` | Unit-test it first; it is where gateway bugs live |
| YAML | Load per-site files from a directory; validate against `contracts/device-map.schema.json`; decode, `scale`, `offset`, `invert`, byte and word order | [design/06](../design/06-yaml-point-map.md) |
| Points | AHU core: `sat`, `sat_sp`, `fan_cmd`, `fan_status`, `filter_dp`, `freeze_stat`. Elevator gateway tier: `car_position`, `direction`, `running`, `in_door_zone`, `door_state`, `mode`, `alarm_button`, `fault_code` | [design/04](../design/04-equipment-ahu.md), [design/03](../design/03-equipment-elevator.md) |
| Store | `PointStore` interface, one `sync.RWMutex` map | Plain on purpose (rev 4.2). No sharding, no atomics |
| Alarms | Lifecycle (on/off delay, deadband), kinds `state` and `mismatch`, device `comm_loss` with suppression of that device's point alarms | Timers: one `time.Timer` per pending alarm behind `Scheduler`. [design/05](../design/05-alarms.md) |
| Rules | `freeze_stat_trip`, `fan_fail`, elevator `controller_fault`, `comm_loss` | Enough to prove one of each path |
| Notifier | Per-alarm-key ordered queue, `seq`, idempotency key with `boot_id`, HMAC + `X-Timestamp`, retry with backoff | Payload exactly per `contracts/webhook-event.schema.json`. [design/07](../design/07-webhook-and-cmms.md) |
| cmms-mock | SQLite (modernc), `webhook_receipts`, `work_orders` with `is_active` and the partial unique index, `GET /work-orders`, `POST /work-orders/{id}/status`, `/stats`, `/healthz` | First unit test: the partial-index upsert. Fallback is in design/07 |
| Status | `/healthz`, `/status`, `/status/devices/{id}`, `/metrics` (labels site and device only) | Shapes per `contracts/bridge-status.openapi.yaml` |
| GUI | Screens 1 (site overview), 2 (elevator detail, I/O groups greyed), 4 (alarms and WOs) | `html/template` + one JS file polling every 2 s. [design/14](../design/14-gui.md) |
| Event log | Webhook `work_order: false` → cmms-mock `events` table, `GET /api/v1/events`; elevator fire service and emergency power as events | [design/15](../design/15-site-operations.md) S6 |
| Pre-flight | `bridge validate <dir>`: same loader as startup, prints read plan per endpoint, exits non-zero on error, opens no connections | S9 |
| Endpoint id | `endpoint.id` in YAML; link drop raises `(site, <endpoint>, _link, comm_loss)`; never-reachable devices raise it too | S2 (full rollup across devices in M1) |
| Disclaimer | Life-safety statement in README and console footer | S8 |
| ADR | `docs/adr/0001-condition-engine.md`: expr-lang/expr vs cel-go behind `ConditionEngine` | Decision only; `condition` rules are built in M1 against `contracts/condition-vectors.json` |

## Out of scope (do not build)

BACnet, diagnostic tier, `condition` rules, heartbeat and reconcile, shelve, `link_health`, site time zone, chattering, rate/deviation/range/stale kinds, byte-order and storm faults, screens 3 and 5, durable outbox, learning pages beyond a stub per component, any performance work.

## Exit gate (eval agent checks; builder cannot mark it done)

1. Link-drop eval green as a required check: exactly 1 `_link` `comm_loss` WO, 0 point WOs from that device, `/status` down then up within 30 s of revert, bridge not restarted.
2. Per-rule fire-and-clear green for the four M1a rules.
3. No-write guarantee green (faultbox sees 0 frames with FC 05, 06, 15, 16).
4. Event-only eval green: fire service Phase I gives 0 WOs and 1 event.
5. Pre-flight eval green: `bridge validate` passes the eval site files and fails each seeded broken one.
6. Screens 1, 2 and 4 render live data from compose.

## Done means

Evals green at the pinned evals tag, `docker compose up` works on a clean machine, a short README section says how to run the slice.
