# YAML point map

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/06-yaml-point-map.md`. Canonical source: this file. Machine-checkable form: `contracts/device-map.schema.json` (evals repo).

### YAML point map

Addresses are zero-based protocol offsets, written explicitly. The 40001-style one-based convention is a classic field error, and it is on the fault roadmap.

```yaml
schema_version: 2
device:
  id: ahu-1
  site: site-001
  asset_id: AHU-01          # CMMS asset (C2)
  location: "Penthouse mech room"
  family: ahu
  driver: modbus-tcp
  endpoint: {id: ahu-1, address: faultbox:1502, max_conns: 1, min_request_gap: 20ms, timeout: 1s}  # id shared by devices on one gateway (rev 4.3, S2)
  unit_id: 2
  poll: {interval: 5s, max_gap: 8}
  encoding: {byte_order: big, word_order: big}   # ABCD
  cmms_priority_map: {critical: P1, high: P2, low: P4}
  timezone: America/Toronto   # rev 4.3, S7; wire stays UTC
points:
  - id: sat
    name: Supply Air Temp
    source: {table: input, address: 100, type: float32}
    units: degC
    range: {min: -40, max: 80}
    tags: [supply, air, temp, sensor]
  - id: filter_dp
    source: {table: input, address: 110, type: int16}
    scale: 0.1               # raw x 0.1 = Pa (T7)
    offset: 0
    units: Pa
  - id: freeze_stat
    source: {table: discrete, address: 3, type: bool}
    invert: true             # NC contact: open = tripped, wire break = trip (T6)
  - id: fan_cmd
    source: {table: coil, address: 0, type: bool}
  - group: counters
    poll: 60s                # per-group override (T9)
    points:
      - id: run_hours
        source: {table: input, address: 200, type: uint32}
        units: h
alarms:
  - id: fan_fail
    kind: mismatch
    points: {cmd: fan_cmd, status: fan_status}
    expect: equal
    on_delay: 60s
    priority: high
    work_order: true
    suppressed_by: [freeze_trip]
```

Enum points carry `states:` (for example `{0: idle, 1: up, 2: down}`), so the CMMS and `/status` show words (T8). `raw_min`/`raw_max` scale a raw count linearly onto `range` (4–20 mA style): `raw_min` maps to `range.min`, `raw_max` to `range.max`. They replace `scale`/`offset` for that point (D-41). A raw value more than `raw_tolerance_pct` of the raw span (default 2.5 % [ASSUMED]) outside `raw_min`…`raw_max` sets quality `bad`, not `decode_suspect`: in the field that is an open loop, shorted loop or failed transmitter, and the RUNBOOK sends the tech to the wiring and the sensor. `decode_suspect` stays for decoding faults caught by the engineering-unit `range` and monotonic checks (word order, wrong scale). Point alarms on a `bad` point are held and the device raises `data_quality`, as for any bad-quality point.

Optional `link_health:` (rev 4.3, S3) names a point the gateway provides to prove its link to the controller; see [15-site-operations.md](15-site-operations.md). Rules take an optional `shelvable:` (default true; S5).

Tags are free-form now and can be aligned to Project Haystack or Brick later without a schema break.
