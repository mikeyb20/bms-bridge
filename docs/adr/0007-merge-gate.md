# ADR 0007 · The merge gate is a script, judged by main's rules

Status: **Proposed** (accepted when Michael merges the guards PR) · Spec: D-43, D-44

## Decision

`scripts/dev merge <PR>` is the only way into `main`. It merges a pull request only when `ci`, `evals / bms-bridge evals` and `risk-tier` are green on its last commit, the branch is up to date with `main`, and, for a sensitive change, Michael has put the `michael-ok` label on it. The script works the risk tier out itself, from the list of sensitive paths on `main`, and trusts nothing the pull request says about itself.

## Context

`main` has no ruleset yet (D-44), so GitHub's Merge button checks nothing. Most changes are written by an agent that uses Michael's own GitHub account, so GitHub can't tell the two apart either. The gate has to hold against an honest mistake by a fast author, and make a deliberate way around it visible.

## Options

| Option | Blocks the Merge button | Needs | Verdict |
| --- | --- | --- | --- |
| **Merge script, rules read from main** | No | A rule in CLAUDE.md | Chosen for now |
| GitHub ruleset with required checks | Yes | Michael's click; free on a public repo | Deferred by D-44. It should be added on top later, not instead |
| `pull_request_target` workflow | No | A repository setting | Rejected: blocked by default on public repos since 2026-12-02, and it runs with more rights than this needs |
| Labels set by CI as proof | No | Write access for the workflow | Rejected: anyone with write access can set a label, so the script would have to work the tier out again anyway |

## How it decides

- **Tier.** T0 is documentation. T1 is a small change in one package, inside a fence, outside the sensitive paths. T2 needs Michael: a sensitive path, size M, a waiver, or a fence that is missing or can't be read. T3 is dependencies, toolchain and images. When in doubt the tier goes up.
- **What was approved.** GitHub doesn't record which commit a label was meant for. The script takes the commit whose checks had started when Michael last added the label.
- **When the approval carries over.** Only when merging the approved commit into today's `main` gives exactly the same files as merging the newest one. Bringing `main` into the branch therefore costs no second approval, and any other edit does. Comparing the text of two diffs is not enough: the same three lines moved from one alarm to another look identical in a diff.
- **Which checks count.** Only runs of this repo's own workflow files, for this pull request, into `main`, on its last commit.
- **Debt.** The counts of duplicates, long functions, skipped tests and so on are measured on the branch and on the commit it started from. There is no file of allowed numbers, so there is no number to edit.

## Consequences

- The Merge button still works, and pressing it skips every check. Michael must not use it, with one exception: the pull request that adds this gate can't be judged by it.
- `risk-tier` is a signal for people. A pull request could edit that workflow file, but the script would still refuse it.
- An approval costs Michael one label per sensitive pull request.
- The label can't prove who added it, because Claude works through the same account. Claude never adds or removes it. That is a rule in CLAUDE.md, backed by deny rules on the PC only.
- Pushing the two images is retried up to three times, because GitHub's registry sometimes refuses a finished upload (`unknown blob`). The evals themselves are never retried.

## Why

A gate that reads its rules from the thing it judges isn't a gate. Everything else here follows from that.

## What we'd improve

- Turn on the ruleset once the walking skeleton is done (D-44), so the button is blocked as well.
- Give Claude its own GitHub account, so an approval shows who gave it.
