# Assumptions

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/00-assumptions.md`. Canonical source: this file. 

## Assumed

| # | Assumption | Tag |
| --- | --- | --- |
| A1 | Modbus TCP only in v1. RTU behind a TCP gateway is roadmap. | (my read) |
| A2 | Bridge is read-only in v1. No writes to any point, and never to elevator or life-safety points in any version. | (industry norm) |
| A3 | Simulators, fault controller and webhook tap belong to the eval side, so the builder cannot make a fault a no-op. | (my read) |
| A4 | Two repos: the existing one becomes `bms-bridge` (builder); a new `bms-bridge-evals` (eval agent). Both repos created and public (decided 2026-11-24). | (my read) |
| A5 | Units are SI internally (°C, Pa). Display units are a YAML field. Example: 250 Pa ≈ 1.0 in. w.c. | (my read) |
| A6 | Scale design target: 50 sites × 2,000 points = 100,000 points at 5 to 60 s poll. v1 proves 1 site only. | (my read) |
| A7 | All thresholds and delays in this doc are example defaults in YAML, not requirements. | (my read) |
| A8 | Current stable Go at scaffold time; stdlib first; SQLite via a pure-Go driver (modernc.org/sqlite). | (industry norm) |
| A10 | GitHub Actions for CI; images published to GHCR. | (my read) |
