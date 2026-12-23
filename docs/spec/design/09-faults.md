# Faults

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/09-faults.md`. Canonical source: this file. Fault API: `contracts/faultctl.openapi.yaml`.

## Faults

The bridge has no fault mode, flag or env var. Faults are applied outside it, at one of four injection layers, and every future fault declares its layer and plugs into the same API.

### Fault injection interface

| Layer | Where | v1 | Example faults |
| --- | --- | --- | --- |
| Network | `faultbox` TCP proxy, bridge ↔ devices | Yes | Link drop, latency, timeouts |
| Device | Simulator hooks | Yes | Byte-order swap, chatter, exceptions, frozen values |
| Transport | `webhook-tap`, bridge ↔ CMMS | Yes (replay only) | Duplicate delivery, CMMS outage, 429 |
| Clock | Sim / container clock offset; in v1, webhook-tap time-shift between bridge and CMMS (D-40) | No, interface only | Clock skew |

```go
type Fault interface {
    ID() string                 // "modbus.link_drop"
    Layer() Layer               // Network | Device | Transport | Clock
    ParamsSchema() []byte       // JSON Schema for params
    Apply(ctx context.Context, t Target, p json.RawMessage) (Handle, error)
    Revert(ctx context.Context, h Handle) error
}
```

`faultctl` HTTP API: `POST /faults` with `{fault, target: {site, device}, params, duration}` returns an instance id; `DELETE /faults/{id}` reverts; `GET /faults` lists active faults. Evals and the demo use the same API.

### v1 faults

| Fault | Injection | Real-world cause | Bridge must | Eval asserts |
| --- | --- | --- | --- | --- |
| Modbus link drop | faultbox: `mode=reset` (RST) or `mode=blackhole` (silent) on one device for 90 s | Gateway reboot, cable, IP conflict, switch port | Detect within 3 poll cycles; set point quality `comm_fail` (never serve last value as good); raise one device `comm_loss` alarm; suppress that device's point alarms; reconnect with backoff; clear on recovery | Exactly 1 open WO `(site-001, ahu-1, _link, comm_loss)` (endpoint level, rev 4.3); 0 point WOs from that device; `/status` shows down then up within 30 s of revert; bridge did not restart |
| Byte-order swap | Device sim switches 32-bit word order ABCD → CDAB | Firmware update, gateway swap, wrong map setting | Range and monotonic checks mark affected points quality `decode_suspect`; one device `data_quality` alarm; no process alarms from suspect points | 1 `data_quality` WO; 0 freeze, setpoint or filter WOs; affected points flagged in `/status` |
| Downstream link lost (rev 4.3, S3) | Sim keeps answering Modbus but freezes all values and drops its `link_health` bit (or stops its heartbeat counter) for 90 s | Serial or network link between gateway and controller cut; controller rebooting | Device `comm_loss` with `reason: downstream_link`; points `comm_fail`; point alarms suppressed | Exactly 1 device `comm_loss` WO; 0 process WOs; recovery note within 30 s of revert |
| Duplicate alarm storm | Sim chatters `freeze_stat` every 0.5 s for 60 s, and webhook-tap replays each delivery 5 times | Chattering contact, loose wiring, retry loops, two integrations on one CMMS | Debounce; flag `chattering`; one webhook per occurrence | Exactly 1 open WO for `(site, ahu-1/freeze_stat, freeze_stat_trip)`; CMMS `stats` shows replays rejected; webhook-tap count matches bridge's sent count |

### Fault roadmap

| Fault | Layer | Target version | What it proves |
| --- | --- | --- | --- |
| Stale data (comm OK, values frozen) | Device | v2 | Stale-data check, quality `stale` |
| Modbus exceptions 02, 04, 06; partial reads | Device | v2 | Per-point error handling, no whole-device failure on one bad register |
| Slow device / timeouts / poll overrun | Network | v2 | Timeouts, overrun metric, no goroutine pile-up |
| Webhook outage, then recovery | Transport | v2 | Durable outbox, no lost or duplicated WOs |
| Bridge restart mid-alarm | Process | v1 eval (moved, A1) | Alarm state recovery, idempotency across restarts |
| BACnet COV subscription loss or lifetime expiry | Device | v2 | Resubscribe, fall back to polling |
| Scaling errors (×10, °F sent as °C) | Device | v2.x | Plausibility checks, data-quality alarm |
| Register map drift / off-by-one (40001 vs 0) | Device | v2.x | Data-quality detection; runbook for map validation |
| BACnet device instance conflict | Network | v2b (BACnet section) | Detect duplicate instance, refuse ambiguous binding |
| BACnet BBMD / broadcast not crossing subnets | Network | v2b (as FDR expiry) | Discovery diagnostics |
| Modbus unit ID conflict behind a gateway | Device | v3 | Identity check per unit |
| Clock skew, out-of-order events | Clock | v3 | Bridge timestamps, ordering in CMMS |
| Real CMMS: auth expiry, rate limit, schema rejection | Transport | After v2 | Adapter retry, dead-letter, re-auth |
| Whole site drops (power, site router) | Network | v2 | Site-level rollup: one WO per site, not per endpoint (rev 4.3 note) |
| Many sites, thousands of points | Scale | v2 (scale eval) | Generated sites at 50 × 2,000 points. If the plain v1 store or per-alarm timers miss the budget, swap in the atomic sharded store and timer wheel behind the same interfaces (rev 4.2) |
