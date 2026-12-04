# ADR 0005 · `/metrics` written by hand, no Prometheus client library

Status: **Accepted** (builder, 2026-12-04, M-05) · Spec: NF-09, AC-08, design/02 A5

## Decision

Write the Prometheus text exposition format directly in `internal/statusapi`. Every family is declared once in a table, and the one function that prints them always emits exactly `{site, device}` labels.

## Context

M-05 needs a handful of per-device counters and gauges (polls, errors, overruns, last poll time, link up, points not good, last good read). The project rule is stdlib first; libraries sit behind interfaces. AC-08 requires that no series ever carries a `point` label.

## Options

| Option | Binary size | Code | Label rule | Notes |
| --- | --- | --- | --- | --- |
| **Hand-written text format** | No change | ~60 lines | One printer, labels fixed | Values read from the PointStore at scrape time, no second set of counters |
| `prometheus/client_golang` (Apache-2.0) | Adds several MB and ~10 transitive modules | Less formatting code | Any caller can add a label | Standard, has histograms and process metrics |
| OpenTelemetry metrics SDK | Larger again | More setup | Same as above | Overkill for one scrape endpoint |

## Consequences

- No new dependency. Values come straight from the PointStore copy, so `/metrics` and `/status` can't disagree.
- The label rule is structural: the printer has no way to add a label. `TestAC08MetricsLabels` parses every series line and fails on any label set other than `site,device`.
- No histograms or Go runtime metrics. If an eval or the console needs them, switch to `client_golang` behind the same handler.

## Why

Seven gauges and counters don't justify a dependency, and putting the AC-08 rule in one function makes it something the code guarantees, not something every caller has to remember.

## What we'd improve

- Add a poll-duration histogram per device when overrun tuning needs a distribution, not just the last value.
