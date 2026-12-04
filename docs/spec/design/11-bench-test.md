# Real-controller bench test

> Reference for [03-technical](../03-technical.md), spec rev 5. Destination: `bms-bridge/docs/spec/design/11-bench-test.md`. Canonical source: this file. 

## Real-controller bench test

Recommendation: prove the bench in compose first (B0), then build a desk bench around a small PLC that runs **our generic register map** (B1). Then put a BACnet gateway in front of it (B2), the way real elevator BACnet interfaces sit in front of a controller. A cheap Modbus I/O module is the budget fallback. A real elevator controller is optional and observe-only (B3). The bridge config must differ from the virtual bench by one line (the endpoint), plus addresses where the PLC forces them. That swap is the proof.

### Options compared

| Option | What you'd buy | Keeps "everything generic"? | Proves | Weakness |
| --- | --- | --- | --- | --- |
| **PLC (recommended)** | Small Ethernet PLC + DI/relay + analog cards, switch panel | Yes: the PLC program publishes the generic elevator/AHU map | Real Modbus TCP stack, scan time, connection limits, real wiring, NC fail-safe, contact bounce, power cycle | Ladder logic and wiring are yours to build |
| Modbus I/O module (budget) | Ethernet DI/relay module, switches | No: fixed vendor register map, so a bench-only map | Real network and TCP behaviour, real contacts | No analog, no device logic; teaches transport, not equipment |
| BACnet gateway on a Raspberry Pi | Pi running an open-source BACnet server that mirrors the PLC's points | Yes | BACnet/IP discovery, RPM, COV, Status_Flags on a real network | Still software you wrote; not a BTL-listed device |
| Used DDC / AHU controller | Second-hand controller | Partly | A real vendor's BACnet or Modbus implementation and its quirks | Config tools are often dealer-only; unknown state [VERIFY per unit] |
| Elevator controller from a mod scrap | De-energized or bench-powered controller, with company permission | No (OEM-specific) | Real elevator gateway or monitoring port, if one exists | Line voltage, safety circuits and OEM access: observe-only, qualified person, never connected to a live car |

The BASpi-IO Raspberry Pi BACnet board was considered, but its maker sells it only to educational institutions ([ccontrols.com](https://ccontrols.com/diy/baspi.php)).

### Phases

| Phase | What | When | Exit |
| --- | --- | --- | --- |
| B0 Virtual bench | `bench-plc` container in the evals repo: a soft PLC with the PLC's quirks (scan cycle, connection limit, latency jitter, restart = power cycle, optional IP change) and a web switch panel with simulated contact bounce | M2 (cheap, no hardware) | All v1 evals pass against `bench-plc`; the switch panel drives every bench demo below |
| B1 Desk PLC bench | The PLC wired to toggle switches, pots and LEDs on 24 VDC; the PLC program maps them to the generic map | M3 to M4 | The bridge runs with only an endpoint/address change; automated network evals pass through faultbox; the manual checklist passes |
| B2 BACnet gateway | A Pi on the same desk network mirrors the PLC points as BACnet objects | After M2b | v2a/v2b BACnet evals pass against real UDP/IP; discovery screen shows the real device |
| B3 Elevator controller (optional) | Observe a scrap controller's BMS or monitoring interface, if it has one | Only with company permission | Point list confirmed against the gateway-tier spec; findings fed back into the I/O catalogue |

### What the bench lets you show, physically

| Demo | Wiring | Expected result |
| --- | --- | --- |
| Freeze stat wire break | NC switch on a DI; pull the wire | Trip alarm (fail-safe), suppression of fan-fail, 1 WO |
| Safety string open | 3 series switches on DIs, one per device | WO names the first open device |
| Lock open while running | Lock switch + run switch | Critical WO |
| Network drop | Unplug the PLC's Ethernet | comm_loss within 3 polls; recovery on replug |
| Power cycle | Switch the 24 VDC supply off and on | Reconnect with backoff; no duplicate WOs |
| Chattering contact | A cheap toggle flicked fast | Chattering flag + one data-quality WO |
| Setpoint not met | Pot on an analog input as SAT | Deviation alarm after the (compressed) delay |

### Evals on real hardware

Network-layer faults stay automated, because faultbox can sit between the bridge and a real PLC. Device-layer faults need hands. The harness gets a `--bench` mode: it prompts "flip S3 (pit stop) now", waits, asserts, and records pass/fail with a timestamp in a bench report. The bench report is committed to the evals repo as evidence. The builder can't edit it.

### Bench safety

Everything on the desk is 24 VDC. Only the power supply's input is 120 VAC: enclosed, fused and wired by a qualified person. Nothing connects to real building or elevator equipment. B3 follows company lockout and permission rules, observe-only, with no jumpers on safety circuits.

### Parts list, option A (PLC bench)

Prices are from the AutomationDirect US store, USD, read 2026-11-29 ([hardware page](https://automationdirect.com/clickplcs/clickplus/click-plus-hardware)). [VERIFY] the CAD price, shipping and duty to Ontario. [VERIFY] from the [CPU spec](https://cdn.automationdirect.com/static/specs/c20xcpu.pdf) that the CPU acts as a Modbus TCP server, and how many connections it allows.

| Part | Part no. | Price (USD) | Note |
| --- | --- | --- | --- |
| CLICK PLUS CPU, Ethernet, 2 option slots, 24 VDC | C2-01CPU-2 | 154.00 | Programming software is free |
| 8 DI 24 VDC + 6 relay out | C2-14DR | 76.00 | Safety string, locks, gate, door zone, alarm button |
| 4 AI 0–10 V + 2 AO + 4 DI + 4 relay | C2-08DR-6V | 112.00 | Pots as SAT and filter DP; fan status, freeze stat |
| 8-switch input simulator | C0-08SIM | 57.00 | Listing came from a page summary [VERIFY] it fits CLICK PLUS |
| 24 VDC power supply, 1.3 A | C0-01AC | 73.00 | Listing came from a page summary [VERIFY] |
| Switches, pots, LEDs, DIN rail, terminals, small enclosure | various | ~60 | My estimate [VERIFY] |
| **Total** |  | **~532** |  |

Option B (budget): Waveshare Modbus POE ETH Relay (B), 8 DI + 8 relays, Modbus TCP, USD 46.99 ([product page](https://www.waveshare.com/product/raspberry-pi/modbus-poe-eth-relay-b.htm)), plus a 12 V supply and switches, about USD 92 total (my estimate for the extras) [VERIFY]. Option C (BACnet gateway, B2): a Raspberry Pi with power supply and SD card, about USD 110 (my estimate) [VERIFY], on top of option A.

### Learning doc (`docs/learn/bench-test.md`)

This page follows the standard learn-page template, with bench specifics:

- **What it is:** a PLC is a small industrial computer that scans inputs, runs logic and updates outputs every few milliseconds. Here it plays an equipment controller.
- **How it interacts:** switch → DI → PLC memory → Modbus register → bridge → rule → webhook → WO, traced with one switch flip.
- **Why a PLC:** it keeps the generic map, it is cheap, it has free tools and it's what integrators meet in the field. The table above covers the alternatives.
- **Limits:** one vendor's Modbus stack; no BTL-listed BACnet; no real elevator logic.
- **How we'd improve it:** add a used BACnet controller, a real DP transmitter and thermistor, and an RS-485 Modbus RTU leg through a gateway.
- **Try it:** run the bench demos table, first in B0 and then on the desk.
- **Interview check:** why is a freeze stat wired NC? What does scan time do to alarm latency? Why bind BACnet by instance and not IP?
