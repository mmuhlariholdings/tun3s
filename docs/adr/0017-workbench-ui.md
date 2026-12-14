# ADR-0017: Workbench UI: persistent panes, tabs, palette and contextual keys

- Status: Accepted
- Date: 2026-12-13
- Supersedes: ADR-0010
- Amended by: ADR-0019 (point 4: a menu bar is a third view of the same actions), ADR-0021 (point 5: the file state moves from the top bar to the status line)

## Context
ADR-0010 modelled the UI on k9s: resource lists reached by `:` commands, a drill-down stack with breadcrumbs, and hints in a header. The M0 demo built that model and showed where it stops fitting a calibration editor:

- **Tuning is comparative.** You move between a handful of related tables (boost target, wastegate base, boost limit) many times a session. A stack makes you pop and push to get between them; it can't hold two places at once.
- **Context matters as much as the cell.** Stock value, change, limits, address and equation belong next to the grid, not one level down behind `d`.
- **Lists of resources aren't the main object.** k9s lists are the product; in tun3s the list is a way to reach a table and the table is the product.
- **Discoverability.** A header of hints and a set of `:` commands to remember suit an operator who already knows the tool. Our users are tuners first and terminal users second.

The project owner asked for the UI to be designed from first principles, using the best of current terminal apps, without the k9s mandate.

## Decision
The TUI is a **workbench**: a fixed set of panes that stay on screen, in the tradition of lazygit, helix, yazi, harlequin and VS Code.

1. **Three panes.** A *navigator* (parameter tree with an inline filter and Category / Type / Changed grouping), the *main* pane (a start screen, or open parameters as tabs), and an *inspector* that describes whatever has focus: the cell under the cursor, the selected parameter or group.
2. **Focus, not depth.** `Tab` moves focus between panes; `Esc` steps back towards the list. Nothing is more than one level deep. The focused pane gets the accent border.
3. **Tabs** keep several parameters open with their own cursor and display mode (`{` `}` to switch, `x` to close). Opening a parameter that is already open switches to its tab.
4. **One way to reach everything:** a fuzzy *command palette* (`Ctrl+P` or `:`) over actions and parameters, and a *Space menu* (which-key style) that lists every action with its key. Actions not built yet are shown with their milestone, so the roadmap is visible in the UI.
5. **Visible state.** A top bar shows the vehicle, ROM, change count, stock ROM, revision and checksum status. A status line shows a mode pill (LIST, TABLE, FILTER …) and the location. A key bar shows the few keys that matter in the current context, and `?` shows all of them.
6. **Responsive layout.** Pane widths follow the terminal width; the inspector needs 110 columns; below 100 an open editor takes the full width; `z` zooms the focused pane. 80×24 remains the minimum (ADR-0016).
7. **Mouse as a complement.** Click to focus, open, switch tabs and modes; wheel to scroll. Everything still works from the keyboard alone (FR-UI-10).
8. **Keymap.** Kept from ADR-0010: keys map to named actions, and `config.yaml` can remap them. Single-letter keys follow vim and lazygit habits (`hjkl`, `gg`/`G`, `/`, `q`).

ADR-0002 (Go with tview and tcell) stands. The workbench draws on tcell directly inside one tview primitive, so tview's widget set doesn't shape the design. Its k9s rationale is now history; the reasons that still hold are the single static binary, startup speed and cross-compiling.

## Consequences
- The generic `ResourceList`, the navigation stack and breadcrumbs from ADR-0010 go away. Views become panes and tabs; ARCHITECTURE §8 describes them.
- KEYMAP.md is rewritten. `1`–`6` view switching and most `:` commands are gone; the palette finds actions by name instead. `d` (describe) is replaced by the inspector, which is always visible.
- Golden snapshots cover the workbench states (start, table, scalar, flag, tabs, filter, grouping, palette, Space menu, help, zoom) at 80×24 and 120×40.
- Split view (FR-UI-8) becomes a second main pane in M6 rather than a separate mode.
