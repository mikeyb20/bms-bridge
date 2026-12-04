# ADR 0004 · cmms-mock storage: modernc.org/sqlite, and Go 1.26

Status: **Accepted** (builder, 2026-12-04, M-06) · Spec: F-10, NF-06, design/07 (A9), R-02

## Decision

1. cmms-mock stores work orders in SQLite through `modernc.org/sqlite` v1.63.0 (BSD-3-Clause, pure Go), behind the `store.Store` interface. WAL mode, `busy_timeout` 5 s, one connection, `BEGIN IMMEDIATE` per webhook.
2. The module moves from Go 1.24 to **Go 1.26** (`go 1.26.0` in go.mod, `golang:1.27-alpine` build image).

## Context

- design/07 names modernc.org/sqlite and flags a risk (R-02): the whole dedup design needs SQLite to accept a unique *partial* index over a *generated* column, and an upsert whose conflict target names that partial index.
- Every modernc.org/sqlite release since v1.46.2 (March 2026) needs Go 1.25 or newer, and v1.60.0 onward needs Go 1.26. Go 1.24 has been out of upstream support since February 2026; on 2026-12-04 the supported releases are 1.26 and 1.27.

## Options

| Option | Licence | No cgo | Fit |
| --- | --- | --- | --- |
| **modernc.org/sqlite** | BSD-3-Clause | Yes | Static binary, distroless image (NF-06); what the spec names |
| mattn/go-sqlite3 | MIT | **No** (cgo) | Breaks the static build; rejected |
| ncruces/go-sqlite3 (wasm) | MIT | Yes | Viable; heavier runtime, no reason to leave the spec's choice |
| Postgres | — | — | A server to run for a mock; rejected for v1 |
| Pin modernc v1.46.1 to stay on Go 1.24 | BSD-3 | Yes | Rejected: ten months of SQLite fixes lost to stay on an unsupported Go |

## Consequences

- R-02 is retired: `cmms/store/r02_test.go` (written first) proves the partial index, the generated column, the upsert and the "closing frees the slot" behaviour on modernc. The documented fallback (insert, then update on constraint error) is not needed.
- One connection serialises every webhook. That is the simplest correct design for a mock and is far below any throughput the evals need; a real CMMS adapter (M3) replaces it.
- The evals repo is still on Go 1.24. That is its owner's call; the two modules never import each other.

## Why

The database, not Go code, enforces "one active work order per alarm". A check-then-insert in Go can be raced by two webhooks; a unique index cannot.

## What we'd improve

- Separate read and write connections if the console (M-10, M-18) makes reads frequent.
- A durable outbox on the bridge side (v2) would let the CMMS stay simple even with many bridges.
