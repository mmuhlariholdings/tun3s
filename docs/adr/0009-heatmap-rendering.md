# ADR-0009: Tables are heatmaps with a custom grid primitive; no 3D

- Status: Accepted
- Date: 2026-12-12

## Context
TunerPro's 3D surface view is popular, but a terminal can't render it usefully. Most real editing happens in the grid anyway; colour shows where the shape of a table changes.

## Decision
- `widgets.HeatGrid` is a custom tview primitive. It draws cell text over a background colour mapped from the cell value through a palette, with frozen X and Y axis headers, virtual scrolling, and cursor and selection overlays.
- **Colour scale:** per table, `min..max` of the current values (or the XDF range if `scale: fixed`). Palettes: `thermal` (default, blue→green→yellow→red), `viridis` (colour-blind-safe) and `mono` (no background; bold or dim by value band).
- **Colour depth:** detect truecolor (`COLORTERM=truecolor|24bit`), otherwise quantise to the xterm 256 palette, otherwise fall back to `mono`.
- **Text contrast:** choose black or white text per cell by the background's luminance.
- **Overlay markers:** the cell border or underline style shows hit density; the focused-cell stats appear in a side panel.
- **1D/2D tables** additionally get a braille line plot (2×4 dots per character) with the baseline as a dim second series (M6).

## Consequences
- No dependency on terminal graphics protocols (sixel, kitty), so it works over SSH and in tmux.
- Golden tests encode the background colour per cell as palette indices, so they don't depend on the terminal.
