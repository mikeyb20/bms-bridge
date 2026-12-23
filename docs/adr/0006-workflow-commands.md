# ADR 0006 · Workflow commands in one Go tool behind `scripts/dev`

Status: **Accepted** (Michael, 2026-12-22, workflow start plan items 9 and 10) · Spec: D-42 to D-45

## Decision

Every workflow step (preflight, build, tests, verify, fence-check, worktrees, and later the merge guards) is a subcommand of one Go program, `scripts/devtool`, started by a five-line shell script, `scripts/dev`. It uses the standard library only and calls `git`, `go` and `gh`.

## Context

The account-wide workflow skills call commands named `just <name>`. This repo had no task runner, only two bash scripts. The same checks must run on a laptop, in a cloud session and in CI, and must give the same answer in all three.

## Options

| Option | Install | Testable | Same everywhere | Notes |
| --- | --- | --- | --- | --- |
| **Go tool + `scripts/dev`** | None: Go is already needed to build | Yes, `go test`, against scratch git repos | Yes | Needs a mapping table in CLAUDE.md |
| `just` | On the PC and in every cloud session | Recipes aren't | Only where installed | Names match the skills exactly |
| Makefile | `make`, usually present | Recipes aren't | Mostly | Awkward arguments (`make verify ID=W-012`) |
| Bash scripts | None | Needs a test framework | macOS and Linux tools differ | Parsing Go test output and diffs in bash is fragile |

## Consequences

- The gate is ordinary Go code with ordinary tests, so a bug in it can be reproduced and fixed like any other.
- Its tests run in `go test ./...`, which adds about 4 s to a cold run.
- It is not part of the product: the Dockerfile builds `./cmd/...` only.

## Why

The checks decide what reaches main, so they need tests more than they need short syntax. Go was the one tool every environment already had.

## What we'd improve

- Cache the built tool if `go run` start-up (under a second when warm) becomes annoying.
