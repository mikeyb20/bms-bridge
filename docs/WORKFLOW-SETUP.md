# Workflow setup

- **Skill version:** workflow-setup 2026-12-23
- **Status:** PR 1 (working loop) open; PR 2 (guards) in progress
- **Next:** Michael merges PR 1, then PR 2 is rebased onto main and opened

## How it works
1. `NEXT.md` holds every item in order. The top Queue row is next.
2. `scripts/dev <command>` runs each step; [CLAUDE.md](../CLAUDE.md) lists the commands and the session rules, and [docs/learn/dev-workflow.md](learn/dev-workflow.md) explains them.
3. Each item: a branch `w-<number>-<name>`, a fence in `.fences/<ID>`, a failing test named after the ID, the change, then `scripts/dev verify <ID>`.
4. The pull request gets three checks: `ci` (tests and guards), `evals / bms-bridge evals`, and `risk-tier`.
5. `scripts/dev merge <PR>` merges it. Documentation and routine changes go in once green. Anything on a path in [.github/sensitive-paths](../.github/sensitive-paths), size M, or a dependency waits for Michael to add the `michael-ok` label.
6. **Never press GitHub's Merge button** once PR 2 is in: it skips every check. PR 2 itself is the one exception.
7. Milestones come from [docs/spec/04-build-plan.md](spec/04-build-plan.md). The spec's master copy is `docs/spec/` (D-42).

## Pieces
The setup skill now tracks each piece on its own instead of one version for the whole repo (its 2026-12-23 edit).

| Piece | Version | State | PR | Date | Note |
|---|---|---|---|---|---|
| `clean` | first | installed | PR 1 | 2026-12-22 | |
| `commands` | first | own | PR 1 | 2026-12-22 | `scripts/dev`, one tested Go tool (ADR 0006) |
| `test-fast` | first | installed | PR 1 | 2026-12-22 | |
| `work-loop` | 2026-12-22 | installed | PR 1 | 2026-12-22 | Milestones need no second plan approval (D-45) |
| `guards` | 2026-12-21 | own | PR 2 | when PR 2 merges | GitHub-hosted runners, no hand-posted `ci` (D-43); ADR 0007 |
| `pr-template` | 2026-12-21 | installed | PR 2 | when PR 2 merges | |
| `permissions` | 2026-12-23 | installed | PR 2 | when PR 2 merges | |
| `screen-check` | 2026-12-22 | missing | – | – | No user interface yet; comes with W-006 |
| `night-review` | 2026-12-23 | missing | – | – | New in the skill after the start plan was approved; Michael's to choose |
| `harness`, `code-map`, `speed` | first | skipped | – | – | See "Skipped or deferred" |

## Pieces
The setup skill now tracks each piece on its own instead of one version for the whole repo (its 2026-12-23 edit).

| Piece | Version | State | PR | Date | Note |
|---|---|---|---|---|---|
| `clean` | first | installed | PR 1 | 2026-12-22 | |
| `commands` | first | own | PR 1 | 2026-12-22 | `scripts/dev`, one tested Go tool (ADR 0006) |
| `test-fast` | first | installed | PR 1 | 2026-12-22 | |
| `work-loop` | 2026-12-22 | installed | PR 1 | 2026-12-22 | Milestones need no second plan approval (D-45) |
| `guards` | 2026-12-21 | own | PR 2 | when PR 2 merges | GitHub-hosted runners, no hand-posted `ci` (D-43); ADR 0007 |
| `pr-template` | 2026-12-21 | installed | PR 2 | when PR 2 merges | |
| `permissions` | 2026-12-23 | installed | PR 2 | when PR 2 merges | |
| `screen-check` | 2026-12-22 | missing | – | – | No user interface yet; comes with W-006 |
| `night-review` | 2026-12-23 | missing | – | – | New in the skill after the start plan was approved; Michael's to choose |
| `harness`, `code-map`, `speed` | first | skipped | – | – | See "Skipped or deferred" |

## Phases
| Step | State | Where |
|---|---|---|
| P0.1 Discover the stack | done 2026-12-22 | below |
| P0.2 Access check | done 2026-12-22 | below |
| P0.3 Instructions and skills | done: `CLAUDE.md` kept with all 8 rules; no `.claude/` folder existed; nothing deleted. Checked by hand, because `/doctor prompt-audit` doesn't run in a cloud session | PR 1 |
| P0.4 Worktrees and branches | done: none in the cloud clone; 6 old remote branches are Michael's to delete; his PC was not inspected | start plan |
| P0.5 CI | done: both workflows run and pass; nothing to switch off | start plan |
| P0.6 Known gaps | done: BB-1 to BB-5 all still open, filed | PR 1 |
| P0.7 Baseline | done | below |
| P1 Commands | done | PR 1 |
| P2 Test tiers | done: `test-fast`, `test`, `test-slow` | PR 1 |
| P6 Working loop | done except the pipeline run, which needs P4 | PR 1 |
| P4.1 Runner | skipped: GitHub-hosted (D-43) | – |
| P4.2 `ci` checks: tests, proof, coverage, fence, ratchet, simulators only | done | PR 2 |
| P4.3 Risk tiers and sensitive paths | done; the label carrying over is tested against a fake GitHub and still has to be seen live on the first T2 PR | PR 2 |
| P4.4 `merge` script | done | PR 2 |
| P4.5 `ci` posted by hand | skipped (D-43) | – |
| P4.6 First merge by hand | open: Michael merges PR 2 | PR 2 |
| P4.7 Debt ratchet | done | PR 2 |
| P4.8 PR template | done | PR 2 |
| P4.9 Permissions in `.claude/settings.json` | done; applies on the PC once the folder is trusted | PR 2 |
| P4.10 Secret scanning | GitHub's own, which covers public repos; no job of ours. Push protection is Michael's to check in settings | – |
| P4 demo PRs, one real item | open: after PR 2 | – |

## Stack
Go service (stdlib first, no cgo), two binaries (`bridge`, `cmms-mock`), SQLite through a pure-Go driver, Docker Compose demo, GitHub Actions, evals in a separate public repo. Public repository, no deploy target.

## Access check
| What | Result |
|---|---|
| Plan and visibility | Public, so rulesets, hosted Actions runners and secret scanning are free. No ruleset today, deferred by D-44 |
| Cloud session can | Push branches, open PRs, read check runs |
| Cloud session can't | Re-run a failed CI job, read branch protection or Actions settings (403), pull the eval lab image (network), so `test-slow` runs in CI or on a PC with Docker |
| `pull_request_target` workflows | Blocked by default on public repos [since 2026-12-02](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target), so the skill's risk-tier trigger can't be used; PR 2 computes the tier from main's rules another way |
| Michael does | "Automatically delete head branches" on; delete the 6 old branches; merge PR 1 and PR 2 |

## Checks run in PR 1
| Command | Result |
|---|---|
| `preflight` | Passes on a clean tree; fails on a dirty one |
| `build`, `test-fast`, `test` | Pass |
| `test-slow` | Fails in the cloud session: the lab image's download host is blocked. It left no containers behind. The same steps pass in CI's `compose` job; CI calls the command itself from PR 2 on |
| `verify AC-04` | Passes, 1 test |
| `verify W-999` | Fails: no test carries that ID |
| `fence-check` | Fails on a branch with files outside its fence |
| `wt-new`, `wt-done`, `wt-prune` | Create a worktree; refuse to remove it before its PR is merged |

`/code-review medium` found 7 problems in the commands before the PR opened, all fixed with tests: the fence ignored uncommitted files, a crashed test binary hid its reason, `verify` accepted a neighbour's ID and skipped tests, `wt-done` broke when run from the worktree it removes, Ctrl-C left the demo stack up, and code branches without an item skipped the fence.

## Review of the guards
A fresh context reviewed PR 2 before it opened and called it not ready: 11 ways past the gate and 2 refusals of good changes. All are fixed, each with a test. The worst: an approved edit could be moved to a different alarm without a new approval; a check from another pull request counted; and `go.work`, `vendor/` or `compose.yaml` could change what is built without Michael seeing it.

A second fresh context then checked the fixes. It found the approval, check and tier logic sound, and 8 smaller problems, all fixed with tests: 2 refused ordinary good changes (two tests that both crash on main, and a new shared test helper), and the rest were gaps such as a mistyped sensitive path that silently protected nothing.

## Baseline and metrics
Measured 2026-12-22 in the cloud session (4 cores).

| Metric | Baseline |
|---|---|
| Clean build | 21.2 s |
| All tests, 3 runs | 7.7, 6.1, 5.0 s |
| All tests with the race detector, 3 runs after a 41.4 s first build | 6.4, 7.0, 6.2 s |
| CI, slowest workflow | about 90 s (evals) |
| Tests / skipped | 78 / 0 |
| Functions over 100 lines | 1 (`config.build`, 224) |
| TODOs without an ID | 0 |
| Fix PRs | 0 of 5 |

Weekly line: `date | items closed | median days triage to merge | reopened | escaped bugs | build | test-fast | worktrees`

- 2026-12-22 | 0 | – | 0 | 0 | 21.2 s | 6.0 s | 1

## Skipped or deferred
| What | Why |
|---|---|
| P3 Code map | `docs/spec/design/02`, `03-technical.md` and `docs/learn/` already cover it |
| P5 Speed | Nothing is slow |
| Rest of P2 (harness, crash replays) | The evals repo owns the simulators and scenarios; fuzzing is W-005 |
| `screen-check` | No user interface yet; it is part of W-006 (M-10) |
| Deploy and smoke commands | Nothing deploys |
| Self-hosted runner, hand-posted `ci` status | D-43 |
| Ruleset on main | D-44 |

## Start plan
Approved by Michael on 2026-12-22 with the default for every item:
1. Keep GitHub-hosted runners. 2. No hand-posted status. 3. Ruleset deferred. 4. `.github/` edited in PR 2 only. 5. Evals run on every PR and `merge` needs them green. 6. No second OK for a plan that follows the spec. 7. Small `screen-check` here at M-10; the evals stay the gate. 8. `docs/spec` refreshed to D-41 and now the master copy. 9. `scripts/dev`, no task runner. 10. Squash single items, rebase small batches.

No installs on Michael's PC, no changes to bms-bridge-evals or the evals pin, simulators only.

## Decided without asking
- The commands are one Go program with tests, not shell scripts ([ADR 0006](adr/0006-workflow-commands.md)).
- `wt-done` and `wt-prune` remove a worktree only when a merged PR contains its last commit. The skill also allows "remote branch gone", which can't tell a merged branch from one that was never pushed.
- `fence-check` fails on a branch that changes code but names no W item, except `setup-*` and `gate-*` branches. Cloud branches may put `claude/` in front.
- Fences carry a `size:` line, so the size cap is checked rather than assumed.
- The debt ratchet compares the branch with main, measured each time, instead of a committed limits file. There is no number to edit.
- The tier is shown in the `risk-tier` check, not as a label, so that check needs no write access.
- Diff coverage leaves out lines that only return an error, and needs 80% of the rest.
- The evals run on documentation PRs too, as today.
- Pushing the images is retried up to 3 times; GitHub's registry failed twice on PR 1. The evals are never retried.
- Added to the sensitive paths after the review, for Michael to strike if he disagrees: `cmd/**`, `internal/store/**`, `.claude/**`, `.mcp.json`, `CLAUDE.md` and `AGENTS.md` and `.gitattributes` in any folder, compose files, `docs/spec/**`, `go.work`, `vendor/**`, `.dockerignore`, and `go.mod` and `go.sum` in any folder.
- Start plan items 1, 2, 3, 6 and 8 are recorded as D-42 to D-45 in `docs/spec/decisions.md`.
