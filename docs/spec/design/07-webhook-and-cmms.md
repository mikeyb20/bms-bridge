# Webhook contract and cmms-mock

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/07-webhook-and-cmms.md`. Canonical source: this file. Machine-checkable form: `contracts/webhook-event.schema.json`, `contracts/cmms-api.openapi.yaml`.

## Alarms and webhook contract

An alarm becomes a work order only after debounce, and only one webhook per occurrence is ever generated; retries reuse its idempotency key.

Alarm lifecycle, rule kinds and chattering: see [05-alarms.md](05-alarms.md).

### Webhook

`POST /api/v1/alarm-events` with headers `Idempotency-Key` and `X-Signature` (HMAC-SHA256 over the X-Timestamp header plus the body, shared secret from env; requests more than 5 min old are rejected to stop replays (R14)).

| Field | Type | Example |
| --- | --- | --- |
| `schema_version` | int | 2 |
| `event_id` | uuid | new per event, same across retries |
| `idempotency_key` | string | sha256 over boot_id, site, device, point, alarm_type, occurrence, state |
| `boot_id` | uuid | random per bridge start (A1) |
| `seq` | int | per alarm key, increases by 1 per event (A2) |
| `site`, `device`, `point` | string | `site-001`, `ahu-1`, `freeze_stat` |
| `asset_id`, `location` | string | from device YAML (C2) |
| `alarm_type` | string | `freeze_stat_trip` |
| `state` | enum | `active`, `cleared` |
| `priority` | enum | `critical`, `high`, `low` |
| `value`, `units`, `quality` | any, string, enum | `true`, none, `good` |
| `occurred_at` | RFC 3339 UTC | 2026-11-25T01:14:55Z |
| `bridge_id` | string | `bridge-01` |

| CMMS response | Meaning | Bridge action |
| --- | --- | --- |
| 201 | Work order created | Done |
| 200 `deduplicated: true` | Replay or already-open work order | Done |
| 400, 401, 422 | Bad payload or signature | Dead-letter, alarm `notify_rejected` |
| 429, 5xx, timeout | Transient | Retry, exponential backoff with jitter, max 10 tries, then dead-letter |

A `cleared` event adds a note to the open work order. It never closes it: a tech closes the work order (industry norm).

**Restart safety (A1):** without `boot_id`, the in-memory occurrence counter resets on restart. The first new alarm would then hash to an old key and be swallowed as a replay. With `boot_id` in the key, a restart can only cause a *new* key for an ongoing problem, and the partial unique index absorbs that.

**Ordering (A2):** each alarm key has its own queue. The next event for that key is not sent until the previous one is acknowledged or dead-lettered, so `cleared` can never overtake `active`. The CMMS also stores the last `seq` per work order and ignores anything lower.

**Transport (C1):** HTTPS by default, `HTTPS_PROXY` honoured, custom CA bundle supported. Outbound only: the bridge needs no inbound port from outside the site.

## Mock maintenance app (cmms-mock)

Go, `net/http`, SQLite through modernc.org/sqlite (pure Go, no cgo), behind a `Store` interface. No cgo means a static binary, a distroless image and painless cross-compiles; the interface means Postgres or a real CMMS can replace SQLite without touching handlers.

### Why two dedup layers

| Layer | Stops | Why it is not enough alone |
| --- | --- | --- |
| Idempotency key (`webhook_receipts` table) | The same delivery arriving twice: network retry, proxy replay, bridge resend | A bridge restart, a second bridge or a chattering point creates a *new* key for the same ongoing problem |
| Partial unique index on active work orders | A second open work order for the same `(site, point, alarm_type)` | It cannot tell a replay from a new occurrence, so it cannot return the original response |

The index is enforced by the database, not by a check-then-insert in Go, so it holds under concurrent webhooks. Closing a work order frees the slot, so the next real occurrence opens a new one. `point` is stored as `device/point` so the triple is unique per site.

**Work-order lifecycle (rev 4).** Real CMMS work orders don't sit at "open": they move to assigned, in progress and on hold. In rev 3 a WO marked in progress fell out of the dedup index, and the next alarm opened a duplicate (R1). The index now covers every non-terminal status. Three more field rules:

| Rule | Behaviour | Ref |
| --- | --- | --- |
| Recurrence | A new WO for the same key within `recurrence_window` (default 30 days) of a closed one links `related_to` and sets `repeat_callback`. The GUI and stats count repeat callbacks. | R2 |
| Work-order context | If an active PM or service WO exists for the asset, OOS, inspection and mode alarms add a note to it instead of opening a new WO | R3 |
| Problem codes | Every rule carries a `problem_code`; the CMMS adapter maps it to the target system's failure codes | R4 |

`POST /api/v1/work-orders/{id}/status` moves a WO through the lifecycle, so the demo and evals can test dedup while a WO is in progress.

```sql
CREATE TABLE work_orders (
  id              INTEGER PRIMARY KEY,
  site            TEXT NOT NULL,
  point           TEXT NOT NULL,          -- device/point
  alarm_type      TEXT NOT NULL,
  asset_id        TEXT,                   -- from device YAML (C2)
  location        TEXT,
  problem_code    TEXT,                   -- per rule, e.g. ENTRAP, DOOR, SHUTDN (R4)
  priority        TEXT NOT NULL,
  status          TEXT NOT NULL CHECK (status IN
                   ('open','assigned','in_progress','on_hold','completed','closed','cancelled')),
  is_active       INTEGER GENERATED ALWAYS AS
                   (status IN ('open','assigned','in_progress','on_hold')) VIRTUAL,  -- R1
  related_to      INTEGER REFERENCES work_orders(id),  -- recurrence link (R2)
  repeat_callback INTEGER NOT NULL DEFAULT 0,
  opened_at       TEXT NOT NULL,
  closed_at       TEXT,
  event_count     INTEGER NOT NULL DEFAULT 1,
  last_seq        INTEGER NOT NULL,       -- ignore events with lower seq (A2)
  last_event_at   TEXT NOT NULL
);
CREATE UNIQUE INDEX wo_one_active
  ON work_orders (site, point, alarm_type) WHERE is_active = 1;

CREATE TABLE webhook_receipts (
  idempotency_key TEXT PRIMARY KEY,
  received_at     TEXT NOT NULL,
  work_order_id   INTEGER REFERENCES work_orders(id),
  status_code     INTEGER NOT NULL
);

CREATE TABLE work_order_events (
  id            INTEGER PRIMARY KEY,
  work_order_id INTEGER NOT NULL REFERENCES work_orders(id),
  event_id      TEXT NOT NULL,
  seq           INTEGER NOT NULL,
  state         TEXT NOT NULL,
  source        TEXT NOT NULL,            -- bridge_rule | device_event
  occurred_at   TEXT NOT NULL,
  device_time   TEXT
);
```

One transaction per webhook: look up the receipt (replay returns the stored response); else upsert into `work_orders` with `ON CONFLICT (site, point, alarm_type) WHERE is_active = 1 DO UPDATE SET event_count = event_count + 1`; write the event and the receipt. WAL mode, `busy_timeout`, one writer connection.

[VERIFY] The upsert relies on SQLite accepting a partial-index conflict target, and on a partial index over a generated column. If the generated column is refused, the index predicate spells out the status list instead. It is the first cmms-mock unit test. If modernc.org/sqlite rejects it, the fallback is INSERT, then UPDATE on the unique-constraint error, inside the same transaction (A9).

```sql
-- rev 4.3: event-only log (S6) and bridge watchdog (S1)
CREATE TABLE events (
  id          INTEGER PRIMARY KEY,
  site        TEXT NOT NULL,
  device      TEXT NOT NULL,
  point       TEXT NOT NULL,
  event_type  TEXT NOT NULL,            -- fire_service, emergency_power, shelve, unshelve, reconcile, clock_skew ...
  state       TEXT,
  detail      TEXT,                     -- JSON
  occurred_at TEXT NOT NULL,
  received_at TEXT NOT NULL
);
CREATE TABLE bridges (
  bridge_id      TEXT PRIMARY KEY,
  boot_id        TEXT NOT NULL,
  sites          TEXT NOT NULL,         -- JSON array
  last_seen_at   TEXT NOT NULL,
  absent_streak  TEXT NOT NULL DEFAULT '{}' -- per alarm key, for orphan notes
);
```

A webhook with `work_order: false` writes to `events` only and never opens a WO. Heartbeat handling is in [15-site-operations.md](15-site-operations.md) S1.

```go
type Store interface {
    ApplyAlarmEvent(ctx context.Context, ev AlarmEvent) (Result, error) // created | deduplicated | replay
    ListWorkOrders(ctx context.Context, f Filter) ([]WorkOrder, error)
    CloseWorkOrder(ctx context.Context, id int64, by string) error
}
```

| Endpoint | Use |
| --- | --- |
| `POST /api/v1/alarm-events` | Webhook target |
| `GET /api/v1/work-orders?site=&status=&point=` | Evals and demo |
| `POST /api/v1/work-orders/{id}/status` | Move a WO through the lifecycle (evals test dedup while in progress) |
| `POST /api/v1/work-orders/{id}/close` | Demo and recovery scenarios |
| `GET /api/v1/stats` | Receipts, replays, dedup count |
| `POST /api/v1/heartbeats` | Bridge heartbeat; response carries `missing` keys and CMMS time (rev 4.3, S1, S7) |
| `GET /api/v1/events?site=&device=&since=` | Event-only log (rev 4.3, S6) |
| `GET /healthz` | Compose health check |
