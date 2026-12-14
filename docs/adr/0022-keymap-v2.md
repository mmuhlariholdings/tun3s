# ADR-0022: Keymap v2: no function keys, one menu on Space

- Status: Accepted (amended by ADR-0023: an AI menu, `a`, between Learn and Help)
- Date: 2026-12-14
- Amends: ADR-0019 (menu bar: how it opens), ADR-0020 (the defaults it remaps); ADR-0017's key bar and `Esc` rules are unchanged

## Context
The keys grew one milestone at a time. Using them on real terminals, the owner found no reliable way to open the menus:

- **`F10` and `Alt`+letter don't reach tun3s on common terminals.** GNOME Terminal (Ubuntu's default) uses `F10` for its own menu and `Alt`+letter for its menu titles; `F1` opens its help. On macOS the F-keys are media keys unless `fn` is held, and `Alt` needs *Use Option as Meta key*. ADR-0019 picked these keys; in practice they fail on the two main targets of ADR-0016.
- **Two menus do one job.** The Space menu (a flat list of 23 shortcuts) and the menu bar (seven menus) overlap, and neither holds everything.
- **One letter means different things in different places.** `h` moves left in tables and logs, folds in the list, opens the hex view after `Space`, reveals a hint on a mission and goes back in the help centre. `o` groups the list but cycles the overlay in a table. `m` changes the display mode in a table, marks a revision in the history and checks a mission after `Space`. `r` reverts in a table and restarts a mission.
- **`Space` doesn't always open the menu.** In an article or a mission it pages down instead.
- **The menus are the least used of six entry points** (`Ctrl+P`, `:`, `Space`, `F10`, `Alt`+letter, `?`).

The mouse failed too, but that was a bug, fixed separately (clicks never reached the workbench).

## Decision
1. **Only keys every terminal passes through.** Defaults use printable characters, `Enter`, `Esc`, `Tab` / `Shift+Tab`, `Backspace`, the arrows, `PgUp` `PgDn` `Home` `End`, and `Ctrl`+letter except the ones terminals and shells keep (`Ctrl+C` stays quit, `Ctrl+Z`, `Ctrl+\`). **No default uses an F-key or `Alt`.** Both stay available to remap (ADR-0020), so nothing a user configured breaks.

2. **One menu, on `Space`.** `Space` opens the menu bar. Each title shows its letter: `f` File, `e` Edit, `v` View, `t` Table, `l` Learn, `h` Help. A second key opens that menu, and each item shows the letter that runs it, so every action is `Space`, a menu letter and an item letter, and the menus teach those letters as you browse. The arrows, `Enter` and the mouse work in the open menu too, and `Esc` steps back one level. The flat Space list goes; the menu bar is the only menu.

3. **The Log menu merges into File and Table.** *Open a log* goes to File; the overlay actions go to Table. That leaves six menus with distinct letters.

4. **The most-used actions keep one key**, the same everywhere:

   | Key | Action |
   |---|---|
   | `Space` | The menu (never pages) |
   | `Ctrl+P` / `:` | Find a parameter or action |
   | `?` | Every key |
   | `Ctrl+O` | Open a file |
   | `Ctrl+S` | Save: a revision in a workspace, else the working ROM |
   | `/` | Filter the parameter list |
   | `Tab` / `Shift+Tab` | Next / previous pane |
   | `{` / `}` | Previous / next tab |
   | `x` / `z` | Close the tab / zoom the pane |
   | `u` / `U` | Undo / redo |
   | `Esc` | Back |
   | `q` | Quit (asks first with unsaved edits) |

   `Ctrl+S` works because tcell puts the terminal in raw mode, which turns flow control off; micro, a tcell editor, uses the same key.

5. **One meaning per letter.**
   - `h j k l` and the arrows only move (or scroll, fold and unfold, which are moves in a tree), in every view.
   - `Space` never pages: `PgDn` / `PgUp`, or `Ctrl+D` / `Ctrl+U`, page in articles, missions and the hex view.
   - The list cycles its grouping with `c`, not `o`; `o` is the table's overlay only.
   - The revision history marks with `v` (as the table selects), not `m`; `m` is the table's display mode only.
   - A mission restarts with `R`, not `r` (`r` is revert); its hint is `t` (tip), not `h`.

6. **The menus, with their letters** (each item also shows a direct key where it has one):

   | Menu | Items |
   |---|---|
   | `f` File | `o` open a file · `n` new workspace · `w` workspaces · `s` save · `r` revision history · `e` export · `l` open a log · `q` quit |
   | `e` Edit | `u` undo · `U` redo · `=` set · `+` add · `-` subtract · `*` multiply · `%` percentage · `]` `[` step · `y` copy · `p` paste · `r` revert · `k` lock |
   | `v` View | `/` filter · `c` changed only · `g` group by category · `t` group by type · `s` start screen · `}` / `{` next / previous tab · `x` close tab · `n` parameter list · `i` inspector · `z` zoom · `h` hex · `w` raw values · `p` split · `m` theme |
   | `t` Table | `v` select · `V` rows · `i` interpolate · `S` smooth · `1`–`4` display · `m` next display · `P` plot · `o` cycle overlay · `O` overlay settings |
   | `l` Learn | `c` help centre · `a` what is this parameter? · `m` missions · `k` check the mission · `t` mission tip · `g` coming from another editor |
   | `h` Help | `?` keys · `f` find |

   So save is `Ctrl+S` or `Space f s`, export `Space f e`, the hex view `Space v h`, checking a mission `Space l k`.

7. **Remapping keeps working.** ADR-0020's action names stay. `menubar` defaults to `space` (no longer `f10`) and `help.centre` has no default key (the Learn menu has it). Overrides already in a user's `config.yaml` keep working; `tun3s keys` lists the new defaults.

## Consequences
- Every action can be reached on any terminal without changing its settings, which is what ADR-0016's targets need.
- Two-key shortcuts after `Space` (`Space w`, `Space h`, `Space m` …) become three keys. The frequent ones get a direct key instead (`Ctrl+S`); the rest are rare enough that a menu which shows its letters is worth one more key. This breaks muscle memory from M2–M8, before 1.0 and documented in the release notes.
- KEYMAP.md, the help overlay, the key bar, the missions and articles that name keys, README and the website change in the same change, with goldens.
- ADR-0019's menu bar stays (titles, mouse, never collapsing per ADR-0021); only how it opens and its letters change.

## Alternatives considered
- **Keep F10 and Alt, add `Space Space` for the menu.** Smallest change, but leaves two menus and the letter clashes, and F-keys stay in the help and key bar as if they worked.
- **A palette only (`Ctrl+P` for everything).** Fast once you know names; poor for discovering what exists, which is what the owner asked the menus for.
- **Vim-style `g` prefixes for views and tabs.** Familiar to vim users only, and `g` already means "top" in lists.
