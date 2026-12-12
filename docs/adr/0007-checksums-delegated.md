# ADR-0007: Checksums are delegated to the flash tool, behind a provider interface

- Status: Accepted
- Date: 2026-12-12

## Context
Modern Bosch and Continental ECUs have several checksums and signatures. TunerPro handles them with per-ECU plugins. MHD and DS1 correct checksums when flashing their supported ECUs. Implementing ECU checksum algorithms is complex, specific to each ECU, and often legally sensitive.

## Decision
- Define `checksum.Provider { Name() string; Status(img) Status; Fix(img) (PatchSet, error) }`.
- Ship one provider, `delegated`, which always reports `Status{State: Delegated, By: "<flash_tool>"}` and whose `Fix` is a no-op.
- The header and export dialog always show the checksum state.

## Consequences
- The user must flash through a tool that corrects checksums. Export says so explicitly.
- A community provider can be added later (e.g. as a Go plugin or WASM module) without changing the core.
