# ADR-0006: Git-backed revisions per workspace

- Status: Accepted
- Date: 2026-12-12

## Context
Tuning is iterative: flash, log, adjust, repeat. Users need history, diffs between any two versions, notes for each version, and rollback.

## Decision
Each workspace is a git repository, managed with `go-git` (no dependency on a system git). Saving (`w`) writes `bins/working.bin` and commits it, with a message whose first line the user writes (default `"edit: <n> params"`) followed by a generated body listing the changed parameters and max Δ. Tags mark flashed versions (`:rev` → `t` → `flashed-2026-12-12`).

The diff view uses tun3s's semantic diff (`core/diff`), not git's diff. Git is only storage.

## Alternatives
- **Binary patch files (bsdiff):** smaller, but needs custom tooling to browse.
- **Copies named by timestamp:** simple, but no metadata and no tooling.

## Consequences
- Each full bin is about 4 MB; git compresses unchanged regions well. Revisit (SPEC §11 Q3) if workspaces grow past 1 GB.
- Power users can use ordinary git tools (`git log`, push to a private remote for backup).
