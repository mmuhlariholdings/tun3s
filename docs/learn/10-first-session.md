# Your first session in tun3s

This walks through tuning in tun3s from the start. Try it on the training car first (the *Missions* section of this help centre), then on your own files.

## Start a workspace

Run `tun3s` with no workspace and choose **New workspace**: give it a name, then pick your definition (`.xdf`), your stock ROM and, if you have one, the ROM you're tuning from. tun3s copies them into the workspace read-only.

Or from the command line:

```
tun3s init m140i --flash-tool mhd
tun3s import bin stock.bin --as stock
tun3s import xdf car.xdf
tun3s
```

## Find your way

- `Ctrl+P` finds any parameter or command by name. `/` filters the list; `c:boost` keeps one category.
- `Enter` opens a parameter in a tab. `Tab` moves between the list, the tabs and the inspector. `Esc` steps back.
- `Space` lists every action with its key, and `F10` opens the menus.
- The inspector on the right explains whatever is selected.

## Make a change

In a table, move with `h j k l`, select with `v`, then:

- `=` sets the selection to a value, `+` `-` add or subtract, `*` multiplies, `%` changes by a percentage.
- `]` `[` step by one unit.
- `u` undoes and `U` redoes.

Values outside the definition's limits are refused; add `!` to clamp instead.

## Save, compare, export

- `Space w` saves a revision with a message.
- `Space r` lists revisions; `Enter` shows what one changed.
- `Space e` exports a ROM for flashing, with a diff summary and checksum status.

## Check with a log

Import a log (`tun3s import log pull.csv`, or `Ctrl+O` in a workspace), open a table and press `o` to overlay it. Then read *Logging and reading logs* again with your own data in front of you.
