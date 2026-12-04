# Alarms: lifecycle, rule kinds, suppression

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/05-alarms.md`. Canonical source: this file. 

## Alarms

An alarm becomes a work order only after debounce, and only one webhook per occurrence is ever generated; retries reuse its idempotency key.

### Alarm lifecycle

1. **Normal → Pending:** rule condition true. Starts the on-delay timer.
2. **Pending → Active:** condition held for `on_delay`. Occurrence number increments; webhook `state: active` queued.
3. **Active → Clearing:** condition false, with deadband for analog rules. Starts the off-delay timer.
4. **Clearing → Normal:** false for `off_delay`. Webhook `state: cleared` queued.
5. **Suppressed:** while the endpoint or device is in comm loss, a point's quality is bad, or the device is shelved, its point alarms are held, not raised. One endpoint-level or device-level `comm_loss` or `data_quality` alarm replaces them (rev 4.3, [15](15-site-operations.md) S2, S3, S5).

**Rule kinds (rev 4, R6).** The typed kinds (threshold, state, mismatch, deviation, rate, range, stale) cover single-point logic. Compound field rules such as entrapment need AND/OR across points, so v1 adds a `condition` kind: a small boolean expression over point values and states, for example `alarm_button && !running && (!in_door_zone || (door_state == closed && door_state_for > 60s))`. It is compiled and type-checked against the device map at load time, so a typo fails at startup, not at 3 a.m. It has no loops, no I/O and no arithmetic beyond comparison. The library choice (expr-lang/expr vs cel-go) goes to an ADR [VERIFY licences].

**Rule parameters per kind (D-36).** `contracts/device-map.schema.json` enforces the required fields.

| Kind | Fields | Meaning |
| --- | --- | --- |
| `state` | `point`, `expect` | Bool point: `expect: true` or `false`, compared after `invert`. Enum point: one state word from the point's `states:`, or a list of words that match if any one matches (`expect: [fire_phase_1, fire_phase_2]`). Numeric points use `threshold`, not `state`. Anything needing AND/OR across points uses `condition` |
| `mismatch` | `points: {cmd, status}`, `expect: equal` | Active when command and status differ. `equal` is the only value in v1 |
| `threshold` | `point`, `op` (`>`, `>=`, `<`, `<=`), `value`, optional `deadband` | Active while `point op value` holds |
| `deviation` | `points: {value, setpoint}`, `limit`, optional `startup_delay` | Active while abs(value − setpoint) > limit |
| `range` | `point`, `min`, `max` | Active while outside [min, max] or NaN |
| `rate` | `point`, `count` (`increments`, `decrements`, `transitions`), `limit`, `window` | Active when the count within the sliding window exceeds `limit` (counter went backwards: `count: decrements`, `limit: 0`) |
| `stale` (v2) | `point`, `unchanged_for` | Active when the value has not changed for that long |
| `condition` | `expr` | Owned condition language (below) |

Gated rules from design/04 (for example dirty filter only with the fan proven and speed ≥ 80 %) are written as `condition` rules.

**Condition language (rev 4.3, D-27).** We own the syntax, not the library. The `condition` grammar is a fixed subset: point ids, enum words from `states:`, `true`/`false`, numbers with units of time (`60s`, `15m`), `&&`, `||`, `!`, parentheses, and `== != < <= > >=`. Each point also exposes `<point>_for`, the time it has held its current value, computed by the bridge (neither library does durations natively). A missing or bad-quality point makes the whole expression evaluate to "unknown", which never raises an alarm and is counted. The library (expr-lang/expr or cel-go) sits behind a `ConditionEngine` interface (`Compile(expr, env) (Program, error)`, `Eval(Program, values) (bool|unknown, error)`), chosen by ADR at M1a. The evals repo owns `contracts/condition-vectors.json`: expression, point values and the expected result. Any engine must pass every vector, so a library swap cannot change what a site file means.

A point that goes Active more than N times in a window is flagged `chattering`. It stays Active, further transitions are counted and not sent, and one separate `chattering` data-quality work order is opened for that point ("check wiring on freeze stat") (T5).

### Consequential-alarm suppression (rev 2, T1)

One root cause opens one work order. A rule can name `suppressed_by:` rules. While a suppressing alarm is active, the suppressed rules are held and counted, and they are never sent. Each family ships defaults, which YAML can override.

| Active alarm | Suppresses |
| --- | --- |
| AHU freeze stat trip | Fan failed to start, SAT setpoint not met, all filter rules |
| AHU duct smoke shutdown | Fan failed to start, SAT setpoint not met, all filter rules (R9) |
| AHU VFD fault | Fan failed to start, SAT setpoint not met, all filter rules (R10) |
| AHU fan failed to start | SAT setpoint not met, all filter rules |
| AHU SAT sensor failed | SAT setpoint not met, hunting |
| Elevator suspected entrapment | Stopped out of door zone, car not moving, controller fault |
| Elevator out of service, inspection, access or fire service | Car not moving, door reopen rate, door fails to close, releveling hunt |
| Elevator safety string open (diagnostic tier, v1.x) | Car not moving, stopped out of door zone (WO names the open device instead) |
| Endpoint comm loss (`_link`, rev 4.3) | Device `comm_loss` and every point alarm on every device behind that endpoint |
| Device shelved (rev 4.3) | Every shelvable rule on that device, including device `comm_loss` |
| Any device comm loss, data quality or BACnet out-of-service | Every point alarm on that device (or that point, for OOS) |
| Active PM or service WO open for the asset (CMMS context, R3) | OOS and mode alarms annotate that WO instead of opening one |
