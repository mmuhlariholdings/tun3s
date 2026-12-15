# tun3s — terminal-first ECU tune editor

> *A keyboard-first workbench for your tunes.*

**🤖 AI-friendly project.** tun3s is built mostly by AI coding agents working from a written spec and architecture decisions, with humans reviewing and owning every change. AI-assisted contributions are welcome, under a strict policy: **open an issue first**, disclose AI use, and stay accountable for what you submit. See [AI_POLICY.md](AI_POLICY.md).

Website: <https://mmuhlariholdings.github.io/tun3s/> · Status: **release candidate**: [v0.1.0-rc.1](https://github.com/mmuhlariholdings/tun3s/releases/tag/v0.1.0-rc.1) is out for testing on macOS and Linux. Milestones M1–M9 are in place: tun3s reads XDF definitions and ROMs, edits them in the workbench with undo and redo, keeps git-backed revisions in a workspace, diffs and exports them, overlays datalogs on tables, has themes, key remapping, split view and plots, opens files from the workbench, teaches with a help centre and missions, and offers opt-in AI explanations with your own key; see `docs/SPEC.md` §10.

![tun3s on the synthetic fixtures: finding a table, editing cells, the plot, split view and the theme picker](docs/demo.gif)

`tun3s` (pronounced "tunes") is a keyboard-driven terminal UI for browsing, editing, diffing and analysing ECU calibration files. It reads the same definition files (XDF) and binaries (.bin) that TunerPro uses. It is laid out as a workbench, like the best modern terminal apps: a parameter tree, open tables as tabs, an inspector that explains whatever you are looking at, and a command palette that finds anything.

It works with any vehicle that has an XDF definition: nothing in it is tied to a make, ECU or flash tool. It is an **editor and analyser, not a flasher**. You still flash with your usual tool, such as MHD (BMW) or DS1 (VAG).

## Install a release

Each [release](https://github.com/mmuhlariholdings/tun3s/releases) has a `.tar.gz` for macOS and Linux on amd64 and arm64, and a `SHA256SUMS` file. Download the archive for your machine and `SHA256SUMS` into one folder, then check and unpack it:

```bash
sha256sum --ignore-missing -c SHA256SUMS
```

```bash
tar -xzf tun3s-*-linux-amd64.tar.gz
```

On macOS, use `shasum -a 256 --ignore-missing -c SHA256SUMS` to check. The binaries aren't signed, so if you downloaded with a browser, clear the quarantine flag with `xattr -d com.apple.quarantine tun3s-*/tun3s`. Put `tun3s` somewhere on your `PATH`. To build from source instead, read on.

## Prerequisites

tun3s runs in macOS and Linux terminals (ADR-0016). To build it from source you need:

| Tool | Version | Needed for |
|---|---|---|
| [Go](https://go.dev/dl/) | 1.25 or later | building and testing (`make build`, `make test`) |
| `git` | any recent | cloning; the build stamps the commit into `tun3s version` |
| `make` | GNU Make or the macOS one | the build targets |
| [golangci-lint](https://golangci-lint.run/) | v2.5.0 | `make lint` only (contributors) |

You don't need a C compiler, a database or anything else: tun3s is a single static binary. Any terminal with 256 colours works; one with true colour (iTerm2, WezTerm, Kitty, Ghostty, Alacritty, GNOME Terminal, Windows Terminal) looks best.

If your Go is 1.21 or later but older than 1.25, Go downloads the right toolchain by itself on the first build (`GOTOOLCHAIN=auto`, the default). Go older than 1.21 can't do that: install a current one.

### macOS

```bash
xcode-select --install
```

```bash
brew install go golangci-lint
```

`xcode-select` installs `git` and `make`. Without Homebrew, use the Go installer from <https://go.dev/dl/>.

### Debian and Ubuntu

```bash
sudo apt install -y git make
```

The `golang-go` package is often too old (Debian 12 ships Go 1.19), so install Go from go.dev. Use `arm64` instead of `amd64` on an ARM machine:

```bash
curl -LO https://go.dev/dl/go1.25.14.linux-amd64.tar.gz
```

```bash
sudo tar -C /usr/local -xzf go1.25.14.linux-amd64.tar.gz
```

```bash
echo 'export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin' >> ~/.profile && . ~/.profile
```

If `/usr/local/go` already holds an older Go, remove that directory first: unpacking over it leaves a broken install. Alternatively, `sudo snap install go --classic` gives you a current Go.

### Fedora and Arch

```bash
sudo dnf install -y golang git make
```

```bash
sudo pacman -S --needed go git make
```

### golangci-lint (contributors)

On Linux, or anywhere without Homebrew:

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.5.0
```

`go install` puts binaries in `$(go env GOPATH)/bin`, usually `~/go/bin`; make sure that directory is on your `PATH`.

### Check your setup

```bash
make doctor
```

It lists each tool with its version, or tells you what is missing.

## Usage

Build `bin/tun3s` from a clone of the repository:

```bash
git clone https://github.com/mmuhlariholdings/tun3s.git && cd tun3s
```

```bash
make build
```

Print the version and build details:

```bash
./bin/tun3s version
```

### Workspaces

A workspace keeps one vehicle's stock ROM, your tune, the definition and every saved revision (a git repository inside it). Create one and import your files; the originals are copied in read-only and never written. The quickest way is `init` with no name: the workbench opens on the new-workspace form, where you name the workspace and choose each file with the picker.

```bash
./bin/tun3s init
```

Or do it from the command line, which suits scripts:

```bash
./bin/tun3s init m140i --flash-tool mhd
```

```bash
./bin/tun3s import bin stock.bin --as stock
```

```bash
./bin/tun3s import bin tune.bin
```

```bash
./bin/tun3s import xdf car.xdf
```

Then `./bin/tun3s` with no arguments opens the workbench on the last workspace used, and `-w NAME` picks another. In the workbench:

- `Ctrl+S` saves a revision; the message is filled in for you (typing replaces it)
- `Space f r` lists revisions: Enter shows what one changed, `v` marks one to compare with another, `s` compares with stock, and Enter on a changed table shows its cells as Δ
- `Space f e` exports a ROM for flashing: it shows the changes from stock and the checksum status and waits for `y` (`f` also tags the revision as flashed)
- `Ctrl+P` then *lock* locks a parameter; the lock is kept in `workspace.yaml`
- `:ws` switches workspace

The same from the command line:

```bash
./bin/tun3s set "Rev limiter" 6800 -m "raise the limiter"
```

```bash
./bin/tun3s set "Boost target" @boost.csv
```

```bash
./bin/tun3s diff
```

```bash
./bin/tun3s revisions
```

```bash
./bin/tun3s export ~/flash/m140i-stage1.bin --flashed
```

- `set` changes a scalar, a flag (`on` / `off`) or a table (a CSV block, pasted at the top-left cell) and saves a revision. A value outside the limits is refused unless `--force` clamps it.
- `diff [A] [B]` compares stock with the working ROM by default; A and B can be `stock`, `working`, a revision hash, a tag or `HEAD~1`. `--cells` lists table cells and `--json` is for scripts.
- `export PATH` shows the changes from stock and the checksum status, and asks before writing. It refuses a ROM whose size differs from stock and a path inside the workspace. `--yes` skips the question; `--flashed` or `--tag NAME` tags the revision.
- `ws` lists workspaces; `ls`, `get` and `defcheck` use the workspace when you don't give `--xdf`.

tun3s doesn't correct checksums: flash with a tool that does (MHD, DS1 and the like), and tun3s shows the status as *delegated*.

### Tables as CSV

Edit a table in a spreadsheet and bring it back:

```bash
./bin/tun3s table "Boost target" --csv > boost.csv
```

```bash
./bin/tun3s table "Boost target" --from-csv boost.csv -m "more boost in the midrange"
```

- `--csv` writes the axis units in the corner cell, the X axis across the top and each row with its Y axis value. Values have just enough decimals to store back exactly, so exporting and importing an untouched table changes nothing. It works on `--xdf` / `--bin` files too.
- `--from-csv FILE` reads the same layout, with or without the axis row and column (when present they must match the table), separated by commas, semicolons or tabs (decimal commas with the last two). It saves a revision; `-m` sets its message and `--force` clamps values outside the limits instead of refusing them.

### Datalog overlay

Import a log into the workspace, then see which cells of a table the engine used:

```bash
./bin/tun3s import log pull.csv
```

```bash
./bin/tun3s overlay "Boost target" --value boost_actual --target boost_target
```

- `import log` copies the log in read-only and prints how its columns map to channels (`rpm`, `load`, `boost_actual`, `gear` …) and which it couldn't find. `--profile generic|mhd|ds1` picks a mapping (the MHD and DS1 ones are unverified starters: check them against your logs), `--map boost_target="Boost Setpoint"` maps a column yourself, and your own profiles go in `profiles/` in the config directory.
- `overlay TABLE` prints the table's grid with samples per cell (`--mode hits`), seconds (`dwell`), the mean of `--value` (`value`) or `--value` minus `--target` (`deviation`). The axes come from the workspace's axis map, or are guessed from the axis units with a note; `--x load --y rpm --remember` stores them. Filters: `--from`/`--to` seconds, `--gear 3`, `--min-throttle 80`, `--steady 300` (rpm/s). `--bilinear` splits samples between neighbouring cells, and `--json` prints per-cell hits, dwell, mean, standard deviation and deviation.

In the workbench, `o` on a table cycles the overlay (off, hits, dwell, value, deviation) and `O` opens its settings: log, axis channels, value and target, filters. Cells show the figure, `·` where no sample fell, and an underline marks cells with samples; the inspector shows the focused cell's statistics. `/h:` lists only the tables the log has samples on.

### Opening files from the workbench

`Ctrl+O` opens a file picker in the workbench: type to filter, `Enter` to choose, then say what the file is: the ROM to edit, a stock ROM to compare with, the definition or a log. You can switch any of them without quitting, and unsaved edits are never dropped: a new definition keeps them, and a new ROM asks whether to save them first. In a workspace each file is imported first, so the original is never written.

With no workspace yet, run `tun3s` on its own:

```bash
./bin/tun3s
```

It opens a launcher: start a new workspace (a short form: a name, then the definition, stock ROM, ROM to tune and any logs, chosen with the picker), open files, try the demo, or reopen a recent session. The palette's *new workspace* and the File menu start a workspace from anywhere.

`Space` opens the menus at the top: a menu's letter (`f` File, `e` Edit, `v` View, `t` Table, `l` Learn, `a` AI, `h` Help), then the item's letter, so export is `Space f e`. Every item shows its letter and its direct key, and you can click them too. No default key needs a function key or `Alt`, so they work in any terminal. See [docs/KEYMAP.md](docs/KEYMAP.md).

### Learning: help centre, guides and missions

New to tuning, or to tun3s? Everything here works offline.

- `Space l c` opens the **help centre**: from what an ECU calibration is, through boost, fuelling, ignition and knock, limiters and logging, to making a change safely. The *Coming from …* guides map what you know from TunerPro, WinOLS, ECUFlash, HP Tuners, EcuTek, COBB Accesstuner, MHD and bootmod3 onto tun3s. The articles are also in [docs/learn/](docs/learn/) and [docs/guides/](docs/guides/).
- The inspector's **What is this?** guesses what the selected parameter controls from its name, unit, category and axes, says it is a guess and why, and warns about custom or template entries. `Space l a` opens the matching article.
- **Missions** (Learn menu, or the launcher) are short assignments on a synthetic training car that ships with tun3s: find a value, raise the rev limiter, add boost in 4th gear and up, pull timing where a log shows knock, smooth a stepped table. `Space l k` checks your work, and `Space l t` gives a tip and says what is off. Progress is kept in `progress.yaml` in the config directory; your own missions (YAML, like those in [training/missions/](training/missions/)) go in `missions/` there.

### AI explanations (opt-in)

tun3s can ask an AI model what a change means, what a whole set of changes adds up to, or what a parameter is (ADR-0018). It is off until you turn it on, connects only when you ask, and always shows the exact text first: parameter names, descriptions, units, axes and values, never the ROM, file paths or your revisions. You use your own key and pay your provider directly; answers are labelled AI-generated and can be wrong.

```bash
tun3s ai enable
```

```bash
tun3s ai key < ~/claude.key
```

```bash
tun3s ai test
```

The key can also come from `ANTHROPIC_API_KEY`; the key file is kept in the config directory with mode 0600, never in `config.yaml` or a workspace. `--model` on `tun3s ai enable` picks another model (default `claude-opus-5-5`). In the workbench, the AI menu (`Space a`) does all this: `Space a e` turns AI on in a form that masks the key, and once on, `m` changes the model, `k` replaces the key and `t` tests it.

```bash
tun3s ai disable
```

`tun3s ai disable`, or `Space a d` in the workbench, turns AI off and deletes the AI settings and the key file, so nothing is left behind; notes you saved stay. A key in `ANTHROPIC_API_KEY` is your shell's to unset.

```bash
tun3s explain "Boost limit"
```

```bash
tun3s explain --from flashed-2026-12-12 --to HEAD --note
```

```bash
tun3s explain --what "Custom map 3"
```

`tun3s explain` prints the text and asks before sending (`--yes` skips the question); `--note` keeps the answer in the workspace's `notes/`. With no parameter it explains every change, stock against the working ROM. `--prompt` prints the text and sends nothing, for pasting into any chat app; it works with AI off. In the workbench, `Space a x` explains the selected parameter's change, `Space a X` all changes (or the open diff), and `Space a w` what a parameter is; each opens a tab on the text first, where `Enter` sends it and `y` copies it.

```bash
tun3s explain --log pull.csv
```

`--log` asks what a datalog shows: tun3s runs its offline checks (below) and sends the full-throttle pulls, the findings, the samples around each and, in a workspace, the related parameters, never the file name. It works outside a workspace too; `--profile` picks the mapping profile. In the workbench, `Space a l` does the same for the open log tab. The AI explains; it doesn't edit your tune.

### Proposed edits from a log

tun3s can propose edits for what a log shows (ADR-0024). Nothing changes by itself: each proposal passes tun3s's guardrails, then waits for you to accept or reject it.

```bash
tun3s propose
```

With no arguments it uses the workspace's latest log (or name one, or give a CSV to import first) and tun3s's own rules, offline: take timing out where knock was logged, richen lambda targets where the log ran lean. `--ai` asks the configured model instead, after showing the exact text; `--prompt` prints that text for any chat app, and `--answer reply.json` reads its answer back through the same guardrails.

```bash
tun3s proposals last
```

```bash
tun3s accept last p2 --cells 7:9,8:9 --value 8:9=16
```

```bash
tun3s reject last p1
```

`accept` applies a proposal, or some of its cells (rows and columns from 1), with any values you changed, checks the guardrails again and saves a revision whose message carries an `AI-proposed:` or `Proposed-by-rules:` trailer. `tun3s export` counts cells that came from proposals and asks a second time; with `--yes`, add `--proposed-confirmed`. In the workbench, `Space a f` proposes with the rules, `Space a F` with the AI, and `Space a r` opens the Proposals tab: `a` accepts, `s` skips a cell, `e` changes its value, `r` rejects. Tables mark proposed cells `✧` and accepted ones `✦`.

The guardrails limit each step and the total change from stock per family (ignition 2° a step and 6° in all; fuel, torque and pedal 5% and 15%; boost 50 hPa and 200 hPa), keep to the direction the finding calls for and to the cells the log covers, and never touch limiters, knock control, component protection or emissions systems. They are general starting points, not limits for your engine, and you can only make them stricter, in `config.yaml`:

```yaml
guardrails:
  ignition: {step: 1, cap: 4}
  fuel: {step_pct: 3, cap_pct: 10}
```

Proposals are kept in the workspace's `proposals/`, committed, with what was asked and answered. tun3s never calls a proposal safe.

### Tuning programmes

A programme works toward one goal a step at a time, and you stay in the loop: declare the car, log it, let tun3s check the log, review one proposed step, save and flash it with your own tool, log again (ADR-0024). Three programmes ship: `fix` (*Fix log issues*: only ever more conservative), `wheelspin` (*Less wheelspin*: lowers torque, boost and pedal demand where the wheels spun) and `throttle` (*Throttle response*: sharper or softer part-pedal demand).

```bash
tun3s programme list
```

```bash
tun3s programme start wheelspin --fuel "98 RON" --hardware stock --condition "60 000 km, no faults" --use road
```

```bash
tun3s programme step pulls.csv
```

```bash
tun3s programme status
```

Each step checks the log first. A log missing a channel the programme needs, or too short, is refused with the reason. A log with knock, timing pulled, lean running or severe intake heat makes the step fix that first, conservatively. A log worse than the last one proposes backing off the last step. Questions about the car left unanswered halve the limits. Proposals are reviewed with `tun3s accept` and `tun3s reject` as any others; `programme step --ai` lets the model propose the step (`--prompt` and `--answer` work as for `propose`). `tun3s programme stop` ends a run. In the workbench, `Space a p` opens the Programmes tab: `Enter` starts a programme or answers a question, `n` takes a step from the log, `N` with the AI, `r` reviews, `X` stops.

`tun3s guardrails` shows the limits in force. There is no mode that turns them off, but you can widen a family's limits up to tun3s's hard ceilings, by typing the sentence it asks for:

```bash
tun3s guardrails expert ignition --step 3 --cap 8
```

The sentence is kept with the bounds in `config.yaml`; editing the numbers without it widens nothing, and `--clear` goes back to the defaults. tun3s doesn't check whether a tune is safe for your engine: you review every change, and you're responsible for what you flash.

### Files outside a workspace

Open a definition and ROM in the workbench. With `--stock`, tun3s compares the ROM with a stock ROM of the same size and marks every change; without it, changes are counted against the ROM as opened. The files you open are never written:

```bash
./bin/tun3s open --xdf car.xdf --bin tune.bin --stock stock.bin
```

To try it on the synthetic files in the repository:

```bash
./bin/tun3s open --xdf testdata/fixtures/synthetic.xdf --bin testdata/fixtures/synthetic.bin
```

`Space v h` shows the bytes of the selected parameter, and `Ctrl+P` then *raw* shows a table's stored values instead of engineering units.

To edit, open a table and:

- select cells with `v` and the movement keys (or `Shift+arrows`); `V` selects the row, `Ctrl+V` the column and `g a` everything
- press `=`, `+`, `-`, `*` or `%`, type a number and press Enter; a value outside the parameter's limits is refused, and adding `!` clamps it instead
- `]` / `[` step by one display unit, `i` interpolates, `S` smooths, `y` / `p` copy and paste, and `r` reverts to stock
- on a scalar card the same edit keys work; on a flag, Enter toggles it
- `u` undoes and `U` (or `Ctrl+R`) redoes, one step per edit
- `Ctrl+S` saves the ROM to `tune.working.bin` next to `tune.bin` (in a workspace it saves a revision); `q` warns once if there are unsaved changes
- `Ctrl+P` then *lock* locks the parameter against edits for the session
- `P` shows a line plot of the cursor's row below the table (one-row tables show it already)
- `Ctrl+P` then *split* shows two open tabs side by side; `Tab` moves between the halves

Or try the workbench on built-in synthetic data, with no files at all:

```bash
./bin/tun3s demo
```

In the workbench, try:

- `↑ ↓` and Enter to open a parameter from the list, then `hjkl` to move around the table and `1`–`4` (or `m`) for Value, Δ, Δ% and Stock
- `Ctrl+P` (or `:`) to find anything: type part of a name, such as `lambda`, and press Enter
- `Space` for a menu of every action, and `?` for every key
- `/boost` to filter the list, `c` to group by category, type or changed, and `h` / `l` to fold groups
- `Tab` to move between panes, `{` `}` to switch tabs, `x` to close one, `z` to zoom, Esc to step back and `q` to quit
- `Space f l` to open the sample datalog in the log viewer
- the mouse: click parameters, tabs, modes and cells, and scroll with the wheel

The terminal must be at least 80×24; 140×40 or larger shows every pane at full width.

### Themes, keys and steps

`Space v m` picks a theme: dark or light, with a thermal, viridis (colour-blind-safe) or mono heatmap. Each theme paints its own background, so either works in any terminal; the heatmap colours tables only. `↑ ↓` previews, Enter keeps it in `config.yaml` (in `~/.config/tun3s/`, or `$TUN3S_HOME`), and Esc puts the old one back. The same file remaps keys and sets the `]` / `[` step per unit:

```yaml
theme: dark
heatmap: viridis
keymap:
  table.plot: t
steps:
  hPa: 10
```

To list every action you can remap, with its key:

```bash
./bin/tun3s keys
```

Mistakes in `config.yaml` (an unknown action, two actions on one key) are printed when tun3s starts. Every key can be remapped, `Esc`, `Tab` and the arrows included, so tun3s works on keyboards without them: *Remapping keys* in [docs/KEYMAP.md](docs/KEYMAP.md) has a ready-made keymap.

### Log viewer

Open a datalog CSV from any logging tool as charts:

```bash
./bin/tun3s log pull.csv
```

tun3s works out the delimiter (comma, semicolon, tab or pipe), decimal commas, preamble lines, the header and units rows, and the time column (seconds, milliseconds or `hh:mm:ss`). It lists anything it guessed or skipped under *Import notes* in the inspector. To print the channels, ranges and notes without opening the viewer:

```bash
./bin/tun3s log --info pull.csv
```

To list what the log shows, worst first: knock, timing pulled, lean at full throttle, boost over or under target, the wastegate at its limit, heat soak and wheelspin:

```bash
./bin/tun3s log pull.csv --findings
```

The checks run offline, on the channels a mapping profile finds (`--profile generic`, `mhd`, `ds1` or your own, else the best match); a check whose channels are missing is listed as not run. Thresholds are general starting points, not limits for your engine, and a log with no findings isn't a safe tune. In the viewer, `f` `F` jump between findings, which are marked on the overview bar and listed in the inspector.

In the viewer, `h` `l` move the cursor, `+` `-` zoom and `0` fits the whole log, `j` `k` pick a channel and `J` `K` reorder, `1` `2` switch between stacked charts and one overlay, `c` chooses channels by name and `a` switches the y scale between the visible window and the whole log. The inspector shows every channel at the cursor, and the min, max and mean of the focused channel across the window. In `tun3s demo`, `Space l` opens a synthetic 3rd-gear pull. Logs are opened read-only and are never written.

### Read a definition and a ROM

Point tun3s at a TunerPro XDF with `--xdf` and a ROM image with `--bin` (in a workspace, leave them out). Both files are opened read-only (the workbench saves edits to a separate working copy). The repository ships a synthetic pair to try it on:

```bash
./bin/tun3s ls --xdf testdata/fixtures/synthetic.xdf
```

```bash
./bin/tun3s get "Embedded axes" --xdf testdata/fixtures/synthetic.xdf --bin testdata/fixtures/synthetic.bin
```

```bash
./bin/tun3s defcheck --xdf testdata/fixtures/synthetic.xdf --bin testdata/fixtures/synthetic.bin
```

- `ls` lists every parameter with its ID, kind, title, category and unit. `--kind scalar|flag|table` and `--filter TEXT` narrow the list.
- `get PARAM` prints a value in engineering units: a scalar with its unit, a flag as on or off, a table as a grid with its axes. PARAM is an ID (`xdf:0x1003`, or just `0x1003`), a title, or any part of a title that matches only one parameter. `--raw` prints the stored integers instead.
- `defcheck` checks the definition: layouts, equations, axes, links, overlaps and addresses outside the ROM (with `--bin`, or the XDF's declared size). It lists XDF elements and attributes tun3s doesn't understand yet, and parameters that are read-only because their equation can't be inverted. It exits 1 if it finds any errors.
- All three take `--json` for scripts.

Other targets: `make test`, `make lint`, `make golden-update` (rewrite UI snapshots), `make build-all` (cross-compile for linux and darwin, amd64 and arm64, into `dist/`) and `make demo-gif` (render `docs/demo.gif` from `docs/demo.tape`; needs [vhs](https://github.com/charmbracelet/vhs), ttyd and ffmpeg).

## This pack

| File | What it is |
|---|---|
| `CLAUDE.md` | Instructions for a Claude Code session building the app |
| `docs/SPEC.md` | Product and functional specification, milestones and acceptance criteria |
| `docs/ARCHITECTURE.md` | Architecture overview with Mermaid diagrams (context, containers, components, data model, flows) |
| `docs/XDF_NOTES.md` | Working notes on the XDF format, with what still needs verifying |
| `docs/KEYMAP.md` | Default key bindings and command reference |
| `docs/learn/`, `docs/guides/` | The help centre's articles and *Coming from …* guides, embedded in the binary |
| `training/` | The synthetic training car (generated by `tools/fixturegen`) and the missions, embedded in the binary |
| `docs/adr/` | Architecture decision records 0001–0021 |
| `AGENTS.md` | Instructions for any AI coding agent (points to `CLAUDE.md`) |
| `AI_POLICY.md` | AI contribution policy: issue first, disclosure, human accountability |
| `CONTRIBUTING.md`, `SECURITY.md` | How to contribute; how to report vulnerabilities |
| `website/` | Project home page, deployed to GitHub Pages by `.github/workflows/pages.yml` |

## Getting started with Claude Code

1. Create an empty repo and copy this pack into it.
2. Start Claude Code in the repo root. It reads `CLAUDE.md` automatically.
3. Ask it: *"Read CLAUDE.md and docs/, then implement milestone M0."*
4. Work milestone by milestone (`docs/SPEC.md` §10). Each one has acceptance criteria to check against.

## Contributing

Contributions with or without AI are welcome. In short:

1. Open an issue with a template and wait for `status: accepted`. Issues labelled `agent-ready` can be handed straight to an AI agent.
2. Build it following `CLAUDE.md` / `AGENTS.md` and the ADRs. Keep it small.
3. Commit with `git commit -s`, plus an `Assisted-by:` trailer if AI helped.
4. Open a PR titled `<type>(<scope>): <summary>` that says `Closes #N`, and fill in the AI disclosure. An automated check enforces this.

Details: [CONTRIBUTING.md](CONTRIBUTING.md) and [AI_POLICY.md](AI_POLICY.md).

## Releasing

Releases are cut from `main`, in either of two ways:

- **From GitHub:** open **Actions → Release → Run workflow**, keep the branch on `main`, type the version (`v0.1.0`, or `v0.1.0-rc.1` for a pre-release) and run it. The workflow tags the current `main` commit itself, so it works from a browser or phone with no clone. It refuses a version that isn't `vX.Y.Z` or `vX.Y.Z-suffix`, a run from another branch, and a tag that already exists.
- **From a clone:** push a tag.

```bash
git tag -a v0.1.0 -m "tun3s v0.1.0" && git push origin v0.1.0
```

Either way, `.github/workflows/release.yml` runs the tests on Linux and macOS, runs `make dist` (the four ADR-0016 binaries, each in a `.tar.gz` with the licence and README, plus `SHA256SUMS`) and publishes a GitHub release with generated notes. A version with a hyphen is marked as a pre-release. `make dist VERSION=v0.1.0` builds the same files locally into `dist/`.

After a release, point the download links in `website/index.html` (the Install section, the hero button and the top bar) at the new version: the links name the version, because GitHub's "latest" skips pre-releases.

## Website

The home page is a single plain HTML page with a stylesheet in `website/`, in the same dark, pane-based look as the terminal UI. Its screenshots in `website/img/` are WebP captures of `tun3s demo` on synthetic data. It has no JavaScript, web fonts, trackers or third-party requests, and no build step. To preview it, run `python3 -m http.server -d website`. Pushes to `main` that touch `website/` deploy it. Before the first deploy, enable Pages once under **Settings → Pages → Source: GitHub Actions**.

## Licence

[MIT](LICENSE).

## Name

The name is a numeronym in the style of `k8s`: `tun3s` sounds like "tunes", the files you build, and isn't tied to any brand or vehicle. The binary, module and config directory are all named `tun3s`. Check the name is free on GitHub and Homebrew before publishing.
