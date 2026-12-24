bms-bridge · Decisions · Updated 2026-12-03 · Owner: Michael

# Decisions

IDs are fixed and never renumbered. D-01 to D-28 carry over from the rev 4.x log with the same numbers. Builder implementation choices go in `bms-bridge/docs/adr/`.

| ID | Date | Decision | Reason | Supersedes |
| --- | --- | --- | --- | --- |
| D-01 | 2026-11-24 | **Evals visible to the builder?** Read-only | Michael's call |  |
| D-02 | 2026-11-24 | **Second repo or CODEOWNERS in one repo?** Second repo (`bms-bridge-evals`) | Michael's call |  |
| D-03 | 2026-11-24 | **Public or private?** Public, both repos | Michael's call |  |
| D-04 | 2026-11-24 | **Repo names** `bms-bridge`, `bms-bridge-evals`, both created | Michael's call |  |
| D-05 | 2026-11-24 | **Scale target** 50 sites × 2,000 points | Michael's call |  |
| D-06 | 2026-11-24 | **Extra elevator modes (fire service Phase I/II, inspection, out of service)** Included | Michael's call |  |
| D-07 | 2026-11-24 | **Fire service = event only, no work order** Yes | Michael's call |  |
| D-08 | 2026-11-24 | **License** MIT | Michael's call |  |
| D-09 | 2026-11-24 | **Simulators and fault lab owned by the eval side** Yes | Michael's call |  |
| D-10 | 2026-11-24 | **Eval effort vs build effort** Eval rigour outranks build speed: a smaller bridge that is provably right beats more features with leaks | Michael's call |  |
| D-11 | 2026-11-24 | **Demo video** Michael records; Claude drafts the 2-min script at end of v1 | Michael's call |  |
| D-12 | 2026-11-24 | **Rev 1 approved for scaffold?** Not yet | Michael's call |  |
| D-13 | 2026-11-25 | **GUI screens 1 to 5 in v1** All five in v1 | Michael's call |  |
| D-14 | 2026-11-25 | **Elevator I/O catalogue** As written; open to Michael's markup. Rev 4.2 moves it to v1.x (see 24) | Michael's call |  |
| D-15 | 2026-11-25 | **v1 elevator sim** Traction only; hydraulic variant v2 | Michael's call |  |
| D-16 | 2026-11-25 | **Learning docs** Accepted, across M1 | Michael's call |  |
| D-17 | 2026-11-25 | **Rev 3 approved for scaffold?** Not yet | Michael's call |  |
| D-18 | 2026-11-29 | **Real CMMS after v2** Open-source self-hosted adapter first, in compose; one commercial showcase adapter later; candidates picked at M2 | Michael's call |  |
| D-19 | 2026-11-29 | **Real-controller test** B0 virtual bench, B1 PLC desk bench, B2 BACnet gateway, B3 optional observe-only | Michael's call |  |
| D-20 | 2026-11-29 | **Hour estimates** Withdrawn in rev 4.2: "ignore this 48h at sporadic hours stuff and just get this thing working". Milestones close on gates only | Michael's call |  |
| D-21 | — | **`condition` expression library** **Open, low stakes.** expr-lang/expr or cel-go behind `ConditionEngine`, ADR 0001 at M1a (see 27) | Open; tracked as Q-05 | |
| D-22 | 2026-11-29 | **Rev 4.1 approved for scaffold?** Not yet | Michael's call |  |
| D-23 | 2026-11-29 | **Rev 4.2 approved for scaffold?** Superseded by 28 | Michael's call |  |
| D-24 | 2026-11-29 | **Architect changes (rev 4.2)** All four accepted ("1a"): plain store and timers until a v2 scale eval demands more; diagnostic tier to v1.x; scripted sims plus scenario-lint; contracts v0 and M1a brief now | Michael's call |  |
| D-25 | 2026-11-29 | **Spec format** Split into a roadmap-organized file set; the Claude Doc is archived | Michael's call |  |
| D-26 | 2026-11-29 | **Site-tech review: 8 critical gaps** All 8 into rev 4.3, shelve included ("All 8, shelve included"). Shelve is the only state-changing bridge endpoint; it never touches equipment | Michael's call |  |
| D-27 | 2026-11-29 | **Plan for any expression library?** Plan for a swap, not a choice: we own a fixed condition syntax; the library sits behind `ConditionEngine`; eval-owned test vectors lock the meaning (default taken, Michael asked; reversible) | Default taken, reversible |  |
| D-28 | 2026-11-29 | **Rev 4.3 approved for scaffold?** Not decided; tracked as Q-10 | — | |
| D-29 | 2026-12-03 | **Brief: GO.** Feature list and priorities in 02-product approved as written; signal metric N = 10 applications (Michael: "default for all") | Stage 1 and 2 gates | |
| D-30 | 2026-12-03 | **Spec format:** rebuild in the standard staged format (intake → release) with fixed IDs, ACs and run-sized milestones (Michael: "1default", "rebuild the spec properly then chunk it out") | Easier to build and stops drift | D-25 (folder layout) |
| D-31 | 2026-12-03 | **Success and kill criteria:** v1 target 2026-12-09 with a 2026-12-06 checkpoint; target employer integrators; no industry reviewers available, so a job-posting check replaces reviewer feedback; park after 6 weeks idle | Michael's answers 1–4 | |
| D-32 | 2026-12-03 | **Eval integrity:** add a planted-bug check (every mutant must turn an eval red; survivors block v1), a nightly flake hunt (5 random seeds per scenario), and the flake rule (no quarantine, no retry-until-green) (Michael: "1a") | Prove the evals can fail; keep the gate trusted | |
| D-33 | 2026-12-03 | **Rev 5 approved for scaffold; start M-01** (Michael, decision card "Approve, start M-01") | All pre-build gates closed | D-28 |
| D-34 | 2026-12-03 | **Spec fixes from the eval thread:** (1) faultctl enum adds `downstream_link_lost` (layer device; params mode `link_health_bit` or `counter_frozen`), contract v0.1.1; (2) `filter_dp` is int16 × 0.1 Pa everywhere (design/04 aligned to design/06 and the sim); (3) the no-write guarantee covers FC 22 and 23 as well as 05, 06, 15, 16 | Bugs: (1) omission against D-26, (2) contradiction between files, (3) FC 22/23 also change device state. No scope change | |
| D-35 | 2026-12-03 | **Bridge-wide settings:** optional `/etc/bms-bridge/bridge.yaml` (`--settings`, env `BRIDGE_SETTINGS`) validated by `contracts/bridge-config.schema.json`; every field defaulted; secrets and identity stay in env; evals compress timers through their own file. cmms-mock settings stay in env per the runtime interface | Gap found by the builder thread; needed by M-15 | |
| D-36 | 2026-12-03 | **Rule parameters per kind defined** (design/05 table, enforced in device-map.schema.json): `state` expect is bool or an enum word or a list of words (match any); `mismatch` expect is `equal` only; threshold/deviation/range/rate/stale/condition fields named; gated rules use `condition` | Gap found by the eval thread; affects M-07 and the eval site files | |
| D-37 | 2026-12-03 | **alarm_type and event_type pinned:** alarm_type = the device-map rule id, or a reserved built-in type (comm_loss, data_quality, chattering, monitoring_offline, clock_skew, shelve, unshelve, reconcile, notify_rejected); CMMS Event.event_type = the webhook alarm_type; map rule ids may not use reserved names (schema enforced) | Needed by AC-24; asked by the eval thread | |
| D-38 | 2026-12-04 | **Modbus client (ADR 0002, accepted by Michael on its card):** own read-only Modbus TCP client, FC 01–04 only; simonvetter/modbus (MIT) as a test-only peer. Q-07 limits (125 registers / 2000 bits) still [VERIFY] against the Modbus spec | Keeps write code out of the binary by construction (NF-01) | Q-04 |
| D-39 | 2026-12-04 | **Signed-request time window and clock skew:** CMMS accepts X-Timestamp within ±5 min (past and future); heartbeats use the same HMAC headers as webhooks (no Idempotency-Key); a valid-signature, out-of-window request gets 401 `timestamp_out_of_window` + `server_time`, and the CMMS itself opens the `clock_skew` WO; the bridge marks clock `skew` and degraded on that 401. AC-38 updated | Builder found that a >5 min skew 401s every webhook, so the bridge could never deliver its own clock_skew WO | |
| D-40 | 2026-12-04 | **Clock-skew injection:** the eval injects skew through webhook-tap as a time-shift lens (shift and re-sign X-Timestamp, shift `server_time` in responses); no clock knob in cmms-mock or the bridge | Keeps test hooks out of the product (design/13 R15) | |
| D-41 | 2026-12-04 | **raw_min / raw_max:** linear raw→range scaling (replaces scale/offset for that point; schema enforced); raw beyond `raw_tolerance_pct` of span (default 2.5 % [ASSUMED]) → quality `bad` (loop/sensor fault), not `decode_suspect`; `decode_suspect` stays for decoding faults | Builder asked (M-05). Builder suggested decode_suspect; chose `bad` because out-of-range raw on an analog loop is a wiring or sensor fault, not a decode error, and the tech needs a different runbook entry | |
| D-42 | 2026-12-22 | **`docs/spec/` in the bms-bridge repo is the master copy of the spec.** Changes land there by PR with a new D-ID; the project's shared-folder copy is history. Contracts still live in bms-bridge-evals | Michael (workflow start plan, item 8): one copy, next to the code it governs, so it can't fall behind again | D-25 (location) |
| D-43 | 2026-12-22 | **CI stays on GitHub-hosted runners, and no result is ever posted by hand.** The workflow's self-hosted runner and hand-posted `ci` status are not used here | Michael (start plan, items 1 and 2): the repo is public, so hosted runners are free and a self-hosted one would run strangers' code; design/13 forbids a posted green status | |
| D-44 | 2026-12-22 | **The main ruleset stays deferred until the walking skeleton works.** Until then the repo's merge script is the only gate, and nobody uses GitHub's Merge button | Michael, 2026-12-07 and start plan item 3 | |
| D-45 | 2026-12-22 | **Milestones run through `NEXT.md`.** A size-M milestone gets a written plan and a fresh-context review, but no second approval when the plan follows this spec; sensitive paths still need the `michael-ok` label to merge | Michael (start plan, item 6) | |
