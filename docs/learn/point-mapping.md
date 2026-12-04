# Point mapping: from raw register to named point, and the status API

## What it is

A controller answers with bare numbers: input register 100 = `0x414E`, register 101 = `0xD2F2`. Nobody on site can use that. Point mapping turns those numbers into `sat = 12.93 degC, quality good, read 2 s ago` and shows it at a URL. Four small parts do it:

| Part | Package | Job |
| --- | --- | --- |
| Poller | `internal/poller` | Asks each device for its registers on a timer |
| Decoder | `internal/decode` | Turns registers or bits into a typed value using the YAML |
| PointStore | `internal/pointstore` | Holds the latest value and quality of every point |
| Status API | `internal/statusapi` | `/status`, `/status/devices/{site/device}`, `/metrics` |

## Where it sits

```mermaid
flowchart LR
  P[planner<br/>read plan per device] --> L[poller<br/>one loop per device poll group]
  L -->|session.Read| S[modbus session<br/>one per endpoint]
  S --> G[gateway / controller]
  L --> D[decode<br/>type, order, scale, invert, states]
  D --> PS[(PointStore<br/>RWMutex map)]
  PS --> A[status API + /metrics]
  PS -.M-07.-> AL[alarm engine]
```

## How it interacts

**The poller.** Every device has one loop per poll group (a device's main interval, plus e.g. a 60 s group for run-hour counters). Each loop first waits a random time inside its interval, so 100 devices with a 5 s interval spread their reads across the 5 s instead of all firing at once (design/02 A8). Then it sends the whole group's planned requests through the endpoint's shared session and decodes the answers. If a poll takes longer than its interval it counts an **overrun** and starts the next poll at once rather than piling up a backlog.

**What a failure looks like on each point**

| What happened | Device `link` | Point `quality` | Value shown |
| --- | --- | --- | --- |
| Good answer | `up` | `good` | New value |
| TCP connect fails, timeout, garbled reply | `down` | `comm_fail` | Last known value (or null if never read) |
| Gateway answers exception 0x0A / 0x0B on every request | `downstream_down` | `comm_fail` | Last known value |
| One request gets a different exception (e.g. 0x02 illegal address) | `up` | `bad` on that request's points only | Last known value |
| Never polled yet | `connecting` | `stale` | null |

Keeping the last known value matters on site: a tech wants to see "it was 12.9 °C when we lost it", and the quality column says it's no longer current.

**The decoder.** All decoding is driven by the YAML, nothing per device in code:

| YAML | Effect | Example |
| --- | --- | --- |
| `type` | `bool`, `uint16`, `int16`, `uint32`, `int32`, `float32` | `sat`: float32, two registers |
| `word_order` | Which register of a 32-bit pair is the high half | Elevator CDAB: `little` |
| `byte_order` | Swap the two bytes inside every register (16- and 32-bit) | BADC devices: `little` |
| `scale`, `offset` | `value = raw × scale + offset` | `filter_dp`: int16 × 0.1 = Pa |
| `raw_min`, `raw_max` + `range` | Map a raw count span linearly onto `range` instead of scale/offset (D-41). A count more than 2.5 % of the span outside it is `bad` | 4–20 mA transmitter: 4000–20000 counts → 0–500 Pa |
| `invert` | Flip a bit | `freeze_stat` is a normally-closed contact: open = tripped |
| `bit` | Take one bit of a 16-bit register | Status words packing 16 flags |
| `states` | Name the raw integer; unknown values show `unknown(N)` | `mode`: `4 → fire_phase_1` |

A float32 that decodes to NaN or infinity is marked `bad`, not shown: those come from a wrong word order or a sensor fault, never from a real temperature. Values are also cleaned of binary noise: a float32 shows the shortest decimal that is the same float32 (12.854583, not 12.854582786560059) and scaled values are rounded to 12 significant digits (−12.3, not −12.300000000000001). No real reading has more precision than that.

**The PointStore** is one Go map from `site/device` to the device's state, guarded by one `sync.RWMutex`. Pollers take the write lock briefly to swap in a poll's results; readers take the read lock and get a copy, so a slow HTTP client never holds the lock. It sits behind the `PointStore` interface so the v2 lock-free version (per-point `atomic.Pointer`, sharded by site) can replace it without touching the poller or the API (design/02).

**The status API** follows `contracts/bridge-status.openapi.yaml`:

- `GET /status`: bridge id, a fresh random `boot_id` per start, the config hash, and one summary per device (link, worst point quality, last good read, overruns, mode text). Placeholders for the notifier (`queue_depth`, `dead_letters`) and clock check (`state: unknown`) until M-08 and M-17 fill them.
- `GET /status/devices/site-001%2Fahu-1`: every point with value, text, units, quality and time. Paged: 200 points by default, at most 500 a page, with an opaque `next_page_token` (AC-09). Both `site-001%2Fahu-1` and `site-001/ahu-1` work.
- `GET /metrics`: Prometheus text, every series labelled `site` and `device` and nothing else (AC-08).
- Callers on the same machine (loopback) are served; anyone else needs `Authorization: Bearer $BRIDGE_API_TOKEN`. With no token set, remote callers always get 401.

## Why we chose it

| Choice | CPU | Memory | Latency | Build effort | Ops effort | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| **One RWMutex map (v1)** | Lock per poll, tiny | One copy of each value | Readers wait microseconds at most | Smallest | None | Chosen: fine far beyond the v1 demo |
| Lock-free per point (`atomic.Pointer`) | No lock contention | One allocation per update | Readers never wait | More code and tests | None | v2, only if the scale eval (50 sites × 2,000 points) shows contention |
| Goroutine per point | 2,000 goroutines per device | High | — | Simple-looking | Hard to reason about pacing | Rejected: requests must be grouped per device anyway |
| **Hand-written `/metrics` (ADR 0005)** | Negligible | None | — | ~60 lines | None | Chosen: stdlib first, the label rule is enforced in one place |
| `prometheus/client_golang` | Same | Larger binary | — | Less code | None | Deferred until we need histograms |

Labels are `site` and `device` only because Prometheus stores one time series per label combination: a `point` label at the 50 × 2,000 target would be 100,000 series per metric, enough to overload a typical Prometheus. Per-point detail lives in `/status`, which is paged.

## Limits

- A raw count outside the `raw_min`…`raw_max` span is `bad`, not `decode_suspect` (D-41): on site that means an open or shorted 4–20 mA loop or a dead transmitter, so the tech goes to the wiring, not the map. `decode_suspect` (engineering-unit range and monotonic checks: wrong word order, wrong scale) arrives in M-13. The 2.5 % tolerance is fixed until per-point `raw_tolerance_pct` lands in the contract.
- `active_alarms` is always 0 and `alarms` is empty until the alarm engine (M-07).
- A single poll group read is all-or-nothing per request; if a 40-register request gets exception 02, all 40 points go `bad`. Narrow `max_gap` to isolate the bad address.
- The demo bridge in compose shows the AHU only once the evals pin moves to a lab with real sims (evals M-03); with the M-01 placeholders every link reads `down`.

## How we'd improve it

- Swap the map for the lock-free store when the v2 scale eval asks for it.
- Add a poll-duration histogram per device (needs either `client_golang` or a hand-written histogram).
- Give `/status/devices/{id}` an ETag so the console (M-10) can skip unchanged pages.

## Try it

```sh
go test ./internal/poller -run TestLinkLoss -v        # comm_fail keeps the last value, then recovers
go test ./internal/statusapi -run 'AC0[89]' -v        # metrics labels, pagination
go test ./cmd/bridge -run TestRunServesLiveStatus -v  # the real demo map against a local Modbus sim
docker compose up --build --wait
curl -s -H "Authorization: Bearer demo-only-change-me" localhost:8080/status/devices/site-001%2Fahu-1
```

## Interview check

1. A point shows `comm_fail` with a value of 12.9. What does that tell the tech, and why not show null?
2. Why can't `/metrics` carry a `point` label, and where does per-point detail go instead?
3. Two hundred devices all have a 5 s poll. What happens at start-up without jitter?
4. A float reads NaN after commissioning. Is that a sensor fault? What else would you check first?
5. Why do readers of the PointStore get a copy rather than a pointer into the map?
