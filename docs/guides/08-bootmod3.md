# Coming from the bootmod3 map editor

bootmod3 flashes and logs, with maps edited in its own editor. tun3s can sit beside it when you have a raw image and an XDF: edit and check in tun3s, and flash with the tool that corrects the checksum.

## What carries over

| In bootmod3 | In tun3s |
|---|---|
| A map in the editor | A table in the definition |
| Comparing with stock | Stock beside the value everywhere; `2` shows Δ |
| Logs | CSV logs, overlaid on tables with `o`; the `generic` profile is a starting point |
| Flashing | `Space f e` exports a file; flash it with your usual tool |

## Doing the same things

| To | Press |
|---|---|
| Find a map | `Ctrl+P` |
| Select and change cells | `v`, then `=` `+` `*` `%` |
| See the change from stock | `2` (Δ) |
| Lay a log over a table | `o` |

## Bringing your files across

tun3s needs a raw image and an XDF for it; it can't read files kept inside bootmod3. Logs exported as CSV can be imported (`tun3s import log pull.csv`), and you map their channels once.

## What tun3s doesn't do

- No flashing, logging or checksum correction.

## Next

Read *Boost*.
