# bms-bridge

A Go service that reads generic building equipment (an elevator controller and an air handling unit) over Modbus TCP, maps raw registers to named points with YAML, raises alarms, and sends them as webhooks to a small mock maintenance system that opens de-duplicated work orders. It only reads: the Modbus driver contains no write function codes.

A separate repo, [bms-bridge-evals](https://github.com/mikeyb20/bms-bridge-evals), owns the simulators, the fault-injection lab and the black-box evals. Every pull request here must pass those evals before it can merge.

> **Status: M-02 scaffold.** Both binaries start and answer `GET /healthz`; the lab services are placeholders. Polling, alarms and work orders arrive in M-04 to M-10.

## Run it

Needs Docker with Compose v2.

```sh
docker compose up --build --wait
curl -s localhost:8080/healthz   # bridge
curl -s localhost:8081/healthz   # cmms-mock
docker compose down -v
```

## Layout

| Path | What |
| --- | --- |
| `cmd/bridge`, `cmd/cmms-mock` | The two binaries |
| `internal/` | Bridge packages (driver, planner, config, store, alarms, notifier, console as they arrive) |
| `docs/spec/` | Snapshot of the spec (rev 5); contracts live in the evals repo |
| `docs/learn/` | Learning pages: what each part is, why it was chosen, how to improve it |
| `docs/adr/` | Architecture decision records |
| `.evals-version` | The evals version that gates this repo (owned by Michael) |

## Licence

MIT. See [LICENSE](LICENSE).
