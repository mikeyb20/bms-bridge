# M2b: BACnet events, v2 faults, scale

**Goal:** event-driven BACnet and the full v2 fault set, plus proof of the scale target.

| Adds | Design |
| --- | --- |
| COV subscriptions (lifetime 300 s, renew at 150 s) with a 5-min verify poll; a lapse marks points stale | [08](../design/08-bacnet.md) |
| GetEventInformation (no Recipient_List writes); Lift object optional profile; elevator group device | [08](../design/08-bacnet.md) |
| All v2 faults incl. the BACnet set, webhook outage with durable outbox, Modbus exceptions, timeouts | [09](../design/09-faults.md) |
| v2 AHU rules: filter missing, short cycling, flatline, hunting, stuck damper, simultaneous heat/cool | [04](../design/04-equipment-ahu.md) |
| **Scale eval:** generated sites at 50 × 2,000 points. If it fails on the plain store or timers, swap in the atomic sharded store and timer wheel behind `PointStore` and `Scheduler` | [02](../design/02-architecture.md) |

**Exit gate:** every v2 fault and the scale eval green as required checks.
