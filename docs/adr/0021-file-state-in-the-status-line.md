# ADR-0021: The menu bar never collapses; file state moves to the status line

- Status: Accepted
- Date: 2026-12-14
- Amends: ADR-0017 point 5, ADR-0019 point 3

## Context
ADR-0019 put the menu titles on the left of the top bar and kept the file state (vehicle, ROM, change count, stock ROM, revision, checksum) on its right. Where the bar was too narrow for both, the titles collapsed to one `≡ Menu` entry. In practice the state rarely fitted beside the titles, so at 120 columns users saw `≡ Menu` and no File menu. The owner reported this and asked that the menu never collapse, with the file state moved somewhere else, as long as it doesn't add quirks.

Comparable programs keep the top row for menus and show the open file's state at the bottom: Microsoft Edit and Turbo Vision-style IDEs pair a menu bar with a bottom status bar; Midnight Commander has menus at the top and a key bar at the bottom; vim and Helix show the file name and a modified marker in a bottom status line; VS Code shows file names on tabs and state in its bottom status bar. tun3s already has a status line (the mode pill, the location, and *saved* or *unsaved* on its right), so the state can move there without adding a row.

## Decision
1. **The menu titles are always shown in full** at the left of the top bar. They take 51 columns with the `tun3s` badge, which fits the 80-column minimum (ADR-0016). `≡ Menu` is gone.
2. **The top bar's right side shows a title when there is room:** the vehicle (or the definition's title) in a session, the log's name in the log viewer, *no workspace open* on the launcher. It holds no other state.
3. **The file state is on the right of the status line**, in this order: the ROM and its change count, the stock ROM, the revision, the checksum status, then *saved*, *● unsaved* or *read-only*.
4. **What gives way when space runs out:** the location and the cell readout on the left come first, because they change with every key. On the right, the stock ROM gives way first, then the revision's message (its hash stays), then the hash, then the checksum. Last, *changed* shortens to the bare count (`tune.bin ● 7 · saved`). The ROM, its count and the saved state always show; if even they don't fit, the location is cut short instead.
5. The checksum status is still on the start screen and in the export dialog, which refuses to export without showing it (SPEC §9).

## Consequences
- ADR-0017 point 5 reads: a top bar shows the menus and the vehicle; a status line shows the mode, the location and the file state.
- ADR-0019 point 3's collapse to `≡ Menu` no longer applies; its "no extra row" still holds.
- Every golden snapshot changes in its first and second-last rows.
- In a table at 80 columns the stock ROM, revision and checksum are usually not on screen; they are on the start screen, and the revision is in `Space r`.
