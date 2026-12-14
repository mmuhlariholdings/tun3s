# Coming from ECUFlash

ECUFlash reads, edits and writes ROMs over a cable, using XML definitions. tun3s does only the editing part, from the keyboard, with a history of every change and logs laid over the tables.

## What carries over

| In ECUFlash | In tun3s |
|---|---|
| ROM image read from the car | The ROM you tune; keep the original as the stock ROM |
| XML definition | A TunerPro XDF: tun3s reads only XDF |
| Tables grouped by category | The parameter list, grouped with `o` |
| Comparing with another ROM | Stock beside the value everywhere; `2` shows Δ |
| Writing the ROM to the car | `Space f e` exports a file; flash it with your usual tool |

## Doing the same things

| To | Press |
|---|---|
| Find a table | `Ctrl+P` |
| Select and change cells | `v`, then `=` `+` `*` `%` |
| Step a value up or down | `]` `[` |
| Undo | `u` |
| Export | `Space f e` |

## Bringing your files across

The ROM image you read from the car is a raw binary, which tun3s opens as it is. You need an XDF definition for the same ROM ID: tun3s can't read ECUFlash's XML definitions.

## What tun3s doesn't do

- It never reads from or writes to the ECU. Keep using ECUFlash, or your flash tool, for that.
- It doesn't correct checksums.

## Next

Read *Your first session in tun3s*.
