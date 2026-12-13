# ADR-0020: Work from limited keyboards, such as phones with hardware keyboards

- Status: Proposed
- Date: 2026-12-13
- Amends: ADR-0016 point 5 (and, depending on the open question below, points 1, 3 and 4)

## Context
ADR-0016 dropped the Android target and, with it, the rule that every `Ctrl` or `Esc` binding has a plain-key alternative. The project owner now wants tun3s usable from phones with small hardware keyboards, such as the Minimal Phone 2 and the Clicks Communicator, both Android devices.

On the Minimal Phone 2's keyboard (a BlackBerry-style QWERTY), these keys exist: letters, `Shift`, `Ctrl`, `Alt`, `Enter`, `Backspace`, `Space`, digits on a `123` layer, and `# ( ) _ - + @ * / : ; ' " % ? ! , $ .`.

These keys tun3s uses today are missing: `Esc`, `Tab`, the arrows, the F-keys, `PgUp` / `PgDn` / `Home` / `End`, and the symbols `=` `[` `]` `{` `}` `<` `>` `|` `\` `~` `^` `&`. That leaves several core actions unreachable:

| Key today | Action |
|---|---|
| `Esc` | Step back, close a dialog |
| `Tab` / `Shift+Tab` | Change pane |
| `{` `}` | Previous / next tab |
| `=` | Set to a value |
| `[` `]` | Step down / up |
| `F10` (ADR-0019) | Open the menu bar |
| `F1` (M8) | Help centre |

Terminal apps on Android (Termux and others) can add an on-screen row of extra keys, but tun3s shouldn't depend on it.

## Decision
1. **Every action is reachable with letters, digits, `Ctrl`, `Alt`, `Shift`, `Space`, `Enter`, `Backspace` and the symbols `: / ? % * + - ! .`.** A key outside that set may stay as the default, but it needs an alternative inside it. CI enforces this with a test over the keymap and the action registry, so a new binding can't break it.
2. **The palette (`:`) and the Space menu remain the fallback for everything.** Both are reachable from the limited set.
3. **Proposed alternatives** (to be confirmed in review; each must not clash with an existing key in its context):

   | Key today | Alternative | Why this key |
   |---|---|---|
   | `Esc` | `Ctrl+G` everywhere; also `Backspace` on an empty input | `Ctrl+G` is the cancel key in Emacs and readline |
   | `Tab` / `Shift+Tab` | `Ctrl+W` / `Ctrl+B` | `Ctrl+W` moves between windows in vim |
   | `{` / `}` | `,` / `.` | Free in every context, and next to each other |
   | `=` | `s` ("set") in a table | Free in tables; `s` in the revisions view is a different context |
   | `[` / `]` | `(` / `)` | Free; on the phone keyboard's T and Y keys |
   | `F10` | `Alt+M`, and `Space m` | `Alt+letter` is the menu convention (ADR-0019) |
   | `F1` (M8) | `Space L` | The Space menu works everywhere |
   | `PgUp` / `PgDn` / `Home` / `End` | `Ctrl+U` / `Ctrl+D` / `g` / `G`, outside text inputs (where `Ctrl+U` clears the line) | vim and less habits |

   The exact table goes into KEYMAP.md once agreed. `config.yaml` remapping (ADR-0017 point 8) lets users pick their own.
4. **Help and the key bar show the alternative** when a limited keyboard is configured (`ui.keyboard: limited` in `config.yaml`), so the hints match the keys the user has.

## Open question for the owner
Where does tun3s itself run?

- **(a) On a computer, with the phone as the terminal** (SSH or similar). The binary targets stay as ADR-0016 says. Only keys and screen size matter.
- **(b) On the phone** (Termux on Android). This reinstates an `android/arm64` build, which ADR-0016 removed. It could be best-effort and outside CI, like Windows.

Either way, phone screens are about 40–60 columns wide in a usable font. ADR-0016 and ADR-0017 keep 80×24 as the minimum. Supporting phones means bringing back a compact layout below 80 columns: one pane at a time and a shorter top bar. That is the larger part of the work, and the main reason ADR-0016 dropped phones.

## Consequences
- A keymap test checks rule 1 for every action, in every context.
- New features (M7's file picker and menu bar, M8's help centre) follow rule 1 from the start, whatever is decided about screen size.
- If phones are in scope, golden snapshots at a phone size (for example 50×20) come back, as ADR-0014 had.
