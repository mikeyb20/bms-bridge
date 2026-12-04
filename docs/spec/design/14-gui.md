# GUI

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/14-gui.md`. Canonical source: this file. Data shapes: `contracts/bridge-status.openapi.yaml`.

## GUI

The screens are agreed in the spec before build, so the APIs are shaped for them and nothing gets re-plumbed later. The GUI is a read-only operator console served by the bridge: Go `html/template`, one small vanilla JS file that polls every 2 s, and no build step or framework. Field realism beats polish: it should look like a tech's service tool, not a marketing dashboard.

| # | Screen | Shows | Fed by | Version |
| --- | --- | --- | --- | --- |
| 1 | Site overview | One tile per device: link state, data quality, mode, active alarm count, open WO count, repeat callbacks (30 days) | `/status` | v1 |
| 2 | Elevator detail | Hoistway strip (floors, car, direction, doors), mode and fire service banner, I/O panel grouped by subsystem like a controller's I/O board (groups greyed "not available on gateway tier" when `access_tier: gateway`, which is every v1 device), counters, active and suppressed alarms | `/status/devices/{id}` | v1 (I/O groups light up in v1.x) |
| 3 | AHU detail | Schematic in airflow order: OA damper, filter DP, coils and valves, fan cmd/status/speed, VFD fault, smoke shutdown, SAT vs setpoint, occupancy, with live values on the drawing | `/status/devices/{id}` | v1 |
| 4 | Alarms and work orders | Active alarms with suppressed children nested under the root cause, chattering flags, the CMMS WO each one opened with its lifecycle status, repeat-callback flag, dedup and replay counts | `/status` + CMMS API | v1 |
| 5 | Point inspector | One point: raw registers (Modbus) or object/property, Status_Flags and Reliability (BACnet), decoded value, scale, quality, last good read, COV vs poll, rules attached | `/debug/raw` + `/status` | v1 (BACnet fields v2) |
| 6 | Commissioning report | Point-to-point checkout table, export to CSV | `bridge checkout` | v1.x |
| 7 | Fault lab panel | Buttons to inject and revert each fault, active faults list. Lives in the **evals repo** (simlab), not the bridge. | faultctl | v1 (demo) |
| 8 | BACnet device discovery | Who-Is results: instance, address, vendor/model, protocol revision, RPM and COV support, bind state, conflicts; BBMD/FDR status | `/status/bacnet` | v2a (rev 4, R20) |

```text
+--------------------------------------------------------------------------+
| site-001 / elev-1   Car 1 (traction)   MODE: NORMAL   LINK: OK  Q: GOOD  |
+--------------+-----------------------------------------------------------+
| HOISTWAY     | I/O BY SUBSYSTEM (gateway tier: groups greyed in v1)      |
|  8  |   |    |  Safety circuit   [ n/a on gateway tier ]                  |
|  7  |   |    |  Doors            door_state: CLOSED   door_zone: YES       |
|  6  |[#]| ^  |  Position         floor: 6   direction: UP                  |
|  5  |   |    |  Drive / brake    [ n/a on gateway tier ]                  |
|  ...         |  Car              alarm_button: OFF   entrapment: NO       |
|  L  |   |    |  Fire service     Phase I: OFF  Phase II: OFF (event only) |
+--------------+-----------------------------------------------------------+
| COUNTERS  run_hours 41,220 h   starts 1,203,551                          |
| ALARMS    [HIGH] door_fail_to_close  active 00:02:13  WO #142 in_progress|
|             -- suppressed: door_reopen_count (child of door_fail...)     |
+--------------------------------------------------------------------------+
```

Screen 2 is the one a hiring manager will judge. It puts the car, the controller's I/O by subsystem and the root-cause alarm on one page, the way a mechanic reads a controller. Screens 1, 3 and 4 get wireframes the same way once you've marked this one up.

```text
+--------------------------------------------------------------------------+
| BACnet discovery   BBMD/FDR: registered (TTL 300 s)   Who-Is: 12 s ago   |
+--------+--------------+----------------+-----+-----+-----+------+--------+
| Inst.  | Address      | Vendor/model   | Rev | RPM | COV | Bind | Issue  |
+--------+--------------+----------------+-----+-----+-----+------+--------+
| 1001   | 10.0.5.21    | generic / AHU  | 22  | yes | yes | OK   |        |
| 1002   | 10.0.5.22    | generic / GW   | 14  | no  | no  | OK   | RP fbk |
| 2001   | 10.0.5.30    | generic / Lift | 24  | yes | yes | CONF | dup ID |
| 2002   | (expected)   | -              | -   | -   | -   | MISS | no I-Am|
+--------+--------------+----------------+-----+-----+-----+------+--------+
```

Screen 8 is the integrator's first stop on a BACnet job: what answered, what it supports, and what's broken. It turns the v2 faults (RP fallback, instance conflict, missing I-Am) into rows a tech can read.

Rev 4.3 additions: a red notify banner on every screen when dead letters or heartbeat failures exist (S1); an amber "shelved by, reason, until" banner on device tiles and detail screens (S5); an event timeline under the work orders on screen 4 (S6); all times in site local time with the zone abbreviation (S7); the life-safety disclaimer in the footer (S8).

Constraints: there are no write controls anywhere in the bridge GUI. Shelving is done with the token-protected API or the `bridge shelve` CLI, never from the console. It is served on localhost or behind the bearer token (C4). Every screen works at 1280 px and on a phone in portrait, because techs check from the machine room. Colour follows alarm priority only: critical, high, low, normal and stale/bad quality.

