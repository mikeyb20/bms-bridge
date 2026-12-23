bms-bridge · Stage 2 Product · Status: approved (D-29) · Updated 2026-12-03 · Owner: Michael

# 02 · Product

Every Must feature has testable acceptance criteria (AC). Most ACs are run by the evals repo as black-box scenarios ([design/13](design/13-evals.md)); a few are unit tests or manual checks, marked as such. Example thresholds and delays come from YAML and are defaults, not requirements.

## Users

| User | Needs from bms-bridge | Touches |
| --- | --- | --- |
| Field technician | One WO that names the root cause; trustworthy data quality; a way to stop WOs while working on a unit; a runbook | Console, WOs, `bridge shelve`, RUNBOOK |
| Service manager / dispatcher | No duplicate WOs; repeat callbacks flagged; knows when monitoring itself is down | CMMS (cmms-mock), console screen 4 |
| Integrator commissioning a site | Write a map, check it offline, go live, see raw vs decoded values | YAML, `bridge validate`, console screen 5, `/debug/raw` |
| Hiring manager / reviewer | See field realism and proof in a few minutes | README, demo video, CI results, presentation page |
| Builder and eval agents | Unambiguous contracts and IDs | contracts/, this spec |

## Core flows

**Flow 1 · Fault to one work order**
1. The device reports a changed value; the bridge polls it through the gateway.
2. The value is decoded and stored with its quality.
3. A rule holds true for its on-delay and goes Active.
4. Suppression checks for an active root cause; a consequence is held, a root cause continues.
5. The notifier sends a signed, ordered webhook with an idempotency key.
6. The CMMS opens one WO, or adds to the active one, or links a repeat callback.
7. The condition clears; a `cleared` note is added. A technician closes the WO.

**Flow 2 · Commission a new site**
1. Write one YAML file per device (or site) with `endpoint.id`, `timezone`, points, rules.
2. Run `bridge validate <dir>`: fix errors; read the read plan per gateway.
3. Drop the files in the config directory and start the bridge.
4. Check screen 5 (raw vs decoded) for each point; check screen 1 for link and quality.

**Flow 3 · Work on equipment without flooding WOs**
1. Tech runs `bridge shelve --device ahu-1 --for 2h --reason "freeze stat test" --by jsmith`.
2. Console shows an amber banner; open WOs get a note; the CMMS logs a shelve event.
3. Entrapment-class alarms still go out.
4. The shelve expires or is removed; rules re-evaluate fresh.

**Flow 4 · Monitoring itself fails**
1. The bridge stops, or the webhook path dead-letters.
2. Heartbeats stop or report dead letters; `/healthz` says degraded; the console shows a red banner.
3. The CMMS opens one `monitoring_offline` WO per site after the timeout.
4. On recovery, reconcile re-sends missing WOs and notes orphaned ones.

**Flow 5 · Diagnose a fault**
1. Tech opens the WO; its title names the alarm and device in site local time.
2. RUNBOOK entry for that alarm: symptom, likely causes, checks, fix, verify, prevent.
3. Console screens 2/3/5 and `/status` confirm state; logs filtered by device.

## Features

Priority: **Must** = v1 definition of done. **Should** = v1.x. **Could** = later versions. **Won't** = never.

### F-01 · Modbus TCP read driver · Must
One session per gateway address, `max_conns`, `min_request_gap`, timeout; FC 01–04 only. ([design/02](design/02-architecture.md))
- **AC-01** Given a full eval run, when faultbox inspects every frame, then it records 0 frames with FC 05, 06, 15, 16, 22 or 23 (every Modbus function that changes device state, D-34).
- **AC-02** Given two devices on one endpoint with `max_conns: 1`, when both poll, then faultbox sees at most 1 concurrent TCP connection to that address.

### F-02 · Read planner · Must
Merge contiguous addresses up to the driver limit and `max_gap`. ([design/02](design/02-architecture.md))
- **AC-03** (unit) Given input registers 0–9 and 20–29, when `max_gap` is 8 the plan has 2 requests; when `max_gap` is 10 it has 1 request.
- **AC-04** (unit) Given any map, then no planned request exceeds the driver's `Limits()` (Modbus: 125 registers, 2000 coils [VERIFY], [Q-07](open-questions.md)).

### F-03 · YAML point map and decode · Must
Types, byte and word order, scale, offset, invert, enum states, quality; JSON Schema validation at load. ([design/06](design/06-yaml-point-map.md), `contracts/device-map.schema.json`)
- **AC-05** Given the decode-vector maps, when the sim serves known raw values, then every `/status` value equals the expected decode for every byte/word order, scale, offset and invert case, checked against `/debug/raw`.
- **AC-06** Given a site file that fails the schema, when the bridge starts, then it exits non-zero and names the file and field.
- **AC-07** Given the sims' published register maps, when a scenario starts, then the harness diff against the bridge YAML is empty.

### F-04 · Status, health and metrics APIs · Must
`/healthz`, `/status`, `/status/devices/{id}`, `/metrics`. (`contracts/bridge-status.openapi.yaml`)
- **AC-08** Given `/metrics`, then no series carries a `point` label; series are labelled by site and device only.
- **AC-09** Given a device with more than 500 points, when `/status/devices/{id}` is called, then the response is paginated with `page_size` ≤ 500 and a `next_page_token`.

### F-05 · Alarm engine · Must
Lifecycle (on/off delay, deadband), kinds threshold, state, mismatch, deviation, range, rate. ([design/05](design/05-alarms.md))
- **AC-10** Given each v1 rule, when the sim drives its condition past the on-delay, then exactly 1 WO opens; when released past the off-delay, then a `cleared` event is recorded on that WO.
- **AC-11** Given 15 min of normal operation, then 0 WOs, 0 data-quality flags and 0 poll overruns occur.

### F-06 · Condition rules · Must
Owned syntax behind `ConditionEngine`; `<point>_for` durations; unknown on bad quality. ([design/05](design/05-alarms.md), [D-27](decisions.md))
- **AC-12** Given `contracts/condition-vectors.json`, then every vector produces its expected result through the bridge.
- **AC-13** Given a condition with an unknown point or enum word, when the bridge starts, then it fails with a compile error naming the rule.

### F-07 · Consequential suppression · Must
`suppressed_by`, family defaults. ([design/05](design/05-alarms.md))
- **AC-14** Given an AHU freeze stat trip, when fan-fail, setpoint and filter conditions also become true, then exactly 1 WO opens and `/status` shows the others as suppressed with counts.
- **AC-15** Given a suspected entrapment, when stopped-out-of-door-zone, car-not-moving and controller-fault are also true, then exactly 1 WO opens.

### F-08 · Chattering · Must
- **AC-16** Given `freeze_stat` toggling every 0.5 s for 60 s, then exactly 1 `freeze_stat_trip` WO and 1 `chattering` WO exist, and webhook-tap's delivery count equals the bridge's sent count.

### F-09 · Notifier and webhook contract · Must
Idempotency key with `boot_id`, per-alarm-key ordering with `seq`, HMAC + timestamp, retry with backoff, dead-letter. ([design/07](design/07-webhook-and-cmms.md), `contracts/webhook-event.schema.json`)
- **AC-17** Given webhook-tap replays every delivery 5 times, then 1 WO exists and CMMS `/stats` counts the replays.
- **AC-18** Given webhook-tap delays `active` and passes `cleared`, then the CMMS ends with the correct state and `last_seq`.
- **AC-19** Given the bridge is killed while an alarm is Active, when it restarts, then still 1 WO is active; after that WO is closed, a new occurrence opens a new WO.
- **AC-20** Given a request with a bad signature, or a timestamp older than 5 min, then the CMMS returns 401 and opens nothing.

### F-10 · cmms-mock · Must
Two dedup layers, lifecycle, recurrence, PM context, problem codes, events. ([design/07](design/07-webhook-and-cmms.md), `contracts/cmms-api.openapi.yaml`)
- **AC-21** Given an active WO set to `in_progress`, when the same alarm arrives with a new key, then no new WO opens and `event_count` increases by 1.
- **AC-22** Given a WO closed less than 30 days ago, when the same alarm recurs, then a new WO opens with `repeat_callback: true` and `related_to` set.
- **AC-23** (unit) Given 20 concurrent identical-alarm webhooks with different keys, then exactly 1 WO exists.
- **AC-24** Given fire service Phase I, then 0 WOs open and 1 event appears in `GET /api/v1/events`.

### F-11 · Comm loss: gateway and device level · Must
([design/15](design/15-site-operations.md) S2)
- **AC-25** Given a link drop on one endpoint for 90 s, then exactly 1 `(site, <endpoint>, _link, comm_loss)` WO, 0 point WOs, `/status` shows down then up within 30 s of revert, and the bridge did not restart.
- **AC-26** Given two devices behind one endpoint, when the endpoint drops, then 1 `_link` WO lists both devices; when only one unit goes silent, then 1 device-level WO.
- **AC-27** Given a device that is down before the bridge starts, then `comm_loss` is raised within 3 poll cycles.

### F-12 · Link health · Must
([design/15](design/15-site-operations.md) S3)
- **AC-28** Given the gateway keeps answering but drops its `link_health` bit (or freezes its counter) for 90 s, then 1 device `comm_loss` with `reason: downstream_link`, 0 process WOs, and a recovery note within 30 s of revert.

### F-13 · Data-quality detection (byte-order swap) · Must
- **AC-29** Given the sim switches word order ABCD → CDAB, then 1 `data_quality` WO, 0 freeze/setpoint/filter WOs, and affected points show `decode_suspect` in `/status`.

### F-14 · Heartbeat, reconcile and degraded health · Must
([design/15](design/15-site-operations.md) S1, S4)
- **AC-30** Given the bridge is stopped, then 1 `monitoring_offline` WO per site opens within `heartbeat_timeout`; on restart, a "restored" note is added.
- **AC-31** Given the CMMS is down past all retries while an alarm goes Active, when it returns, then the WO exists after the next heartbeat.
- **AC-32** Given a restart while an alarm is Active, when the condition then clears, then that WO gets exactly one "no longer active" note.
- **AC-33** Given any dead letter, then `/healthz` returns 200 with `status: degraded`, and the console shows the notify banner.

### F-15 · Device shelve · Must
([design/15](design/15-site-operations.md) S5)
- **AC-34** Given a shelved AHU, when freeze trip and fan fail occur, then 0 WOs open and 2 shelve events are logged.
- **AC-35** Given a shelved elevator, when a suspected entrapment occurs, then 1 WO opens.
- **AC-36** Given a shelve expires (or the bridge restarts) while a condition is still true, then the alarm goes Active after its normal on-delay.
- **AC-37** Given a shelve request without a token, from localhost or remote, then 401; given a duration over `max_shelve`, then 400.

### F-16 · Site time and clock drift · Must
([design/15](design/15-site-operations.md) S7)
- **AC-38** Given a 2 min clock offset between bridge and CMMS (injected by webhook-tap, D-40), then `/status` shows a clock warning and a `clock_skew` event is logged; at 10 min, the CMMS rejects the bridge's requests as out of window and itself opens 1 `clock_skew` WO per site for that bridge, and the bridge shows clock state `skew` with `/healthz` degraded (D-39).
- **AC-39** Given `timezone: America/Toronto`, then `/status` devices carry the zone, and console times show local time with the zone abbreviation (Playwright check).

### F-17 · `bridge validate` · Must
([design/15](design/15-site-operations.md) S9)
- **AC-40** Given the eval site files, then exit 0 and a read plan per endpoint; given each seeded broken file (bad address, unknown point in a rule, shared address with different endpoint ids), then non-zero; and faultbox sees 0 connections during validate.

### F-18 · Operator console, screens 1–5 · Must
Read-only, server-rendered, polls every 2 s. ([design/14](design/14-gui.md))
- **AC-41** Given the compose stack, then screens 1–5 render live data, and no page contains a form or control that issues a non-GET request.
- **AC-42** Given 1280 px and 400 px widths, then no screen scrolls horizontally (Playwright).
- **AC-43** Given a remote call to `/debug/raw` without a token, then 401.

### F-19 · v1 equipment families · Must
Elevator gateway-tier points and rules; AHU points and v1 rules. ([design/03](design/03-equipment-elevator.md), [design/04](design/04-equipment-ahu.md)) Covered by AC-10, AC-14, AC-15.

### F-20 · RUNBOOK · Must
- **AC-44** (lint) Every v1 fault and every v1 WO-opening alarm has a RUNBOOK entry with all six headings. ([design/10](design/10-runbook-format.md))

### F-21 · Learning docs and ADRs · Should
- **AC-45** (lint) Each M1 page in [design/12](design/12-learning-docs.md) exists with the required sections; every Accepted ADR is linked from at least one page.

### F-22 · README, disclaimer, demo · Must
- **AC-46** (manual) README has "what this proves", the monitoring-only statement, the life-safety disclaimer, and a working link to the demo video; the console footer shows the disclaimer.

### F-23 · Eval separation and CI gate · Must
([design/13](design/13-evals.md))
- **AC-47** Given a bridge PR with a failing eval, then it cannot merge.
- **AC-48** Given the harness module, then `go list -deps` contains no bridge package (CI step).
- **AC-49** Given the builder's token, then a push to `bms-bridge-evals` is refused.

### F-24 · Eval integrity: planted bugs, flake hunt, flake rule · Must
([design/13](design/13-evals.md), [D-32](decisions.md))
- **AC-50** Given each planted-bug build in the evals repo's catalogue, when the full eval suite runs against it, then at least one eval fails; a planted bug that survives blocks v1 until a new eval catches it.
- **AC-51** Given the nightly job, then every scenario runs 5 times with fresh random seeds, and any failure is filed with its seed as an evals-repo issue.
- **AC-52** Given a flaking eval, then it stays a required check (no quarantine, no automatic retry) until the evals-repo issue is fixed.

### Later features

| ID | Feature | Priority | Phase | Design |
| --- | --- | --- | --- | --- |
| F-30 | Elevator diagnostic tier (board-level I/O, 15 subsystems) | Should | v1.x | [03](design/03-equipment-elevator.md) |
| F-31 | `bridge checkout` commissioning report + screen 6 | Should | v1.x | [01](design/01-overview.md), [14](design/14-gui.md) |
| F-32 | BACnet/IP read: bind by instance, RPM/RP, Status_Flags quality, discovery screen 8 | Could | M2a | [08](design/08-bacnet.md) |
| F-33 | BACnet COV + verify poll, GetEventInformation, Lift profile, v2 BACnet faults | Could | M2b | [08](design/08-bacnet.md) |
| F-34 | Durable outbox | Could | v2 | [07](design/07-webhook-and-cmms.md) |
| F-35 | Scale eval (50 × 2,000) and optimized store/timers if it fails | Could | v2 | [02](design/02-architecture.md) |
| F-36 | Stale-data detection; 24 h history per point | Could | v2 | [01](design/01-overview.md) |
| F-37 | v2 AHU rules: filter missing, short cycling, flatline, hunting, stuck damper, simultaneous heat/cool | Could | v2 | [04](design/04-equipment-ahu.md) |
| F-38 | Documented plugin API + second device family | Could | M3 | [02](design/02-architecture.md) |
| F-39 | Real CMMS adapters: open-source self-hosted first, then one commercial | Could | M3 | [D-18](decisions.md) |
| F-40 | Real-hardware bench (B1, B2, optional B3), installers, v1.0 | Could | M4 | [11](design/11-bench-test.md) |
| F-41 | Site-level outage rollup | Could | v2 | [15](design/15-site-operations.md) |

ACs for later features are written when their phase starts.

## UI/UX notes

Screens, wireframes and the API feeding each are in [design/14](design/14-gui.md). States every screen must handle:

| State | Shown as |
| --- | --- |
| Empty (no devices configured) | "No devices configured. Add a site file and run `bridge validate`." |
| Link down / downstream down | Grey tile, last good read time, `comm_fail` on every point |
| Data suspect / stale | Value shown with a quality badge, never styled as good |
| Shelved | Amber banner: who, reason, until (site local time) |
| Notify degraded | Red banner on every screen: dead letters, last heartbeat result |
| Clock warning | Banner with the offset |
| Gateway tier | Diagnostic I/O groups greyed: "not available on gateway tier" |

## Non-goals

Commanding any equipment; any life-safety function; vendor register maps; acknowledging alarms on devices; alarm UI inside the CMMS; dashboards and trending beyond the console (later).

## Exit checklist

- [x] Every Must feature has ACs
- [x] Michael approves the feature list and priorities (D-29)
