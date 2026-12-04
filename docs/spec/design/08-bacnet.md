# BACnet mapping (v2)

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/08-bacnet.md`. Canonical source: this file. 

## BACnet mapping (v2, rev 4)

BACnet plugs in as a second `Driver` behind the same named-point model. YAML points gain a BACnet `source`, and everything downstream (alarms, suppression, webhook, CMMS, GUI) stays the same. The bridge is a read-only BACnet client, like a B-OWS operator workstation with every write service removed.

### Objects and properties to named points

| BACnet | Named point field | Notes |
| --- | --- | --- |
| Device instance + object id (`analog-input:3`) + property (`present-value`) | `source` | Bound by **device instance**, not IP, so a DHCP change doesn't break the map |
| Analog Input / Output / Value | `kind: analog` | `Units` read at bind time and checked against YAML `units`; a mismatch is a `data_quality` alarm |
| Binary Input / Output / Value | `kind: binary` | `Polarity` honoured; `Active_Text`/`Inactive_Text` shown in the GUI |
| Multi-state Input / Output / Value | `kind: enum` | `State_Text` read at bind time and fills `states:` unless YAML overrides it |
| `Status_Flags` | `quality` | See the quality table |
| `Reliability` | `quality_detail` | For example `no-sensor` or `over-range` shown in the point inspector |
| Lift / Elevator Group objects | Optional `profile: bacnet-lift` | Maps `Car_Position`, `Car_Moving_Direction`, `Car_Door_Status`, `Car_Mode`, `Fault_Signals`, `Passenger_Alarm`, `Car_Load`, `Energy_Meter`. Defined in ANSI/ASHRAE 135-2024 cl. 12.59. The revision that introduced it is not verified. Most installed elevator gateways expose plain AI/BI/MSV objects, so the generic mapping is the default. |

```yaml
- id: car_position
  source: {protocol: bacnet, device: 1001, object: analog-value:1, property: present-value}
  kind: analog
- id: mode
  source: {protocol: bacnet, device: 1001, object: multi-state-value:2}
  kind: enum          # states filled from State_Text
```

### Status_Flags to point quality

| Flag | Quality | Alarm behaviour |
| --- | --- | --- |
| `fault` | `bad` (detail from `Reliability`) | Point alarms suppressed; one `data_quality` alarm per device |
| `out-of-service` | `oos` | Point alarms suppressed, **no WO**. Event logged: someone took it out of service on purpose. |
| `overridden` | `overridden` | Alarms still evaluate; the GUI shows a hand icon. Ties to the "fan in hand" rule. |
| `in-alarm` | unchanged | Informational; the device's own alarm comes through events |

### Discovery and health

1. **Bind:** at startup, send a ranged Who-Is for the configured instances. I-Am gives address, max APDU and segmentation. Read the Device object: vendor, model, firmware, `Protocol_Revision`, `Protocol_Services_Supported`.
2. **Health:** read the Device object's `System_Status` every 60 s. No reply after 3 tries means `comm_loss`, the same as Modbus.
3. **Rebind:** a later I-Am with a new address rebinds automatically and logs the change. Two I-Ams for one instance from different addresses means `instance_conflict`: refuse the binding and raise a `data_quality` alarm.
4. **Across subnets:** the bridge registers as a foreign device with the site BBMD (FDR, renewed at half the TTL). In compose, the eval side's BACnet proxy plays the BBMD.

### Polling vs COV

| Mode | Used for | Rules |
| --- | --- | --- |
| ReadPropertyMultiple | Default for all points | Batched up to the device's max APDU; no segmentation if the device doesn't support it |
| ReadProperty fallback | Devices without RPM in `Protocol_Services_Supported` | Chosen automatically at bind time and logged |
| SubscribeCOV | Binary, multi-state, and analog points with a `COV_Increment` | Lifetime 300 s, renewed at 150 s. Plus a verify poll every 5 min, because a lapsed subscription goes silent rather than failing. |

**COV lapse feeds the stale-data check:** if a COV point gets no notification and fails the verify poll or resubscribe, it goes to quality `stale`, falls back to polling, and logs a `cov_lapse` event. If more than 25 % of a device's points go stale, that raises one `data_quality` alarm.

### Device events as a second alarm source

- The bridge reads active events with `GetEventInformation` every 60 s, and accepts unsolicited event notifications when the site integrator has already added it to a Notification Class recipient list.
- It never writes `Recipient_List` itself, and it never sends `AcknowledgeAlarm`: both are writes.
- YAML maps each device event to a canonical `alarm_type` (`event_maps_to: sat_out_of_range`). A device event and a bridge threshold alarm for the same condition share one key, so the CMMS opens one WO. The `source` field records both.
- Device timestamps are kept as `device_time`. Bridge receive time stays canonical, because BACnet devices are often off on time (clock skew).

### Read-only by construction

The BACnet driver does not implement WriteProperty, WritePropertyMultiple, priority-array writes, AcknowledgeAlarm, DeviceCommunicationControl, ReinitializeDevice or any file service. SubscribeCOV is the only request that creates state on a device. It can be turned off per device (`cov: off`) for sites that limit subscriptions. An eval asserts that none of those services ever appears on the wire. Fire service stays event-only and hardwired, never on BACnet.

### v2 BACnet faults

| Fault | Injection | Bridge must | Eval asserts |
| --- | --- | --- | --- |
| COV lapse | Sim accepts SubscribeCOV, then stops notifying | Detect via the verify poll; quality `stale`; fall back to polling | Points go stale and recover; no false process WO; `cov_lapse` logged |
| Out-of-service flag | Sim sets `Out_Of_Service` on a point that is in alarm | Suppress; no WO | 0 WOs while OOS; WO opens if still in alarm after OOS clears |
| Instance collision | A second sim answers I-Am with the same instance | Refuse the binding; `instance_conflict` | 1 `data_quality` WO; no data from either device trusted |
| Missing I-Am | Sim ignores Who-Is but answers unicast reads | Bind from static address if configured, else `comm_loss` | Behaviour matches config; no crash loop |
| No RPM support | Sim omits RPM from services supported | Fall back to ReadProperty | All points read; fallback logged; poll overrun metric stays under the limit |
| Small APDU / no segmentation | Sim reports max APDU 206, no segmentation | Split RPM batches | All points read; no abort or reject PDUs |
| FDR expiry | BBMD drops the foreign device registration | Re-register; rediscover | Discovery recovers within one TTL |
| Device event + threshold alarm together | Sim raises an event while the bridge rule also trips | One alarm key | Exactly 1 WO, both sources recorded |

### Docs notes (`docs/learn/bacnet.md`)

The page covers objects and properties, services as verbs, the priority array (and why we never touch it), BACnet/IP vs MS/TP, BBMD and foreign device registration, PICS and BTL listing, and BACnet/SC as the fix for no-security legacy BACnet. It also covers what to pin down at bid time for an elevator BACnet interface (your notes of 2026-11-29).
