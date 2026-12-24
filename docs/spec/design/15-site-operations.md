# Site operations: what a tech needs on day one

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/15-site-operations.md`. Canonical source: this file. Machine-checkable form: `contracts/bridge-status.openapi.yaml` (shelves, notify health), `contracts/cmms-api.openapi.yaml` (heartbeats, events), `contracts/webhook-event.schema.json`, `contracts/device-map.schema.json`.

Rev 4.3 adds eight items from a site-technician review (D-26). Each one prevents a lost work order, a silent failure, or a flood of work orders. They are standard behaviour, not quality-of-life features.

| # | Item | Milestone |
| --- | --- | --- |
| S1 | Heartbeat and reconcile: someone watches the watcher | M1 |
| S2 | Comm loss per gateway, not per device | M1 |
| S3 | `link_health`: gateway answers but the controller behind it is dead | M1 |
| S4 | Active-alarm resync after a restart or a CMMS outage (part of S1) | M1 |
| S5 | Device shelve for maintenance work | M1 |
| S6 | A home for event-only alarms | M1a |
| S7 | Site time zone and clock-drift check | M1 |
| S8 | Life-safety disclaimer | M0 |
| S9 | `bridge validate` pre-flight command | M1a |

## S1 + S4. Heartbeat and reconcile

**Problem.** If the bridge crashes, or the webhook path dead-letters, everything goes quiet. Quiet looks like "all good".

**Design.** Every `heartbeat.interval` in `bridge.yaml` (default 60 s; `contracts/bridge-config.schema.json`) the bridge sends `POST /api/v1/heartbeats`:

| Field | Meaning |
| --- | --- |
| `bridge_id`, `boot_id` | Who is alive, and since which start |
| `sent_at` | Bridge clock, RFC 3339 UTC (used by S7) |
| `sites` | Sites this bridge serves |
| `active_alarms` | The alarm keys `(site, device, point, alarm_type)` the bridge currently holds Active, with their priority |
| `dead_letters` | Count of events dead-lettered since boot |

The CMMS does three things with it:

1. **Watchdog.** If no heartbeat arrives for `heartbeat_timeout` (default 5 min), the CMMS opens one `monitoring_offline` work order per site that bridge served, with point `_bridge`. The next heartbeat adds a "monitoring restored" note. It never auto-closes: someone should find out why.
2. **Missing work orders.** Any active alarm key with work order expected but no active WO is returned in the response as `missing`. The bridge re-queues an `active` event for each one (new event, same occurrence rules). This recovers alarms lost to a restart or to a CMMS outage that outlasted the retries, until the v2 durable outbox exists.
3. **Orphaned work orders.** An active WO opened by this bridge whose key is absent from two heartbeats in a row gets one note: "condition no longer active (bridge reconcile)". This covers the `cleared` event that a restart can lose. The WO stays open: a tech closes it.

Guard rail: a key that was dead-lettered with 400/401/422 is not re-sent by reconcile until the config hash changes, so a bad payload can't loop.

**Bridge-side visibility.** Dead letters never rely on the path that just failed: `/healthz` stays 200 (so compose doesn't restart-loop) but returns `{"status":"degraded","reasons":[...]}`; `/status` carries a `notify` block (queue depth, dead letters, last heartbeat result); the console shows a red banner; `bridge_dead_letters_total` and `bridge_heartbeat_failures_total` are metrics.

## S2. Comm loss per gateway

**Problem.** Four cars behind one gateway. The gateway reboots: four `comm_loss` WOs for one root cause.

**Design.** Comm loss has two levels.

| Level | Trigger | Alarm key | Suppresses |
| --- | --- | --- | --- |
| Endpoint (`_link`) | The session to the address fails: connect refused, reset, or timeouts for every unit on it, for 3 poll cycles | `(site, <endpoint id>, _link, comm_loss)` with `affected_devices` listed | Device-level `comm_loss` and every point alarm on every device behind it |
| Device (`_device`) | The endpoint answers other units but this unit ID times out or returns gateway exception 0x0A/0x0B, for 3 poll cycles; or its `link_health` point fails (S3) | `(site, <device>, _device, comm_loss)` | Every point alarm on that device |

Endpoint id: `endpoint.id` in YAML. Devices that share an address must name the same id; if a device's endpoint is not shared, the id defaults to the device id. In the v1 compose stack each sim is its own endpoint, so the link-drop WO is `(site-001, ahu-1, _link, comm_loss)`.

A device that has **never** answered since bridge start raises the same alarms after 3 poll cycles. It does not wait for a first good read.

Later (v2): a site-level rollup when every endpoint on a site drops together (power outage, site router), so a site outage is one WO, not twenty.

## S3. `link_health` point

**Problem.** The most common elevator gateway failure: the gateway answers Modbus, the serial or network link to the controller behind it is dead, and the gateway keeps serving the last values. Every point reads "good". Stale-data detection is v2.

**Design.** A device map may mark one point as its link-health source:

```yaml
link_health:
  point: gw_ctrl_comm_ok     # gateway's own "controller comm OK" bit
  kind: bit                  # bit: false = link down
# or
link_health:
  point: ctrl_heartbeat      # counter the controller increments
  kind: counter              # unchanged for `timeout` = link down
  timeout: 30s
```

When it fails, the device goes to `comm_loss` (device level, `reason: downstream_link`), its points go to quality `comm_fail`, and its point alarms are suppressed. The sims expose both kinds. Gateways that offer neither still get the v2 stale-data check.

## S5. Device shelve

**Problem.** A tech works on an AHU: fan off, freeze stat tested. Without a shelve, that opens a pile of WOs. The elevator covers itself with inspection mode; the AHU has no such signal.

**Design.**

| Rule | Detail |
| --- | --- |
| Effect | Point alarms on the device are held and counted, never sent. Device `comm_loss` is held too (the tech may unplug things) |
| Not shelvable | Rules with `shelvable: false`. Family defaults: elevator `suspected_entrapment` and `stopped_out_of_door_zone`. These always go out |
| Required fields | `site`, `device`, `reason`, `by`, `duration` |
| Limit | `duration` ≤ `max_shelve` (default 8 h). It expires on its own; there is no "shelve forever" |
| On expiry | Rules are evaluated fresh. A condition still true goes Active after its normal on-delay |
| Restart | Shelves are in memory in v1. A bridge restart ends every shelve, so the failure mode is "alarms resume", never "alarms stay hidden" |
| Records | Shelve and unshelve are logged and sent to the CMMS as event-only events (S6). Open WOs on the device get a note |
| Visible | An amber banner on the device in the console: who, why, until when. `/status` lists active shelves |
| Interface | `POST /api/v1/shelves`, `DELETE /api/v1/shelves/{id}`, `GET /api/v1/shelves`. A bearer token is always required, including on localhost. A `bridge shelve` CLI wraps it. The console shows shelves but has no button: it stays read-only |

This is the bridge's only state-changing endpoint. It changes what the bridge reports, never the equipment. The Modbus and BACnet drivers still contain no write paths.

## S6. Event-only alarms have a home

Fire service, emergency power, independent service too long, BACnet out-of-service, shelve and unshelve, and reconcile notes are events, not work orders. The webhook carries them with `work_order: false`. The CMMS stores them in an `events` table (`GET /api/v1/events?site=&device=&since=`), and console screen 4 shows them as a timeline under the work orders. A webhook with `work_order: false` never opens a WO.

## S7. Site time and clock drift

- Each device map carries `timezone` (IANA, for example `America/Toronto`), defaulting to the bridge's `default_timezone`. Every timestamp on the wire stays UTC. The console, WO titles and notes show site local time with the zone abbreviation.
- The CMMS returns its own time in every heartbeat response. The bridge records `clock_offset`. Above 30 s it shows a warning in `/status` and the console, and sends a `clock_skew` event. Above 5 min the bridge can no longer deliver anything, because every signed request falls outside the CMMS's ±5 min window (D-39). So the CMMS acts itself: for a request whose HMAC is valid but whose `X-Timestamp` is out of window, it rejects the payload (replay protection still holds), returns 401 with `{"reason":"timestamp_out_of_window","server_time":...}`, and opens one `clock_skew` WO for that bridge (point `_bridge`) on each site the bridge last reported. The bridge, on that 401, marks its clock state `skew` and `/healthz` degraded. Requests with a bad signature never open anything. (Full clock faults stay on the v3 fault roadmap.)

## S8. Life-safety disclaimer

The README and the console footer state: bms-bridge is supplementary monitoring. It does not replace, and must not be relied on in place of, the emergency communication, fire alarm interface or any other life-safety system the code requires. An entrapment work order is a maintenance prompt, not an emergency response. [VERIFY before citing a clause: the CSA B44 emergency-communication requirement and the B44 edition TSSA enforces in Ontario.]

## S9. `bridge validate`

`bridge validate <config dir>` loads every site file exactly as startup does and exits non-zero on any error. It prints per endpoint: devices, points, the read plan (requests per poll and the largest request), and the estimated poll time at the configured `min_request_gap`. It runs offline: it never opens a connection. This is the first thing a tech runs before going live, and CI runs it on the eval repo's site files.
