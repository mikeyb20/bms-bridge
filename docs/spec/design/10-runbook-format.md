# RUNBOOK.md format

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/10-runbook-format.md`. Canonical source: this file. 

## RUNBOOK.md format

One entry per fault, written for a service tech at a laptop, not for a developer. Every command in an entry must work against the compose stack. The bridge exposes `GET /debug/raw?device=&table=&addr=&count=` so a tech can see raw registers the way they would with a Modbus poll tool.

| Heading | Content |
| --- | --- |
| Symptom | What the operator sees: WO title, `/status` state, metric |
| Likely causes | Field causes, most common first |
| Checks | Numbered commands with expected output |
| Fix | What to change, where |
| Verify | How to confirm recovery, including WO handling |
| Prevent | What would stop it recurring |

Example, abridged:

```markdown
### Device comm loss (Modbus link drop)
Symptom: WO "ahu-1 comm loss"; /status ahu-1 link=down; all ahu-1 points quality=comm_fail.
Likely causes: gateway or controller rebooted; cable or switch port; IP changed or duplicated.
Checks:
1. curl bridge:8080/status | jq '.devices["ahu-1"]'  -> last_good_read, error counts
2. Logs: grep device=ahu-1 for "connection reset" (RST) vs "i/o timeout" (silent drop)
3. From the bridge host: nc -vz <device-ip> 502
Fix: restore the network path; no bridge restart needed.
Verify: link=up, quality=good, comm_loss cleared; close the WO with a note.
Prevent: reserve the device IP; alarm on gateway uptime reset.
```
