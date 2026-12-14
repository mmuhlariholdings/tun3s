# tun3s — default key bindings

tun3s is a workbench (ADR-0017): a parameter list on the left, open parameters as tabs in the middle and an inspector on the right. `Tab` moves focus between panes and `Esc` steps back towards the list. You never need to remember more than three keys:

- **`Ctrl+P`** (or `:`) finds any parameter or action by name.
- **`Space`** opens a menu of every action with its key.
- **`?`** lists every key.

The key bar at the bottom shows the keys that matter where you are. Every binding maps to a named action, and `config.yaml` can remap single keys (M6): see *Remapping keys* below. The **M** column shows the milestone that delivers it. The M2 keys work in `tun3s open` and in `tun3s demo`; the M3 edit keys work in a workspace and in `tun3s open` (the demo is read-only and says so); the M4 keys need a workspace (`tun3s` with no arguments, after `tun3s init`), and in `tun3s open` they say so. *early* marks the log viewer, built ahead of M5 at the owner's request.

## Anywhere

| Key | Action | M |
|---|---|---|
| `Ctrl+P` / `:` | Command palette: fuzzy search over actions and parameters; Enter runs or opens | M2 |
| `Space` | Actions menu (shows each action's key; later actions show their milestone) | M2 |
| `/` | Filter the parameter list (focuses it) | M2 |
| `Tab` / `Shift+Tab` | Next / previous pane; in split view, list → left half → right half | M2, M6 |
| `{` / `}` | Previous / next open tab | M2 |
| `x` | Close the tab | M2 |
| `z` | Zoom the focused pane; `Esc` or `z` again restores | M2 |
| `Esc` | Step back: leave zoom, then back to the tab this one was opened from (a diff or cell diff), then editor → list, then clear the filter | M2, M4 |
| `?` | Every key, as an overlay | M2 |
| `q` / `Ctrl+C` | Quit; with unsaved changes the first press warns and a second quits | M2, M3 |
| `u` / `U` (`Ctrl+R`) | Undo / redo | M3 |
| `Ctrl+O` | Open a file from disk: a ROM, stock ROM, definition or log. See *File picker* | M7 |
| `F10` / `Alt`+letter | Menu bar: see *Menu bar* | M7 |
| `F1` | Help centre: tuning fundamentals, guides and missions | M8 |

## Space menu

On a short terminal the menu shows its keys in two columns.

| Key | Action | M |
|---|---|---|
| `Space f` | Find a parameter or command (same as `Ctrl+P`) | M2 |
| `Space o` | Open a file (same as `Ctrl+O`) | M7 |
| `Space /` | Filter the parameter list | M2 |
| `Space c` | Show changed parameters only | M2 |
| `Space g` / `Space k` | Group by category / by type | M2 |
| `Space s` | Start screen (`j`/`k`, `PgUp`/`PgDn`, `Home`/`End` move through the changes; the list scrolls) | M2 |
| `Space x` | Close the tab | M2 |
| `Space n` / `Space i` | Toggle the parameter list / the inspector | M2 |
| `Space z` | Zoom the focused pane | M2 |
| `Space h` | Hex view of the parameter | M2 |
| `Space w` | In a workspace: save a revision, with a generated message you can edit (typing replaces it). In `tun3s open`: save to the working ROM (`tune.bin` → `tune.working.bin`) | M3, M4 |
| `Space r` | Revision history: see *Revisions and diffs* | M4 |
| `Space e` | Export the ROM for flashing: asks for a path, then shows the diff summary, the checksum status and warnings; `y` exports, `f` exports and tags `flashed-DATE`, `Esc` cancels. Refused while there are unsaved edits | M4 |
| `Ctrl+P` *ws* (`:ws`) | List workspaces and switch to another (refused while there are unsaved edits) | M4 |
| `Space l` | Open a datalog in the log viewer (in the demo: the sample log) | early |
| `Ctrl+P` *overlay* | Overlay settings for the open table (the same as `O`); *cycle the overlay* is `o` | M5 |
| `Space t` | Theme: `↑↓` / `j k` preview dark or light chrome with the thermal, viridis or mono heatmap, `Enter` keeps it (saved to `config.yaml`), `Esc` restores | M6 |
| `Space ?` / `Space q` | Help / quit | M2 |
| `Ctrl+P` *new workspace* | New workspace: see *New workspace* | M7 |
| `Space a` | *What is this parameter?*: open the help-centre article for the selected or open parameter | M8 |
| `Space m` | Check the running mission: see *Missions* | M8 |
| `Space M` | Show the running mission's next hint, from any tab | M8 |

## Help centre (M8)

`F1` (or Learn → *Help centre*) opens the help centre as a tab: the fundamentals of tuning, then *Coming from …* guides for users of other editors. Everything in it is embedded in the binary and works offline; the same Markdown is in `docs/learn/` and `docs/guides/`.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `PgUp PgDn`, `g` / `G` | Contents: choose an article | M8 |
| `Enter` / `l` / `→` | Read it | M8 |
| `j k`, `PgDn` / `Space`, `PgUp`, `g` / `G` | In an article: scroll, page, top, end | M8 |
| `n` / `]`, `p` / `[` | Next / previous article | M8 |
| `h` / `←` / `Esc` | Back to the contents; `Esc` there goes back to the list | M8 |

The inspector's *What is this?* section guesses, offline, what the selected parameter controls (boost, fuelling, ignition timing, knock control, torque, pedal, limiter or idle) from its name, category, unit and axes, labels the guess as a guess with its reasons, and warns when a parameter looks like a custom or template entry (a name such as *Custom map*, an address of 0, or one laid over several other parameters). The definition's own description, when it has one, is shown above it. `Space a` opens the matching article.

## Missions (M8)

Learn → *Missions* (or *Missions* on the launcher) lists game-style assignments played on a synthetic **training car** that ships with tun3s. Starting a mission opens the car afresh from stock with its log; nothing you own is opened or written. Work in the parameter's own tab as usual, then press `Space m` from anywhere to check: a wrong attempt says what is off (cells outside the region changed, a cell off by how much, a step too large).

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `Enter` | The list: choose and start a mission | M8 |
| `c` / `Space m` | Check the mission | M8 |
| `h` / `Space M` | Reveal the next hint; `Space M` shows it from any tab, and a failed check points to it | M8 |
| `r` | Restart the mission (the car goes back to stock) | M8 |
| `n` | After a mission: start the next one | M8 |
| `Esc` | Back to the list; `Esc` there goes back to the parameter list | M8 |
| `{` `}` | Switch between the mission and the tabs you work in | M2 |

Progress (missions done, best times and the daily streak) is kept in `progress.yaml` in the config directory. Missions are YAML: your own in `missions/` in the config directory are listed after the shipped ones, which are in `training/missions/` in the repository.

## File picker (M7)

`Ctrl+O` opens a browser of the disk, starting in the folder tun3s was started in (then wherever you last picked a file). It lists folders and the files tun3s can open (`.xdf`, `.bin`, `.ori`, `.rom`, `.mod`, `.ecu`, `.dat`, `.csv`, `.txt`, `.log`, `.tsv`), and above them, with ★, the files of recent sessions.

| Key | Action | M |
|---|---|---|
| type | Fuzzy-filter the list; a path (`/…`, `~/…`, `dir/file`) goes straight there on `Enter` | M7 |
| `↑ ↓` (`Ctrl+P` / `Ctrl+N`), `PgUp PgDn`, `Home End` | Move | M7 |
| `Enter` / `→` | Open the folder, or choose the file | M7 |
| `Backspace` / `←` | Delete a character; on an empty filter, up a folder | M7 |
| `Tab` / `Ctrl+A` | All files, or only the ones tun3s opens | M7 |
| `Ctrl+U` | Clear the filter | M7 |
| `Esc` | Close | M7 |

After choosing a file, pick its role (`↑ ↓` and `Enter`, or its letter): `r` the ROM to edit, `s` a stock ROM to compare with, `d` the definition, `l` a log. The likeliest role is preselected by extension. In a workspace the file is imported first (read-only, as `tun3s import` does). A new definition keeps your edits; a new ROM replaces the one you're editing, so with unsaved edits tun3s asks first: `w` saves them (a revision, or the working ROM), `d` discards them, `Esc` cancels.

## New workspace (M7)

From the palette (*new workspace*), the File menu, or the launcher. A form asks for a name, then the definition, the stock ROM, the ROM to tune (the stock ROM unless you choose another) and any logs, each chosen with the file picker. `↑ ↓` / `Tab` move between fields, `Enter` chooses a file (or adds a log), `Backspace` clears a field, and `Enter` on *Create workspace* checks the files, creates the workspace and imports them, as `tun3s init` and `tun3s import` would. Nothing is created when the files can't be read together. `Esc` cancels.

`tun3s` with no workspace yet, in a terminal, opens the **launcher**: *New workspace*, *Open files*, *Try the demo* and your recent sessions. `↑ ↓` choose and `Enter` opens.

## Menu bar (M7)

The menus sit at the left of the top bar: File, Edit, View, Table, Log, Learn and Help. They never collapse: the file state lives on the right of the status line (ADR-0021). Each menu lists actions with their key on the right, so browsing them teaches the keys; actions that arrive later show their milestone. The Learn menu holds the help centre, *What is this parameter?*, the missions and the guides.

| Key | Action | M |
|---|---|---|
| `F10` | Open the File menu (`F10` again closes) | M7 |
| `Alt+F` `Alt+E` `Alt+V` `Alt+T` `Alt+O` `Alt+L` `Alt+H` | Open File, Edit, View, Table, L*o*g, Learn, Help | M7 |
| `↑ ↓` (`j k`) | Move | M7 |
| `← →` (`h l`, `Tab`) | Previous / next menu | M7 |
| `Enter` | Run the item | M7 |
| `Esc` | Close | M7 |

Click a title to open it, an item to run it, anywhere else to close. Edit and Table items act on the open tab exactly as their keys do. Some terminals send `Alt` as `Esc` then the key, or not at all (macOS Terminal: enable *Use Option as Meta key*; iTerm2: set Option to *Esc+*); `F10` and the mouse always work.

## Revisions and diffs (M4)

`Space r` opens the revision history as a tab, newest first.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `g` / `G` | Move | M4 |
| `Enter` | Open a diff tab of what the revision changed (against the one before it) | M4 |
| `m` | Mark the revision (◆); `Enter` on another then compares the two, older → newer. `m` on the marked one clears it | M4 |
| `s` | Compare the stock ROM with the revision | M4 |

In a diff tab, `j k` (`g` / `G`) move through the changed parameters and `Enter` on a table opens its cell diff: a read-only table tab in Δ mode, where Δ is the newer revision minus the older and *Stock* shows the older. On a scalar or flag, `Enter` shows its change. `Esc` goes back the way you came: cell diff → diff → revisions → the list. Tabs opened from the list, the palette or the Space menu go straight to the list.

## Parameter list

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓` | Move | M2 |
| `PgUp PgDn` | Page | M2 |
| `g` / `G` (`Home` / `End`) | Top / bottom | M2 |
| `Enter` / `l` / `→` | Open the parameter, or unfold a group | M2 |
| `Enter` on a group | Fold or unfold it | M2 |
| `h` / `←` | Fold the group | M2 |
| `o` | Group by category → type → changed (like TunerPro's parameter tree) | M2 |

While the filter has focus, type to narrow the list, `↑ ↓` (`Ctrl+P` / `Ctrl+N`) move, `Enter` opens and keeps the filter, `Esc` clears it, and `Backspace` on an empty filter leaves it.

### Filter prefixes

| Prefix | Meaning |
|---|---|
| `c:` | Category |
| `u:` | Unit |
| `m:` | Changed from stock only |
| `h:` | Tables the overlay log has samples on (M5; needs a workspace with a log). Unmapped tables use the channels guessed from their axis units |
| `k:` | Kind (`table`, `scalar`, `flag`) |
| `!term` | Negate |

You can combine them: `/c:boost m: target`.

## Log viewer

Opened with `Space l`, from a log in the parameter list, or with `tun3s log FILE.csv`. Logs are read-only.

| Key | Action | M |
|---|---|---|
| `h` `l` / `←` `→` | Move the cursor one column; `H` `L` / `Shift+←` `Shift+→` move ten | early |
| `g g` / `G` (`Home` / `End`) | Cursor to the start / end of the log | early |
| `j` `k` / `↓` `↑` | Focus the next / previous channel | early |
| `J` `K` | Move the focused channel down / up | early |
| `+` (`=`) / `-` | Zoom in / out around the cursor | early |
| `0` | Fit the whole log | early |
| `PgUp` / `PgDn` | Pan by most of a window | early |
| `1` / `2` (`m` toggles) | Stacked charts / one overlay chart | early |
| `a` | Y scale: the visible window or the whole log | early |
| `c` | Channel picker: type to search, `Space` shows or hides, `Esc` done | early |
| `d` | Hide the focused channel | early |

Mouse: click a chart to move the cursor, click the overview bar to jump, wheel to zoom.

## Table editor

| Key | Action | M |
|---|---|---|
| `h j k l` / arrows | Move | M2 |
| `H L` / `Home End` | Row start / end | M2 |
| `g g` / `G` | First / last row | M2 |
| `PgUp PgDn` | Page | M2 |
| `1` `2` `3` `4` | Display: Value, Δ, Δ%, Stock | M2 |
| `m` / `M` | Next / previous display mode | M2 |
| `v` / `Shift+arrows` | Range select | M3 |
| `V` | Select row | M3 |
| `Ctrl+V` | Select column | M3 |
| `g a` | Select all | M3 |
| `=` | Set value | M3 |
| `+` / `-` | Add / subtract | M3 |
| `*` | Multiply | M3 |
| `%` | Change by percentage | M3 |
| `]` / `[` | Step up / down by one display unit, or by the unit's step from `steps:` in `config.yaml` | M3, M6 |
| `i` | Interpolate (one row or column goes straight along it; a block prompts: rows / cols / both) | M3 |
| `S` | Smooth selection | M3 |
| `y` / `p` | Copy / paste at the cursor (copy also puts TSV on the system clipboard where the terminal supports it) | M3 |
| `r` | Revert selection to stock (without `--stock`: to the ROM as opened) | M3 |
| `!` (in an edit prompt) | Clamp values outside min/max instead of refusing the edit | M3 |
| `Esc` | Clear the selection, then back to the list | M3 |
| `o` | Cycle the datalog overlay: off → hits → dwell → value → deviation. Value and deviation are skipped until `O` names their channels. The first time on a table with no axis map, it opens `O` with the channels guessed from the axis units | M5 |
| `O` | Overlay settings: log, X/Y axis channels, value and target channels, time range, gear, minimum throttle, steady state (max rpm/s), nearest or bilinear cells. `↑↓` field, `←→` choose, type numbers, `Enter` applies, `Esc` cancels. The axis map and cell assignment go into `workspace.yaml` and the next revision; the rest lasts for the session | M5 |
| `P` | Toggle the line plot below the grid: one row's values in braille, stock dim, the cursor's column marked. On by default for one-row tables; in a table with rows it follows the cursor's row | M6 |

Locking a table, the raw-value display and split view are palette actions (`Ctrl+P` then type *lock*, *raw* or *split*): M3, M2 and M6. *Split* shows two tabs side by side: the other half gets the tab you were on before, `{` `}` change the focused half's tab, and *split* again (or closing down to one tab) ends it. It needs two open tabs and a main pane of 60 columns; the inspector, then the list, give way to make room. *Show raw values* switches the open table between engineering and stored values; scalar and flag cards always show their raw value. Edits use engineering values, so they are refused while a table shows raw values. In a workspace, locks are stored in `workspace.yaml` and the next revision records them; in `tun3s open` they last for the session.

With an overlay on, each cell shows the overlay figure (hits, seconds, the channel's mean or the mean of value − target) and `·` where no sample fell; the colour stays the table's own heatmap, and an underline marks cells with samples, bold where they hold at least half the busiest cell's count (ADR-0009). The status line and the inspector show the focused cell's hits, dwell, mean ± standard deviation and deviation. Overlays need a workspace with a log: `tun3s import log FILE.csv`.

Every edit is one undo step. An edit that would take any value outside the parameter's limits changes nothing: the prompt stays open with a warning, and adding `!` clamps instead.

## Scalar and flag cards

| Key | Action | M |
|---|---|---|
| `=` `+` `-` `*` `%` | Edit a scalar through the value prompt (`!` clamps) | M3 |
| `]` / `[` | Step a scalar up / down by one display unit | M3 |
| `Enter` / `=` | Toggle a flag | M3 |
| `r` | Revert to stock | M3 |

## Hex view

Opened with `Space h` for the selected or open parameter. It shows the parameter's bytes with four rows of neighbours on each side: the parameter's bytes are bright, and bytes that differ from stock are amber and underlined.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓` | Scroll | M2 |
| `PgUp PgDn` | Page | M2 |
| `g g` / `G` (`Home` / `End`) | Top / bottom | M2 |

## Mouse

| Gesture | Action | M |
|---|---|---|
| Click a parameter | Open it | M2 |
| Click a tab, mode or grouping segment | Switch to it | M2 |
| Click a cell | Move the cursor there | M2 |
| Wheel | Scroll the pane under the pointer | M2 |
| Click outside an overlay | Close it | M2 |

## Remapping keys (M6)

`config.yaml` (in `$XDG_CONFIG_HOME/tun3s/`, or `$TUN3S_HOME`) maps action names to keys:

```yaml
keymap:
  table.plot: t          # t toggles the plot too (P still does)
  table.overlay: ctrl+o
theme: light             # dark | light
heatmap: viridis         # thermal | viridis | mono
steps:                   # ] and [ step by these, per unit
  hPa: 10
  rpm: 100
```

`tun3s keys` lists every action with its context (global, list or table) and its key, with your overrides applied and any problems at the end. A key is one character, `space`, `ctrl+LETTER`, `alt+LETTER`, or a named key: `esc`, `tab`, `backtab`, `enter`, `backspace`, `up`, `down`, `left`, `right`, `pgup`, `pgdn`, `home`, `end`, `f1` to `f12` (M7, ADR-0020). An override adds a key: the default keeps working. It can't take another action's default key where both work (a global action can't take `y`, the table's copy key), but a list or table action may take a global key, which then means that action in its own context only (`list.group: space` groups the list, and `Space` still opens the menu everywhere else). Table keys also work on scalar and flag cards. Key sequences (`g g`, `g a`) and the keys after `Space` can't be remapped. Unknown action names, keys tun3s can't read, keys already taken and two overrides on one key are printed when tun3s starts and ignored; the alphabetically first override keeps a contested key.

Since M7 every key is a named action, including `back` (`Esc`), `pane.next` / `pane.prev` (`Tab` / `Shift+Tab`), `cursor.up` … `cursor.right` (the arrows), `page.up`, `page.down`, `page.top`, `page.bottom`, `confirm` (`Enter`), `erase` (`Backspace`), `open.file` (`Ctrl+O`), `menubar` (`F10`) and `help.centre` (`F1`). An override of one of these named keys also works inside dialogs, the palette, the picker and the menus: a remapped `back` closes them as `Esc` does. Plain characters are never remapped inside dialogs, so you can still type them. The key bar, the menus, the palette and help show your keys.

### Keyboards without Esc, Tab, arrows, F-keys or brackets

Some keyboards, such as those on some phones, have no `Esc`, `Tab`, arrows, F-keys or `= [ ] { }`. Copy this into `config.yaml` and every action stays in reach:

```yaml
keymap:
  back: ctrl+g          # Esc
  pane.next: ctrl+w     # Tab
  pane.prev: ctrl+b     # Shift+Tab
  tab.prev: ","         # {
  tab.next: "."         # }
  table.set: s          # =
  table.step.down: "("  # [
  table.step.up: ")"    # ]
  menubar: alt+m        # F10
```

Tables still move with `h j k l`, lists with `j k`, and the palette (`Ctrl+P`) reaches everything else. tun3s needs a terminal of at least 80×24 (ADR-0016).
