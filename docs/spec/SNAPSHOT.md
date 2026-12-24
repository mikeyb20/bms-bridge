# Where the spec lives

This folder is the **master copy** of the bms-bridge spec set (rev 5) since 2026-12-22 (D-42). It started as a snapshot of the project's shared folder, last synced at D-41.

`contracts/` is deliberately not here: the contracts live in [bms-bridge-evals/contracts](https://github.com/mikeyb20/bms-bridge-evals/tree/main/contracts), where the eval side owns them and the builder cannot edit them. Where a file here links to `contracts/`, read it there.

The spec is changed only through `decisions.md` (a new D-ID), in a PR to this repo.
