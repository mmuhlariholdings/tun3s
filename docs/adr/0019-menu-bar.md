# ADR-0019: A menu bar drawn from the action registry

- Status: Accepted (amended by ADR-0022: the menus open with Space, and F10, Alt+letter and F1 have no default)
- Date: 2026-12-13
- Amends: ADR-0017 point 4
- Amended by: ADR-0021 (point 3: the titles never collapse; the file state moves to the status line)

## Context
ADR-0017 gives one way to reach everything: the command palette and the Space menu, both over the same named actions. The project owner asked for a file menu, "if that's a TUI convention, to give shortcuts context", as long as tun3s stays a terminal-native application.

It is a convention in full-screen terminal programs: Midnight Commander, Turbo Vision apps, `nano`'s help line, `htop`'s function-key bar, Microsoft Edit and many text-mode IDEs show a menu bar, usually opened with `F10` or `Alt` plus a letter. Its value is the one the owner names: a menu groups actions under nouns (File, Edit, View …) and shows each action's key beside it, so people learn the keys by browsing. The Space menu does part of this, but it is one long list, and new users don't know to press Space.

The cost is a screen row, which matters at 80×24, and a third surface that could drift from the palette and the Space menu.

## Decision
1. **A menu bar is a third view of the same action registry**, not a separate list of commands. Each action gains a menu name; the palette, the Space menu and the menu bar are all generated from it, so they can't disagree. Unbuilt actions show their milestone, as in the Space menu.
2. **Menus:** File (new workspace, open a file, recent files, switch ROM, definition, stock or log, save, export, quit), Edit (undo, redo, edit operations, lock), View (panes, split, zoom, plot, theme, display mode), Table, Log, Learn (help centre, missions, "coming from …" guides) and Help.
3. **No extra row.** The menu titles sit at the left of the existing top bar (`File Edit View …`) and the state on its right, which already holds the vehicle, ROM, revision and checksum. Where the bar is too narrow for both, the titles collapse to a single `≡ Menu` entry.
4. **Keys:** `F10` opens the first menu, `Alt`+the underlined letter opens that menu, arrows move, `Enter` runs, `Esc` closes. Clicking a title opens it. Each item shows its key on the right. `F10` and `Alt` combinations are added to the keymap and can be remapped (ADR-0017 point 8).
5. Drawn with tcell inside the workbench primitive, like every other overlay; no tview menu widget.

## Consequences
- ADR-0017 point 4 reads "one *registry*, three views" instead of two.
- New golden snapshots: the bar, and each menu open, at 80×24 and 120×40.
- KEYMAP.md gains the menu bindings and lists each action's menu.
- Some terminals (macOS Terminal by default) send `Alt` as `Esc` + key or not at all; `F10` and the mouse always work, and the docs say how to set "Option as Meta".
