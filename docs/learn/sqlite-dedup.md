# cmms-mock: two dedup layers in SQLite

## What it is

cmms-mock is a stand-in for a maintenance system (CMMS). The bridge sends it a signed webhook every time an alarm becomes active or clears; it turns those into work orders a technician would be dispatched on. Its one hard job is to never open two work orders for one problem, even when the same webhook arrives twice, the bridge restarts mid-alarm, or twenty deliveries land at the same moment.

## Where it sits

```mermaid
flowchart LR
  B[bridge notifier] -->|POST /api/v1/alarm-events<br/>HMAC + timestamp| A[cmms-mock api]
  A -->|1. receipt by idempotency key| R[(webhook_receipts)]
  A -->|2. upsert on partial unique index| W[(work_orders)]
  A -->|work_order false| E[(events)]
  T[technician / evals] -->|status, close| A
  H[harness] -->|GET work-orders, events, stats| A
```

## How it interacts

**Every webhook, in order, inside one transaction:**

1. **Authenticate.** `X-Signature` must be hex HMAC-SHA256 of `X-Timestamp + "." + body` with the shared secret; only then is the timestamp checked, which must be within 5 minutes of the CMMS clock either way. Otherwise 401 with a `reason`, and nothing is parsed or stored (AC-20, D-39).
2. **Validate** the body against `contracts/webhook-event.schema.json` (400 if not).
3. **Layer 1, idempotency key.** If the key is already in `webhook_receipts`, return the stored answer as `replay`. This stops the *same delivery* arriving twice: a network retry, a proxy replay.
4. **Event-only?** `work_order: false` (fire service, emergency power) goes to the `events` table and never opens a work order (AC-24).
5. **Layer 2, active work order.** For `active`, one SQL upsert: insert a new open work order, or, if the partial unique index `(site, point, alarm_type) WHERE is_active = 1` already has one, add 1 to its `event_count`. This stops a *new delivery about an old problem*: the bridge restarted and made a new key, or two bridges see the same fault.
6. **`cleared`** adds a note to the active work order. It never closes it: a technician closes work orders.
7. Write the event row and the receipt, commit.

`is_active` is a generated column: true for `open`, `assigned`, `in_progress` and `on_hold`. So a work order a tech has already picked up still absorbs new occurrences (AC-21). `completed`, `closed` and `cancelled` free the slot, so the next real occurrence opens a fresh work order.

**Ordering.** Each event carries `seq`, increasing per alarm within one bridge boot. A lower `seq` from the same boot never moves the work order's state backwards. A new `boot_id` restarts `seq` at 1, and that is accepted, not mistaken for an old event.

| Response | When |
| --- | --- |
| 201 `created` | New work order |
| 200 `deduplicated` | Active work order updated (`event_count` + 1) |
| 200 `replay` | Same idempotency key as an earlier delivery: original answer |
| 200 `noted` | `cleared` added to the active work order (or nothing to note) |
| 200 `event_logged` | Event-only |
| 400 | Not JSON, fails the schema, or header and body keys differ |
| 401 `{"reason":"bad_signature"}` | Signature wrong or missing: nothing stored |
| 401 `{"reason":"timestamp_out_of_window","server_time":...}` | Signature valid but the bridge clock is more than 5 min off (D-39). From M-17 this also opens a `clock_skew` work order |

## Why we chose it

| Option | CPU | Correct under concurrency | Build effort | Ops effort | Verdict |
| --- | --- | --- | --- | --- | --- |
| **Receipts table + partial unique index** | One indexed lookup + one upsert | Yes: the database enforces it | Small | None (embedded file) | Chosen |
| Check-then-insert in Go | Same | **No**: two requests both see "none" and both insert | Small | None | Rejected |
| Idempotency key only | Lowest | Only for exact replays; a restart's new key duplicates | Smallest | None | Rejected: misses A1 |
| Active-WO index only | Low | Yes for duplicates, but can't return a replay's original answer | Small | None | Rejected: retries look like new events |
| Postgres | Similar | Yes | More | A server to run | Rejected for a mock (ADR 0004) |

## Limits

- One SQLite connection: every webhook waits its turn. Fine for one site in a demo; a real CMMS is the answer, not a faster mock.
- The 5-minute window assumes the bridge and CMMS clocks agree. A bridge clock more than 5 minutes off will have every webhook rejected; the heartbeat clock-skew check (M-17) is what surfaces that.
- Recurrence (`repeat_callback`, AC-22) and PM context arrive in M-18; heartbeats and the watchdog in M-15.

## How we'd improve it

- Purge receipts older than the bridge's longest retry window to keep the table small.
- Record the signer (bridge id) per receipt so one leaked secret can be traced.
- Replace with the real CMMS adapter after v2: the `Store` interface is the seam.

## Try it

```sh
docker compose up --build --wait
curl -s localhost:8081/api/v1/stats
curl -s 'localhost:8081/api/v1/work-orders?active=true'
go test ./cmms/... -run 'AC2' -v     # AC-20, AC-21, AC-23, AC-24
```

## Interview check

1. Why are there two dedup layers? Give a failure each one alone would miss.
2. Why must "one active work order" be a database constraint and not an `if` in Go?
3. A tech sets a work order to in progress, then the alarm fires again. What happens and why?
4. Why does `cleared` not close the work order?
5. What breaks if the bridge's clock is 6 minutes slow, and how would you find out?
