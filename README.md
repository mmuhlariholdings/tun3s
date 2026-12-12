# tun3s — terminal-first ECU tune editor

> *k9s is to Kubernetes what tun3s is to your tunes.*

`tun3s` (pronounced "tunes") is a keyboard-driven terminal UI for browsing, editing, diffing and analysing ECU calibration files. It reads the same definition files (XDF) and binaries (.bin) that TunerPro uses. It takes its navigation model (`:` commands, `/` filters, drill-down with Enter, Esc to go back, single-key actions) from k9s.

It works with any vehicle that has an XDF definition: nothing in it is tied to a make, ECU or flash tool. It is an **editor and analyser, not a flasher**. You still flash with your usual tool, such as MHD (BMW) or DS1 (VAG).

## This pack

| File | What it is |
|---|---|
| `CLAUDE.md` | Instructions for a Claude Code session building the app |
| `docs/SPEC.md` | Product and functional specification, milestones and acceptance criteria |
| `docs/ARCHITECTURE.md` | Architecture overview with Mermaid diagrams (context, containers, components, data model, flows) |
| `docs/XDF_NOTES.md` | Working notes on the XDF format, with what still needs verifying |
| `docs/KEYMAP.md` | Default key bindings and command reference |
| `docs/adr/` | Architecture decision records 0001–0014 |

## Getting started with Claude Code

1. Create an empty repo and copy this pack into it.
2. Start Claude Code in the repo root. It reads `CLAUDE.md` automatically.
3. Ask it: *"Read CLAUDE.md and docs/, then implement milestone M0."*
4. Work milestone by milestone (`docs/SPEC.md` §10). Each one has acceptance criteria to check against.

## Name

`k9s` sounds like "canines", a pun on `k8s`. `tun3s` sounds like "tunes", the files you build, and isn't tied to any brand or vehicle. The binary, module and config directory are all named `tun3s`. Check the name is free on GitHub and Homebrew before publishing.
