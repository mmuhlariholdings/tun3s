# Coming from EcuTek

EcuTek tuning happens in its own software and file format, with features added to the ECU. tun3s is a general editor for raw images described by an XDF, so it fits beside EcuTek only when you have such an image and definition.

## What carries over

| In EcuTek | In tun3s |
|---|---|
| Maps in a tune | Tables in the definition |
| Comparing a tune with the original | Stock beside the value everywhere; `2` shows Δ |
| Logs | CSV logs, overlaid on tables with `o` |

## Doing the same things

| To | Press |
|---|---|
| Find a map | `Ctrl+P` |
| Select and change cells | `v`, then `=` `+` `*` `%` |
| See the change | `2` (Δ) or `3` (Δ%) |

## Bringing your files across

tun3s can't read EcuTek's files. If you have a raw image and an XDF for the same software, open them in a workspace. Logs exported as CSV can be imported.

## What tun3s doesn't do

- Features added to the ECU's code have no equivalent: tun3s changes only the values a definition describes.
- No ECU communication and no checksum correction.

## Next

Read *Torque-based engine management*.
