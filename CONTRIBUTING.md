# Contributing to tun3s

Thanks for helping. tun3s is built in the open, mostly by AI coding sessions steered by people, and **AI-assisted contributions are welcome**. Please read the [AI contribution policy](AI_POLICY.md) before you start. It applies to everyone, including people who don't use AI.

## The short version

1. **Open an issue first** with the bug or feature template. Wait for `status: accepted`.
2. **Claim it** with a comment, and wait to be assigned. `agent-ready` issues are ready to hand to an AI agent as written.
3. **Set up and build**: install the tools in the [README prerequisites](README.md#prerequisites) and run `make doctor`. Then branch, following [`CLAUDE.md`](CLAUDE.md) / [`AGENTS.md`](AGENTS.md) and the [ADRs](docs/adr/).
4. **Test**: `make test` and `make lint` must pass locally.
5. **Commit** with conventional messages, an `Assisted-by:` trailer if AI helped, and a DCO sign-off (`git commit -s`).
6. **Open a PR** titled `<type>(<scope>): <summary>` (e.g. `feat(core/expr): add hex literals`) that says `Closes #N`, and fill in the template, including the AI disclosure.

The PR policy check enforces steps 1, 5 and 6. Title rules are in [AI_POLICY.md §6](AI_POLICY.md#6-pr-titles-follow-one-format). A PR without an accepted issue is closed without review. The only exception is Markdown-only fixes of 20 lines or fewer outside `docs/adr/`.

## Where to start

- Issues labelled [`agent-ready`](https://github.com/mmuhlariholdings/tun3s/labels/agent-ready) or [`good first issue`](https://github.com/mmuhlariholdings/tun3s/labels/good%20first%20issue).
- The milestones in [`docs/SPEC.md` §10](docs/SPEC.md#10-milestones--acceptance-criteria). Work goes in milestone order, M0 → M6.

## Proposing a design change

Architecture decisions live in [`docs/adr/`](docs/adr/). To change one, open an issue explaining why. If the maintainers agree, it's labelled `status: needs-adr`, and the first PR adds a new ADR with status *Proposed*. Code follows once the ADR is accepted.

## Things we won't merge

- Anything that talks to an ECU or vehicle, makes network calls, or adds telemetry (ADR-0003).
- ECU-specific checksum algorithms (ADR-0007).
- Real XDFs, bins, datalogs or other calibration data, in any form.
- Features whose purpose is defeating emissions equipment.
- Large unrequested rewrites, reformatting or dependency changes.

## Licence

tun3s is MIT-licensed ([`LICENSE`](LICENSE)). By contributing, you agree that your contribution is released under the same licence.

## Security

See [`SECURITY.md`](SECURITY.md). Don't open public issues for vulnerabilities.
