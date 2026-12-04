bms-bridge · Stage 5 Release · Status: draft · Updated 2026-12-03 · Owner: Michael

# 05 · Release (v1)

## Definition of done

- [ ] Every Must feature's ACs pass as a required CI check at the pinned evals tag ([02-product](02-product.md))
- [ ] Planted-bug job green: every mutant caught (AC-50); no open flake issues
- [ ] `docker compose up` works on a clean machine from the README in under 15 min (stranger test)
- [ ] RUNBOOK entries for all 4 v1 faults and every WO-opening v1 alarm (AC-44)
- [ ] M1 learning pages and ADRs (AC-45)
- [ ] README: what this proves, monitoring-only statement, life-safety disclaimer, demo link (AC-46)
- [ ] Demo video published

## Ship checklist

- [ ] Tag `v1.0.0-rc` → `v1` in bms-bridge; tag the matching evals release and pin it
- [ ] Images for bridge and cmms-mock built and pushed to GHCR, referenced by digest in the demo compose file
- [ ] Release notes: features by F-ID, known limits (BACnet, durable outbox, diagnostic tier are later)
- [ ] Licence check: every dependency's licence is compatible with MIT [VERIFY at release]
- [ ] Presentation page and README agree with this spec revision
- [ ] Backup: both repos and the spec set exported to the Library

## Post-launch check

| When | Check | Rule |
| --- | --- | --- |
| Before the first application | Job-posting check ([00-intake](00-intake.md)) | Fewer than half the skills shown → pivot |
| 6 weeks after v1 | Signal metric ([01-brief](01-brief.md)) | Continue to M2a if the search is active; park if no progress for 6 weeks |
