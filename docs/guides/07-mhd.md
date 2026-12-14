# Coming from the MHD map editor

MHD flashes and logs, and its map editor changes values in a calibration. tun3s is built to sit beside it: you edit and check in tun3s, and flash with MHD, which corrects the checksum.

## What carries over

| In MHD | In tun3s |
|---|---|
| A calibration file | The ROM you tune; keep the original as the stock ROM |
| An XDF for that calibration | The same XDF |
| Maps by category | The parameter list, grouped with `o` |
| MHD logs | CSV logs; the starter profile `mhd` maps their channels |
| Flashing | `Space f e` exports a file; MHD flashes it |

## Doing the same things

| To | Press |
|---|---|
| Find a map | `Ctrl+P` |
| Select and change cells | `v`, then `=` `+` `*` `%` |
| See the change from stock | `2` (Δ) or `3` (Δ%) |
| Lay a log over a table | `o` |
| Export to flash | `Space f e` |

## Bringing your files across

Create the workspace with MHD as the flash tool, so export reports that MHD corrects the checksum:

```
tun3s init m140i --flash-tool mhd
tun3s import bin stock.bin --as stock
tun3s import xdf car.xdf
```

Then import your logs with `tun3s import log pull.csv`.

## What tun3s doesn't do

- It doesn't flash, log or correct checksums: MHD does.

## Next

Read *Your first session in tun3s*.
