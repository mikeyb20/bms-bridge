# Learning pages

Each page follows the same template (design/12): What it is · Where it sits · How it interacts · Why we chose it · Limits · How we'd improve it · Try it · Interview check. A PR that changes a component updates its page.

| Page | Covers | Status |
| --- | --- | --- |
| [containers-and-ci.md](containers-and-ci.md) | Images, compose, healthchecks, the eval gate | M-02 |
| [dev-workflow.md](dev-workflow.md) | How a change gets from idea to main: commands, fences, proof | Workflow setup |
| 00-tour.md | Whole system, one fault end to end | Planned (M-22) |
| [modbus.md](modbus.md) | Registers, function codes, gateways, the read planner, `bridge validate` | M-04 |
| [point-mapping.md](point-mapping.md) | Poller, decoder, PointStore, `/status` and `/metrics` | M-05 |
| alarms.md | Debounce, suppression, chattering, one cause = one WO | Planned (M-07) |
| webhooks-idempotency.md | Retries, ordering, idempotency keys | Planned (M-08) |
| [sqlite-dedup.md](sqlite-dedup.md) | cmms-mock: signatures, receipts, partial unique index, ordering | M-06 |
| faults-and-evals.md | Fault layers, black-box testing, separate repo | Planned (M-22) |
| elevator-io.md | Elevator subsystems and what each signal tells a mechanic | Planned (M-11) |
| ahu-basics.md | AHU sequence and standard failures | Planned (M-11) |
