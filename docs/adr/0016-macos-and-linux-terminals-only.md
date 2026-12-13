# ADR-0016: Target macOS and Linux terminals only; drop the Android target

- Status: Accepted
- Date: 2026-12-12
- Supersedes: ADR-0014

## Context
ADR-0014 made Android phones running Termux a secondary target. That added an `android/arm64` build, a compact layout below 80 columns, 48×20 golden snapshots and a plain-key alternative for every Ctrl or Esc binding. The project owner has decided that phone use isn't important for tun3s. Its users tune at a desk, in a terminal on macOS or Linux. The extra target costs design and test effort on every view.

## Decision
1. tun3s targets terminals on **macOS and Linux** (amd64 and arm64). CI builds `linux/amd64`, `linux/arm64`, `darwin/amd64` and `darwin/arm64`.
2. Windows stays best-effort, as SPEC §3 already says. It isn't built in CI, and Windows-only bugs are accepted but not prioritised.
3. Android/Termux is no longer a target. There's no `android/arm64` build, no compact layout, and no Termux-specific documentation.
4. Golden snapshots use 80×24 and 120×40 only (ADR-0013).
5. Plain-key alternatives to Ctrl and Esc bindings are no longer required. The ones in KEYMAP.md remain as conveniences, provided they don't conflict with other bindings.

## Consequences
- M0's build matrix and M2's acceptance criteria get smaller.
- FR-WS-6, FR-UI-11 and FR-UI-12 are dropped from the spec.
- If phone use becomes interesting again, it needs a new ADR.
