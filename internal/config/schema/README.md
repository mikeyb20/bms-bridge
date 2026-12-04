# Embedded contract copies

`device-map.schema.json` is a byte-for-byte copy of `contracts/device-map.schema.json` from mikeyb20/bms-bridge-evals at the commit or tag in `/.evals-version`. The bridge embeds it so `bridge validate` and start-up check every site file against the same contract the evals use, with no network.

Never edit it here. Refresh it with `scripts/sync-contracts.sh` when the evals pin moves.
