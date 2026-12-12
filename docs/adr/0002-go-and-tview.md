# ADR-0002: Go with tview/tcell for the TUI

- Status: Accepted
- Date: 2026-12-12

## Context
The UX target is k9s, which is written in Go on `rivo/tview` + `gdamore/tcell`. Alternatives considered:

| Option | Pros | Cons |
|---|---|---|
| **Go + tview** | Same stack as k9s: table, pages and flex primitives map directly to the k9s patterns. Single static binary, fast startup, easy cross-compiling. | tview is widget-based (retained mode), so a custom heatmap needs a hand-written primitive |
| Go + Bubble Tea | Elm architecture, nice testing, lipgloss styling | Large tables need careful work for performance; less like k9s out of the box |
| Rust + ratatui | Performance, strong typing for binary codecs | Slower iteration; immediate mode needs more app-state plumbing; further from k9s |

## Decision
Use Go (latest stable, ≥1.23) with `rivo/tview` and `gdamore/tcell/v2`. Write custom primitives for the heatmap grid and braille plots that draw directly on the `tcell.Screen`.

## Consequences
- k9s's source is a useful reference for patterns: header and crumbs, the command prompt, the hint bar, page stacks. Don't copy its code. k9s is Apache-2.0, so any borrowed snippet must keep its attribution.
- `tcell.SimulationScreen` makes golden-snapshot tests possible (ADR-0013).
- Third-party libraries: `spf13/cobra` (CLI), `go-git/go-git/v5` (revisions), `sahilm/fuzzy` (filter), `gopkg.in/yaml.v3`, the standard library's `encoding/xml` and `log/slog`. Add others only with justification in the PR.
