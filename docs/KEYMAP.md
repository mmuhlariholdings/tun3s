# tun3s — default key bindings

tun3s is a workbench (ADR-0017): a parameter list on the left, open parameters as tabs in the middle and an inspector on the right. `Tab` moves focus between panes and `Esc` steps back towards the list. You never need to remember more than three keys:

- **`Space`** opens the menus: then a menu's letter, then an item's letter (ADR-0022).
- **`Ctrl+P`** (or `:`) finds any parameter or action by name.
- **`?`** lists every key.

No default needs a function key or `Alt`, so every key works in GNOME Terminal, macOS Terminal and iTerm2 without changing their settings.

The key bar at the bottom shows the keys that matter where you are. Every binding maps to a named action, and `config.yaml` can remap single keys (M6): see *Remapping keys* below. The **M** column shows the milestone that delivers it. The M2 keys work in `tun3s open` and in `tun3s demo`; the M3 edit keys work in a workspace and in `tun3s open` (the demo is read-only and says so); the M4 keys need a workspace (`tun3s` with no arguments, after `tun3s init`), and in `tun3s open` they say so. *early* marks the log viewer, built ahead of M5 at the owner's request.

## Anywhere

| Key | Action | M |
|---|---|---|
| `Space` | The menus: see *Menus* | M2, ADR-0022 |
| `Ctrl+P` / `:` | Command palette: fuzzy search over actions and parameters; Enter runs or opens | M2 |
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
| `Ctrl+S` | In a workspace: save a revision, with a generated message you can edit (typing replaces it). In `tun3s open`: save to the working ROM (`tune.bin` → `tune.working.bin`) | ADR-0022 |

## Menus (ADR-0022)

The menus sit at the left of the top bar: File, Edit, View, Table, Learn and Help. They never collapse: the file state lives on the right of the status line (ADR-0021).

`Space` gives the bar focus and each title shows its letter. A menu's letter opens it, and each item shows its letter on the left and its direct key, if it has one, on the right. So every action is `Space`, a menu letter and an item letter, and browsing the menus teaches the letters.

| Key | Action |
|---|---|
| `Space` | Give the bar focus (`Space` again, or `Esc`, closes it) |
| `f` `e` `v` `t` `l` `h` | Open File, Edit, View, Table, Learn or Help |
| the item's letter | Run it |
| `← →` (`Tab`) | Previous / next menu |
| `↑ ↓` (`Ctrl+P` / `Ctrl+N`), `Home` `End` | Move through the items |
| `Enter` | Open the menu, or run the item |
| `Esc` | Step back: from a menu to the titles, then close |

Click a title to open it, an item to run it, anywhere else to close. Edit and Table items act on the open tab exactly as their keys do.

| Menu | Items |
|---|---|
| `f` File | `o` open a file (`Ctrl+O`) · `n` new workspace · `w` workspaces (`:ws`) · `s` save (`Ctrl+S`) · `r` revision history · `e` export · `l` open a log · `q` quit |
| `e` Edit | `u` undo · `U` redo · `=` set · `+` add · `-` subtract · `*` multiply · `%` percentage · `]` `[` step up / down · `y` copy · `p` paste · `r` revert to stock · `k` lock or unlock |
| `v` View | `/` filter · `c` changed only · `g` group by category · `t` group by type · `s` start screen · `}` `{` next / previous tab · `x` close tab · `n` parameter list · `i` inspector · `z` zoom · `h` hex view · `w` raw values · `p` split · `m` theme |
| `t` Table | `v` select · `V` rows · `i` interpolate · `S` smooth · `1` `2` `3` `4` value, Δ, Δ%, stock · `m` next display · `P` plot · `o` cycle the overlay · `O` overlay settings |
| `l` Learn | `c` help centre · `a` what is this parameter? · `m` missions · `k` check the mission · `t` mission tip · `g` coming from another editor |
| `a` AI | While off: `e` turn on AI explanations · `x` `X` `w` `l` `F` copy a prompt for any chat app. While on: `x` explain this change · `X` explain all changes · `w` what is this parameter? · `l` troubleshoot this log · `F` propose fixes from the log (AI) · `m` change the model · `k` replace the key · `t` test the connection · `d` turn off and delete the key (ADR-0023). Always: `f` propose fixes from the log (tun3s's rules, offline) · `r` review proposals (M11, ADR-0024) · `p` tuning programmes (M12) |
| `h` Help | `?` keys · `f` find (`Ctrl+P`) |

So export is `Space f e`, the hex view `Space v h`, the theme `Space v m` and checking a mission `Space l k`.

*Export* asks for a path, then shows the diff summary, the checksum status and warnings; `y` exports, `f` exports and tags `flashed-DATE`, `Esc` cancels. When some changed cells came from accepted proposals, it counts them and asks again: `y` exports them too (M11). It is refused while there are unsaved edits. *Start screen*: `j`/`k`, `PgUp`/`PgDn`, `Home`/`End` move through the changes. *Theme*: `↑↓` / `j k` preview dark or light chrome with the thermal, viridis or mono heatmap, `Enter` keeps it (saved to `config.yaml`), `Esc` restores. *Open a log* in the demo opens the sample log.

## Help centre (M8)

Learn → *Help centre* (`Space l c`) opens the help centre as a tab: the fundamentals of tuning, then *Coming from …* guides for users of other editors. Everything in it is embedded in the binary and works offline; the same Markdown is in `docs/learn/` and `docs/guides/`.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `PgUp PgDn`, `g` / `G` | Contents: choose an article | M8 |
| `Enter` / `l` / `→` | Read it | M8 |
| `j k`, `PgDn` / `Ctrl+D`, `PgUp` / `Ctrl+U`, `g` / `G` | In an article: scroll, page, top, end | M8 |
| `n` / `]`, `p` / `[` | Next / previous article | M8 |
| `h` / `←` / `Esc` | Back to the contents; `Esc` there goes back to the list | M8 |

The inspector's *What is this?* section guesses, offline, what the selected parameter controls (boost, fuelling, ignition timing, knock control, torque, pedal, limiter or idle) from its name, category, unit and axes, labels the guess as a guess with its reasons, and warns when a parameter looks like a custom or template entry (a name such as *Custom map*, an address of 0, or one laid over several other parameters). The definition's own description, when it has one, is shown above it. `Space l a` opens the matching article.

## AI explanations (M9, ADR-0018, ADR-0023)

Off until you turn them on, from the AI menu. While AI is off, its first item, *Turn on AI explanations* (`Space a e`), opens a form: type or paste a key, which is masked and kept in a file only you can read, never in `config.yaml`, and name the model (default `claude-opus-5-5`). `↑ ↓` / `Tab` move between fields, `Enter` turns AI on or tests the connection (which sends no tune data and turns AI on too), `Esc` cancels. It won't turn on without a key. `ANTHROPIC_API_KEY`, when set, takes precedence over the file.

While AI is on, `Space a m` changes the model, `Space a k` replaces the key and `Space a t` tests the connection. `Space a d` turns AI off: it asks first (`y` turns off, `Esc` keeps it on), then deletes the AI settings from `config.yaml` and the key file. Notes saved in workspaces stay; a key in `ANTHROPIC_API_KEY` is your shell's, so unset it yourself.

*Explain this change* (`Space a x`) explains the selected parameter's change from stock; *Explain all changes* (`Space a X`) explains the open diff tab's changes, or else the whole ROM against stock; *What is this parameter? (AI)* (`Space a w`) asks what a parameter is, adding the offline guess and its neighbours' names. Each opens the **AI tab** on the exact text that would be sent: parameter names, descriptions, units, axes and values, never the ROM, file paths or revisions.

*Troubleshoot this log* (`Space a l`, M10, ADR-0024) needs a log tab: it sends the log's full-throttle pulls, the offline findings, the samples around each one and, in a workspace, the parameters related to them. The log's file name isn't sent.

| Key | Action | M |
|---|---|---|
| `Enter` | Send the text shown; after a failure, try again | M9 |
| `y` | Copy the text, for any chat app (all there is with AI off); on an answer, copy the answer | M9 |
| `j k`, `PgDn` / `Ctrl+D`, `PgUp` / `Ctrl+U`, `g` / `G` | Scroll, page, top, end | M9 |
| `Esc` | While asking: cancel | M9 |
| `s` | Save the answer as a workspace note (`notes/`, committed) | M9 |
| `p` | Show the text that was sent again | M9 |
| `x` | Close the tab | M2 |

Answers are labelled AI-generated: they can be wrong, and tun3s doesn't judge whether a tune is safe.

## Proposed edits (M11, ADR-0024)

*Propose fixes from the log* proposes edits for what the open log tab shows, or else the workspace's latest log; it needs a workspace. `Space a f` uses tun3s's own rules, offline: take timing out where knock was logged, richen lambda targets where the log ran lean. `Space a F` asks the AI instead (with AI off, it opens the prompt to copy; paste the answer back with `tun3s propose --answer`). Either way, every proposal passes tun3s's guardrails (step limits, a cap against stock, the direction the finding calls for, only the cells the log covers, never limiters, knock control, component protection or emissions) and opens in the **Proposals tab**. Nothing changes until you accept it. `Space a r` opens the tab on the newest set.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `g` / `G` | Move between proposals and their cells | M11 |
| `a` | Accept the proposal under the cursor: its cells not skipped, with any changed values, checked against the guardrails again | M11 |
| `s` | Skip the cell, or put it back; on a proposal's heading, all of its cells | M11 |
| `e` | Change the cell's proposed value before accepting | M11 |
| `r` | Reject the proposal | M11 |
| `Enter` | Open the table at the cell | M11 |

## Tuning programmes (M12, ADR-0024)

`Space a p` opens the **Programmes tab**. With no programme running, it lists *Fix log issues*, *Less wheelspin* and *Throttle response* and the questions about the car (fuel, hardware, condition, use, and feel for throttle response); any left unanswered halves the limits. With one running, it shows the declaration, what to log next and each step. Every screen states that tun3s doesn't check whether a tune is safe.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `g` | Move between programmes and questions (none running) | M12 |
| `Enter` | Start the programme under the cursor, or answer the question | M12 |
| `n` | Check the log (the open log tab's, or the latest) and take the next step with tun3s's rules | M12 |
| `N` | The same, with the AI proposing (with AI off, it opens the prompt to copy). Back-offs, refused logs, the end and the caps never ask a model | M12 |
| `r` | Review the latest step's proposals in the Proposals tab | M12 |
| `X` | Stop the running programme; its proposals stay | M12 |
| `[` / `]` | Previous / next proposal set | M11 |

Accepting makes an ordinary edit: `u` undoes it and `Ctrl+S` saves it as a revision, whose message gains an `AI-proposed:` (or `Proposed-by-rules:`) trailer. Tables mark proposed cells `✧` and accepted ones `✦` in the AI colour, while the cell still holds the accepted value; the inspector says where the cell's value came from. The diff tab and the revision list carry the same badge. The guardrails are general starting points, not limits for your engine: tun3s never calls a proposal safe.

## Missions (M8)

Learn → *Missions* (or *Missions* on the launcher) lists game-style assignments played on a synthetic **training car** that ships with tun3s. Starting a mission opens the car afresh from stock with its log; nothing you own is opened or written. Work in the parameter's own tab as usual, then press `Space l k` from anywhere to check: a wrong attempt says what is off (cells outside the region changed, a cell off by how much, a step too large).

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `Enter` | The list: choose and start a mission | M8 |
| `c` / `Space l k` | Check the mission | M8 |
| `t` / `Space l t` | Show the next tip; `Space l t` shows it from any tab, and a failed check points to it | M8 |
| `PgDn` / `Ctrl+D`, `PgUp` / `Ctrl+U` | Page | M8 |
| `R` | Restart the mission (the car goes back to stock) | M8 |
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

## Revisions and diffs (M4)

`Space f r` opens the revision history as a tab, newest first.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓`, `g` / `G` | Move | M4 |
| `Enter` | Open a diff tab of what the revision changed (against the one before it) | M4 |
| `v` | Mark the revision (◆); `Enter` on another then compares the two, older → newer. `v` on the marked one clears it | M4 |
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
| `c` | Group by category → type → changed (like TunerPro's parameter tree) | M2 |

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

Opened with `Space f l`, from a log in the parameter list, or with `tun3s log FILE.csv`. In a workspace, the logs you imported (in the new-workspace form, from `Ctrl+O` or with `tun3s import log`) are listed under *Logs*; with none yet, `Space f l` opens the file picker and imports the log you choose. Logs are read-only.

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
| `f` / `F` | Next / previous finding: moves the cursor there and toasts what it is (ADR-0024) | M10 |

The tab runs tun3s's offline checks (knock, timing pulled, lean, boost over or under target, wastegate at its limit, heat soak, wheelspin) on the channels the mapping profile finds. The overview bar marks each finding, red when severe; the inspector lists them, and the checks that couldn't run for want of a channel. Thresholds are general starting points, not limits for your engine.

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

With an overlay on, each cell shows the overlay figure (hits, seconds, the channel's mean or the mean of value − target) and `·` where no sample fell; the colour stays the table's own heatmap, and an underline marks cells with samples, bold where they hold at least half the busiest cell's count (ADR-0009). The status line and the inspector show the focused cell's hits, dwell, mean ± standard deviation and deviation. Overlays need a workspace with a log: add one with `Space f l`, or `tun3s import log FILE.csv`.

Every edit is one undo step. An edit that would take any value outside the parameter's limits changes nothing: the prompt stays open with a warning, and adding `!` clamps instead.

## Scalar and flag cards

| Key | Action | M |
|---|---|---|
| `=` `+` `-` `*` `%` | Edit a scalar through the value prompt (`!` clamps) | M3 |
| `]` / `[` | Step a scalar up / down by one display unit | M3 |
| `Enter` / `=` | Toggle a flag | M3 |
| `r` | Revert to stock | M3 |

## Hex view

Opened with `Space v h` for the selected or open parameter. It shows the parameter's bytes with four rows of neighbours on each side: the parameter's bytes are bright, and bytes that differ from stock are amber and underlined.

| Key | Action | M |
|---|---|---|
| `j k` / `↑ ↓` | Scroll | M2 |
| `PgUp PgDn` (`Ctrl+U` `Ctrl+D`) | Page | M2 |
| `g g` / `G` (`Home` / `End`) | Top / bottom | M2 |

## Mouse

| Gesture | Action | M |
|---|---|---|
| Click a menu title | Open the menu (click an item to run it) | M7 |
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

`tun3s keys` lists every action with its context (global, list or table) and its key, with your overrides applied and any problems at the end. A key is one character, `space`, `ctrl+LETTER`, `alt+LETTER`, or a named key: `esc`, `tab`, `backtab`, `enter`, `backspace`, `up`, `down`, `left`, `right`, `pgup`, `pgdn`, `home`, `end`, `f1` to `f12` (M7, ADR-0020). An override adds a key: the default keeps working. It can't take another action's default key where both work (a global action can't take `y`, the table's copy key), but a list or table action may take a global key, which then means that action in its own context only (`list.group: space` groups the list, and `Space` still opens the menu everywhere else). Table keys also work on scalar and flag cards. Key sequences (`g g`, `g a`) and the letters inside the menus can't be remapped. Unknown action names, keys tun3s can't read, keys already taken and two overrides on one key are printed when tun3s starts and ignored; the alphabetically first override keeps a contested key.

Since M7 every key is a named action, including `back` (`Esc`), `pane.next` / `pane.prev` (`Tab` / `Shift+Tab`), `cursor.up` … `cursor.right` (the arrows), `page.up`, `page.down`, `page.top`, `page.bottom`, `confirm` (`Enter`), `erase` (`Backspace`), `open.file` (`Ctrl+O`), `save` (`Ctrl+S`), `menu` (`Space`; `menubar`, its name before ADR-0022, still works) and `help.centre`, which has no default key but can be given one (`help.centre: f1`). An override of one of these named keys also works inside dialogs, the palette, the picker and the menus: a remapped `back` closes them as `Esc` does. Plain characters are never remapped inside dialogs, so you can still type them. The key bar, the menus, the palette and help show your keys.

### Keyboards without Esc, Tab, arrows or brackets

Some keyboards, such as those on some phones, have no `Esc`, `Tab`, arrows or `= [ ] { }`. No default needs an F-key (ADR-0022). Copy this into `config.yaml` and every action stays in reach:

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
```

Tables still move with `h j k l`, lists with `j k`, the menus open with `Space` and move with `Ctrl+P` / `Ctrl+N`, and the palette (`Ctrl+P`) reaches everything else. tun3s needs a terminal of at least 80×24 (ADR-0016).
