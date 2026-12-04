# M2a: BACnet read

**Goal:** the same points and alarms over BACnet/IP, read-only.

| Adds | Design |
| --- | --- |
| BACnet/IP driver: Who-Is/I-Am, bind by device instance, ReadPropertyMultiple with ReadProperty fallback | [08](../design/08-bacnet.md) |
| Units and State_Text mapping, Status_Flags and Reliability to point quality, Device object health | [08](../design/08-bacnet.md) |
| Stale-data detection; 24 h ring-buffer history per point | [01](../design/01-overview.md) |
| GUI screen 8 (discovery) and BACnet fields on screen 5 | [14](../design/14-gui.md) |
| Eval side: BACnet sims, UDP BVLC-aware proxy | [13](../design/13-evals.md) |
| B0 virtual bench PLC in compose | [11](../design/11-bench-test.md) |

**Exit gate:** v2a evals (binding, RP fallback, quality mapping, stale data) green as required checks; still no write services in the binary.
