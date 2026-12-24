# The dev workflow

## What it is

A set of small commands that every change goes through, so that "it works" is something a script showed and not something somebody said. One list, `NEXT.md`, says what to work on. Each item gets a number such as W-013, a short list of files it may touch (its fence), and a test that carries its number.

## Where it sits

```mermaid
flowchart LR
  N[NEXT.md<br/>pick the top item] --> P[preflight]
  P --> W[branch w-013-…]
  W --> R[failing test<br/>TestW013_…]
  R --> F[.fences/W-013]
  F --> C[change]
  C --> V[verify W-013<br/>+ fence-check]
  V --> PR[Pull request]
  PR --> E[ci, evals, risk-tier]
  E --> M[merge script]
```

## How it interacts

| Command | In | Out | On failure |
| --- | --- | --- | --- |
| `preflight` | The checkout, origin | Repo, branch, worktree, HEAD | Dirty tree, stale main or a missing tool stops you before you start |
| `build` | Source | Static binaries in `.out/bin` | Compiler output |
| `test-fast` | Every unit test | Failures and a one-line count; full log in `.out/` | Non-zero exit |
| `test` | The same tests | Adds gofmt, vet, static build and the race detector | Non-zero exit |
| `test-slow` | `docker-compose.yml` | The demo stack up against the simulators, probed, then removed | Container logs; the stack is still removed |
| `verify <ID>` | Tests named after the ID | Which ones passed | **Zero matching tests is a failure**, and so is a skipped one |
| `fence-check` | `.fences/<ID>` and the branch's diff | Nothing if inside | Lists every file outside the fence, committed or not. A branch that changes code but names no item fails too |
| `guards` | The branch and the commit it started from | One result per guard, listed below | Any guard that fails |
| `ci` | The checkout | `test`, then `guards`; what the CI workflow runs | Non-zero exit |
| `risk-tier <PR>` | The PR's files, `.github/sensitive-paths` on main | T0 to T3 and the reasons | Fails while a T2 or T3 change has no valid `michael-ok` |
| `merge <PR>` | The PR's checks, tier and approval | Merges and deletes the branch | Refuses, and says what is missing |
| `wt-new`, `wt-done`, `wt-prune` | An ID | A separate folder per item | Never removes a worktree that is dirty or whose PR isn't merged |

The guards, all run by `scripts/dev guards`:

| Guard | Question it asks | How it is fooled less easily |
| --- | --- | --- |
| `fence-check` | Did the change stay inside its list of files? | Uncommitted files count too |
| `sim-check` | Does any test, config or script name a host that isn't a simulator? | Any written-out IP address outside loopback and the documentation ranges fails |
| `ratchet` | Are there more duplicates, long functions, skipped tests or untracked TODOs, or fewer tests, than on main? | Main is measured each time, so there is no limits file to edit |
| `proof-check` | Do the new tests fail on main and pass here? | If one test crashes on main, the others are run again one by one, so the crash can't vouch for them |
| `diff-coverage` | Do tests run at least 80% of the changed lines? | Lines that only pass an error on are left out of the count, so nobody writes tests for them |

When a guard can't apply, the fence says so in the open: `waive: proof - reason`, and the same for `coverage` or `ratchet`. A waiver always makes the change T2, so Michael sees it.

| Tier | What | Who merges |
| --- | --- | --- |
| T0 | Documentation only | Claude, once the checks are green |
| T1 | One item, up to 3 code files and 200 changed lines in one package, no sensitive path. Tests and docs don't count | Claude, once the checks are green |
| T2 | A sensitive path, size M, a waiver, or a missing or unreadable fence | After Michael adds `michael-ok` |
| T3 | Dependencies, toolchain, images | After Michael adds `michael-ok` |

Nothing here talks to equipment. Unit tests use in-process fakes on the loopback address, and `test-slow` starts the eval lab's simulators.

## Why we chose it

| Option | Run time | Build effort | Ops effort | Verdict |
| --- | --- | --- | --- | --- |
| **One tested Go tool** | About 6 s for every test | One small program | Nothing to install | Chosen ([ADR 0006](../adr/0006-workflow-commands.md)) |
| A written checklist | None | None | Relies on memory each time | Rejected: a rule nobody runs is a wish |
| `just` or `make` recipes | Same | Less | One more tool to install in every session | Rejected: the logic would be untested shell |

Two ideas do most of the work:

- **A test must be able to fail.** `verify` treats "no tests ran" as a failure, because a typo in a test name otherwise looks exactly like success.
- **A fence is written before the edit.** Deciding which files may change while you still remember why keeps a small fix small, and makes any extra file a visible decision.

## Limits

- `verify` proves that tests with the right name pass. It can't tell whether they test the right thing; a reviewer does that.
- GitHub's Merge button skips all of this until `main` has a ruleset (D-44). Merge with the script only ([ADR 0007](../adr/0007-merge-gate.md)).
- `sim-check` reads text. An address put together while a test runs gets past it.
- The fence is a list the author writes. It stops drift, not bad judgment.
- `test-slow` uses fixed ports, so it can't run while the demo stack is up.

## How we'd improve it

- Add the ruleset, so GitHub refuses a red merge as well as the script.
- Add `screen-check` with the console in M-10: compare what each screen shows with `/status`.

## Try it

```sh
scripts/dev help
scripts/dev verify AC-04    # one spec criterion, by its ID
scripts/dev verify W-999    # fails: no test carries that ID
```

## Interview check

1. Why is "zero tests ran" treated as a failure?
2. What does the race detector find that a normal test run doesn't, and why isn't it in `test-fast`?
3. Why can't git alone tell you that a squash-merged branch is safe to delete?
4. What does a fence protect against that code review doesn't?
5. Why does the merge script read the sensitive paths from `main` and not from the pull request?
6. Two diffs have identical text. Why can they still be different changes?
7. Why is a test that already passes on `main` not proof of a fix?
