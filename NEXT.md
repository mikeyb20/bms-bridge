# Handoff (latest session)
- Done: workflow setup, PR 1 (commands, NEXT.md, session protocol, spec refresh to D-41).
- Half-done: workflow setup, PR 2 (guards). Status and resume point: [docs/WORKFLOW-SETUP.md](docs/WORKFLOW-SETUP.md).
- Next: finish setup, then W-001, then W-002 (M-07).

# Queue
Milestone detail stays in [docs/spec/04-build-plan.md](docs/spec/04-build-plan.md); a row here only orders and tracks it. Eval milestones (M-09 rest, M-20, M-21, M-24) are worked in bms-bridge-evals and appear here only as blockers.

| ID | Item | Size | Pri | Status | Lane | Source | Done when |
|---|---|---|---|---|---|---|---|
| W-001 | Config loader rejects unknown keys in an alarm entry (`shelvabel: false`, `on_dealy: 5s` pass today) | S | P1 | queued | cloud or local | ER-BB-1 (bridge half) | `verify W-001`: `bridge validate` exits non-zero and names the file and key; valid maps still pass |
| W-002 | M-07 Alarm engine core: lifecycle, `state` and `mismatch` rules, scheduler, `_link` comm loss | M | P2 | blocked: W-001 | local | M-07 / F-05, F-11 (part) | M-07's "Done when" and `verify M-07` |
| W-003 | Tests and images use one Go version (tests run 1.26, images build with 1.27) | S | P2 | queued; toolchain change, needs Michael's OK | cloud | ER-BB-4 | `go.mod`, `Dockerfile` and CI name the same version and a check fails if they differ |
| W-004 | M-08 Notifier: signed webhooks, idempotency key with `boot_id`, ordered queue, retry, dead-letter | M | P2 | blocked: W-002 | local | M-08 / AC-17 to AC-19 | M-08's "Done when" and `verify M-08` |
| W-005 | Fuzz the config loader and the register decoder, and fuzz nightly in CI | M | P2 | queued; the nightly job edits `.github/` | local | ER-BB-2 | Both fuzz targets run 60 s clean; a nightly job runs every fuzz target |
| W-006 | M-10 Console screens 1, 2 and 4, plus this repo's `screen-check` command. Walking-skeleton gate | M | P2 | blocked: W-004, evals M-09 | local | M-10 / F-18, F-22 (part) | M-10's "Done when"; `screen-check` compares each screen with `/status` at 1280 and 400 px, against simulators only |
| W-007 | M-11 Rule kinds threshold, deviation, range, rate; all v1 points and rules | M | P2 | blocked: W-006 | local | M-11 / AC-10, AC-14 | M-11's "Done when" and `verify M-11` |
| W-008 | M-12 Condition engine, entrapment and stopped-out-of-door-zone rules | M | P2 | blocked: W-007, Q-05 | local | M-12 / AC-12, AC-13, AC-15 | Every condition vector passes; a typo fails at startup |
| W-009 | M-13 Chattering, `decode_suspect`, `data_quality` alarm | M | P2 | blocked: W-007 | local | M-13 / AC-16, AC-29 | M-13's "Done when" and `verify M-13` |
| W-010 | M-14 Gateway rollup, never-reachable devices, `link_health` | M | P2 | blocked: W-007 | local | M-14 / AC-26 to AC-28 | M-14's "Done when" and `verify M-14` |
| W-011 | M-15 Heartbeat, watchdog, reconcile, degraded `/healthz` | M | P2 | blocked: W-006 | local | M-15 / AC-30 to AC-33 | M-15's "Done when" and `verify M-15` |
| W-012 | Alarm contract rejects unknown keys too, with a misspelled-key eval vector; pin bump here | S | P2 | blocked: change and release in bms-bridge-evals (Michael) | cloud | ER-BB-1 (contract half) | Pinned contract has `unevaluatedProperties: false` on `alarms.items`; evals green |
| W-013 | A device whose point has an unknown quality counts as `good` (`DeviceState.Quality` ranks it 0; latent, nothing sets one today) | XS | P3 | queued | cloud | found in setup; NF-13 | `verify W-013` |
| W-014 | Learning pages for buildinfo, clock, contract, health, httpserver, testutil; a lint fails on a missing page | S | P3 | queued | cloud | ER-BB-3; overlaps M-22 / AC-45 | Pages exist; the lint fails when one is removed |
| W-015 | Site deployment section in the spec: update and rollback, diagnostics bundle, endpoint TLS, site network | M | P3 | queued; needs Michael's choices, before any pilot | project-spec | ER-BB-5 | Section approved in `docs/spec/design/15-site-operations.md` with a D-ID |

# Backlog
- M-16 Shelve API and CLI (needs M-12). Elevator entrapment and stopped-out-of-door-zone must be non-shelvable by default in code, not only in YAML (rest of ER-BB-1).
- M-17 Site timezone and clock skew (needs M-15)
- M-18 CMMS recurrence, close, console screens 3 and 5, `/debug/raw` (needs M-10)
- M-22 Runbook, learning pages, README, doc lints (needs M-18)
- M-23 Clean-machine run, demo script and video, tag v1 (needs M-22 and evals M-24)
- Q-13: the v1 target of 2026-12-09 has passed; D-31 says move the date and keep the evals. Needs a new date from Michael.
- `docs/spec/PROJECT-INSTRUCTIONS.md` still names the old v1 date.
- `config.build` is 224 lines, the only function over 100; split it when a change next touches it.

# Done (last 30 days; older rows move to docs/DONE.md)
- Before this list existed: M-02 (PR #1), M-04 (PR #2), M-06 (PR #3), M-05 (PR #4), evals pin v0.1.0 (PR #5)
