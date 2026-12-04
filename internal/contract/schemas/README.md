# Embedded contract copies

Each `*.schema.json` and `*.openapi.yaml` here is a byte-for-byte copy of the same file in `contracts/` from mikeyb20/bms-bridge-evals at the commit or tag in `/.evals-version`. The binaries embed them: the bridge checks every device map against `device-map.schema.json` (start-up and `bridge validate`), and cmms-mock checks every webhook body against `webhook-event.schema.json`, so both use the same contract as the evals, with no network. `bridge-status.openapi.yaml` is used by tests: every `/status`, `/status/devices/{id}` and `/healthz` body the tests produce is validated against its response schemas.

Never edit them here. Refresh it with `scripts/sync-contracts.sh` when the evals pin moves.
