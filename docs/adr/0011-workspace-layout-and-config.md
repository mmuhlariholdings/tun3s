# ADR-0011: Workspace layout and configuration locations

- Status: Accepted
- Date: 2026-12-12

## Decision
Follow the XDG base directory spec (on macOS too, for terminal-tool consistency; `TUN3S_HOME` overrides everything).

```
$XDG_CONFIG_HOME/tun3s/config.yaml        # global settings, keymap, theme
$XDG_CONFIG_HOME/tun3s/profiles/*.yaml    # log mapping profiles (user)
$XDG_STATE_HOME/tun3s/tun3s.log            # logs, last-session state
$XDG_DATA_HOME/tun3s/workspaces/<name>/   # default workspace root
  workspace.yaml
  defs/            # imported XDFs (read-only copies)
  bins/
    stock.bin      # read-only
    working.bin    # current, committed on save
  logs/            # imported CSVs
  .git/
```

Workspaces can also live anywhere (`tun3s init --path ./my-car`); `config.yaml` keeps a registry of known workspaces.

## Consequences
- A workspace is self-contained and portable: zip it or push it to a private git remote.
- Definitions and bins are copied, never symlinked, so revisions stay reproducible.
