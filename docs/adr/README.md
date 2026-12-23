# Architecture Decision Records

One file per real choice: Context, Options, Decision, Consequences, Why, and What we'd improve (template in [design/12](../spec/design/12-learning-docs.md)). Numbers are fixed once assigned.

| ADR | Decision | Status |
| --- | --- | --- |
| 0001 | Condition engine: expr-lang/expr or cel-go behind `ConditionEngine` ([Q-05](../spec/open-questions.md)) | Reserved, decided before M-12 |
| [0002](0002-modbus-client.md) | Own read-only Modbus TCP client, FC 01–04 only | Accepted 2026-12-04 |
| [0003](0003-config-parsing-libraries.md) | go.yaml.in/yaml/v3 + santhosh-tekuri/jsonschema/v6 for device maps | Accepted 2026-12-04 |
| [0004](0004-sqlite-and-go-version.md) | modernc.org/sqlite for cmms-mock; module moves to Go 1.26 | Accepted 2026-12-04 |
| [0005](0005-metrics-exposition.md) | `/metrics` written by hand, labels site and device only | Accepted 2026-12-04 |
| [0006](0006-workflow-commands.md) | Workflow commands in one stdlib Go tool behind `scripts/dev`; no task runner to install | Accepted 2026-12-22 |
| [0007](0007-merge-gate.md) | `scripts/dev merge` is the only gate; tiers and sensitive paths are read from `main` | Proposed, accepted when the guards PR merges |

Planned from the spec (design/12): compile-time plugins, endpoint sessions, two-layer dedup, the separate evals repo, the pure-Go SQLite driver, read-only by construction. Each is written in the milestone that builds it.
