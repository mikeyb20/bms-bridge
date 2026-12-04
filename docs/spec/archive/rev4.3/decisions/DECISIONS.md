# Decision log

> Every decision, dated. Michael decides scope; builder ADRs decide implementation and live in `bms-bridge/docs/adr/`. Numbers are stable: never renumber.

| # | Question | Decision | Date |
| --- | --- | --- | --- |
| 1 | Evals visible to the builder? | Read-only | 2026-11-24 |
| 2 | Second repo or CODEOWNERS in one repo? | Second repo (`bms-bridge-evals`) | 2026-11-24 |
| 3 | Public or private? | Public, both repos | 2026-11-24 |
| 4 | Repo names | `bms-bridge`, `bms-bridge-evals`, both created | 2026-11-24 |
| 5 | Scale target | 50 sites × 2,000 points | 2026-11-24 |
| 6 | Extra elevator modes (fire service Phase I/II, inspection, out of service) | Included | 2026-11-24 |
| 7 | Fire service = event only, no work order | Yes | 2026-11-24 |
| 8 | License | MIT | 2026-11-24 |
| 9 | Simulators and fault lab owned by the eval side | Yes | 2026-11-24 |
| 10 | Eval effort vs build effort | Eval rigour outranks build speed: a smaller bridge that is provably right beats more features with leaks | 2026-11-24 |
| 11 | Demo video | Michael records; Claude drafts the 2-min script at end of v1 | 2026-11-24 |
| 12 | Rev 1 approved for scaffold? | Not yet | 2026-11-24 |
| 13 | GUI screens 1 to 5 in v1 | All five in v1 | 2026-11-25 |
| 14 | Elevator I/O catalogue | As written; open to Michael's markup. Rev 4.2 moves it to v1.x (see 24) | 2026-11-25 |
| 15 | v1 elevator sim | Traction only; hydraulic variant v2 | 2026-11-25 |
| 16 | Learning docs | Accepted, across M1 | 2026-11-25 |
| 17 | Rev 3 approved for scaffold? | Not yet | 2026-11-25 |
| 18 | Real CMMS after v2 | Open-source self-hosted adapter first, in compose; one commercial showcase adapter later; candidates picked at M2 | 2026-11-29 |
| 19 | Real-controller test | B0 virtual bench, B1 PLC desk bench, B2 BACnet gateway, B3 optional observe-only | 2026-11-29 |
| 20 | Hour estimates | Withdrawn in rev 4.2: "ignore this 48h at sporadic hours stuff and just get this thing working". Milestones close on gates only | 2026-11-29 |
| 21 | `condition` expression library | **Open, low stakes.** expr-lang/expr or cel-go behind `ConditionEngine`, ADR 0001 at M1a (see 27) | |
| 22 | Rev 4.1 approved for scaffold? | Not yet | 2026-11-29 |
| 23 | Rev 4.2 approved for scaffold? | Superseded by 28 | 2026-11-29 |
| 24 | Architect changes (rev 4.2) | All four accepted ("1a"): plain store and timers until a v2 scale eval demands more; diagnostic tier to v1.x; scripted sims plus scenario-lint; contracts v0 and M1a brief now | 2026-11-29 |
| 25 | Spec format | Split into a roadmap-organized file set; the Claude Doc is archived | 2026-11-29 |
| 26 | Site-tech review: 8 critical gaps | All 8 into rev 4.3, shelve included ("All 8, shelve included"). Shelve is the only state-changing bridge endpoint; it never touches equipment | 2026-11-29 |
| 27 | Plan for any expression library? | Plan for a swap, not a choice: we own a fixed condition syntax; the library sits behind `ConditionEngine`; eval-owned test vectors lock the meaning (default taken, Michael asked; reversible) | 2026-11-29 |
| 28 | Rev 4.3 approved for scaffold? | **Open** | |
