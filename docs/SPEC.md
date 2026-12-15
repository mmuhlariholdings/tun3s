# tun3s — Product & Functional Specification

Status: Draft v0.1 · Owner: project author · Last updated: 2026-12-12

## 1. Summary

`tun3s` is a terminal-first calibration editor for ECU binaries. It loads a **definition** (TunerPro XDF) and a **binary** (.bin), shows every parameter in a keyboard-first workbench (a filterable parameter tree, tabs of open parameters and a context inspector), and lets you view and edit scalars, flags and 1D/2D/3D tables. It shows tables as colour heatmaps, diffs against a stock baseline, and overlays datalogs onto tables so you can see which cells the engine actually used.

The output is a modified .bin, which you flash with your existing tool (MHD for BMW, DS1 for VAG).

## 2. Goals

1. **Effortless navigation.** Every parameter is two or three keystrokes away, and nothing is more than one level deep. `Ctrl+P` finds anything, `/` filters the list, `Space` shows every action, `?` shows every key (ADR-0017).
2. **TunerPro-compatible.** Open real XDF and .bin pairs used with MHD and DS1 exports without conversion.
3. **Safe by default.** Never overwrite the source bin. Every change can be undone and is versioned. Show diffs before export.
4. **Data-driven tuning.** Overlay datalogs (CSV) on tables to show cell hits, actual-vs-target and deviation.
5. **Vehicle-agnostic.** Nothing in the core assumes a make, ECU or flash tool. Everything vehicle-specific lives in the definition, the workspace config or a log mapping profile. The BMW and Audi in §4 are the first test cars, not limits.
6. **Scriptable.** A headless CLI (`tun3s diff`, `tun3s get`, `tun3s set`, `tun3s export`) shares the same core as the TUI.

## 3. Non-goals (v1)

- **Flashing, reading or communicating with an ECU** (see ADR-0003).
- **Writing checksums for specific ECUs.** The flash tool corrects them. There is a plugin seam for later (ADR-0007).
- **Writing XDFs.** Read-only at first; a small editor for user-defined parameters may come later.
- **3D surface rendering.** Heatmaps and braille line plots replace it (ADR-0009).
- **Windows-first support.** Target macOS and Linux terminals; Windows (Windows Terminal) is best-effort. Android/Termux is not a target (ADR-0016).
- **Defeating emissions equipment.** Out of scope. The user is responsible for complying with local law.

## 4. Users and context

**Primary persona: enthusiast tuner.** Owns a BMW M140i (B58, flashed with MHD) and an Audi TTRS (2.5 TFSI, flashed with DS1). Is comfortable in a terminal and already uses TunerPro with XDFs. Iterates on the same car: edit, flash, log, compare, adjust.

**Typical session:**

1. Open the `m140i` workspace. The last bin and XDF load.
2. `/boost` to filter to boost tables, then Enter to open *Boost target* in a tab. *Wastegate duty base* opens beside it.
3. Load last night's MHD log. Cells hit in 3rd gear are outlined, with actual vs target shown.
4. Select a block of cells and apply +3%. Smooth the edges with interpolation.
5. Group by *Changed* to review all changes vs stock, then `Space w` to save a revision and `Space e` to export `stage1_v8.bin`.
6. Flash with MHD.

## 5. Core concepts (domain glossary)

The UI uses the words tuners already use; the code and these docs keep the domain terms. The *UI label* column gives the word on screen.

| Term | UI label | Meaning |
|---|---|---|
| **Workspace** | Vehicle | A car: its definitions, baseline bin, revisions, logs and settings |
| **Definition** | Definition | A parsed XDF describing parameters, addresses and scaling |
| **Image** | ROM | An in-memory byte buffer of a .bin plus edit history |
| **Baseline** | Stock | The image to compare against (usually stock) |
| **Parameter** | Parameter | A scalar, flag, or table (1D/2D/3D) defined by the definition |
| **Category** | Category | Grouping from the XDF (e.g. Boost, Fuel, Ignition) |
| **Axis** | Axis | Row or column breakpoints of a table; fixed labels or read from the bin |
| **Scaling** | Equation | Raw ↔ engineering-unit conversion (XDF `MATH` equation) |
| **Revision** | Revision | An immutable snapshot of an image, stored in the workspace's git repo |
| **Log** | Log | A datalog CSV plus a column mapping profile |
| **Overlay** | Overlay | Log samples projected onto a table's axes |

## 6. Functional requirements

IDs: `FR-<area>-<n>`. Priority: **M** = must (v1), **S** = should, **C** = could.

### 6.1 Workspace & files
- **FR-WS-1 (M)** `tun3s init <name>` creates a workspace directory (ADR-0011) with `workspace.yaml`, `defs/`, `bins/`, `logs/` and a git repo.
- **FR-WS-2 (M)** `tun3s` with no args opens the last-used workspace; `tun3s -w <name>` opens a specific one; `:ws` lists and switches workspaces.
- **FR-WS-3 (M)** Import a bin (`tun3s import bin <path> [--as stock]`). The source file is copied, its SHA-256 is recorded, and it is never modified.
- **FR-WS-4 (M)** Import a definition (`tun3s import xdf <path>`). Validate that its declared size and base offset fit the bin, and warn on mismatch.
- **FR-WS-5 (S)** Open ad hoc without a workspace: `tun3s open --xdf a.xdf --bin b.bin`. Workspace-only features are then disabled with a clear message.
- ~~**FR-WS-6**~~ Dropped: Android/Termux is not a target (ADR-0016).

### 6.2 Definitions
- **FR-DEF-1 (M)** Parse XDF: header, categories, constants (scalars), flags and tables, including axes, embedded data, MATH equations, units, decimal places, min/max and descriptions (see XDF_NOTES.md).
- **FR-DEF-2 (M)** Support element sizes of 8, 16 and 32 bits, signed and unsigned, both endiannesses, row- or column-major order, and custom strides.
- **FR-DEF-3 (M)** Support axes that are fixed label lists, axes embedded in the bin, and axes linked to another table.
- **FR-DEF-4 (M)** Tolerate unknown elements and attributes: keep them, log at debug level, and never crash.
- **FR-DEF-5 (S)** Show a definition's diagnostics view (`:defcheck`): overlapping addresses, out-of-range addresses, unparsable equations, duplicate IDs.
- **FR-DEF-6 (C)** Allow multiple definitions per workspace, with a user overlay definition (YAML) for personal notes, favourites and extra parameters.

### 6.3 Expressions & scaling
- **FR-EXP-1 (M)** Evaluate XDF MATH equations with a safe, sandboxed evaluator: `+ - * / ^ ( )`, unary minus, numeric literals including hex, variable `X`, and common functions as discovered in real files (ADR-0008).
- **FR-EXP-2 (M)** Inverse conversion for writing: solve analytically for linear forms. Otherwise search the raw integer domain (exhaustively for ≤16-bit, by bisection on monotonic 32-bit). Report non-monotonic equations as read-only.
- **FR-EXP-3 (M)** Quantisation feedback: when an entered value cannot be represented exactly, show the value actually stored (e.g. `you typed 1.03 → stored 1.0312`).

### 6.4 Workbench (TUI)
The TUI is a workbench of persistent panes (ADR-0017). A **top bar** holds the menus and, on the right, the vehicle (ADR-0021). Below it sit three panes: the **navigator** (parameter tree with an inline filter and grouping), the **main pane** (the start screen, or open parameters as tabs) and the **inspector**. A **status line** shows the mode (LIST, TABLE, SCALAR, FLAG, FILTER, FIND …) and the location on the left, and the file state on the right: ROM with its changed count, stock ROM, current revision, checksum status and saved state; a **key bar** shows the keys for the current context. The palette, the Space menu, help and confirmations open as overlays, so they never add navigation levels.

| Surface | How to reach it | Purpose |
|---|---|---|
| Start screen | At launch, `Space s` | Vehicle and ROM, every change from stock (Enter opens it; the list scrolls, with `PgUp` `PgDn` `Home` `End`), first steps |
| Navigator | `Tab`, `/`, `Esc` from the editor | Every parameter, grouped by category, type or changed; filter by name and prefixes |
| Table tab | Enter on a table | Heatmap grid, frozen axis headers, display modes, selection, edit operations, overlay |
| Scalar / flag tab | Enter on a scalar or flag | Value, stock, change and range bar; on/off state |
| Inspector | Always visible from 110 columns (`Space i`) | The focused cell (value, stock, change) and the parameter: size, range, limits, address, layout, equation, description |
| Command palette | `Ctrl+P` / `:` | Fuzzy search over actions and parameters |
| Space menu | `Space` | Every action with its key and, if not built yet, its milestone |
| Revisions | `Space r` | Git-backed history: message, time, changed-parameter count; diff any two |
| Logs | `Space l` | Imported logs, with duration and channels; select the active overlay log |
| Hex | `Space h` | Raw bytes at the parameter's address range, with neighbouring bytes |
| Help | `?` | Every key, by context |

- **FR-UI-1 (M)** `/` opens a fuzzy filter over name, category and description; `Esc` clears. Filter state is kept for each view.
- **FR-UI-2 (M)** Filter prefixes: `/c:boost` for category, `/m:` for modified only, `/h:` for log-hit only, `/u:hPa` for unit.
- **FR-UI-3 (M)** Table editor heatmap: per-table colour scale (min→max), truecolor with 256-colour fallback, and a monochrome mode (ADR-0009).
- **FR-UI-4 (M)** Table editor selection: arrow keys and hjkl move; Shift+arrows or `v` select a range; `V` selects a row; `Ctrl+v` selects a column; `ga` selects all.
- **FR-UI-5 (M)** Edit operations on a cell or selection: set (`=`), add (`+`), multiply/percent (`*`, `%`), increment and decrement by step (`]`/`[`), linear interpolate across rows, columns or both (`i`), smooth (`S`), copy and paste (`y`/`p`), and revert to baseline (`r`).
- **FR-UI-6 (M)** Switch between showing engineering values, Δ vs baseline (absolute and %), baseline values (`1`–`4`, `m` cycles) and raw values (palette).
- **FR-UI-7 (S)** For 1D/2D tables (one data row), show a braille line plot of the current value vs baseline below the grid.
- **FR-UI-8 (S)** Split the main pane to show two tabs at once, e.g. boost target and WGDC base.
- **FR-UI-9 (M)** The terminal can be resized at any time, and views adapt. Tables larger than the viewport scroll, with axis headers frozen.
- **FR-UI-10 (M)** Mouse support: click to focus, open, switch tabs and modes; wheel to scroll. Everything must also work from the keyboard alone.
- ~~**FR-UI-11**~~ Dropped: no compact phone layout (ADR-0016). 80×24 is the minimum supported size.
- ~~**FR-UI-12**~~ Dropped: plain-key alternatives to Ctrl and Esc are conveniences, not a requirement (ADR-0016).
- **FR-UI-13 (S)** The navigator groups parameters by category, by type or by changed-from-stock (`o`), with foldable groups, like TunerPro's parameter tree.
- **FR-UI-14 (M)** The inspector describes whatever has focus (a cell, a parameter, a group), including a compact heatmap preview for tables. Layout is responsive: the inspector needs 110 columns, an open editor takes the full width below 100, and `z` zooms the focused pane.
- **FR-UI-15 (M)** Open parameters are tabs with their own cursor and display mode; reopening a parameter switches to its tab. The palette (`Ctrl+P` / `:`) finds actions and parameters, and the Space menu lists every action with its key.
- **FR-UI-16 (M)** The table editor shows the display modes as a segmented control, a colour scale with its range for the current mode, axis names with their units, and an inspector for the focused cell (position, value, stock, change, changed-cell count, limits).

### 6.5 Editing, undo & revisions
- **FR-ED-1 (M)** All edits go through a command layer that records undo and redo (`u` / `Ctrl+r`), grouped per user action.
- **FR-ED-2 (M)** Enforce XDF min/max. An edit that goes out of range is rejected with a message, or clamped if the user confirms with `!`.
- **FR-ED-3 (M)** `w` saves a revision: it writes the image to `bins/working.bin` and makes a git commit with an auto-generated message listing the changed parameters, which the user can edit.
- **FR-ED-4 (M)** `X` exports the image to a user-chosen path for flashing, after showing a diff summary and the checksum status.
- **FR-ED-5 (M)** Locked parameters: the user can lock a table (`L`) to prevent accidental edits; the lock is stored in workspace config.
- **FR-ED-6 (S)** Partial revert: revert selected parameters or cells to any earlier revision.

### 6.6 Datalogs & overlay
- **FR-LOG-1 (M)** Import CSV logs. Detect the delimiter, header row, time column and units row, if present.
- **FR-LOG-2 (M)** Column mapping profiles (YAML) map log channels to the semantic channels `rpm`, `load`, `boost_actual`, `boost_target`, `iat`, `afr`, `timing_cyl[n]`, `knock_cyl[n]` and so on. Ship starter profiles for MHD and DS1 marked *unverified*. The user confirms or edits the mapping on first import.
- **FR-LOG-3 (M)** Tables declare which channels their axes use through the workspace axis map (e.g. *Boost target*: x=`load`, y=`rpm`). Prompt for the mapping the first time a log is overlaid on an unmapped table.
- **FR-LOG-4 (M)** Overlay modes (`o` cycles): **hits** (outline cells by sample count), **dwell** (time spent), **value** (mean of a chosen channel per cell, e.g. actual boost), **deviation** (actual − target).
- **FR-LOG-5 (S)** Filters: time range, gear, minimum throttle, and steady-state-only (low d(rpm)/dt).
- **FR-LOG-6 (C)** Suggest corrections: propose a cell adjustment from deviation (e.g. boost target or fuel trims), shown as a preview diff that is never applied automatically.
- **FR-LOG-7 (S)** Log viewer: open a log on its own, read-only, as time-series charts. Stacked charts (one per channel) or one overlay chart; a cursor that reads every shown channel at one instant; min, max and mean over the visible window; zoom and pan; a channel picker. `tun3s log FILE.csv` opens it, and `--info` prints the channels, ranges and import notes instead. *Delivered ahead of M5 at the owner's request, together with the FR-LOG-1 importer; see Open question 8.*

### 6.7 CLI (headless)
- **FR-CLI-1 (M)** `tun3s get <param> [--raw|--json]` prints a parameter.
- **FR-CLI-2 (M)** `tun3s set <param> <value|@file.csv>` writes to the working image and creates a revision.
- **FR-CLI-3 (M)** `tun3s diff [<revA>] [<revB>] [--json]`.
- **FR-CLI-4 (M)** `tun3s export <path>`.
- **FR-CLI-5 (S)** `tun3s defcheck`, `tun3s ls [--kind table] [--filter boost]`.
- **FR-CLI-6 (C)** `tun3s table <param> --csv` exports a table, and `tun3s table <param> --from-csv` imports one.

### 6.8 Checksums
- **FR-CHK-1 (M)** Show checksum status in the header: `delegated (MHD)`, `delegated (DS1)`, `verified`, `invalid` or `unknown`. The default for both target platforms is *delegated*, configured per workspace.
- **FR-CHK-2 (C)** Checksum plugin interface (ADR-0007). No ECU-specific algorithms ship in v1.

## 7. Non-functional requirements

| ID | Requirement |
|---|---|
| NFR-1 | Cold start to an interactive list in under 300 ms for a 4 MB bin and an XDF with 5,000 parameters, on a 2020-era laptop |
| NFR-2 | Keystroke-to-render under 16 ms in table editor for tables up to 32×32 |
| NFR-3 | Ships as a single static binary with no runtime dependencies |
| NFR-4 | Byte-exact round trip: load and export with no edits produces an identical SHA-256 |
| NFR-5 | Writes are atomic: write to a temp file, fsync, then rename |
| NFR-6 | No network access at runtime and no telemetry, except opt-in AI explanations the user configures and requests (ADR-0018) |
| NFR-7 | Unit test coverage ≥ 80% for `core/*` packages; golden tests for every view |
| NFR-8 | Works in 80×24; best at 120×40 or larger |
| NFR-9 | Accessible colour: the heatmap has a colour-blind-safe palette option and a numbers-only mode |

## 8. Configuration

- Global: `$XDG_CONFIG_HOME/tun3s/config.yaml` (theme, keymap overrides, default palette, workspace root).
- Per-workspace: `<ws>/workspace.yaml`. Example:

```yaml
name: m140i
vehicle: "BMW M140i (B58)"
flash_tool: mhd            # mhd | ds1 | other
checksum: delegated
definition: defs/b58.xdf
baseline: bins/stock.bin
working: bins/working.bin
log_profile: profiles/mhd.yaml
axis_map:
  "Boost target (WGDC)": { x: load, y: rpm }
locked: ["Torque limit (driver)"]
favourites: ["Boost target (WGDC)", "Ignition timing main"]
```

## 9. Safety requirements

1. Imported originals are made read-only on disk and are never opened for writing.
2. Export always shows a diff summary and the checksum status, and asks for confirmation.
3. If the export bin's size differs from the baseline's, refuse to export.
4. If the image's SHA-256 doesn't match any revision, warn about edits made outside tun3s.
5. Out-of-range or non-monotonic-inverse writes are rejected unless the user explicitly overrides.
6. The UI says plainly, on export and in `--help`, that tun3s doesn't validate whether a tune is safe for the engine.

## 10. Milestones & acceptance criteria

### M0 — Skeleton (½ day)
- Go module, folder layout (ARCHITECTURE §4), Makefile, CI (lint, test), `tun3s version`.
- **AC:** `make test` and `make lint` pass in CI; the binary builds for linux/amd64, linux/arm64, darwin/amd64 and darwin/arm64 (ADR-0016); `tun3s version` runs.

### M1 — Core read path
- XDF parser, bin image, value codec, expression evaluator (forward only).
- `tun3s ls`, `tun3s get`, `tun3s defcheck`.
- **AC:** Synthetic fixtures (see `CLAUDE.md` → testing) parse with zero errors; `get` returns the expected values for every fixture parameter; round trip is byte-exact (NFR-4).

### M2 — TUI browse
- Workbench (top bar, navigator, tabs, inspector, status line, key bar), palette, Space menu, help, fuzzy filter and grouping, hex view, read-only table heatmap, mouse support.
- **AC:** Each binding in KEYMAP.md that is marked M2 works. Golden snapshot tests pass for each workbench state at 80×24 and 120×40.

### M3 — Editing
- Inverse scaling, command layer with undo and redo, every edit operation in FR-UI-5, min/max enforcement, locking, save to working.bin.
- **AC:** Property test: for random edits, the raw value written decodes back to the displayed value. 1,000 random undo/redo sequences return to the original SHA-256.

### M4 — Workspaces, revisions, diff, export
- `init` and `import`, git-backed revisions, diff view and cell diff, export flow with its safety checks.
- **AC:** A full scenario script (init → import → edit → save → diff → export) passes as an integration test. The exported file differs from the baseline only at the edited addresses.

### M5 — Datalog overlay
- CSV import (done early), mapping profiles, axis map, overlay modes, log filters.
- **AC:** With a synthetic log of known samples, hit counts and mean values per cell match hand-calculated expectations, including the cell-boundary rules in ARCHITECTURE §7.

### M6 — Polish
- Split view, braille plots, themes, keymap overrides, CLI table CSV import and export, docs and a demo GIF (vhs).
- **AC** *(the spec gave none; written in M6, see question 14)*: Each binding in KEYMAP.md marked M6 works. Golden snapshots of the split view, the plot and the themes pass at 80×24 and 120×40. For every fixture table, `tun3s table T --csv` then `tun3s table T --from-csv` saves nothing, and changing one cell in the CSV changes only that cell. A keymap override in `config.yaml` rebinds its action, and conflicts and unknown names are reported at startup. The four ADR-0016 targets build. `docs/demo.gif` is rendered from the committed `docs/demo.tape` on synthetic data.

### M7 — Files and workspaces from the workbench
- **File picker** (`Ctrl+O`, palette *Open file*): a keyboard-first browser of the disk, filtered by type (XDF, bin, CSV) with fuzzy search, recent files and recent folders. It opens a file in the role it fits: a ROM to edit, a stock ROM to compare against, a definition, or a log.
- **Switch files in place:** change the ROM, stock ROM, definition or log of the open session without quitting. Unsaved edits are saved, kept as a revision or discarded first, never lost silently. Recent sessions are listed on the start screen.
- **New workspace** (palette *New workspace*, `tun3s` with no arguments outside a workspace): a short flow that names the vehicle, then picks the definition, the stock ROM, the ROM to start from (stock by default) and any logs with the file picker, imports them (read-only, SHA-256 checked, as `tun3s init` and `import` do) and opens the result.
- **Menu bar** (ADR-0019).
- **Remap every key** (ADR-0020): back, pane, paging and menu-bar keys become remappable actions, remaps work inside dialogs, `alt+letter` and named keys are accepted, and hints show the remapped keys. KEYMAP.md gets a ready-made keymap for keyboards without `Esc`, `Tab`, arrows, F-keys or brackets.
- **AC:** From a running workbench, a user can open another bin, a different stock ROM, a different XDF and a log without quitting, and an unsaved edit is never lost on the way (integration test). The new-workspace flow produces the same workspace as `tun3s init` plus `import` on the same files. Originals are never opened for writing (test with read-only fixtures). Golden snapshots of the picker, the flow and the menus pass at 80×24 and 120×40. Each M7 binding in KEYMAP.md works. With the example limited-keyboard keymap loaded, a scripted session that never sends `Esc`, `Tab`, arrows, F-keys or `= [ ] { }` can open a file, edit a table, step back out of every dialog, switch panes and tabs, and open the menu bar.

### M8 — Learn: help centre, guides and missions
- **Help centre** (`F1`, palette *Learn*, the Learn menu): articles that take someone who has never tuned to the fundamentals, then to tuning in tun3s. Topics: what an ECU calibration is; reading a map (axes, units, interpolation); torque-based engine management; boost (targets, limits, wastegate control, boost by gear); fuelling and lambda; ignition timing and knock; limiters (rev, speed, torque); logging and reading logs; making a change safely and checking it with a log. Articles are Markdown embedded in the binary and also published in `docs/learn/`.
- **Parameter explainer, offline:** the inspector gains *What is this?*. It uses the XDF's own description when there is one, otherwise heuristics over the name, unit, category and axes (keywords such as boost, lambda, ign, torque, limit; units such as hPa, °CRK, Nm; axis units such as rpm and gear) to say what family a parameter likely belongs to. Every guess is labelled as a guess. It also flags likely **custom or template** parameters (categories or names such as "Custom map", parameters that overlap many others, or that sit at address 0) as distinct from the definition's normal maps.
- **Coming from …** guides in `docs/guides/` and in the help centre: for users of TunerPro, WinOLS, ECUFlash, HP Tuners, EcuTek, COBB Accesstuner and the MHD and bootmod3 map editors, each with a side-by-side of their concepts and keys and the tun3s equivalent, and how to bring their files across. Products are named only to compare; no logos or copied text.
- **Missions (training mode):** game-style assignments on a synthetic *training car* that ships with tun3s, so nothing real is at risk. Each mission has a briefing, a goal checked by the program, hints, and a debrief explaining the concept. Examples: find and read a value; raise the rev limiter by 200 rpm; add 10 % boost only in 4th gear and up above 3000 rpm; pull 2° of timing where a log shows knock; smooth a stepped table; review and export a change set. Progress (missions done, best times, streaks) is stored in the config directory. Missions are data (YAML) so the community can add more.
- **AC:** Every article and guide renders in the help centre at 80×24 and 120×40 (goldens for the index and one article). Every mission can be completed by a scripted key sequence in a test, and a wrong attempt is detected with a helpful hint. The offline explainer's heuristics are unit-tested on the synthetic fixtures, including one custom-template parameter. Nothing in M8 uses the network.

### M9 — AI explanations *(done; ADR-0018, ADR-0023)*
- `ai:` in `config.yaml` (enabled, provider, model; the key from `ANTHROPIC_API_KEY` or a 0600 key file), the AI menu (`Space a`) to turn it on, change the model or key, test the connection, and turn it off, which deletes the settings and the key file (ADR-0023).
- *Explain this change* (one parameter), *Explain these changes* (the start screen's list, a diff between revisions, or a whole ROM against stock) and *What is this parameter?* with the model's help, each showing what will be sent first. `tun3s explain` does the same from the CLI.
- With AI off, the same actions offer *Copy prompt*, which puts the same context on the clipboard for use in any chat app.
- **AC:** With no `ai:` section or no key, no connection is attempted (test with a failing transport). The text sent matches the preview exactly and contains no ROM bytes or file paths (test). Answers are marked as AI-generated. The provider is faked in CI.

### M10 — Log findings and AI troubleshooting *(done; ADR-0024)*
- `core/finding`: offline findings from a log and its profile: knock or timing pulled per cylinder, boost under- or overshoot, wastegate at its limit, lean under load, heat soak, wheelspin. Each has a severity, time windows, channels and the rpm/load cells involved.
- Findings in the log viewer (marks on the overview bar, a list in the inspector, `f` `F` jump to each time window) and `tun3s log FILE --findings`. Works with AI off. Jumping from a finding to the table cells through the overlay is left for M11, where proposals need the same cell lookup.
- *Troubleshoot this log* (AI menu, and `tun3s explain --log`): sends the findings, per-pull summaries and short windows around each event, never the whole log, after the preview. The answer can be kept as a note.
- **AC:** Each finding kind is detected on a synthetic log made to show it, and not on a clean one (fixturegen). The prompt holds no file paths and no more than the summarised samples (test). Nothing connects with AI off.

### M11 — AI-proposed edits *(done; ADR-0024)*
- *Propose fixes* from a log's findings: the model answers in a fixed JSON structure; code checks every proposal against the definition's limits, locks, step limits, cumulative caps against stock, direction rules and the families AI may never touch (limiters, knock control, component protection, emissions). Dropped proposals are listed with the reason.
- Proposals appear as hints in their own colour over the table; review per proposal: accept, accept a selection, edit then accept, reject. Accepted proposals become ordinary undoable edits whose patches carry an *AI-proposed* source, shown with a badge and colour in the change list and diff, in an `AI-proposed:` trailer on the revision, and counted separately on export, which asks to confirm them.
- Proposals and their exchange are kept in `proposals/` in the workspace, committed. Proposals need a workspace.
- A rule-based baseline (retard where knock was logged, scale fuel by lambda error) offers the same kind of proposals with AI off.
- **AC:** No proposal outside a guardrail can be accepted by any path: TUI, CLI or paste (tests per rule). Provenance survives undo, save, reload and diff. Goldens of the hint layer and the review dialog at 80×24 and 120×40. The provider is faked in CI.
- *As built:* `core/guard` holds the guardrails; `app` proposes (rules, or the AI's JSON through `output_config.format`), files sets in `proposals/` with `index.json`, and re-checks the guardrails on accept against the ROM as it is then. Provenance is by value: a cell counts as proposed while it still holds the value accepted, so undo or a later edit clears the mark and redo restores it; accepted values are recorded in the set. The patch source names the set and proposal. Proposals with AI off go through `tun3s propose --prompt` and `--answer`; the workbench copies the prompt but has no paste-back. CLI: `propose`, `proposals`, `accept`, `reject`; `export --yes` needs `--proposed-confirmed`. A `guardrails:` section in `config.yaml` can only lower the limits.

### M12 — Tuning programmes *(done: three programmes; ADR-0024)*
- Programmes, least risk first: *Fix log issues* (more conservative only), *Less wheelspin*, *Better launch*, *Throttle response*, *More power*. Each declares the families it may touch, direction rules, step limits, caps, required channels, what a clean log is, and when to stop.
- A supervised loop: declare fuel, hardware, engine condition and use → log the pulls the programme asks for → check the log is usable and clean → one proposed step → review, save, flash with your own tool → compare the next log, and propose backing off on a regression.
- *Expert bounds*: wider step limits and caps per family, set by the user with a typed confirmation, up to fixed hard ceilings. There is no mode that skips review, skips logs between steps, or lifts the never-touched families (ADR-0024 §4).
- **AC:** A scripted run of each programme on the training car's synthetic logs reaches its target or stops at its cap; a log showing a regression produces a back-off proposal; a log missing a required channel stops the programme with a clear message. The UI never calls a proposal safe, and SPEC §9.6's statement shows on every programme screen.
- *As built:* *Fix log issues*, *Less wheelspin* and *Throttle response* ship; *Better launch* and *More power* wait for a later milestone (open question 22). `core/programme` holds the catalogue, the declaration, the log check (required channels, at least 50 samples, clean: no knock, timing pulled, lean or severe intake heat), the comparison between logs (new, or more than 10% worse, knock, timing pull, lean or overboost) and the targets; `core/guard` holds the hard ceilings, `Expert` and `Scale`. `app` keeps runs in `programmes/` with `index.json`, committed, one running at a time. A step is *refused* (unusable log, recorded with the reason, nothing changes), *back off* (a regression after a programme step: the cells it changed, back to their values in the revision it was proposed against), *done*, *fix first* (a dirty log: conservative fixes only, as *Propose fixes*), *at cap* (nothing may move further: the run stops), or a *step*: *Less wheelspin* lowers torque, boost and pedal demand one full step in the cells visited while the wheels spun; *Throttle response* raises (sharper) or lowers (softer) the pedal map's 10–60 % pedal columns one step, keeping each row rising with the pedal. Unanswered declaration questions halve the limits. Proposals carry the run and mode, and accepting one re-checks it with the programme's limits and direction (a back-off may only move against the programme's direction). After a regression in *Fix log issues*, whose steps are all more conservative, the run notes that the cause may not be the tune and goes on fixing. Expert bounds live in `config.yaml` under `expert_bounds:` with the typed sentence; edited numbers without it widen nothing. CLI: `programme list|start|step|status|stop`, `guardrails`, `guardrails expert`. TUI: `Space a p`. The training car gains a pedal map (pedal % × rpm, u16, X/100); `GuessChannel` maps `gear` and pedal or throttle units.

## 11. Open questions

1. Exact MHD and DS1 log column names and units. Collect sample logs from the user's own cars to finalise the profiles.
2. Which XDF MATH functions appear in the user's actual XDFs? Run `defcheck` on them in M1 and widen the evaluator as needed.
3. Should revisions store full bins (simple, ~4 MB each) or binary patches? The default is full bins with git LFS off. Revisit if workspaces grow too large.
4. Is a "compare two cars" view useful, or only within a workspace?
5. *(M0)* `tun3s demo` is a read-only prototype of the M2 workbench (ADR-0017). It runs on built-in synthetic data in `internal/tui/demo`, so the navigation can be tried before the core exists. It is not an ADR-0012 component, and it is replaced by the real views in M2. When M2 lands, delete the package, or keep it only if it is rebuilt on top of `app`. **Resolved in M2:** the package became `tui/workbench`, the real workbench. It draws a `Dataset` view model that `FromSession` builds from an `app.Session`. `tun3s demo` still works: `Sample` builds a synthetic `Dataset` directly, so the demo and its screenshots don't depend on fixture files.
6. *(M0)* go.mod declares Go 1.24, because the pinned tview/tcell/cobra versions need it. CLAUDE.md says ≥ 1.23, and 1.24 meets that. *(M9: raised to Go 1.25, which the Claude Go SDK v2 needs (ADR-0018); the owner approved it on 2026-12-14.)*
7. *(M0 demo review)* The UI labels follow tuner vocabulary: Vehicle, Definition, ROM, Stock, Revision (§5). Is "Vehicle" the right word for a workspace, or would "Car" or "Project" read better? And should `:ws` get a matching alias such as `:car`?
8. *(log viewer, ahead of M5)* At the owner's request, the CSV importer (FR-LOG-1) and a log viewer (FR-LOG-7) landed before M1. Choices made, simplest first:
   - `core/datalog` holds the columnar `Frame` from ARCHITECTURE §7 (stdlib only); `infra/logcsv` reads files into it; `tui/logview` draws it with braille line plots (ADR-0009's renderer, used here ahead of M6 for logs only).
   - The importer needs no profile: it detects the delimiter, decimal comma, preamble, header and units rows, and finds the time column by name (seconds, milliseconds, microseconds or `hh:mm:ss`). With no time unit and a median step of 5 or more it assumes milliseconds and says so. Mapping profiles (FR-LOG-2) remain M5. Check these rules against real MHD and DS1 logs (question 1).
   - Until the M2 workbench exists, `tun3s log` opens the viewer in the demo shell (`internal/tui/demo`) with no ROM loaded, and the demo has a synthetic sample log under *Logs*.
   - Overlaying a log on a table stays M5.
9. *(M1)* Choices made while building the read path, simplest first:
   - Until workspaces exist (M4), `ls`, `get` and `defcheck` take the files as `--xdf FILE` and `--bin FILE`. *(M4: without those flags they use the workspace.)*
   - The XDF interpretations in XDF_NOTES "What M1 implements" are unverified (1-based `CATEGORYMEM`, stride bits as extra bits, the type-flag bits, linked-axis values). Confirm them with `defcheck` and `get` on the user's real XDFs against TunerPro (`TUN3S_REAL_FIXTURES`).
   - Decoded values live in `core/values`, which reads a definition against a `core/image` image. The element layout type is `codec.Layout`, and `definition.Layout` is an alias for it, so codec doesn't depend on definition.
   - `get` matches PARAM by ID, then exact title, then a part of a title that matches only one parameter; anything else is an error that lists the matches.
10. *(M2)* Choices made for the workbench on real files, simplest first:
    - `tun3s open --xdf FILE --bin FILE [--stock FILE]` (FR-WS-5) opens the workbench until workspaces exist. `--stock` is the baseline; it must be the same size as the ROM. Without it, stock equals the ROM, so nothing shows as changed and the start screen says how to compare. *(Changed in M3: without `--stock` the baseline is the ROM as opened, so this session's edits show as changes and `r` reverts to it.)*
    - A parameter that can't be read (for example, an address past the end of the ROM) stays in the list. Its inspector shows why, and opening it shows a toast instead of a tab.
    - Parameters with no category go in an *Uncategorized* group. A table axis is named by its unit, or `x` / `y` without one; a one-row table with an index Y axis is drawn as 1D.
    - With no `decimalpl`, values use the fewest decimals (up to 3) that show them exactly. Limits come from the definition's min/max, or else from sampling the equation across the raw range (so a non-monotonic equation gets its true range); floats with no min/max have none.
    - Raw values are a per-tab switch on tables (palette: *Show raw values*); scalar and flag cards always show the raw value. The hex view shows four rows of neighbours each side, 16 bytes a row, or 8 when the pane is narrow.
    - The top bar shows the XDF title where a workspace will show the vehicle, no revision, and "checksum: not checked" (ADR-0007; export arrives in M4).
    - The workbench tests open the synthetic fixtures through `infra/xdf` and `infra/fsx`, like `tun3s open`. Test code may import infra; `internal/archtest` checks only the packages themselves.
11. *(M3)* Choices made for editing, simplest first:
    - Until revisions exist (M4), `Space w` saves the whole ROM to a working copy next to it: `tune.bin` → `tune.working.bin`, through `fsx.AtomicWrite`. `app.Session.Save` refuses the XDF, the ROM it opened and the stock ROM. Reopen the working copy with `tun3s open --bin tune.working.bin` to keep going. M4 replaces this with revisions in the workspace. *(Done in M4: in a workspace `Space w` saves a revision; `tun3s open` keeps the working copy.)*
    - Without `--stock`, the baseline is the ROM as opened (`Session.Baseline`), so edits show as changes and `r` reverts to it. This replaces the M2 rule above.
    - Locks (FR-ED-5) live in the session only; M4 stores them in the workspace config. *(Done in M4.)* Locking is the palette action *Lock or unlock the parameter*.
    - Limits are the definition's min/max intersected with the range the layout can store (the inverter's range). An edit with any value outside them is refused as a whole; `!` in the prompt clamps each value. Raw values that can't hold the exact value round to the nearest stored value (ADR-0008); the toast counts these as *quantised*.
    - `]` / `[` step by one display unit (10^-decimals); configurable steps wait for config in M6. *(Done in M6: `steps:` in `config.yaml`.)*
    - `i` on a single row or column interpolates along it without asking; a block prompts for rows, columns or both (bilinear from the four corners). `S` is a 3×3 mean, clipped at the edges, over the original values.
    - `y` copies into the workbench and, as TSV, to the system clipboard through the terminal (OSC 52 where tcell supports it). `p` pastes the workbench copy at the selection's top-left, clipped at the grid; pasting TSV from the system clipboard needs an asynchronous clipboard read and is left for M6 *(still open after M6, see question 14)*. `core/edit` already parses TSV (decimal comma too) for that and for CSV import.
    - Edits use engineering values. They are refused while a table shows raw values, so `=` never means two things.
    - `q` with unsaved changes warns once; a second `q` (or `Ctrl+C`) quits without saving. Any other key disarms it.
    - Flags toggle with `Enter` or `=`, and `r` restores only their masked bits.
12. *(M4)* Choices made for workspaces, revisions and export, simplest first:
    - `tun3s` with no arguments opens the last workspace used; `-w NAME` (or a directory holding `workspace.yaml`) picks another, and becomes the last used. With no workspace yet it prints how to start. `ls`, `get` and `defcheck` still take `--xdf` / `--bin`; without them they use the workspace. `tun3s open` stays for files outside a workspace.
    - `init NAME [--path DIR] [--flash-tool mhd|ds1|other] [--vehicle TEXT]` creates the ADR-0011 layout under the workspace root and commits `init: NAME`. The registry is `config.yaml` (`workspaces:` name → path, other keys kept) and `state.yaml` (`last_workspace`). With no NAME, in a terminal, `init` opens the workbench on the new-workspace form (the launcher's *New workspace*); outside a terminal it fails and asks for NAME, so a script never waits on a full-screen view.
    - `import bin FILE --as stock` copies the stock ROM to `bins/stock.bin` (read-only, mode 0444) and makes it the baseline; `import bin FILE` (the default `--as working`) replaces `bins/working.bin`. Every ROM must be the size of the baseline. `import xdf FILE` copies the definition to `defs/` read-only. An original is never replaced: importing a second file under the same name is refused, and the names `stock.bin` and `working.bin` are reserved for those roles. Each import is one commit.
    - Locks are stored in `workspace.yaml` as parameter IDs; titles are accepted when reading. The file is committed with each revision.
    - A revision is a commit of `workspace.yaml` and `bins/working.bin` with go-git. The message's first line is yours or a generated one (`edit: <param>`, `edit: N params`, `edit: N bytes`, or `edit: settings` when only locks changed); the body lists each change with its max Δ (ADR-0006). The CLI `set` saves a revision per call (`-m` sets the message).
    - `set PARAM VALUE|@FILE.csv` sets a scalar, a flag (`on`/`off`) or a table from a CSV block (comma, semicolon or tab; decimal comma with semicolons or tabs) pasted at the top-left cell. Out-of-limit values are refused unless `--force` clamps them (SPEC §9.5).
    - The revision list is `tun3s revisions` (aliases `revs`, `history`), `tun3s ws` lists workspaces (the last used marked `*`), and `diff [A] [B]` defaults to `stock` → `working`. A revision is `stock`, `working`, a hash prefix (4+ hex digits), a tag, `HEAD` or `HEAD~n`.
    - Export refuses unsaved edits in the workbench (save a revision first), a path inside the workspace and a size mismatch with the baseline. It warns when there is no stock ROM, when the ROM matches no revision, on changed bytes outside every parameter, and when it will replace an existing file. It writes through `fsx.AtomicWrite`. `--flashed` (or `f` in the dialog) tags the revision `flashed-YYYY-MM-DD`; `--tag NAME` sets any tag. The checksum status is always "delegated (TOOL)" (ADR-0007).
    - Opening a workspace whose `working.bin` matches no revision prints a warning on stderr (SPEC §9.4); export warns too.
    - Partial revert of a parameter to a chosen revision (FR-ED-6) is not built; `r` still reverts to stock. A later issue can add it on top of `Session.ReadImage`.
    - The keys follow KEYMAP.md (`Space w`, `Space e`, the palette's *lock*) rather than the single letters in FR-ED-3/4/5 (`w`, `X`, `L`), which are taken by table movement and editing.
    - FR-WS-3: each import records the source path and its SHA-256 under `imports:` in `workspace.yaml`. FR-WS-4: the import warns when the XDF's declared size differs from the ROM's and when parameters lie outside the ROM; XDF base offsets are not modelled yet (XDF_NOTES), so they aren't checked.
    - go-git is pinned to v5.16.5, the last release that builds with Go 1.24 (question 6).
    - The workbench's cell diff reuses the table editor read-only, with *Stock* showing the older revision; revision hashes and times are masked in its golden snapshots.
13. *(M5)* Choices made for the datalog overlay, simplest first:
    - `tun3s import log FILE.csv [--profile NAME] [--map CHANNEL=COLUMN]` copies the log to `logs/` read-only and commits it, like the other imports. It prints the mapping and the channels it couldn't find; "confirms or edits the mapping on first import" (FR-LOG-2) is that printout plus `--map`, which the workspace keeps (`channels:` in `workspace.yaml`) for every log. There is no interactive mapping dialog.
    - Profiles: `generic` (verified against nothing vehicle-specific), `mhd` and `ds1` (both `unverified: true`, see question 1) are embedded; `$config/profiles/*.yaml` adds profiles or replaces one of the same name (ADR-0011). Without `--profile`, the profile that maps the most columns wins, and the workspace's flash tool breaks a tie. The choice is stored as `log_profile`.
    - Channels are semantic names (`rpm`, `load`, `boost_actual` …) or, failing that, column names, so an unmapped column can still be overlaid.
    - The axis map (`axis_map:` table ID → `x`, `y`) is guessed from the axis units when unset (rpm, %, hPa/kPa/bar/psi, °C, km/h, λ). The CLI uses the guess with a note on stderr, and `--remember` stores it; the workbench opens the settings with the guess the first time (FR-LOG-3) and stores it on Enter. Either way it's committed with the next revision.
    - The log, value and target channels and the filters are per session in the workbench and per call in the CLI; only the axis map and the cell assignment (`overlay_assign`) are kept in the workspace.
    - Hits use the underline (ADR-0009) rather than an outline: a terminal cell has no border to draw. Bold marks cells with at least half the busiest cell's hits.
    - Filters are AND-ed. Steady state is a maximum rpm rate in rpm/s over the steps before and after a sample; minimum throttle and gear need those channels mapped, otherwise the overlay says which is missing.
    - `Space l` still opens logs given to `tun3s log`; workspace logs are chosen in `O`. Showing a workspace log in the log viewer, and FR-LOG-6 correction suggestions, are left for later issues.
14. *(M6)* Choices made for the polish milestone, simplest first:
    - The spec gave M6 no acceptance criteria, so M6 wrote the ones in §10.
    - A theme is the chrome (`dark` or `light`) plus a heatmap palette (`thermal`, `viridis` or `mono`, ADR-0009). `Space t` previews the six pairs and Enter saves `theme:` and `heatmap:` to `config.yaml`, keeping its other keys. In a terminal with fewer than 256 colours the heatmap falls back to `mono` (dim, plain and bold, with ░▒▓█ in the scale) and says so once. Each theme paints its own background, the log viewer included, so its text reads the same on a dark or a light terminal: on the terminal's own background, light text vanished on a light terminal and dark text on a dark one. The picker shows each heatmap's own sample, and says that heatmaps only colour tables when none is open.
    - Keymap overrides (ADR-0017 §8) map an action name to a key under `keymap:` in `config.yaml`; `tun3s keys` lists the actions, their contexts and their keys. A key is one character, `space` or `ctrl+LETTER`; multi-key sequences, function keys and the leader keys after `Space` are not remappable yet. An override adds a key and the default keeps working, so an override may not take another action's default where both are live; a list or table action may take a global key within its own context. Unknown actions, bad keys, taken keys and two overrides on one key in overlapping contexts are reported on stderr at startup and ignored, and the alphabetically first override keeps a contested key.
    - `steps:` maps a unit to the `]` / `[` step (`hPa: 10`, matched case-insensitively); other units keep one display unit.
    - Split view is the palette action *split*: the other half shows the tab you were on before, `Tab` / `Shift+Tab` move list → left → right, and `{` `}` change the focused half's tab. It needs two tabs and 60 columns for the main pane; the inspector, then the list, give way to make room. Running *split* again, or closing down to one tab, ends it.
    - The plot is a braille line of one row below the grid, stock dim and current in the accent colour, with the cursor's column marked. One-row tables show it by default; `P` toggles it, and in a table with rows it follows the cursor's row. It steps aside when the pane is too short.
    - `tun3s table T --csv` writes the corner cell (`Y unit \ X unit`), the X labels, then each row with its Y label. Values use the fewest decimals that store back to the same raw value, so the round trip is exact. `--from-csv FILE` takes the same layout, with or without the header and label column (checked against the table's axes when present), detects comma, semicolon or tab, and saves one revision. It needs a workspace; `--csv` also works on `--xdf` / `--bin`.
    - The demo GIF is rendered with vhs from `docs/demo.tape` (`make demo-gif`), using `tun3s open` on the synthetic fixtures with a throwaway `TUN3S_HOME`.
    - Not built: pasting TSV from the system clipboard (it needs an asynchronous clipboard read in tcell), a typed `:action` runner, and remapping key sequences. Each can be its own issue.
15. *(planning M7–M9, after the owner's feature requests)* Choices made, simplest first:
    - The requests are grouped by dependency: files and workspaces first (M7), then learning, which needs no decisions (M8), then AI, which needs ADR-0018 (M9). The menu bar needs ADR-0019 and lands with M7. *(Both ADRs accepted by the owner on 2026-12-13, with the Claude Go SDK approved for M9; the order M7, M8, M9 stands.)*
    - The help centre and missions are offline and built on synthetic data. Is that the right order, or should AI come before learning?
    - Which "coming from" platforms matter most? The list in M8 is a first guess; each guide is a separate piece of work.
    - Missions use the existing demo car, grown into a training car with a matching synthetic log. Should there also be missions that run on the user's own files (read-only)?
    - Explaining a whole change set can be large (the owner's Stage 1 file changes 396 parameters). M9 sends a summary (names, units, cell counts, largest changes) and lets the user drill down, rather than every cell.
16. *(M7)* Choices made, simplest first:
    - The picker starts in the folder tun3s was started in, then reopens where the last file was picked. It shows only the extensions tun3s opens (Tab shows all) and hides dotfiles. Recent files are the files of the last ten sessions, kept in `state.yaml` under `recent`; there is no separate list of recent folders.
    - Opening a file asks for its role, preselected by extension. Outside a workspace a ROM chosen before any definition waits for one. A new definition keeps the edits (they are bytes, not parameters); a new ROM asks to save or discard unsaved edits first. In a workspace every file is imported, so originals stay read-only and revisions keep working.
    - The new-workspace flow is a single form rather than a sequence of screens. It asks for a workspace name (the vehicle is named later with `tun3s ws vehicle`, as with `tun3s init`), checks the definition and ROMs open together before creating anything, and keeps the default workspace folder.
    - `tun3s` with no workspace opens the launcher only when stdout is a terminal; piped, it prints the old instructions.
    - The menu bar always shows full titles (amended by ADR-0021, which moved the file state to the status line). Edit and Table items send the same key the user would press. The Learn items show M8 until the help centre exists, and `F1` says so.
    - Remaps of named keys apply in dialogs; remaps to plain characters don't, so typing still works. The edit keys' context (table) also covers scalar and flag cards.
17. *(M8)* Choices made, simplest first:
    - The help centre is a tab, not an overlay, so an article can stay open beside the parameter it explains. Articles and guides are Markdown in `docs/learn/` and `docs/guides/`, embedded by package `docs` (outside `internal/`, so it has no layer). A small renderer in `tui/markdown` handles headings, paragraphs, lists, quotes, fenced code and tables; links show as their text, since a terminal can't follow them.
    - The explainer's families are boost, fuelling, ignition timing, knock control, torque, pedal and throttle, limiter and idle. Name and category keywords vote first (knock before limiter before the quantity limited), units add weight, and ties go to the earlier family. Only the definition's own description makes an answer not a guess. A parameter is flagged as custom or template when its name or category says so, when it sits at address 0, or when it overlaps three or more other parameters. The synthetic fixtures gain *Custom map 1*, a placeholder at address 0, rather than a map laid over the scalars, which would have changed every diff test. The demo, which has no definition, is explained from its names and units alone.
    - The *What is this?* section sits below *Definition* in the inspector, so on short terminals it is what gets cut off; `Space a` opens the matching article.
    - The guides name products only to compare, and describe only what each tool is widely known to do. They say plainly which files tun3s can't read (WinOLS projects, ECUFlash XML definitions, HP Tuners, EcuTek, Accesstuner and bootmod3 files): tun3s needs a raw image and an XDF.
    - The training car is its own small synthetic definition (rev and speed limiters, injector flow, boost by gear, ignition by rpm and load, a stepped torque limit) with a two-pull log that knocks between 4000 and 5000 rpm at 80 % load and up, rather than the demo car: the missions need real loading, editing and checking, which the read-only demo doesn't do. `tools/fixturegen` writes it to `training/car/`, and package `training` embeds it with the missions. At run time it is copied to `training/` in the state directory, rewritten only when it differs, and opened like any file; each mission opens it afresh from stock.
    - Five missions ship: find a value, raise the rev limiter, *4th gear and up*, *pull timing where it knocks* and smooth a stepped table. *Review and export a change set* is left out: export needs a workspace, and the training car runs as a plain session. Goals are one of four kinds (a parameter open, a scalar change or value, a table change by percent or delta inside an axis region with everything else unchanged, or a smoothness limit), checked against current and stock values; a failed check names the problem and the first cell it found.
    - Progress (missions done, best times in seconds, the daily streak) is in `progress.yaml` in the config directory, as the spec says, though it is state rather than configuration. The player's own missions in `missions/` there follow the shipped ones; a broken one stops the missions from loading, with its file name, rather than being skipped silently.
    - No item in the menus waits on a milestone any more; the mechanism stays for M9.
18. *(M8, owner feedback)* The menu bar never collapses to `≡ Menu`. The file state moved from the top bar to the right of the status line (ADR-0021). When the line is short it gives way in this order: the stock ROM, the revision message, the revision hash, the checksum, then `● N changed` shortens to `● N`. The ROM, the change count and the saved state always stay. The vehicle sits on the right of the top bar when there is room.

19. *(keymap v2, ahead of M9)* Default keys changed under ADR-0022, which amends ADR-0019 and ADR-0020. `Space` opens the menu bar, and the menus carry letters (`f e v t l h`), so every action is `Space`, a menu letter and an item letter. `Ctrl+S` saves. `F10`, `Alt`+letter and `F1` have no default, because GNOME Terminal and macOS take them; the names `menu` (alias `menubar`) and `help.centre` can still be bound in `keymap:`. Each letter keeps one meaning inside a view: the list groups with `c`, revisions are marked with `v`, a mission tip is `t` and restart `R`. `Space` no longer pages; `Ctrl+D` / `Ctrl+U` do. The old Space list of actions is gone, and the palette (`Ctrl+P`) still finds every action.
20. *(M9)* Choices made for AI explanations, simplest first:
    - The settings are `ai: {enabled, provider, model}` in `config.yaml`; a `key:` there is refused. The key comes from `ANTHROPIC_API_KEY`, else `<config>/claude.key`, written with mode 0600; a key file others can read is refused, as ssh does. `tun3s ai key` reads the key from standard input, so it shows as it is pasted in a terminal; the workbench form masks it. Hiding it in the CLI would need `golang.org/x/term` as a direct dependency.
    - Every request shows its preview first, not only the first in a session: it is one keypress, and it keeps "what you see is what is sent" true for each request. The preview puts the message before the system prompt, which is the same for every request.
    - The client uses the SDK's beta Messages endpoint so that, on models that take it, a refusal by the safety classifiers is retried server-side on a fallback model (`fallbacks: "default"`); other models are called without it. The SDK's own lookup of environment variables and profiles is turned off: tun3s finds the key itself.
    - A whole change set lists up to 200 parameters, each with its change and, for tables, its three largest cell changes at their axis positions. Tables of up to 400 cells are sent in full for a single parameter; larger ones as a range and the largest changes.
    - Notes are `notes/<date-time>-<title>.md` in the workspace, committed on their own as `note: <title>`.
    - The SDK adds about 7 MB to the binary (11 MB → 18 MB, stripped), mostly generated API types. ADR-0018's alternative, a small `net/http` client in `infra/ai`, would avoid that. Is the size acceptable?
    - Not verified against the live API from the build environment (no network access to it); tests use a fake transport. Try `tun3s ai test` with a real key.
21. *(after M9, owner feedback)* AI got its own menu, `a` between Learn and Help (ADR-0023, amending ADR-0022). While AI is off it offers *Turn on AI explanations* first, then copy-a-prompt items; while on, the explain items, model, key, test, and *Turn off AI and delete the key*. Turning off, from the menu (after `y`) or `tun3s ai disable`, removes the `ai:` section and the key file; the setup form lost its on/off toggle. The M9 keys `Space l x X w s` became `Space a x X w e`, without aliases.
22. *(planning, ADR-0024 accepted 2026-12-15)* AI log troubleshooting, proposed edits and programmes (M10–M12). Settled in M11: the AI colour (violet: `#c792ea` dark, `#8250df` light) with `✧`/`✦` badges so colour is never the only cue. Still open: the default step limits and caps per family (placeholders in `core/guard`: ignition 2°/6°, fuel, torque and pedal 5%/15%, boost 50/200 hPa), which need real logs from the owner's cars; whether *Better launch* and *More power* ship; M12 left them for a later milestone, at the owner's choice, until the corrective programmes have been used on real cars. Also open: the hard ceilings for expert bounds (placeholders: ignition 4°/10°, fuel, torque and pedal 10%/25%, boost 100/400 hPa), and the part-pedal range *Throttle response* shapes (10–60 % pedal). The owner's "hardcore" mode is replaced by *expert bounds* (ADR-0024 §4), which the owner accepted with the ADR.
