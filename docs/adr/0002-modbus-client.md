# ADR 0002 · Modbus TCP client: write our own read-only client

Status: **Accepted** 2026-12-04 by Michael (proposed by builder 2026-12-03) · Settles: Q-04 · Blocks: M-04
Decision recorded by Michael on the ADR card, 2026-12-04. Spec: [Q-04](../spec/open-questions.md), NF-01, AC-01, D-34.

## Decision

Write a small Modbus TCP client in `internal/driver/modbus` that can only build function codes 01, 02, 03 and 04. Use `github.com/simonvetter/modbus` (MIT) as a **test-only** dependency: its server is the reference peer in our unit tests, so our client is checked against someone else's implementation, not only our own.

## Context

- NF-01 / AC-01: the bridge is read-only toward equipment. "No Modbus write FCs or BACnet write services in the binary."
- The bridge needs: MBAP framing, transaction IDs, one session per endpoint (several unit IDs behind one gateway), timeouts, exception responses, reconnect. It does not need RTU, serial, or a server.
- The read planner (M-04) owns coalescing and per-request limits, so the client only sends the requests it is handed.

## Options

| Option | Licence (checked from the module zip on proxy.golang.org, 2026-12-03) | Latest | Write FCs in the package (05/06/15/16/22/23 per D-34) | Fit |
| --- | --- | --- | --- | --- |
| **A. Own read-only client** (~300–400 lines) | MIT (ours) | — | None: the encoder has no case for 05/06/15/16/22/23 | Read-only is provable by reading one file; we own timeouts and reconnect |
| B. simonvetter/modbus | MIT | v1.6.4 (2025-11-06) | Yes: `WriteCoil`, `WriteRegister(s)`, `WriteFloat32` and more | Good, well-used API; we would have to wrap it and trust the linker to drop write code |
| C. grid-x/modbus (goburrow fork) | BSD-3-Clause | v1.5.1 (2026-09-04) | Yes | Active; same wrap-and-trust problem |
| D. goburrow/modbus | BSD-3-Clause | v0.1.0 (2018) | Yes | Unmaintained since 2018: rejected |

## Why A

1. **The safety claim gets stronger and easier to show.** With A, "the bridge cannot write" is a property of the code: there is no function anywhere in the binary that can build a write frame. With B or C it is a property of our wrapper plus the Go linker's dead-code removal, which is real but is not something you can point to in an interview or an audit. Elevator monitoring is exactly where a reviewer will ask "can this thing move the car?"
2. **The scope is small.** Read-only Modbus TCP is four request PDUs, one response parser per pair, MBAP header, exception codes. The hard parts of a Modbus library (RTU timing, serial, server side) are the parts we don't need.
3. **Control over field behaviour.** Comm-loss detection (NF-03), per-endpoint sessions with several unit IDs, and transaction-ID mismatch handling are things we want to tune and log our own way. Wrapping a library means working around its reconnect and locking choices.
4. **Learning value.** Michael gets a byte-level page on MBAP and the read FCs, which is the thing integrators debug with Wireshark on site.

## Consequences

We own a small protocol implementation, so its bugs are ours. How we contain that:

| Risk | Mitigation |
| --- | --- |
| Our own protocol bugs | Unit tests run our client against the simonvetter server (test-only import, never in the binary); table tests for every exception code; fuzz test on the response parser |
| Interop with odd devices | v1 targets the eval sims; B1 bench (real PLC) is the field check. Gateway quirks become config flags, not code forks |
| Proof the dependency stays test-only | CI step: `go list -deps ./cmd/...` must not contain `simonvetter` |
| Proof no write FC exists | Unit test greps the driver package for FC 05/06/15/16/22/23 constants (D-34); the eval (AC-01) checks no write frame crosses faultbox |

## Facts checked

- Per-request limits (Q-07): 125 registers for FC 03/04, 2000 bits for FC 01/02. Matches the Modbus Application Protocol spec v1.1b3 §6.1 to 6.4 from memory, and simonvetter's client enforces the same numbers (`client.go`, checks at `quantity > 125` and `quantity > 2000`). I could not open the modbus.org PDF from this environment, so Q-07 stays **[VERIFY]** against the PDF; AC-04 tests the configured value either way.

## What we'd improve later

- Pipelining several requests per TCP connection (transaction IDs make it legal) if the v2 scale eval shows poll latency is the bottleneck.
- Modbus RTU-over-TCP or serial only if a real site needs it; that is where a library starts to pay for itself.
