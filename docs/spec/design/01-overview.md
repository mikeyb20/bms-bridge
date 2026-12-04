# Purpose, scope and architecture overview

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/01-overview.md`. Canonical source: this file. 

## Purpose and scope

bms-bridge is a portfolio piece for a move into BMS/controls software. The audience is hiring managers at controls integrators and BAS vendors, so the measure of quality is field realism: correct point semantics, sane alarm handling, honest data quality and a runbook a tech could follow. UI polish is out of scope.

| Area | v1 | v2 (v2a + v2b) | Later / out of scope |
| --- | --- | --- | --- |
| Protocols | Modbus TCP (holding, input, coil, discrete input) | BACnet/IP (ReadProperty, COV) | Vendor drivers, Modbus RTU direct |
| Equipment | Generic elevator controller, generic AHU | Same families over BACnet | Any vendor register map |
| Points | Read, decode, scale, invert, quality flag | Stale-data detection; 24 h ring-buffer history per point (C7) | Writes: no write function codes are compiled into the driver (C3) |
| Alarms | Typed rules, debounce, consequential suppression, comm-loss suppression | Hunting, stuck damper, simultaneous heat/cool, short cycling | Alarm UI |
| Faults | Link drop, byte-order swap, duplicate alarm storm | Stale data, Modbus exceptions, timeouts, webhook outage | See roadmap |
| Health | `/healthz` (with degraded state), paginated `/status`, `/metrics` labelled by site and device, heartbeat to the CMMS with reconcile (S1) | Stale-data and poll-overrun health | Dashboards |
| Work orders | HTTPS webhook (proxy-aware) to mock CMMS, dedup, asset ID and location | Durable outbox | Real CMMS (first item after v2) |
| Site operations (rev 4.3) | Gateway-level comm loss, `link_health`, device shelve, event log, site time zone, `bridge validate` (see [15](15-site-operations.md)) |  |  |
| Security | Debug and status endpoints on localhost or bearer token; secrets from env |  |  |
| Commissioning |  | `bridge checkout --site` point-to-point report, v1.x (C6) |  |
| Install | Docker compose (demo) |  | Static binary + systemd and Windows service at v1.0 (C5) |
| Proof | RUNBOOK.md entry + eval per fault, **evals a required CI check on every PR (moved from v2, U1)**, compose up, 2-min demo video | v2 evals added to the gate |  |

**Non-goals in every version:** commanding an elevator, touching fire service or any life-safety function, and shipping a vendor register map. Elevator points are monitoring only (industry norm).

The README carries a monitoring-only statement (C10): the elevator connection reads through an owner- or OEM-approved monitoring interface, it never affects operation, and no write path exists in the code. It also carries the life-safety disclaimer in [15-site-operations.md](15-site-operations.md) (S8). The README opens with a short "what this proves" table that maps features to job skills (points and alarms, Modbus/BACnet, commissioning, runbooks, evals) and links the demo video (U6).

## Architecture

The bridge is one Go binary with a fixed pipeline: driver, poller, decoder, point store, alarm engine, notifier. Everything between the bridge and the outside world (devices, CMMS) passes through eval-owned proxies, which is where faults are injected.

```mermaid
flowchart LR
  subgraph EV["bms-bridge-evals (eval-owned, read-only to builder)"]
    ES[elevator-sim<br/>Modbus TCP]
    AS[ahu-sim<br/>Modbus TCP]
    FB[faultbox<br/>Modbus-aware TCP proxy]
    WT[webhook-tap<br/>HTTP proxy]
    FC[faultctl API]
    H[harness<br/>Go tests]
  end
  subgraph BR["bms-bridge (builder-owned)"]
    B[bridge<br/>driver > poller > decoder > store > alarms > notifier]
    G[GUI + /status + /metrics]
    C[cmms-mock<br/>Go + SQLite]
  end
  ES --> FB
  AS --> FB
  FB -->|reads only| B
  B --> G
  B -->|HTTPS webhook| WT --> C
  FC -.->|inject| FB
  FC -.->|inject| ES
  FC -.->|inject| WT
  H -.->|asserts via public APIs| G
  H -.-> C
  H -.-> FC
```

Every path into or out of the bridge runs through an eval-owned proxy, and the harness reaches the bridge only through its public endpoints.

### Components

| Component | Repo | Role |
| --- | --- | --- |
| `bridge` | bms-bridge | Polls devices, decodes via YAML, evaluates alarms, sends webhooks, serves `/status` and `/metrics` |
| `cmms-mock` | bms-bridge | Receives webhooks, opens de-duplicated work orders, REST API, SQLite |
| `elevator-sim`, `ahu-sim` | bms-bridge-evals | Generic Modbus TCP servers with simple physics and scenario hooks |
| `faultbox` | bms-bridge-evals | Modbus-aware TCP proxy between bridge and sims (network-layer faults) |
| `webhook-tap` | bms-bridge-evals | HTTP proxy between bridge and CMMS; records every delivery, can replay, delay or drop |
| `faultctl` | bms-bridge-evals | Fault API that drives faultbox, sims and webhook-tap |
| `harness` | bms-bridge-evals | Go test runner that brings the stack up, injects faults, asserts |
