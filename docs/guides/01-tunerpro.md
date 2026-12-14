# Coming from TunerPro

TunerPro users will feel at home: tun3s reads the same XDF definitions and bin files, and its parameter list is the parameter tree you know. The difference is that everything is done from the keyboard, every change is a revision you can compare and undo, and export checks the file before you flash it.

## What carries over

| In TunerPro | In tun3s |
|---|---|
| XDF definition | The same file: open it with `Ctrl+O` or `tun3s import xdf` |
| Bin file | The ROM you tune; a second bin is the stock ROM to compare with |
| Parameter tree by category | The parameter list; `o` groups by category, type or changed |
| Table, constant, flag | Table, scalar, flag |
| Compare with another bin | Every view shows stock beside the value; `2` shows Δ in a table |
| Saving the bin | `Ctrl+S` saves a revision; `Space f e` exports a ROM to flash |
| Checksum plugin | tun3s doesn't correct checksums: your flash tool does |

## Doing the same things

| To | Press |
|---|---|
| Find a parameter by name | `Ctrl+P`, or `/` to filter the list |
| Open it | `Enter` |
| Select cells | `v` and move, or `Shift`+arrows |
| Set, add, multiply, change by % | `=` `+` `*` `%` |
| Interpolate, smooth | `i`, `S` |
| See the change from stock | `2` (Δ) or `3` (Δ%) |
| Undo | `u` |

## Bringing your files across

Start a workspace (`tun3s`, then **New workspace**) and choose your XDF, your stock bin and the bin you have been working on. tun3s copies them in and never writes to them; your edits go into the workspace's history.

Some XDF features are not read yet. tun3s says so when it loads a definition: `tun3s defcheck --xdf car.xdf` lists anything it skipped.

## What tun3s doesn't do

- It doesn't talk to the ECU: no datalogging over a cable and no flashing.
- It doesn't correct checksums. Use the flash tool you flash with.

## Next

Read *Your first session in tun3s*, or try the missions on the training car.
