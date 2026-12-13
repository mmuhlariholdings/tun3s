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
    shell[AppShell<br/>header, hints, crumbs, prompt]
    router[Router / view stack]
    views[Views<br/>ResourceList, TableEditor, Diff, Hex, Describe, Logs, Rev]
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
      image/        # Image, Patch, History (undo/redo)
      codec/        # ElementLayout → read/write uint/int/float
      expr/         # lexer, parser, AST eval, inverse solver
      diff/
      overlay/
      checksum/     # Provider interface + "delegated" no-op
    app/
      session.go  commands.go  queries.go  revisions.go  logs.go
    infra/
      xdf/          # XDF → definition
      logcsv/
      gitstore/
      fsx/
      config/
    tui/
      shell/ router/ keymap/ theme/
      views/
        resourcelist/ tableeditor/ diff/ hex/ describe/ logs/ revisions/ help/
      widgets/      # heatmap grid, braille plot, prompt, breadcrumbs
    cli/            # cobra commands
  testdata/
    fixtures/       # synthetic xdf + bin pairs (generated)
    golden/         # TUI snapshots
  tools/fixturegen/ # generates synthetic fixtures deterministically
  docs/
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

### 6.2 Save revision and export

```mermaid
sequenceDiagram
  actor U as User
  participant V as View
  participant RS as RevisionService
  participant FS as infra.fsx
  participant G as infra.gitstore
  U->>V: w
  V->>RS: Save(message?)
  RS->>RS: diff(image, lastRevision) → summary
  RS->>FS: AtomicWrite(bins/working.bin)
  RS->>G: Commit(working.bin, message)
  RS-->>V: Revision{id, summary}
  U->>V: X
  V->>RS: PrepareExport()
  RS-->>V: diff vs baseline, checksum status, size check
  V->>U: confirm dialog
  U->>V: y, path
  V->>FS: AtomicWrite(path)
```

## 7. Datalog overlay model

1. Read the CSV into a columnar `Frame` (float64 columns, time column).
2. Map columns to semantic channels through the profile.
3. For the table, look up the axis channels in `axis_map`.
4. **Cell assignment:** for each sample, find the breakpoint interval on each axis. Assign the sample to the **nearest breakpoint** (the default, which matches how most ECUs weight cells), or split it between neighbouring cells with bilinear weights (`overlay.mode: bilinear`).
5. Accumulate per cell: count, dwell seconds, and sum and sum-of-squares of the chosen value channel.
6. Render: hits are an outline whose intensity follows the count; value and deviation replace the cell text, with the heatmap still showing the table value; a side panel shows stats for the focused cell.

## 8. TUI architecture

- **Framework:** `rivo/tview` on `gdamore/tcell/v2`, the same stack as k9s (ADR-0002).
- **AppShell:** a fixed layout: header (6 rows: session info and aligned hints), a tab bar of top-level views, the prompt, the main page stack, a breadcrumb/status line and a flash line. Help and the command palette draw as overlays.
- **Router:** a stack of `View`s. `Push` on drill-down, `Pop` on Esc. A `:command` replaces the stack root. Breadcrumbs come from the stack.
- **View interface:**

```go
type View interface {
    Name() string                 // breadcrumb label
    Primitive() tview.Primitive
    Hints() []keymap.Hint         // shown in header / hint bar
    HandleAction(a keymap.Action) bool
    Refresh(ctx context.Context)  // re-query app layer
    SetFilter(f filter.Query)
}
```

- **Keymap:** keys map to named actions, which views handle. Default bindings are in KEYMAP.md and can be overridden in `config.yaml` (ADR-0010).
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
