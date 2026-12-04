# M3: Plugins, second family, real CMMS

| Adds | Design |
| --- | --- |
| Plugin interfaces documented with one third-party-style example driver or family | [02](../design/02-architecture.md) |
| Second device family (pick at M3 start) | |
| Open-source self-hosted CMMS adapter, running in compose beside cmms-mock and gated by evals (decision 18) | [07](../design/07-webhook-and-cmms.md) |
| One commercial CMMS showcase adapter after that [VERIFY APIs then] | |
| Real-CMMS transport faults: auth expiry, rate limit, schema rejection | [09](../design/09-faults.md) |

**Exit gate:** adapter evals green against the real open-source CMMS in compose.
