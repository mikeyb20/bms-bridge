bms-bridge · Open questions · Updated 2026-12-03 · Owner: Michael

# Open questions

| ID | Question | Default | Blocks | Status |
| --- | --- | --- | --- | --- |
| Q-01 | Signal metric: how many applications should the project be attached to? | 10 | — | Closed (D-29) |
| Q-02 | Kill criteria | Answered 2026-12-03 ([D-31](decisions.md)) | — | Closed |
| Q-03 | Target employer type | Integrators ([D-31](decisions.md)) | — | Closed |
| Q-04 | Modbus client: write our own or use an existing Go library? Candidates and licences [VERIFY] | ADR 0002 by the builder, reviewed by Michael | M-04 | Open |
| Q-05 | Condition engine: expr-lang/expr or cel-go behind `ConditionEngine` | ADR 0001 by the builder; licences [VERIFY] (believed MIT and Apache-2.0) | M-12 | Open |
| Q-06 | Which CSA B44 clause covers emergency communication, and which edition TSSA enforces in Ontario? | Disclaimer cites no clause until verified | — (F-22 text only) | Open |
| Q-07 | Confirm Modbus per-request limits (125 registers, 2000 coils) against the Modbus spec | Use them; AC-04 tests the configured value | — | Open [VERIFY] |
| Q-08 | Is there a mature Go BACnet client for the read-only subset? (R-01) | Spike before M2a; fallback: our own thin client | M2a | Open |
| Q-09 | GitHub settings: can the required check be bound to the evals app on these public repos? | Yes (public repos on Free support rulesets) [VERIFY when setting up] | M-02 | Open |
| Q-10 | Approve the spec for scaffold? | Approved 2026-12-03 | — | Closed (D-33) |
| Q-11 | Flake policy | Accepted with planted-bug check and nightly flake hunt | — | Closed (D-32) |
| Q-12 | Elevator I/O catalogue markup from Michael (field review) | As written | F-30 (v1.x) | Open |
| Q-13 | v1 date 2026-12-09: keep, or move if M-10 isn't green on 2026-12-06? | Move the date, keep the evals | M-23 | Open |
