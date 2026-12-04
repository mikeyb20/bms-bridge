-- cmms-mock schema (design/07). Applied once at start; every statement is
-- idempotent so restarting on an existing database is safe.

CREATE TABLE IF NOT EXISTS work_orders (
  id              INTEGER PRIMARY KEY,
  site            TEXT NOT NULL,
  point           TEXT NOT NULL,          -- device/point
  alarm_type      TEXT NOT NULL,
  asset_id        TEXT,
  location        TEXT,
  problem_code    TEXT,
  priority        TEXT NOT NULL CHECK (priority IN ('critical','high','low')),
  status          TEXT NOT NULL CHECK (status IN
                   ('open','assigned','in_progress','on_hold','completed','closed','cancelled')),
  -- R1: every non-terminal status counts as active, so a WO a tech has
  -- picked up still absorbs new occurrences of the same alarm.
  is_active       INTEGER GENERATED ALWAYS AS
                   (status IN ('open','assigned','in_progress','on_hold')) VIRTUAL,
  related_to      INTEGER REFERENCES work_orders(id),
  repeat_callback INTEGER NOT NULL DEFAULT 0,
  opened_at       TEXT NOT NULL,
  closed_at       TEXT,
  event_count     INTEGER NOT NULL DEFAULT 1,
  last_seq        INTEGER NOT NULL,
  last_boot_id    TEXT NOT NULL,          -- seq restarts at 1 on each bridge boot
  last_state      TEXT NOT NULL,          -- active | cleared, from the newest accepted event
  last_event_at   TEXT NOT NULL
);

-- Layer 2 of dedup: at most one active WO per (site, point, alarm_type),
-- enforced by the database so concurrent webhooks can't race past it.
CREATE UNIQUE INDEX IF NOT EXISTS wo_one_active
  ON work_orders (site, point, alarm_type) WHERE is_active = 1;

-- Layer 1 of dedup: one row per delivered idempotency key, holding the
-- response so a replay gets the original answer back.
CREATE TABLE IF NOT EXISTS webhook_receipts (
  idempotency_key TEXT PRIMARY KEY,
  received_at     TEXT NOT NULL,
  work_order_id   INTEGER REFERENCES work_orders(id),
  status_code     INTEGER NOT NULL,
  result          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS work_order_events (
  id            INTEGER PRIMARY KEY,
  work_order_id INTEGER NOT NULL REFERENCES work_orders(id),
  event_id      TEXT NOT NULL,
  boot_id       TEXT NOT NULL,
  seq           INTEGER NOT NULL,
  state         TEXT NOT NULL,
  source        TEXT NOT NULL,            -- bridge_rule | device_event
  applied       INTEGER NOT NULL,         -- 0 when ignored as out of order (A2)
  occurred_at   TEXT NOT NULL,
  received_at   TEXT NOT NULL,
  device_time   TEXT
);

CREATE TABLE IF NOT EXISTS events (
  id          INTEGER PRIMARY KEY,
  site        TEXT NOT NULL,
  device      TEXT NOT NULL,
  point       TEXT NOT NULL,
  event_type  TEXT NOT NULL,              -- = the webhook alarm_type (D-37)
  state       TEXT,
  detail      TEXT,                       -- JSON
  occurred_at TEXT NOT NULL,
  received_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS counters (
  name  TEXT PRIMARY KEY,
  value INTEGER NOT NULL
);
