# Evals and separation

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/13-evals.md`. Canonical source: this file. Contracts live in the evals repo: `bms-bridge-evals/contracts/`.

## Evals and separation

The evals are a separate repo, built by a separate agent, that tests the bridge only as a black box. The builder can read it, cannot change it, and cannot change anything that decides whether a fault really happened.

### What each side owns

| Owner | Repo | Owns |
| --- | --- | --- |
| Builder agent | `bms-bridge` | `bridge`, `cmms-mock`, point maps, RUNBOOK.md, demo compose |
| Eval agent | `bms-bridge-evals` | Simulators, faultbox, webhook-tap, faultctl, harness, scenarios, `contracts/` |
| Michael | Both | Contracts approval, CODEOWNERS, branch rules, evals release tags |

### How separation is enforced

| Control | Stops |
| --- | --- |
| Separate repo; builder token has read-only access to `bms-bridge-evals` | Editing evals, sims or fault behaviour |
| Contracts (OpenAPI for CMMS, `/status`, faultctl; JSON Schema for YAML maps and webhook) live in the evals repo | Moving the goalposts by editing the spec it is tested against |
| Harness imports no bridge package; a CI step fails if `go list -deps` shows the bridge module | White-box shortcuts |
| Harness talks only to compose, faultctl, `/status`, `/metrics`, the CMMS API and webhook-tap | Testing internals instead of behaviour |
| webhook-tap counts every real delivery independently of the CMMS | A CMMS that reports dedup it did not do |
| Bridge has no fault awareness; scenarios randomize target device, start time and seed | Special-casing a known scenario |
| Bridge PRs run evals at a pinned evals tag; result is a required check | Merging red, or swapping in a weaker evals version |
| CODEOWNERS on `.github/workflows/**` and the evals pin in `bms-bridge`, owner Michael, code-owner review required | Builder editing the gate |
| Required check bound to the evals workflow's app, not any status | Builder posting a fake green status |

The last three rely on branch protection or rulesets. Both repos are public (D-03), so these are available on GitHub Free.

### Harness flow per scenario

1. `docker compose -p eval-<scenario>-<seed> up` with the bridge image pinned by commit SHA.
2. Wait for all health checks; assert baseline: 0 open WOs, all devices `up`.
3. Apply the fault through faultctl; wait up to the scenario timeout.
4. Assert the fault-state expectations (v1 faults table).
5. Revert; assert recovery expectations; assert no extra WOs appeared.
6. Collect logs, `/status`, CMMS dump, webhook-tap log; tear down.

Output is JUnit XML plus a JSON summary. Pass/fail only, no scores. CI runs on every bridge PR and nightly on `main`.

### Eval coverage (rev 2)

Faults alone don't catch leaks. v1 evals also prove that normal operation is quiet, that every rule fires and clears, and that the bridge never writes.

| Eval | Asserts | Review ref |
| --- | --- | --- |
| 3 v1 fault scenarios | v1 faults table | (rev 1) |
| Steady-state soak, 15 min | 0 work orders, 0 data-quality flags, no poll overrun | U2 |
| Per-rule fire and clear | Each v1 rule opens exactly 1 WO when driven by the sim, and sends `cleared` when released | U2 |
| Consequential suppression | Freeze trip yields 1 WO, not 4; entrapment suppresses its dependents | T1 |
| Restart mid-alarm | Bridge killed while an alarm is active; after restart, still 1 open WO; a new occurrence after close opens a new WO | A1 |
| Webhook ordering | webhook-tap delays `active` and lets `cleared` pass; CMMS ends with the correct state and `last_seq` | A2 |
| No-write guarantee | faultbox sees 0 frames with function codes 05, 06, 15, 16, 22 or 23 across the whole run (D-34) | C3 |
| Decode vectors | Every byte and word order, `scale`, `offset` and `invert`, checked via `/debug/raw` against `/status` | U3 |
| Map agreement | The sims publish their own register map; the harness diffs it against the bridge's YAML before any scenario runs | U4 |
| Endpoint exposure | `/debug/raw` refuses remote calls without a token; `/api/v1/shelves` refuses every call without a token, local or not | C4, S5 |
| Watchdog (rev 4.3) | Bridge stopped: 1 `monitoring_offline` WO per site within `heartbeat_timeout`; restarted: "restored" note | S1 |
| Reconcile (rev 4.3) | CMMS down past all retries while an alarm goes Active, then back: the WO exists after the next heartbeat. Bridge restarted while Active, condition clears: the WO gets one "no longer active" note | S1, S4 |
| Gateway rollup (rev 4.3) | Two devices behind one endpoint, endpoint dropped: exactly 1 `_link` WO naming both; 0 device or point WOs. One unit silent while the other answers: 1 device WO | S2 |
| Never-reachable device (rev 4.3) | Device down before bridge start: `comm_loss` within 3 poll cycles | S2 |
| Shelve (rev 4.3) | Shelved AHU with freeze trip and fan fail: 0 WOs, 2 shelve events; shelved elevator with entrapment: 1 WO; shelve expires: alarms resume after on-delay; restart ends the shelve | S5 |
| Event-only (rev 4.3) | Fire service Phase I: 0 WOs, 1 event in `/api/v1/events` | S6 |
| Clock drift (rev 4.3) | Apparent offset of 2 min: warning and `clock_skew` event; of 10 min: `clock_skew` WO opened by the CMMS. The offset is injected by webhook-tap as a time-shift lens (re-signs X-Timestamp shifted back, shifts `server_time` forward); neither cmms-mock nor the bridge has a clock setting (D-40) | S7, D-39 |
| Pre-flight (rev 4.3) | `bridge validate` exits 0 on the eval site files and non-zero on each seeded broken file (bad address, unknown point in a rule, shared address with different endpoint ids) | S9 |
| Condition vectors (rev 4.3) | Every row of `contracts/condition-vectors.json` gives the expected result through the bridge | Decision 27 |

### Making evals deterministic (rev 4)

An eval that flakes gets ignored, and an ignored eval is a leak. Four rules:

1. **Compressed timers through config, not test flags (R15).** The evals repo owns its own site YAML, where a 15 min delay becomes 15 s and 4 h becomes 40 s. The bridge reads it like any other site file. One real-timer soak with production YAML runs nightly, not on PRs.
2. **Scripted, seeded sims (R16).** Every scenario is a file with a timeline of point states and fault actions. The seed fixes the jitter, so a failure replays exactly.
3. **Eventually-within, from config.** Each assertion waits at most `on_delay + 3 × poll interval + webhook budget`, computed from the YAML in use. No hand-tuned sleeps.
4. **Coherent sims without a state machine (rev 4.2).** v1 sims play scripted timelines. A `scenario-lint` step rejects impossible combinations before a run (for example running with doors open, in door zone while between floors, fan proven with the command off and no hand flag). That gives the same guarantee as a full elevator state machine at a fraction of the code. A state machine is reconsidered only if the diagnostic tier (v1.x) needs it.

### Eval integrity (rev 5, D-32)

Passing evals prove nothing unless the evals can fail. Three rules:

1. **Planted-bug check (mutation testing by hand).** The evals repo keeps a catalogue of patches, each planting one known bug into a copy of the bridge source at the commit under test: `boot_id` left out of the idempotency key; `seq` ordering dropped; last value served as `good` during comm loss; suppression skipped; a hidden Modbus write (FC 06); chattering detection disabled; `link_health` ignored; shelve hiding entrapment; heartbeat never sent; enum words mapped off by one. CI builds each mutant and runs the full suite. Every mutant must turn at least one eval red. A survivor is a missing eval and blocks v1 until one is written. The catalogue lives only in the evals repo, so the builder can't tune code to it; it grows with each new feature.
2. **Nightly flake hunt.** PRs run each scenario once at a fixed seed. Nightly, every scenario runs 5 times with fresh random seeds. A failure is filed as an evals-repo issue with its seed, which replays it exactly.
3. **Flake rule.** A flaking eval is an evals-repo bug. The check stays required; no quarantine, no automatic retry, no "re-run until green".

The v2 eval side adds a UDP, BVLC-aware proxy (BBMD and fault injection for BACnet/IP) beside faultbox. BACnet sims may use the open-source C BACnet Stack, because the eval repo is free to pick its own language (R18).
