# ADR-0012: Layered architecture with a headless core

- Status: Accepted
- Date: 2026-12-12

## Context
The TUI and the CLI must behave identically, and the domain logic (codecs, scaling, overlay maths) must be testable without a terminal.

## Decision
Four layers under `internal/`: `core` (pure domain, no I/O), `app` (use cases, orchestration), `infra` (file formats, git, fs), and the UI adapters `tui` and `cli`.

Rules:
1. `core` imports only the standard library.
2. `app` imports `core` and the interfaces it declares itself; concrete `infra` is injected in `cmd/tun3s/main.go`.
3. `tui` and `cli` import `app` (and `core` types for display), never `infra`.

An `internal/archtest` test fails the build if an import breaks these rules.

## Consequences
- The CLI gets every feature that is in `app` for almost nothing.
- There's a little boilerplate for interfaces.
