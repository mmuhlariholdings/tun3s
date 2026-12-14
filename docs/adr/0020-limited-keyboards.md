# ADR-0020: Limited keyboards are served by remapping every key

- Status: Accepted (amended by ADR-0022: no default key needs a function key or Alt)
- Date: 2026-12-13
- Relates to: ADR-0016 point 5, ADR-0017 point 8

## Context
The project owner wants tun3s usable from terminals on phones with small hardware keyboards, such as the Minimal Phone 2 and the Clicks Communicator. The Minimal Phone 2's keyboard has letters, `Shift`, `Ctrl`, `Alt`, `Enter`, `Backspace`, `Space`, digits and `# ( ) _ - + @ * / : ; ' " % ? ! , $ .`. It has no `Esc`, `Tab`, arrows, F-keys or `PgUp` / `PgDn` / `Home` / `End`, and no `=` `[` `]` `{` `}`.

One option was to give every key a built-in second key that such keyboards have. The owner chose remapping instead: tun3s keeps one set of defaults, and anyone whose keyboard lacks a key gives that action another one in `config.yaml`. Keyboards differ too much for one set of alternatives to suit them all, and a second key for everything would crowd the keymap for everyone else.

The remapping built in M6 (ADR-0017 point 8) is close, but not enough:

- It remaps actions whose default key is a character or `Ctrl`+letter. `Esc`, `Tab`, `Shift+Tab`, the arrows and the F-keys aren't actions in it, so a keyboard without them can't reach "step back" or "next pane".
- It only applies outside dialogs. The palette, prompts, the Space menu and every dialog read `Esc` and the arrows directly.
- The keys it accepts are one character, `space` or `ctrl+letter`. `alt+letter` isn't accepted.

## Decision
1. **No built-in alternative keys.** ADR-0016 point 5 stands, and the defaults stay as KEYMAP.md lists them.
2. **Every key-driven action can be remapped**, including back / cancel (`Esc`), next and previous pane (`Tab` / `Shift+Tab`), cursor movement (the arrows; `hjkl` already exist), paging (`PgUp` / `PgDn` / `Home` / `End`) and the menu bar (`F10`, ADR-0019).
3. **Remaps apply everywhere a key does something**, dialogs and overlays included. A remapped back key closes the palette, a prompt or a dialog, as `Esc` does.
4. **Keys a remap can use:** one character, `space`, `ctrl+letter`, `alt+letter`, and the named keys (`esc`, `tab`, `backtab`, `enter`, `backspace`, `up` / `down` / `left` / `right`, `pgup` / `pgdn` / `home` / `end`, `f1`–`f12`).
5. **Hints follow the remap.** The key bar, the Space menu, the palette, help and the menu bar show the key the user actually has.
6. **A ready-made example.** KEYMAP.md includes a keymap for keyboards without `Esc`, `Tab`, arrows, F-keys or brackets that people can copy into `config.yaml`:

   ```yaml
   keymap:
     back: ctrl+g        # Esc
     pane.next: ctrl+w   # Tab
     pane.prev: ctrl+b   # Shift+Tab
     tab.prev: ","       # {
     tab.next: "."       # }
     table.set: s        # =
     table.step.down: "(" # [
     table.step.up: ")"  # ]
     menubar: alt+m      # F10
   ```

   `tun3s keys` prints the effective keymap.

## Consequences
- The keymap gains actions for back, pane, page and menu-bar keys, and dialogs read keys through the same translation layer.
- Tests check that each new action can be remapped, that a remapped back key closes every dialog, and that hints show the remapped key.
- Phone screens stay out of scope: the 80×24 minimum and the macOS and Linux targets of ADR-0016 are unchanged. Someone using a phone as the terminal for tun3s running on a computer (SSH, for example) needs a window of at least 80×24.
- The work is part of M7, because M7 adds the menu bar and the file picker.
