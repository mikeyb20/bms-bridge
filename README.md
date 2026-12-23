# bms-bridge

A Go service that reads generic building equipment (an elevator controller and an air handling unit) over Modbus TCP, maps raw registers to named points with YAML, raises alarms, and sends them as webhooks to a small mock maintenance system that opens de-duplicated work orders. It only reads: the Modbus driver contains no write function codes.

A separate repo, [bms-bridge-evals](https://github.com/mikeyb20/bms-bridge-evals), owns the simulators, the fault-injection lab and the black-box evals. Every pull request here must pass those evals before it can merge.

> **Status: M-05.** The bridge validates its device maps, polls every device over a read-only Modbus TCP client, decodes registers into named points and serves them at `/status` and `/metrics`. cmms-mock accepts signed webhooks and keeps de-duplicated work orders in SQLite. Alarms and webhooks arrive in M-07 and M-08.

## Run it

Needs Docker with Compose v2.

```sh
docker compose up --build --wait
curl -s localhost:8080/healthz   # bridge
curl -s localhost:8081/healthz   # cmms-mock
# Live points (the token is the compose demo default; loopback inside the container needs none):
curl -s -H "Authorization: Bearer demo-only-change-me" localhost:8080/status/devices/site-001%2Fahu-1
curl -s -H "Authorization: Bearer demo-only-change-me" localhost:8080/metrics
docker compose down -v

# Check the device maps and print the read plan (no network):
go run ./cmd/bridge validate configs/demo
```

## Layout

| Path | What |
| --- | --- |
| `cmd/bridge`, `cmd/cmms-mock` | The two binaries |
| `internal/` | Bridge packages (driver, planner, config, store, alarms, notifier, console as they arrive) |
| `configs/demo/` | Demo device maps (AHU and elevator), matching the eval lab's simulators |
| `cmms/` | cmms-mock store (SQLite) and HTTP API |
| `docs/spec/` | The spec (rev 5, master copy); contracts live in the evals repo |
| `docs/learn/` | Learning pages: what each part is, why it was chosen, how to improve it |
| `docs/adr/` | Architecture decision records |
| `scripts/dev` | Workflow commands: `scripts/dev help` ([why each one exists](docs/learn/dev-workflow.md)) |
| `NEXT.md` | What is being worked on, in order |
| `.evals-version` | The evals version that gates this repo (owned by Michael) |

## Licence

MIT. See [LICENSE](LICENSE).
