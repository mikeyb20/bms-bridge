# Modbus TCP, the read planner and `bridge validate`

## What it is

Modbus is the oldest common language between building controllers and the systems that watch them. A controller exposes four numbered tables of values; a client asks "give me 10 values from table X starting at address Y" and the controller answers. Nothing is pushed: the client has to ask, over and over. Modbus TCP wraps those questions in a 7-byte header and sends them over an ordinary network connection, usually to port 502.

The bridge only ever asks questions. It cannot change a value in a controller, because the code that would build a "write" request does not exist in it.

## Where it sits

```mermaid
flowchart LR
  Y[configs/*.yaml] --> L[config.Load<br/>schema + cross-checks]
  L --> P[planner<br/>points to requests]
  P --> S[modbus session<br/>one per endpoint]
  S -->|FC 01-04 only| G[gateway or controller :502]
  G -->|unit 1| E[elevator controller]
  G -->|unit 2| A[AHU controller]
  L --> V[bridge validate<br/>prints the plan, no sockets]
```

## How it interacts

**The four tables and their read codes**

| Table | Holds | Read function code | Typical use |
| --- | --- | --- | --- |
| coil | 1 bit, writable by a master | 0x01 | Commands, e.g. `fan_cmd` |
| discrete | 1 bit, read-only | 0x02 | Contacts, e.g. `freeze_stat`, `running` |
| holding | 16-bit register, writable | 0x03 | Setpoints, e.g. `sat_sp` |
| input | 16-bit register, read-only | 0x04 | Measurements and states, e.g. `sat`, `car_position` |

A 32-bit value (float32, uint32) takes two registers. Which register holds the high half is the **word order**: ABCD is big-endian words, CDAB swaps them. Our AHU is ABCD and our elevator is CDAB on purpose, because getting that wrong is a classic commissioning fault (a temperature of 21.5 °C reads as 1.4e-41 or 4.2e+12).

**Addresses are zero-based.** Old documentation writes "40001" for the first holding register. The YAML always uses the protocol offset (0). A 40001-style number is still a legal address (the schema allows 0–65535), so the config can't catch it; the map-agreement eval (AC-07) does, by diffing our YAML against the simulator's own map.

**One frame on the wire** (read 2 input registers at 100 from unit 2):

```
00 07 | 00 00 | 00 06 | 02 | 04 | 00 64 | 00 02
tid     proto   length  unit  FC   start   quantity
```

The answer echoes the transaction id, unit and function, then a byte count and the data. If the controller refuses, the function comes back with the top bit set (0x84) and an **exception code**:

| Code | Name | What a technician should think |
| --- | --- | --- |
| 0x02 | Illegal data address | The map reads something the device doesn't have, or a read bridged a gap it won't allow |
| 0x04 | Server device failure | The controller itself is unhappy |
| 0x06 | Server busy | Slow down: raise `min_request_gap` |
| 0x0A | Gateway path unavailable | Gateway is up, the line behind it is not |
| 0x0B | Gateway target failed to respond | Gateway is up, the controller behind it is silent ("downstream link lost") |

**Sessions.** The bridge keeps one session per *endpoint* (host:port), not per device. Two elevator controllers behind one gateway share it and are told apart by unit id. `max_conns` caps how many TCP connections the session opens (many gateways accept only one or two), `min_request_gap` spaces requests out, and `timeout` bounds each one. On a timeout or a malformed reply the connection is closed, because a late answer could otherwise be read as the answer to the next question.

**The read planner** groups a device's points by table, sorts them, and merges neighbours into one request while the request stays within the driver's limits (125 registers, 2000 bits) and the run of unmapped addresses between two points is at most `max_gap`. Fewer requests means a faster poll; but some devices answer exception 02 if a request covers addresses they don't implement, so `max_gap` defaults to 0.

**After the read.** The poller sends each device's planned requests through its endpoint session on a timer, and the decoder turns the answers into named points: see [point-mapping.md](point-mapping.md).

**`bridge validate`** runs the same loader and planner as start-up and prints the plan, without opening a socket. If validate passes, the bridge will start with exactly that plan.

## Why we chose it

| Choice | CPU | Network | Latency | Build effort | Ops effort | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| **Own read-only client (ADR 0002)** | Minimal | One request per merged block | One round trip per block | ~400 lines + tests | None | Chosen: read-only is provable from one file |
| Library (simonvetter, grid-x) | Same | Same | Same | Less code | None | Rejected: write functions ship in the binary |
| Per-device connections | Same | More TCP connections | Same | Simpler | Gateways reject extra connections | Rejected: real gateways cap connections |
| One request per point | Same | 5–10× more requests | Poll time grows with points | Trivial | Slow gateways overrun | Rejected: doesn't scale to 2,000 points |

## Limits

- Polling only. A value that flips and flips back between polls is missed; that's what event-capable protocols (BACnet COV, v2) fix.
- One request at a time per connection. Modbus TCP allows several in flight (transaction ids exist for that), but many gateways handle them badly.
- No RTU or serial. Real sites sometimes put a serial-to-TCP converter in front of RTU devices; that works if the converter speaks Modbus TCP.
- Request limits (125/2000) are from the Modbus spec as remembered and matched against another implementation; still marked [VERIFY] against the PDF (Q-07).

## How we'd improve it

- Pipeline requests when the scale eval (v2) shows poll time is the bottleneck.
- Learn per-device `max_gap` automatically: start wide, narrow when a device answers 02.
- Add `byte_order`/`word_order` auto-detection hints to `validate` by reading a known-value register.

## Try it

```sh
go run ./cmd/bridge validate configs/demo          # the read plan, no network
go run ./cmd/bridge validate internal/config/testdata/bad-shared-address   # exit 1, names file and field
go test ./internal/driver/modbus -run TestReadAllTables -v   # our client against a reference server
```

## Interview check

1. Why does the bridge keep one session per gateway rather than per device, and what does the unit id do?
2. A float reads 4.2e+12 on site. What's your first suspicion and how do you confirm it?
3. Exception 0x0B on every request to one unit, while other units on the same gateway are fine. What's broken?
4. Why can't merging requests always be maximal? What does `max_gap` trade off?
5. How would you prove to a client that this system cannot write to their elevator controller?
