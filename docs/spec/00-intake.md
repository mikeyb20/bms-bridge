bms-bridge · Stage 0 Intake · Status: approved (converted from rev 4.3) · Updated 2026-12-03 · Owner: Michael

# 00 · Intake

| Field | Entry |
| --- | --- |
| One-line pitch | A read-only Go service that turns building-equipment registers (elevator, AHU) into named points, decides what is a real fault, and opens exactly one maintenance work order per root cause, with a separate test system that breaks it on purpose and proves it still works. |
| Problem / who has it | Building operators and service companies get floods of duplicate or meaningless alarms from BMS integrations: one failure opens several work orders, chattering contacts open hundreds, and dead links look healthy. The technician pays for it. Michael also needs a portfolio piece that proves he can build controls software, for a move from elevator operations into BMS/controls software. |
| Why now | Michael is preparing the career move; the field knowledge is current; the spec is far enough along to build. |
| Size | **L** (two repos, two protocols, simulators, fault lab, CI gate). All stages apply. |
| Kill criteria | Park-or-pivot rules (Michael, 2026-12-03, [D-31](decisions.md)): **Success park:** Michael lands a controls-software role; freeze at the last tag, maintain only. **Pivot:** the job-posting check (below) shows the demo misses what integrators ask for; re-scope toward it. **Re-scope, not kill:** the walking skeleton (M-10 gate) isn't green after 12 build runs; cut breadth, keep evals. **Park:** no progress for 6 weeks. |
| Job-posting check | No industry reviewers are available (Michael: "maybe 0"). Instead, before applying: take 10 current controls-integrator job postings, list the skills they ask for, and check which ones the README and demo show. Fewer than half covered → pivot. |
| Target employer | Controls integrators (default accepted 2026-12-03). The demo leads with commissioning, point mapping, alarms and runbooks. |
| Lane | Build lane. Displaces: [ASSUMED] nothing scheduled; Michael works on it in sporadic sessions. |

**Exit:** Michael chose to spec it (2026-11-24) and to rebuild it in this format (2026-12-03, [D-30](decisions.md)).
