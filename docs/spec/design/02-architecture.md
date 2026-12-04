# Architecture: interfaces, scale, security

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/02-architecture.md`. Canonical source: this file. 

### Plugin interfaces

Plugins register at compile time (`init()` into a registry, selected by YAML `driver:` and `family:`). Go's `plugin` package (.so) is rejected: it needs cgo, exact toolchain matches and breaks static images. Out-of-process plugins over gRPC stay possible later behind the same interface.

```go
// Protocol plugin: Modbus TCP in v1, BACnet/IP in v2.
// One Session per endpoint (host:port), NOT per device: devices behind a
// gateway share it and are addressed by unit ID (rev 2, review A3).
type Driver interface {
    Name() string
    Limits() ReadLimits // e.g. Modbus: 125 regs, 2000 coils per read [VERIFY]
    Open(ctx context.Context, ep EndpointConfig) (Session, error)
}

type EndpointConfig struct {
    Address       string        // host:port
    MaxConns      int           // default 1; many gateways allow only a few
    MinRequestGap time.Duration // pacing for slow gateways
    Timeout       time.Duration
}

type Session interface {
    // Read executes requests already built by the core read planner.
    Read(ctx context.Context, unit UnitID, reqs []ReadRequest) ([]RawResult, error)
    Health() LinkHealth // state, last good read, error counters
    Close() error
    // No write method in v1. Writes are not compiled into the driver (C3).
}

// Device family plugin: elevator, ahu; later chiller, VAV, etc.
type Family interface {
    Name() string
    ValidateMap(m PointMap) error  // required points present, types sane
    DefaultRules() []RuleSpec      // family alarm rules, overridable in YAML
    DefaultSuppressions() []Suppression // consequential-alarm rules (T1)
}

// Alarm rule kinds: threshold, state, mismatch, deviation, rate, range, stale.
type RuleKind interface {
    Name() string
    Compile(spec RuleSpec) (Rule, error)
}
```

**Read planner (core, driver-agnostic):** it groups a device's points by table, merges addresses into contiguous reads up to the driver's `Limits()`, and bridges gaps only up to the device's `max_gap`, because some devices throw exception 02 when a read spans unmapped addresses (A4).

### Scale constraints (design now, build when the scale eval demands it)

- Point identity is always `site/device/point`, for example `site-001/ahu-1/sat`. No global point names.
- One poll loop per device; concurrency is capped per endpoint (`max_conns`). The first poll is jittered across the interval so sites don't burst together (A8).
- **Later (v2, when the scale eval demands it):** each point holds an immutable value record swapped with `atomic.Pointer`, so readers never take a lock, and the store is sharded by site (A10). **v1 (rev 4.2):** one `sync.RWMutex` map behind the same `PointStore` interface.
- Alarm rules run on changed values. **Later (v2):** time-based rules share one timer wheel per shard ticking at 1 s (A7). **v1 (rev 4.2):** one `time.Timer` per pending alarm behind a `Scheduler` interface.
- The notifier uses an `Outbox` interface: a bounded in-memory queue in v1 and a durable store in v2. Queues are per alarm key and ordered (see Webhook). One shared `http.Client` with keep-alive and a global in-flight cap (default 8) (A11).
- **Metrics rule:** Prometheus labels are site and device only, never point (A5). Poll overrun, read errors, queue depth and webhook outcomes are all per device.
- `/status` returns site and device summaries. `/status/devices/{id}` returns points, paginated (A6).
- Config is per-site YAML files loaded from a directory, so adding a site means adding a file. Each file carries a `schema_version`, and the config hash is logged and shown in `/status` (C8).
- Logs are structured JSON (`log/slog`) carrying site, device and point (C9).

### Security and client-site deployment (rev 2)

| Concern | v1 design | Review ref |
| --- | --- | --- |
| Can it move equipment? | No. The Modbus driver contains no write function codes (05, 06, 15, 16, 22, 23), and an eval asserts that no write frame ever crosses faultbox. | C3 |
| Egress from the BAS network | HTTPS only, `HTTPS_PROXY` honoured, custom CA bundle; outbound only | C1 |
| Exposed endpoints | `/status`, `/debug/raw` and `/metrics` bind to localhost by default; remote access needs a bearer token | C4 |
| State-changing endpoints | Only `/api/v1/shelves` (rev 4.3, S5). Always token-protected. It changes what the bridge reports, never the equipment | S5 |
| Secrets | Webhook HMAC secret and tokens come from env or a file, never from YAML | (industry norm) |
| Install on locked-down sites | Docker for the demo; a static binary with systemd and Windows service wrappers at v1.0 | C5 |
| Supportability | `schema_version`, config hash in logs and `/status`, slog JSON logs | C8, C9 |

### Why 50 sites × 2,000 points

The target is sized to look like a mid-size integrator's monitored portfolio, not one building. It is a design load to keep in mind, not a v1 test.

| Figure | Value | Basis |
| --- | --- | --- |
| Points per site | 2,000 | A mid-size commercial building runs a few hundred to several thousand BAS points (industry norm, rough) |
| Sites | 50 | Big enough that per-site shortcuts break, small enough for one bridge process (my read) |
| Total points | 100,000 | 50 × 2,000 |
| Point reads at 5 s / 60 s poll | 20,000/s / ~1,667/s | 100,000 ÷ interval |
| Modbus requests at 5 s / 60 s, if ~50 points per coalesced read | 400/s / ~33/s | Coalescing assumption (my read) |
| Point store memory at ~300 B per point | ~30 MB | Estimate (my read) |

What it changes now: no goroutine per point, register coalescing from day one, per-gateway concurrency limits, the metrics label rule and a poll-overrun metric. These are cheap and they are about correctness. What waits (rev 4.2): the lock-free store, the timer wheel and sharding are built only when a v2 scale eval (generated sites at the target load) fails on the plain v1 versions. The interfaces (`PointStore`, `Scheduler`) are fixed in v1 so the swap touches nothing else. Interview story: the eval told us when to optimize.
