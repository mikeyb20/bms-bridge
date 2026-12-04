# Learning docs

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/12-learning-docs.md`. Canonical source: this file. 

## Learning docs (rev 3)

The docs double as a course. Each system is explained so that Michael can learn it and defend it in an interview: what it is, how it talks to its neighbours, why it was the most efficient choice, and what we would do to improve it.

### Structure

| Path | Content | Written in |
| --- | --- | --- |
| `docs/learn/00-tour.md` | Whole-system tour: one diagram, one fault followed end to end from sim to work order | M1 |
| `docs/learn/modbus.md` | Registers vs coils, function codes, word order, gateways and unit IDs, why polling | M1 |
| `docs/learn/point-mapping.md` | Raw register to named point: scale, invert, quality, units | M1 |
| `docs/learn/alarms.md` | Debounce, deadband, suppression, chattering, and why one cause = one WO | M1 |
| `docs/learn/webhooks-idempotency.md` | Delivery guarantees, retries, ordering, idempotency keys | M1 |
| `docs/learn/sqlite-dedup.md` | Partial unique index vs app-level checks, transactions, WAL | M1 |
| `docs/learn/faults-and-evals.md` | Fault layers, black-box testing, why the evals live in another repo | M1 |
| `docs/learn/elevator-io.md` | Elevator subsystems and their I/O, what each tells a mechanic (from the I/O catalogue) | M1 |
| `docs/learn/ahu-basics.md` | AHU sequence, each point's job, the standard failures | M1 |
| `docs/learn/scaling.md` | The 50 × 2,000 target, where the time goes, what breaks first | M2 |
| `docs/learn/bacnet.md` | Objects and properties, COV vs polling, BBMD, Lift object | M2 |
| `docs/adr/NNNN-<decision>.md` | One Architecture Decision Record per real choice | As decided |

### Template for every learn page

1. **What it is.** Plain language, no jargon in the first paragraph.
2. **Where it sits.** A diagram showing its neighbours.
3. **How it interacts.** What goes in, what comes out, and what happens on failure.
4. **Why we chose it.** An alternatives table with an efficiency column (CPU, network, latency, build effort, operational effort).
5. **Limits.** Where it stops being the right choice.
6. **How we'd improve it.** Concrete next steps, linked to the roadmap.
7. **Try it.** One or two commands against the compose stack.
8. **Interview check.** 3 to 5 questions you should be able to answer after reading.

ADRs use the same "why" and "improve" sections, plus Context, Options, Decision and Consequences. The first ADRs come straight from this spec: compile-time plugins, endpoint sessions, two-layer dedup, the separate evals repo, the pure-Go SQLite driver, and read-only by construction.

**Rule:** a PR that changes a component updates its learn page in the same PR. A CI docs check in the bridge repo fails if a page is missing a template heading or has a broken link.
