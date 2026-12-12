# ADR-0004: XDF is the first input format; the domain model is format-neutral

- Status: Accepted
- Date: 2026-12-12

## Context
The user's definitions are TunerPro XDFs, and both MHD and DS1 can export bins that work with TunerPro. Other ecosystems use other formats (WinOLS map packs, A2L/ASAP2, ECUFlash XML). Tying the core to XDF structures would make those hard to add later.

## Decision
- `core/definition` defines format-neutral types: `Definition`, `Parameter` (Scalar, Flag, Table), `Axis`, `Grid`, `ElementLayout` and `Scaling`.
- `infra/xdf` is one `definition.Loader` that maps XDF to those types, keeping unknown XDF attributes in a `Raw map[string]string` on each parameter for the describe view.
- Parameter IDs are stable: `xdf:<uniqueid>` when present, otherwise a hash of the title and address.

## Consequences
- An A2L loader can be added later without touching the TUI.
- Writing XDF back out is not supported in v1 (non-goal).
- XDF quirks (base offset, type flags) are resolved in the loader; the core sees only absolute addresses and explicit layouts.
