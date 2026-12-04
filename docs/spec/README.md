bms-bridge · Spec index · Rev 5 · Updated 2026-12-03 · Owner: Michael

# bms-bridge spec (rev 5)

**Approved for build 2026-12-03 (D-33).** Single source of truth for bms-bridge, in the standard staged format. Rev 5 rebuilds rev 4.3 with fixed IDs (F-, AC-, NF-, R-, Q-, D-, M-), testable acceptance criteria and run-sized milestones ([D-30](decisions.md)).

| Stage | File | Status |
| --- | --- | --- |
| 0 · Intake | [00-intake.md](00-intake.md) | Approved |
| 1 · Brief | [01-brief.md](01-brief.md) | Approved: GO (D-29) |
| 2 · Product | [02-product.md](02-product.md) | Approved (D-29) |
| 3 · Technical | [03-technical.md](03-technical.md) + [design/](design/) reference files | Draft |
| 4 · Build plan | [04-build-plan.md](04-build-plan.md): M-01 to M-24 with run prompts | Draft |
| 5 · Release | [05-release.md](05-release.md) | Draft |
| Living | [decisions.md](decisions.md), [open-questions.md](open-questions.md) | — |
| Contracts | [contracts/](contracts/) → moves to `bms-bridge-evals/contracts/` | v0 |

## How to read it

| You are | Read first | Then |
| --- | --- | --- |
| Michael | 01-brief, open-questions | 04-build-plan milestone table |
| Builder agent | Your milestone's prompt in 04-build-plan, its ACs in 02-product, contracts/ | Only the design/ files the prompt names |
| Eval agent | 04-build-plan (eval milestones), 02-product ACs, contracts/, design/13 | design/09, design/15 |

## Rules

1. IDs are fixed. Cite by ID. Never renumber.
2. Contracts win over prose. A conflict is a bug: stop and report.
3. Changes after approval go through [decisions.md](decisions.md) as a new D-ID.
4. No hour budgets. Milestones close on their "done when" checks and the eval gate.
5. `archive/rev4.3/` holds the old roadmap and milestone briefs for reference only. Don't build from it.
