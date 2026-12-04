# ADR 0003 · Config parsing: go.yaml.in/yaml/v3 and santhosh-tekuri/jsonschema/v6

Status: **Accepted** (builder, 2026-12-04, M-04) · Spec: F-03, F-17, AC-06, AC-40, NF-06

## Decision

Parse device maps with `go.yaml.in/yaml/v3` and validate them against the embedded `contracts/device-map.schema.json` with `github.com/santhosh-tekuri/jsonschema/v6`. Both sit inside `internal/config`; nothing else imports them.

## Context

Go's standard library has neither a YAML parser nor a JSON Schema validator. The contract is JSON Schema 2020-12 and lives in the evals repo, so the bridge must check files against *that* schema, not a hand-written copy of its rules, or the two will drift.

## Options

| Need | Option | Licence (from module source, 2026-12-04) | Latest | Notes |
| --- | --- | --- | --- | --- |
| YAML | **go.yaml.in/yaml/v3** | MIT + Apache-2.0 | v3.0.6 (2026-10-13) | The YAML org's maintained continuation of gopkg.in/yaml.v3; same API |
| YAML | gopkg.in/yaml.v3 | MIT + Apache-2.0 | v3.0.1 (2022) | Unmaintained; rejected |
| YAML | goccy/go-yaml | MIT | v1.19.2 | Good errors, larger API; no need for it |
| Schema | **santhosh-tekuri/jsonschema/v6** | Apache-2.0 | v6.0.3 (2026-06-28) | Full 2020-12 support, structured output with instance paths |
| Schema | Hand-written checks | — | — | Drifts from the contract; rejected |

## Consequences

- Two runtime dependencies (plus `golang.org/x/text`, pulled in by the validator for messages). Both pure Go: the static, no-cgo build holds (NF-06).
- Errors name file and JSON-pointer field (`ahu-1.yaml: /points/3/source/table: ...`), which is what AC-06 asks for.
- The schema is a byte-for-byte copy at the evals pin. `scripts/sync-contracts.sh --check` proves it; when the pin moves the copy must be refreshed.
- What the schema can't express (a rule naming an unknown point, a 32-bit value at address 65535, two endpoint ids on one address) is checked in Go after the schema passes.

## Why

The evals and the bridge read the same contract. Validating against the real schema makes "contracts win over prose" mechanical instead of a promise.

## What we'd improve

- Run `sync-contracts.sh --check` in CI (needs a `[gate]` change to `ci.yml`, Michael's call).
- Point to the YAML line and column, not only the JSON pointer, by keeping the `yaml.Node` tree for error reporting.
