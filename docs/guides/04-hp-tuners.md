# Coming from HP Tuners

HP Tuners pairs an editor with a scanner, and its files belong to its own ecosystem. tun3s is an editor for raw images described by an XDF, with logs from any tool laid over the tables.

## What carries over

| In HP Tuners | In tun3s |
|---|---|
| Tune file | A raw ROM image plus an XDF definition |
| Tables with axes | Tables with axes; the inspector explains the open one |
| Compare with another file | Stock beside the value everywhere; `2` shows Δ |
| Scanner histograms over a table | The log overlay: `o` on a table (hits, dwell, value, deviation) |
| Copy and paste between tables | `y` and `p` |

## Doing the same things

| To | Press |
|---|---|
| Find a table | `Ctrl+P` |
| Select and change cells | `v`, then `=` `+` `*` `%` |
| Smooth or interpolate | `S`, `i` |
| Lay a log over the table | `o`; `O` for its settings |

## Bringing your files across

tun3s can't read HP Tuners tune files. It works only with a raw image and an XDF for it. If your scanner can export a log as CSV, tun3s can import it (`tun3s import log pull.csv`) and you map its channels once.

## What tun3s doesn't do

- No reading or writing the ECU, and no scanner.
- No checksum correction.

## Next

Read *Logging and reading logs*.
