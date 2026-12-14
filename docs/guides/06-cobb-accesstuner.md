# Coming from COBB Accesstuner

Accesstuner edits maps for a handheld that flashes and logs. tun3s is a desktop-terminal editor for raw images described by an XDF, with logs laid over the tables.

## What carries over

| In Accesstuner | In tun3s |
|---|---|
| Map | Table, scalar or flag |
| Map categories | The parameter list, grouped with `o` |
| Comparing with the stock map | Stock beside the value everywhere; `2` shows Δ |
| Logs from the handheld | CSV logs, overlaid on tables with `o` |

## Doing the same things

| To | Press |
|---|---|
| Find a map | `Ctrl+P` |
| Select and change cells | `v`, then `=` `+` `*` `%` |
| Smooth or interpolate | `S`, `i` |
| Revert to stock | `r` |

## Bringing your files across

tun3s can't read Accesstuner's map files. It needs a raw image and an XDF for it. Logs exported as CSV can be imported; you map their channels once.

## What tun3s doesn't do

- No flashing and no logging from the car.
- No checksum correction.

## Next

Read *Boost*, then *Logging and reading logs*.
