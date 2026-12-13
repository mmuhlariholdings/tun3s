# tun3s — default key bindings

Following k9s: `:` for commands, `/` to filter, Enter to drill in, Esc to go back, `?` for help. Every binding maps to a named action and can be remapped in `config.yaml` (ADR-0010). The **M** column shows the milestone that delivers it.

We also borrow from other terminal apps where it keeps navigation shallow: a tab bar with number keys (as in lazygit and btop), a command palette that also jumps to parameters, a preview pane (as in file managers such as ranger), and help as an overlay rather than another level. ADR-0010 asks for differences from k9s to be recorded here; these are additions, and the k9s keys all still work.

## Global

| Key | Action | M |
|---|---|---|
| `:` | Command palette: matching commands and parameters; Enter runs or opens the highlighted one, ↑ ↓ choose, Tab completes | M2 |
| `1`–`6` | Tables, Scalars, Flags, All, Diff, Categories (resets the stack, like a `:` command) | M2 |
| `/` | Filter current view | M2 |
| `Esc` | Clear filter, close prompt, or pop view | M2 |
| `Enter` | Drill into the selection | M2 |
| `?` | Help for the current view, as an overlay (Esc or `?` closes it) | M2 |
| `Ctrl+c` / `:q` | Quit (asks if there are unsaved changes) | M2 |
| `d` | Describe the selected parameter | M2 |
| `x` | Hex view of the selected parameter | M2 |
| `*` (list views) | Toggle favourite | M2 |
| `u` / `Ctrl+r` | Undo / redo | M3 |
| `w` | Save revision | M4 |
| `X` | Export bin | M4 |
| `Ctrl+w s` | Split view | M6 |

## Lists

| Key | Action | M |
|---|---|---|
| `o` | Organise by category → type → none (like TunerPro's parameter tree) | M2 |
| `Enter` / `Space` on a group | Fold or unfold the group | M2 |
| `h` / `l` | Fold the current group / unfold it | M2 |
| `p` | Toggle the preview pane (needs at least 100 columns) | M2 |

## Alternative keys

Some Ctrl and Esc bindings also have a plain-key alternative, for convenience (for example, inside tmux). They aren't required for new bindings (ADR-0016).

| Binding | Plain-key alternative |
|---|---|
| `Esc` (back, clear filter, close prompt) | `q` or `Backspace` on an empty prompt |
| `Ctrl+c` (quit) | `:q` |
| `Ctrl+r` (redo) | `U` |
| `Ctrl+v` (select column) | `C` |
| `Ctrl+w s` (split view) | `:split` |
| `Shift+arrows` (range select) | `v`, then move |

## Commands

| Command | Alias | View | M |
|---|---|---|---|
| `:tables` | `:t` | Tables list | M2 |
| `:scalars` | `:s` | Scalars list | M2 |
| `:flags` | `:f` | Flags list | M2 |
| `:all` | `:a` | All parameters | M2 |
| `:cat` | | Category tree | M2 |
| `:fav` | | Favourites | M2 |
| `:defcheck` | | Definition diagnostics | M2 |
| `:diff [rev]` | `:d` | Diff vs baseline or a revision | M4 |
| `:rev` | | Revisions | M4 |
| `:ws [name]` | | Workspaces / switch | M4 |
| `:logs` | `:l` | Logs | M5 |
| `:theme <name>` | | Switch theme | M6 |
| `:q` | | Quit | M2 |

## Filter prefixes

| Prefix | Meaning |
|---|---|
| `c:` | Category |
| `u:` | Unit |
| `m:` | Modified vs baseline only |
| `h:` | Has log hits only |
| `k:` | Kind (`table`, `scalar`, `flag`) |
| `!term` | Negate |

You can combine them: `/c:boost m: target`.

## Table editor

| Key | Action | M |
|---|---|---|
| `h j k l` / arrows | Move | M2 |
| `H L` / `Home End` | Row start / end | M2 |
| `g g` / `G` | First / last row | M2 |
| `Tab` | Cycle display: value → raw → Δ → Δ% → baseline | M2 |
| `v` / `Shift+arrows` | Range select | M3 |
| `V` | Select row | M3 |
| `Ctrl+v` | Select column | M3 |
| `g a` | Select all | M3 |
| `=` | Set value | M3 |
| `+` / `-` | Add / subtract | M3 |
| `*` | Multiply (in the table editor; outside it, toggles favourite) | M3 |
| `%` | Change by percentage | M3 |
| `]` / `[` | Step up / down (step = 1 display unit, or configured) | M3 |
| `i` | Interpolate (prompts: rows / cols / both) | M3 |
| `S` | Smooth selection | M3 |
| `y` / `p` | Copy / paste (also as TSV to the system clipboard) | M3 |
| `r` | Revert selection to baseline | M3 |
| `L` | Lock or unlock the table | M3 |
| `!` (in an edit prompt) | Override min/max clamp | M3 |
| `o` | Cycle overlay: off → hits → dwell → value → deviation | M5 |
| `O` | Overlay settings (log, channels, filters) | M5 |
| `P` | Toggle line plot (1D/2D tables) | M6 |
