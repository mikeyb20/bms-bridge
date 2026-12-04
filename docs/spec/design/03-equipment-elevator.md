# Equipment: elevator controller

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/03-equipment-elevator.md`. Canonical source: this file. 

## Equipment and points

Both devices are generic: addresses, enums and fault codes are defined by our simulators and documented in the YAML, not copied from any vendor. 32-bit values span two registers on purpose, so word order matters and the byte-order fault has something to break.

### Elevator controller (monitoring only)

| Point | Modbus table | Type | Values / units |
| --- | --- | --- | --- |
| `car_position` | input | uint16 | Floor index; landing labels (B, G, 2…) mapped in YAML |
| `direction` | input | uint16 enum | 0 idle, 1 up, 2 down |
| `running` | discrete | bool | Car in motion (rev 2, T2) |
| `in_door_zone` | discrete | bool | Car within a landing's door zone (rev 2, T2) |
| `door_state` | input | uint16 enum | 0 closed, 1 opening, 2 open, 3 closing |
| `mode` | input | uint16 enum | 0 normal, 1 independent, 2 fire service Phase I, 3 fire service Phase II, 4 inspection, 5 out of service, 6 emergency power |
| `fire_recall` | input | uint16 enum | 0 none, 1 main landing, 2 alternate landing (rev 2) |
| `fire_hat_flashing` | discrete | bool | Hoistway or machine room detector tripped (rev 2) |
| `alarm_button` | discrete | bool | In-car alarm or emergency phone active (rev 2) |
| `fault_code` | input | uint16 | 0 = none; generic code table in YAML |
| `run_hours` | input | uint32 (2 regs) | h, monotonic |
| `starts` | input | uint32 (2 regs) | count, monotonic |
| `door_cycles` | input | uint32 (2 regs) | count, monotonic (rev 2) |
| `door_reopens` | input | uint32 (2 regs) | count, monotonic (rev 2) |

Modes 2 to 6 and the fire recall points are generic stand-ins for the fire service and emergency power operations in ASME A17.1/CSA B44 (requirement 2.27.3 per my memory). [VERIFY the clause and the B44 edition TSSA currently enforces in Ontario.] All of them are monitored as events only.

| Elevator alarm | Rule (example default) | Output |
| --- | --- | --- |
| Suspected entrapment | state: `alarm_button` on and (`running` off and `in_door_zone` off, or doors closed > 60 s) | Work order, critical |
| Stopped out of door zone | state: `running` off, `in_door_zone` off, doors closed, for 30 s | Work order, critical |
| Car not moving | mismatch: `running` on, `car_position` unchanged 60 s | Work order, high |
| Controller fault | state: `fault_code != 0` for 5 s | Work order, high |
| Out of service | state: mode 5 for 15 min | Work order, high |
| Door reopen rate high | rate: `door_reopens` > 20 per hour | Work order, low (predictive) |
| Fire service active | state: mode 2 or 3, with `fire_recall` and `fire_hat_flashing` in the event | Event only, no work order |
| Emergency power | state: mode 6 | Event only |
| Independent too long | state: mode 1 for 4 h | Event, low |
| Counter went backwards | rate: any monotonic counter decreased | Data-quality alarm. RUNBOOK lists controller board swap as a cause and how to re-baseline (T3). |

Suspected entrapment and stopped out of door zone are `shelvable: false` (rev 4.3, S5): a device shelve never hides them.

The direction-only rule from rev 1 is gone: direction can stay latched while the car is parked with doors open (T2).

### Elevator I/O catalogue (rev 3)

The rev 2 point list covers what an OEM BMS gateway typically exposes. A mechanic troubleshoots from the controller's I/O, so the simulator models the common I/O by subsystem as well. Real controllers pack I/O into bit-mapped registers, so the YAML gains a `bit:` field (for example `{table: input, address: 300, type: uint16, bit: 4}`). The sim exposes each group as one or two status words, which costs almost nothing to poll.

**Two access tiers (rev 4, R5).** This is a field reality: a BMS/BACnet gateway on an elevator controller typically gives position, direction, mode, faults, door state and in/out of service, and little else. Board-level I/O (the safety circuit bit by bit, locks, leveling, brake) comes from the OEM diagnostic or remote-monitoring port, which usually needs OEM agreement.

| Tier | YAML | Points | Default |
| --- | --- | --- | --- |
| `gateway` | `access_tier: gateway` | The rev 2 point list plus mode, fault code, alarm button and fire service events | Yes: what most real buildings give a BMS |
| `diagnostic` | `access_tier: diagnostic` | Everything in the catalogue below | Opt-in per device; the sim exposes it on a second unit ID. **Ships in v1.x (rev 4.2); v1 is gateway tier only.** |

Rules that need diagnostic points are disabled on gateway-tier devices, not left to false-alarm on missing data. The GUI greys those I/O groups as "not available on gateway tier".

Sources: GAL GALaxy IV traction manual Rev 2.1 ("GAL-T") and GAL Complex Hydraulic manual Rev 2.1 ("GAL-H"), [traction](https://www.gal.com/wp-content/uploads/2020/02/GALaxy-IV-Manual-DSD-412.pdf), [hydro](https://www.gal.com/wp-content/uploads/2019/05/Galaxy-Hydro-Manual-v2.1.pdf). The manuals' full I/O tables (GAL-T §4.7–4.11, GAL-H §5.2.4) could not be read, so this list is assembled from their operating-mode and fault sections. Other sources: the BACnet Lift object (ANSI/ASHRAE 135-2024 cl. 12.59, [summary](https://docs.chipkin.com/protocols/bacnet/objects/lift/)) and [Nidec BMS-LINK](https://moen.nidec.com/elevators/Motion-Control-Engineering/Products/Monitoring-Solutions/BMS-Link). Signal names are generic. Bracketed names are one vendor's labels and are shown only to help you map. Please mark up anything a mechanic would want that's missing.

| Subsystem | Generic points (I/O) | What it tells the mechanic | Source | Version |
| --- | --- | --- | --- | --- |
| Safety circuit | `safety_string_ok` + one bit per device: governor overspeed, top/bottom final limit, pit stop, car top stop, in-car stop, controller stop, emergency exit, car safeties operated, buffer switch, rope gripper / emergency brake, reverse phase (hydro) | Which switch opened, not just "car shut down" | GAL-T §1.5.3; GAL-H §1.4.3, §4.6.1 | v1.x (diagnostic tier) |
| Door locks and gates | Hall door locks top/middle/bottom [DLT/DLM/DLB], car gate front/rear [GS/RGS], lock bypass and gate bypass switch active | Lock open while running is critical. Bypass left on is a safety finding. | GAL-H §3.2.2, §4.6.1; GAL-T §1.5.6 | v1.x (diagnostic tier) |
| Doors | Open limit [DOL], close limit [DCL], open/close command, reopen devices (safety edge, photo eye / light curtain), DOB/DCB buttons, nudging | Door fails to close (command with no DCL in T s), reopen storms, a stuck detector edge | GAL-H §1.4.1; GAL-T §1.5.2; nudging (industry norm) | v1.x (diagnostic tier) |
| Position and leveling | Door zone [DZ], up/down level [UL/DL], directional limits [UN/DN], terminal slowdowns [UT/DT, UTS/DTS], emergency terminal [ETS], encoder or binary position [BP] | Releveling hunts at a floor, a slowdown hit out of sequence, lost position | GAL-T §1.4.2, §2.6; GAL-H §3.2.10 | v1.x (diagnostic tier) |
| Drive and motion | Run, up, down commands; drive ready; drive fault; motor contactor feedback; speed; safety processor trip [SFC] | Drive faulted vs commanded but not moving vs safety processor dropped the run | GAL-T §1.4.3; GAL-H §4.5 | v1.x (diagnostic tier) |
| Brake (traction) | Brake pick/hold command, brake lift switch, emergency brake state | Commanded but not lifted (dragging brake), lifted without command | GAL-T §1.3.1; brake switch (industry norm) | v1.x (diagnostic tier) |
| Traction-specific | Ascending car overspeed, unintended movement, motor thermal, traction loss | Code-required protections tripping, with their reset requirements | GAL-T §8.7, §8.8, §8.14 (from contents) | v2 |
| Hydraulic-specific | Pump motor run, up/down valves, leveling valves, low oil / stalled mode, hot oil, pump motor thermal | Low-oil stall and hot oil are classic hydro callbacks | GAL-H §1.4.16; valves and thermal (industry norm) | v2 (`machine: hydraulic` variant) |
| Fire service | Phase I hall key, Phase II car key, lobby/primary smoke detector, alternate, machine room and hoistway detectors, fire return light, fire hat flashing, fire buzzer | Which detector initiated recall and where the car went. Events only. | GAL-T §1.5.11–1.5.13; GAL-H §1.4.11–1.4.13; other detectors (industry norm) [VERIFY vs B44] | v1 |
| Emergency power | Emergency power active, car selected to run on EP | Explains a car parked during a power event | GAL-T §1.5.14; GAL-H §1.4.14 | v1 |
| Special operations | Inspection (car top, in-car, machine room), access, independent, attendant, code blue, seismic switch, counterweight derailment | Why the car isn't answering calls; who left it on inspection | GAL-T §1.5.4–1.5.10, §1.5.15 | Modes via `mode` in v1; per-switch bits v1.x (diagnostic); seismic v2 |
| Car and passenger | Load weigher full load / overload [LW/LC], passenger alarm, emergency phone active, car light, car fan | Overload complaints, entrapment, cab comfort calls | GAL-T §1.5.8; BACnet Lift `Passenger_Alarm`, `Car_Load` | `alarm_button` v1; the rest v1.x (diagnostic) |
| Calls and dispatch | Registered car calls, assigned hall calls, next stopping floor | "Car skipping floors" or a stuck call button | BACnet Lift `Registered_Car_Call`, `Assigned_Landing_Calls`; Nidec BMS-LINK | v2 |
| Energy | Energy meter | Energy per trip, a standby-power trend | BACnet Lift `Energy_Meter` | v2 |
| Controller health | Active fault list, fuse faults, board comms faults | Board or fuse failure vs field device failure | GAL-H §4.6.1; BACnet Lift `Fault_Signals` | v1.x (diagnostic tier) |

New rules this I/O enables in v1.x, diagnostic tier (example defaults, all suppressed by inspection and access modes):

| Rule | Logic | Output |
| --- | --- | --- |
| Safety string open | `safety_string_ok` false; the WO names the first open device bit | WO, critical |
| Lock or gate open while running | `running` and any lock or gate open | WO, critical |
| Door fails to close | close command, no close limit within 20 s | WO, high |
| Releveling hunt | UL/DL toggles > 6 times in 60 s at a landing | WO, low |
| Brake not lifting | brake command on, lift switch off > 2 s | WO, critical |
| Bypass left on | lock or gate bypass active > 5 min outside inspection | WO, critical |
| Drive fault | drive fault true | WO, high, with the controller fault code |

The I/O catalogue goes in `docs/learn/elevator-io.md` with a plain explanation of each subsystem.
