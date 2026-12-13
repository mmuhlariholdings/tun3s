# tun3s — terminal-first ECU tune editor

> *A keyboard-first workbench for your tunes.*

**🤖 AI-friendly project.** tun3s is built mostly by AI coding agents working from a written spec and architecture decisions, with humans reviewing and owning every change. AI-assisted contributions are welcome, under a strict policy: **open an issue first**, disclose AI use, and stay accountable for what you submit. See [AI_POLICY.md](AI_POLICY.md).

Website: <https://mmuhlariholdings.github.io/tun3s/> · Status: **pre-alpha**. M0 (project skeleton and UI demo) is in place.

`tun3s` (pronounced "tunes") is a keyboard-driven terminal UI for browsing, editing, diffing and analysing ECU calibration files. It reads the same definition files (XDF) and binaries (.bin) that TunerPro uses. It is laid out as a workbench, like the best modern terminal apps: a parameter tree, open tables as tabs, an inspector that explains whatever you are looking at, and a command palette that finds anything.

It works with any vehicle that has an XDF definition: nothing in it is tied to a make, ECU or flash tool. It is an **editor and analyser, not a flasher**. You still flash with your usual tool, such as MHD (BMW) or DS1 (VAG).

## Usage

tun3s runs in macOS and Linux terminals (ADR-0016). It needs Go 1.24 or later to build.

```bash
make build
```

Print the version and build details:

```bash
./bin/tun3s version
```

Try the terminal UI with built-in synthetic data. The demo is a read-only prototype of the navigation; nothing is read from or written to disk:

```bash
./bin/tun3s demo
```

In the demo, try:

- `↑ ↓` and Enter to open a parameter from the list, then `hjkl` to move around the table and `1`–`4` (or `m`) for Value, Δ, Δ% and Stock
- `Ctrl+P` (or `:`) to find anything: type part of a name, such as `lambda`, and press Enter
- `Space` for a menu of every action, and `?` for every key
- `/boost` to filter the list, `o` to group by category, type or changed, and `h` / `l` to fold groups
- `Tab` to move between panes, `{` `}` to switch tabs, `x` to close one, `z` to zoom, Esc to step back and `q` to quit
- the mouse: click parameters, tabs, modes and cells, and scroll with the wheel

The terminal must be at least 80×24; 140×40 or larger shows every pane at full width.

Other targets: `make test`, `make lint`, `make golden-update` (rewrite UI snapshots) and `make build-all` (cross-compile for linux and darwin, amd64 and arm64, into `dist/`).

## This pack

| File | What it is |
|---|---|
| `CLAUDE.md` | Instructions for a Claude Code session building the app |
| `docs/SPEC.md` | Product and functional specification, milestones and acceptance criteria |
| `docs/ARCHITECTURE.md` | Architecture overview with Mermaid diagrams (context, containers, components, data model, flows) |
| `docs/XDF_NOTES.md` | Working notes on the XDF format, with what still needs verifying |
| `docs/KEYMAP.md` | Default key bindings and command reference |
| `docs/adr/` | Architecture decision records 0001–0016 |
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

## Website

The home page is a single plain HTML page with a stylesheet in `website/`, styled like an old text-based car forum. It has no JavaScript, web fonts, images, trackers or third-party requests, and no build step. To preview it, run `python3 -m http.server -d website`. Pushes to `main` that touch `website/` deploy it. Before the first deploy, enable Pages once under **Settings → Pages → Source: GitHub Actions**.

## Licence

[MIT](LICENSE).

## Name

The name is a numeronym in the style of `k8s`: `tun3s` sounds like "tunes", the files you build, and isn't tied to any brand or vehicle. The binary, module and config directory are all named `tun3s`. Check the name is free on GitHub and Homebrew before publishing.
