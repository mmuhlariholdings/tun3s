# Coming from WinOLS

WinOLS is built around finding maps in a raw image and describing them in a project. tun3s starts from the other end: a definition already says where the maps are, and tun3s is a workbench for changing them safely and checking them against logs.

## What carries over

| In WinOLS | In tun3s |
|---|---|
| Project with an original and versions | Workspace with a stock ROM and revisions |
| A map you have marked in the hex | A table in the definition (XDF) |
| Original vs. modified view | Stock beside the value everywhere; `2` shows Δ |
| Versions of a project | `Space f r`: every revision, and the difference between any two |
| Hex view | `Space v h` on a parameter shows its bytes and its neighbours |
| Checksum module | tun3s doesn't correct checksums: your flash tool does |

## Doing the same things

| To | Press |
|---|---|
| Find a map by name | `Ctrl+P` |
| Select and change cells | `v`, then `=` `+` `*` `%` |
| See the change from the original | `2` (Δ) or `3` (Δ%) |
| Compare two versions | `Space f r`, `v` on one, `Enter` on the other |
| Export the file to flash | `Space f e` |

## Bringing your files across

tun3s can't read WinOLS project files or map packs. What it needs:

- the original as a raw binary, and your modified file as a raw binary;
- a TunerPro XDF that describes the maps for that software.

Open them in a new workspace. If you have no XDF for your software, tun3s has nothing to show you yet: it has no map finder.

## What tun3s doesn't do

- No map finding, no 3D view, no damos import.
- No checksum correction and no ECU communication.

## Next

Read *Reading a map*, then *Making a change safely*.
