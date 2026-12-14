# tun3s — Architecture

The diagrams are Mermaid; they render on GitHub and in most Markdown viewers. Decisions referenced as ADR-NNNN are in `docs/adr/`.

## 1. System context (C4 level 1)

```mermaid
flowchart LR
  user([Tuner])
  tun3s[tun3s<br/>terminal tune editor]
  tp[(TunerPro XDF<br/>definitions)]
  bin[(ECU .bin<br/>exported by flash tool)]
  logs[(Datalog CSVs)]
  mhd[MHD<br/>BMW flash and log]
  ds1[DS1<br/>VAG flash and log]
  ecu[[Car ECU]]

  user -- keyboard --> tun3s
  tp --> tun3s
  bin --> tun3s
  logs --> tun3s
  tun3s -- modified .bin --> mhd
  tun3s -- modified .bin --> ds1
  mhd -- flash / read / log --> ecu
  ds1 -- flash / read / log --> ecu
  mhd -. export .-> bin
  mhd -. log .-> logs
  ds1 -. export .-> bin
  ds1 -. log .-> logs
```

tun3s never talks to the ECU (ADR-0003). The flash tools are the only path to the car.

## 2. Containers (C4 level 2)

```mermaid
flowchart TB
  subgraph binary[tun3s single binary]
    cli[CLI layer<br/>cobra commands]
    tui[TUI layer<br/>tview app]
    app[Application services<br/>session, commands, queries]
    core[Core domain<br/>definition, image, codec, expr, diff, overlay]
    infra[Infrastructure<br/>XDF parser, CSV reader, git store, fs]
  end
  ws[(Workspace dir<br/>yaml + bins + git)]
  cfg[(XDG config)]

  cli --> app
  tui --> app
  app --> core
  app --> infra
  infra --> ws
  infra --> cfg
```

**Dependency rule:** `core` imports nothing from the other layers. `infra` implements interfaces declared in `core` or `app`. `tui` and `cli` call only `app`. Enforce this with `go-arch-lint` or a simple import test (ADR-0012).

## 3. Components

```mermaid
flowchart LR
  subgraph core
    def[definition<br/>Parameter, Table, Axis, Scalar, Flag]
    img[image<br/>Image, Patch, History]
    codec[codec<br/>read/write element by layout]
    expr[expr<br/>parse, eval, inverse]
    diff[diff<br/>param- and cell-level]
    ovl[overlay<br/>binning, stats]
    chk[checksum<br/>Provider interface]
    expl[explain<br/>offline guess, custom flag]
    mis[mission<br/>goal checks, progress]
  end
  subgraph app
    sess[Session<br/>workspace + def + image + baseline]
    cmd[CommandBus<br/>edit commands, undo]
    q[Queries<br/>list, filter, describe]
    rev[RevisionService]
    logsvc[LogService]
  end
  subgraph infra
    xdf[xdf.Parser]
    csv[logcsv.Reader]
    git[gitstore<br/>go-git]
    fsx[fsx<br/>atomic writes, locks]
  end
  subgraph tui
    shell[Workbench<br/>top bar, panes, status, key bar]
    router[Focus and tabs]
    views[Panes and tabs<br/>Navigator, TableEditor, ParamCard, Inspector, Hex, Logs, Rev]
    km[Keymap]
    theme[Theme / palette]
  end

  xdf --> def
  sess --> def & img & chk
  cmd --> img & codec & expr
  q --> def & codec & expr
  rev --> git & diff
  logsvc --> csv & ovl
  views --> q & cmd & rev & logsvc
  router --> views
  shell --> router
  km --> router
```

## 4. Repository layout

```
tun3s/
  cmd/tun3s/main.go
  internal/
    core/
      definition/   # domain types, validation
      image/        # Image, Patch, PatchSet, Tx, History (undo/redo)
      edit/         # Selection and edit operations: target values for cells
      values/       # decode scalars, flags, tables and axes from an image
      codec/        # ElementLayout → read/write uint/int/float
      expr/         # lexer, parser, AST eval, inverse solver
      diff/
      datalog/      # columnar log Frame, ranges, envelopes (log viewer)
      overlay/
      checksum/     # Provider interface + "delegated" no-op
      explain/      # offline "what is this?": family guess, custom-template flag (M8)
      mission/      # mission goals, the checker and its hints, progress (M8)
    app/
      session.go    # Session: definition + ROM + baseline, reads
      edit.go       # edit commands, undo/redo, locks, working-copy save
      queries.go
      ports.go      # what infra provides: Repo (revisions), Files, Registry, Codec
      workspace.go  # init, import, revisions, diff, export plan (M4)
      ai.go         # Explainer port, AI settings, prompt builders, notes (M9)
    infra/
      xdf/          # XDF → definition
      logcsv/
      gitstore/     # app.Repo on go-git: commit, log, read, tag; never checks out
      fsx/          # read-only file loads, AtomicWrite, read-only imports
      config/       # XDG paths, config.yaml registry, state.yaml, YAML codec;
                    # mission YAML, progress.yaml, the training car's copy (M8);
                    # the ai: section and the 0600 key file (M9)
      ai/           # app.Explainer for Claude (M9, ADR-0018): the only package
                    # allowed to reach the network, built only when AI is on
    tui/
      workbench/    # the shell: navigator, table editor, cards, hex view, inspector,
                    # palette, Space menu, help, toasts; Dataset view model built
                    # from app.Session (FromSession) or synthetic (Sample, tun3s demo);
                    # also themes, the keymap translation layer, split view, plots
      logview/      # read-only log viewer: braille charts, cursor, picker
      braille/      # braille canvas shared by the log viewer and table plots
      markdown/     # renders help-centre Markdown into styled lines (M8)
    cli/            # cobra commands; infra comes in as options from main
  docs/             # also package docs: embeds learn/ and guides/ for the help centre
  training/         # package training: embeds the training car (generated) and missions
  testdata/
    fixtures/       # synthetic xdf + bin pairs (generated)
    golden/         # TUI snapshots
  tools/fixturegen/ # generates synthetic fixtures and the training car deterministically
```

## 5. Domain model

```mermaid
classDiagram
  class Definition {
    +ID string
    +Title string
    +BaseOffset int64
    +DefaultLayout ElementLayout
    +Categories []Category
    +Params map~ParamID~Parameter
    +Diagnostics []Diagnostic
  }
  class Parameter {
    <<interface>>
    +ID() ParamID
    +Name() string
    +Kind() Kind
    +Categories() []CategoryID
    +AddressRanges() []Range
  }
  class Scalar {
    +Addr int64
    +Layout ElementLayout
    +Scale Scaling
    +Unit string
    +Min, Max float64
  }
  class Flag {
    +Addr int64
    +Layout ElementLayout
    +Mask uint64
  }
  class Table {
    +X Axis
    +Y Axis
    +Data Grid
    +Scale Scaling
    +Unit string
    +Min, Max float64
  }
  class Axis {
    +Count int
    +Source AxisSource
    +Unit string
  }
  class AxisSource {
    <<union>>
    Labels []float64
    Embedded Grid+Scaling
    Linked ParamID
  }
  class Grid {
    +Addr int64
    +Rows, Cols int
    +Layout ElementLayout
    +MajorStrideBits, MinorStrideBits int
    +ColumnMajor bool
  }
  class ElementLayout {
    +SizeBits 8|16|32
    +Signed bool
    +Float bool
    +LittleEndian bool
  }
  class Scaling {
    +Forward Expr
    +Inverse Inverter
    +Decimals int
  }
  class Image {
    +Bytes []byte
    +SHA256() string
    +Apply(Patch)
  }
  class History {
    +Undo() Patch
    +Redo() Patch
  }
  Definition "1" o-- "*" Parameter
  Parameter <|.. Scalar
  Parameter <|.. Flag
  Parameter <|.. Table
  Table *-- Axis
  Table *-- Grid
  Axis *-- AxisSource
  Grid *-- ElementLayout
  Scalar *-- ElementLayout
  Image o-- History
```

**Key invariants**

- `Image` is the only mutable state. Parameters are pure views over (Definition, Image).
- Every mutation is a `Patch{Addr, Old []byte, New []byte}`. Undo applies the inverse patch.
- A command that changes N cells produces one `PatchSet`, which is one undo step.

## 6. Key flows

### 6.1 Edit a table selection

```mermaid
sequenceDiagram
  actor U as User
  participant TE as TableEditor view
  participant CB as app.CommandBus
  participant EX as core.expr
  participant CO as core.codec
  participant IM as core.image
  U->>TE: select range, press * then 1.03 Enter
  TE->>CB: Execute(MultiplyCells{param, range, 1.03})
  loop each cell
    CB->>CO: Read(addr, layout) → raw
    CB->>EX: Forward(raw) → value
    CB->>CB: target = value*1.03, clamp-check min/max
    CB->>EX: Inverse(target) → raw', stored
    CB->>CO: Encode(raw', layout) → bytes
  end
  CB->>IM: Apply(PatchSet)
  CB-->>TE: Result{changed, quantised[], rejected[]}
  TE->>TE: re-render heatmap, flash "38 cells ×1.03 (4 quantised)"
```

**As built in M3.** The command layer is `app.Session.Edit(param, selection, op, force)`, with `SetFlag`, `Revert`, `Undo`, `Redo`, `Lock` and `Save` beside it; there is no separate `CommandBus` type yet. `core/edit` turns an operation (`Set`, `Add`, `Multiply`, `Percent`, `Step`, `Interpolate`, `Smooth`, `Paste`, `Revert`) and a `Selection` into target values, with no knowledge of bytes. `Session.Edit` checks every target against the limits (definition min/max intersected with the inverter's range) and refuses the whole edit unless `force` clamps. It then converts each target with the parameter's cached `expr.Inverter` and writes it through an `image.Tx`. `Tx.Commit` turns the writes into one `PatchSet` (contiguous runs merged, unchanged bytes skipped), which `History` keeps as one undo step. The workbench re-reads only the parameters whose bytes changed, plus tables whose axis links to one of them, and updates them in place so tabs and the list keep their state. Saving goes through an `app.Saver` that `cmd/tun3s` injects (`fsx.AtomicWrite`), so `tui` never imports `infra`.

### 6.2 Save revision and export

As built in M4: `app.Workspace` is the revision service, and it reaches git and the disk only through the ports in `app/ports.go`.

```mermaid
sequenceDiagram
  actor U as User
  participant V as Workbench or CLI
  participant W as app.Workspace
  participant D as core.diff
  participant FS as infra.fsx (Files)
  participant G as infra.gitstore (Repo)
  U->>V: Space w (or tun3s set)
  V->>W: Pending(session)
  W->>D: Images(def, HEAD rom, session rom)
  W-->>V: changes → DefaultMessage
  V->>U: message prompt
  U->>V: Enter
  V->>W: SaveRevision(session, message)
  W->>FS: WriteFile(bins/working.bin) (AtomicWrite)
  W->>G: Commit(message + body, workspace.yaml, working.bin)
  W-->>V: Revision
  U->>V: Space e, path (or tun3s export PATH)
  V->>W: PrepareExport(session, path)
  W->>D: Images(def, baseline, rom)
  W-->>V: plan: diff, checksum status, warnings (refuses unsaved, size mismatch, inside the workspace)
  V->>U: plan + confirm
  U->>V: y (or f: tag flashed-DATE)
  V->>W: Export(plan, tag)
  W->>FS: WriteFile(path) (AtomicWrite)
  W->>G: Tag(revision, tag)
```

## 7. Datalog overlay model

1. Read the CSV into a columnar `Frame` (float64 columns, time column). This exists already: `infra/logcsv` reads the file into `core/datalog.Frame`, and `tui/logview` plots it (SPEC FR-LOG-7). The cli layer may not import infra, so `cmd/tun3s` passes `logcsv.Load` to `cli.Execute` as an option.
2. Map columns to semantic channels through the profile.
3. For the table, look up the axis channels in `axis_map`.
4. **Cell assignment:** for each sample, find the breakpoint interval on each axis. Assign the sample to the **nearest breakpoint** (the default, which matches how most ECUs weight cells), or split it between neighbouring cells with bilinear weights (`overlay_assign: bilinear` in `workspace.yaml`). The boundary rules, which `core/overlay` tests by hand-calculated samples:
   - Axes must be finite and strictly monotonic, ascending or descending. A table with one row and an index Y axis is 1D: only X is used.
   - A sample exactly halfway between two breakpoints goes to the **later** one (the higher index).
   - A sample outside the axis range goes to the edge cell with full weight and is counted as *clamped*; it is not dropped.
   - A sample with no axis value (NaN, an empty CSV field) is counted as *missing* and left out.
   - Bilinear splits a sample between the four (two in 1D) surrounding cells by its position in the interval; a clamped axis gives weight 1 to the edge.
5. Accumulate per cell: hits (weights), dwell seconds, and sum and sum-of-squares of the chosen value channel and of value − target. Dwell is the time to the next sample (`t[i+1] − t[i]`); the last sample takes the step before it, and a log of one sample has no dwell. A sample without a value is counted in hits and dwell but left out of the mean.
6. **Filters** run before binning: time range `[from, to]`, gear (compared after rounding), minimum throttle, and steady state, which keeps a sample only when the rpm rate of change over the step before **and** the step after is at most the limit (rpm/s). A filter whose channel the log lacks is an error rather than a silent no-op.
7. Render: cells show the mode's figure (hits, dwell, mean, deviation) or `·`; the heatmap still shows the table value; an underline marks cells with samples, bold where dense (ADR-0009); the inspector shows stats for the focused cell. `tun3s overlay` prints the same grid, or JSON.

## 8. TUI architecture

- **Framework:** `rivo/tview` on `gdamore/tcell/v2` (ADR-0002). The workbench is one tview primitive that draws on tcell directly, so layout and interaction aren't limited by tview's widgets.
- **Workbench** (ADR-0017): a top bar (menus, vehicle), three panes (navigator, main, inspector), a status line with a mode pill on the left and the file state (ROM, changes, stock, revision, checksum, saved) on the right (ADR-0021), and a key bar. Pane widths follow the terminal width; the inspector needs 110 columns, an open editor takes the full width below 100, and zoom shows only the focused pane.
- **Focus and tabs:** focus is either the navigator or the main pane; `Tab` switches and `Esc` steps back towards the list. The main pane holds the start screen or a list of open tabs, each with its own pane state (cursor, display mode, scroll). There is no view stack and no breadcrumb trail: the status line shows the location instead. A tab opened from inside another (a diff from the revision history, a cell diff from a diff) remembers that tab, and `Esc` returns to it while it is open, so drilling down never leaves you stranded at the list.
- **Overlays:** the palette, Space menu, help, confirmations and toasts draw over the panes and capture input until closed. An `inputMode` decides who gets keys: overlay first, then the global keys, then the focused pane.
- **Pane interface:**

```go
type Pane interface {
    Title() string                       // tab or pane title
    Draw(s tcell.Screen, r Rect, focused bool)
    HandleAction(a keymap.Action) bool   // false: not handled here
    Click(x, y int) bool
    Hints() []keymap.Hint                // key bar for this context
    Inspect() []inspector.Section        // what the inspector shows
    Refresh(ctx context.Context)         // re-query app layer
}
```

- **Keymap:** keys map to named actions; the Space menu and palette are generated from the same action registry, so every action has a name, a key and, until it is built, a milestone. Defaults are in KEYMAP.md and can be overridden in `config.yaml` (ADR-0017). *(As built in M6: the panes still switch on default keys, and overrides are a translation layer in front of them. `keyActions` lists each remappable action with its context and default key; a pressed key that an override names is translated to that action's default key, and the default keeps working. `cli` reads `config.yaml` through `app.UI` and hands it to the shell as `workbench.Settings`.)*
- **Mouse:** click and wheel events are routed by pane geometry from the last draw.
- **Rendering:** the TableEditor uses a custom `widgets.HeatGrid` primitive that draws cells directly with `tcell.Screen.SetContent` for speed, with frozen axis headers and virtual scrolling.
- **Minimum size:** 80×24 (ADR-0016). Below that, the shell shows a "terminal too small" notice instead of a broken layout.
- **Testing:** views render into `tcell.SimulationScreen`; golden snapshots compare the text plus a compact encoding of the styles (ADR-0013).

## 9. Error handling & logging

- Domain errors are typed (`ErrOutOfRange`, `ErrNotInvertible`, `ErrLocked`, `ErrAddressOutOfBounds`). The UI turns them into flash messages, never panics.
- Logs go to a structured `log/slog` file at `$XDG_STATE_HOME/tun3s/tun3s.log`, at level `info` by default and `debug` with `--debug`.
- A panic in the TUI restores the terminal, writes a crash report, and prints its path.

## 10. Extension points

| Seam | Interface | v1 implementation |
|---|---|---|
| Definition formats | `definition.Loader` | XDF |
| Checksums | `checksum.Provider` | `delegated` (no-op, reports status) |
| Log formats | `logcsv.Dialect` + mapping profile | generic CSV; MHD and DS1 profiles marked unverified |
| Overlay value functions | `overlay.Reducer` | mean, max, min, count |
| Themes | YAML | default, high-contrast, colour-blind-safe |
| AI explanations | `app.Explainer` (ADR-0018) | Claude through the official Go SDK (`infra/ai`); off until configured |
