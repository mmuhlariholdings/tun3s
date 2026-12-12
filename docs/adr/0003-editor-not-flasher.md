# ADR-0003: tun3s is an editor and analyser, not a flasher

- Status: Accepted
- Date: 2026-12-12

## Context
TunerPro itself does not flash modern ECUs. For the target cars, MHD (BMW B58) and DS1 (VAG 2.5 TFSI) handle reading, flashing, checksum correction and logging over proprietary protocols, often with per-ECU unlocks. Writing a flasher would mean reverse-engineering those protocols, would risk bricking an ECU, and would likely breach the tools' terms.

## Decision
tun3s has no ECU communication of any kind: no OBD, no J2534, no ENET. Its inputs are files (bin, XDF, CSV). Its output is a file (bin). The flash tool remains the trusted last step.

## Consequences
- Much smaller scope and risk; no hardware needed to develop or test.
- Checksum handling can be delegated (ADR-0007).
- The workflow means moving files between tun3s and the flash tool. To make that easy: `X` export remembers the last export directory, and an optional `export_hook` in workspace.yaml runs a user command after export (e.g. copy to a synced folder for the MHD phone app).
