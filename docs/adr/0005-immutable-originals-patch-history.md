# ADR-0005: Immutable originals, in-memory image with patch-based undo

- Status: Accepted
- Date: 2026-12-12

## Context
Corrupting a stock bin, or losing track of what changed, is the costliest mistake in tuning. TunerPro edits in place, and many users keep versions by hand-naming files.

## Decision
- Imported bins are copied into the workspace, their SHA-256 is recorded, and their file mode is set to read-only. Nothing opens them for writing.
- The editable state is an in-memory `image.Image` (`[]byte`). Every change is a `Patch{Addr, Old, New}`. A user action produces one `PatchSet`, which is one undo step.
- `History` holds undo and redo stacks of PatchSets. It is cleared on load, and kept across saves so you can undo past a save.
- Only `fsx.AtomicWrite` writes to disk: write to a temp file in the same directory, fsync, rename, then fsync the directory.

## Consequences
- Undo is cheap and exact. A test can assert that any undo/redo sequence returns to a known SHA-256.
- Memory use is the bin size (4–8 MB) plus patches, which is trivial.
