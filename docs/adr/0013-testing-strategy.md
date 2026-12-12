# ADR-0013: Testing with synthetic fixtures, property tests and TUI golden snapshots

- Status: Accepted
- Date: 2026-12-12

## Context
Real XDFs and bins can't be committed (licensing, privacy). Binary codecs are easy to get subtly wrong, for example endianness, strides or signedness. TUI regressions are hard to spot by reading code.

## Decision
1. **Synthetic fixtures:** `tools/fixturegen` deterministically generates XDF + bin pairs covering every layout combination, where values follow a known formula (e.g. `cell(r,c) = r*100 + c`). The generated files are committed under `testdata/fixtures`, and CI regenerates them to check they're up to date.
2. **Property tests** (`testing/quick` or `pgregory.net/rapid`): codec round trips, expression inverse, undo/redo returning to the original SHA-256, diff symmetry.
3. **Golden TUI snapshots:** render views into `tcell.SimulationScreen` at 80×24 and 120×40, and serialise text plus per-cell style codes. Update with `go test ./... -update`.
4. **Scenario tests:** script key sequences against the app (`tui/testkit.Press("…")`) and assert on the resulting state and snapshots.
5. **Real-file smoke tests:** opt-in with `TUN3S_REAL_FIXTURES=/path` and never run in CI.

## Consequences
- High confidence in the binary maths without proprietary data.
- Snapshot churn when the UI changes on purpose; reviewers check the snapshot diffs.
