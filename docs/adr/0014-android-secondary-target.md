# ADR-0014: Android phones (via Termux) are a secondary target

- Status: Superseded by ADR-0016
- Date: 2026-12-12

## Context
The author plans to use a keyboard-equipped Android phone (Minimal Phone 2, full-colour display) as a terminal, alongside a laptop. MHD and DS1 both have Android apps, so bins and logs are already on the phone. The laptop stays the primary target. Phone support should cost little and must not reshape the design.

## Decision
1. **Runtime:** Termux on Android (arm64). Android's built-in Linux Terminal app, where a phone supports it, is a bonus and not a requirement.
2. **Build:** add a pure-Go Android build (`CGO_ENABLED=0 GOOS=android GOARCH=arm64`) to the M0 build matrix. In M0, confirm that it runs in Termux. If it doesn't, fall back to a static `linux/arm64` build, and record which one was chosen in this ADR's Consequences.
3. **Narrow screens:** below 80 columns, a compact layout applies: a one-line header, list views drop low-priority columns (each `ResourceSpec` column has a priority), and the hint bar shows only `?` for help. Above 80 columns, nothing changes.
4. **Keys:** every action must be reachable without Esc or Ctrl, which phone keyboards often lack or hide. Each Ctrl or Esc binding gets a plain-key alternative (KEYMAP.md, *Phone-friendly alternatives*).
5. **Files:** no special code. Import and export already take any path. Document Termux shared storage (`termux-setup-storage`, then `~/storage/shared/...`) as the place to swap files with the MHD and DS1 apps. The existing `export_hook` covers copying to a specific folder.
6. **Testing:** golden snapshots get a third size, 48×20, for the compact layout. Testing on a real phone is manual and happens once per milestone. It's a "should", not a release blocker.

## Consequences
- Small extra work in M0 (build target) and M2 (compact layout, alternative keys).
- No new dependencies. Git, file writes and the expression engine are already pure Go with no system dependencies.
- If phone use becomes primary later, revisit with a new ADR (e.g. touch input, larger default font sizing).
