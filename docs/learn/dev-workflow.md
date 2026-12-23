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
  PR --> E[CI and the evals]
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
| `wt-new`, `wt-done`, `wt-prune` | An ID | A separate folder per item | Never removes a worktree that is dirty or whose PR isn't merged |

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
- The fence is a list the author writes. It stops drift, not bad judgment.
- `test-slow` uses fixed ports, so it can't run while the demo stack is up.

## How we'd improve it

- Block a merge when these checks are red (the next setup step).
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
