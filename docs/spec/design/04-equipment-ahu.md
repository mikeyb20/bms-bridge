# Equipment: AHU

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/04-equipment-ahu.md`. Canonical source: this file. 

### AHU

Core points are yours. The extra points are needed to model the standard AHU issues; the sim exposes all of them in v1 because sim points are cheap, and rules land across v1 and v2.

| Point | Table | Type | Units | Core / added |
| --- | --- | --- | --- | --- |
| `sat` supply air temp | input | float32 (2 regs) | °C | Core |
| `sat_sp` SAT setpoint | holding | float32 | °C | Core |
| `fan_cmd` | coil | bool |  | Core |
| `fan_status` (CT or DP switch) | discrete | bool |  | Core |
| `filter_dp` | input | int16, `scale: 0.1` (raw × 0.1 = Pa) | Pa (display in. w.c.) | Core (type per D-34) |
| `freeze_stat` (NC, hardwired, usually manual reset) | discrete | bool | tripped = true | Core |
| `fan_speed` VFD speed feedback | input | float32 | % | Added rev 4 (R8) |
| `vfd_fault` | discrete | bool |  | Added rev 4 (R10) |
| `smoke_shutdown` duct detector | discrete | bool | tripped = true | Added rev 4 (R9) |
| `occ_mode` | input | uint16 enum | 0 unoccupied, 1 occupied, 2 warm-up/cool-down | Added rev 4 (R10) |
| `mat` mixed air temp | input | float32 | °C | Added |
| `oat` outside air temp | input | float32 | °C | Added |
| `oad_cmd`, `oad_pos` damper cmd / feedback | holding / input | float32 | % | Added |
| `clg_vlv`, `htg_vlv` valve cmd | holding | float32 | % | Added |

| AHU issue | Detection rule (example default) | Version |
| --- | --- | --- |
| Freeze stat trip | state: `freeze_stat` true (after `invert`). Stays active until someone resets it at the unit (R11). | v1 |
| Duct smoke shutdown | state: `smoke_shutdown` true. Event plus WO, high; the fire alarm system owns the response. | v1 (R9) |
| VFD fault | state: `vfd_fault` true | v1 (R10) |
| Fan failed to start | mismatch: `fan_cmd` on, `fan_status` off > 60 s | v1 |
| Fan running in hand / override | mismatch: `fan_cmd` off, `fan_status` on > 60 s | v1 |
| SAT sensor failed / out of range | range: `sat` outside -40 to 80 °C, or NaN | v1 |
| Dirty filter | threshold: `filter_dp` > 250 Pa for 10 min, with fan proven and `fan_speed` ≥ 80 % (R8) | v1 |
| SAT setpoint not met | deviation: abs(`sat` − `sat_sp`) > 2 °C for 15 min, after a 15 min `startup_delay`, and `occ_mode` occupied (T4, R10) | v1 |
| Filter missing or DP tube off | threshold: `filter_dp` < 10 Pa for 10 min, fan proven, `fan_speed` ≥ 80 % | v2 |
| Fan short cycling | rate: > 6 `fan_status` starts per hour | v2 |
| Sensor flatlined | stale: value unchanged 30 min while fan proven | v2 |
| Hunting | rate: > 6 SAT setpoint crossings or valve reversals in 10 min | v2 |
| Stuck damper | mismatch: abs(`oad_cmd` − `oad_pos`) > 10 % for 5 min | v2 |
| Simultaneous heating and cooling | state: both valves > 5 % for 10 min | v2 |
| Economizer not economizing | deviation: OA damper at minimum when `oat` favourable, from `mat` and `oat` | v3 |
| Leaking valve | deviation: SAT moves with valve at 0 % | v3 |

These align in spirit with the ASHRAE Guideline 36 AHU fault conditions (industry norm). I have not checked the fault-condition numbers against the guideline, so the doc does not cite them.
