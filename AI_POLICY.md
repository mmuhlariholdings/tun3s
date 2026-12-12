# AI contribution policy

**tun3s is an AI-friendly project.** Most of it is being written by AI coding sessions working from a written spec ([`docs/SPEC.md`](docs/SPEC.md)), architecture decisions ([`docs/adr/`](docs/adr/)) and agent instructions ([`CLAUDE.md`](CLAUDE.md), [`AGENTS.md`](AGENTS.md)). You're welcome to contribute with Claude Code, Copilot, Cursor, Codex, Aider or any other tool, or with none.

What we ask in return is that **a human owns every contribution**. AI makes code cheap to write and expensive to review. The rules below keep review cheap, so we can accept far more contributions than we could otherwise.

The decision behind this policy is [ADR-0015](docs/adr/0015-ai-friendly-contributions.md).

## The rules

### 1. Issue first

Every pull request must close an issue that a maintainer has labelled **`status: accepted`**. Link it in the PR body with `Closes #123`.

- Open an issue (bug or feature template) and wait for triage. Don't start coding on `status: needs-triage`.
- Comment on the issue to claim it, and wait to be assigned. Unassigned PRs may be closed.
- Issues labelled **`agent-ready`** have acceptance criteria and pointers precise enough to hand straight to an AI agent. Start there.
- **Exception:** a PR that changes only Markdown files outside `docs/adr/`, with 20 lines or fewer changed (typos, broken links), doesn't need an issue.

A PR without an accepted issue is closed without review. That's not a judgement on the code; it's how we keep the queue reviewable.

### 2. Disclose AI use

Tick one box in the PR template's *AI disclosure* section:

- **No AI used**
- **AI-assisted**: you wrote it, with AI completions, suggestions or chat help.
- **AI-generated**: an agent wrote most of it, and you directed and reviewed it.

Each AI-assisted or AI-generated commit carries a trailer naming the tool, for example:

```
Assisted-by: Claude Code
```

`Co-Authored-By: <tool> <email>` trailers that tools add on their own are also accepted. Disclosing never counts against you. Not disclosing does.

### 3. A human is responsible

By opening a PR you confirm that:

- you have **read and understood every changed line**, and can explain any of it without asking a model;
- you ran `make test` and `make lint` locally and they pass;
- you will **answer review comments yourself**. Using AI to make the requested changes is fine. Pasting model output back as your reply is not.

**No unattended agents.** Agents may not open issues, PRs or comments, or push to PRs, without a human reviewing each action first. Maintainers may run their own automation.

### 4. Fit the project

- Follow [`CLAUDE.md`](CLAUDE.md) / [`AGENTS.md`](AGENTS.md): milestone order, layer rules (ADR-0012), test-first for `internal/core/...`, conventional commits.
- **Don't contradict an accepted ADR.** If you think one is wrong, say so in an issue. If the maintainers agree, the issue gets `status: needs-adr`, and the first PR is a new ADR with status *Proposed*, before any code.
- **Safety rules are non-negotiable**, whoever or whatever wrote the code: no network calls or telemetry, no ECU or vehicle communication (ADR-0003), no ECU-specific checksum algorithms (ADR-0007), no writes to imported originals, and **never commit real XDFs, bins or logs**. Test data is synthetic, from `tools/fixturegen`.

### 5. Keep it small

- One issue per PR, one concern per PR.
- Aim for **under 400 changed lines**, not counting generated fixtures and golden snapshots. Split anything bigger; ask on the issue how.
- Don't mix drive-by refactors, reformatting or dependency bumps into a feature PR. Adding a dependency needs a maintainer's yes on the issue first.

### 6. PR titles follow one format

Every PR title uses the [Conventional Commits](https://www.conventionalcommits.org/) format, the same as our commit messages:

```
<type>(<scope>): <summary>
```

- **type** is one of `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore`, `revert`. Add `!` after the type or scope for a breaking change (`feat(cli)!: …`).
- **scope** is optional, lowercase, and names the area touched, usually a package path from [ARCHITECTURE §4](docs/ARCHITECTURE.md#4-repository-layout): `core/codec`, `core/expr`, `infra/xdf`, `tui/tableeditor`, `cli`, `fixturegen`, `adr`, `website`, `deps`.
- **summary** is in the imperative mood ("add", not "added" or "adds"). It starts with a lowercase letter, has no full stop at the end, and contains no issue number (`Closes #N` goes in the body).
- The whole title is **72 characters or fewer**.

Good: `feat(core/codec): decode s16 LE tables with 16-bit stride`, `fix(tui): keep filter when returning from describe`, `docs(adr): propose ADR-0016 binary patch revisions`.

PRs are squash-merged, so the title becomes the commit on `main`. The PR list then reads like a changelog, and reviewers can filter by type or scope (for example, search `is:pr in:title core/expr`).

### 7. Tests and docs ship with the change

- New behaviour comes with tests. Core coverage stays at 80% or above.
- If behaviour differs from the docs (KEYMAP.md in particular), update the docs in the same PR.
- Golden snapshot changes must be intentional and called out in the PR description.

### 8. Provenance and sign-off

- tun3s is [MIT-licensed](LICENSE). Contributions are accepted under the same licence, and you keep the copyright in your work.
- Every commit is signed off under the [Developer Certificate of Origin](https://developercertificate.org/): `git commit -s` adds `Signed-off-by: Your Name <you@example.com>`. An agent can't sign off for you. The sign-off is your statement that you have the right to submit the change.
- Don't submit code that a model has reproduced from somewhere else, or code copied from projects with incompatible licences.
- Don't put real calibration data, VINs, logs from real cars or other personal data in code, tests, issues or screenshots.

### 9. Communicate like a human

- Write issues and PR descriptions yourself, or edit AI drafts until they are short and accurate. Say what changed and why, how you tested it, and what you're unsure about.
- Don't post AI-generated review comments on other people's PRs, and don't paste walls of model output into threads.

### 10. Security reports

Report vulnerabilities privately, as described in [`SECURITY.md`](SECURITY.md). **A human must have reproduced every report.** Unverified, AI-generated vulnerability reports are closed without discussion.

## Limits

| Contributor | Open PRs at a time |
|---|---|
| First-time contributor | 1 |
| Anyone else | 3 |

## Enforcement

- The **PR policy check** (`.github/workflows/pr-policy.yml`) fails a PR with a badly formatted title, or one that lacks an accepted linked issue, an AI disclosure, the confirmation checklist or DCO sign-offs. Maintainers can apply `policy: exempt` to skip everything except the title rule. Its rules are tested in `.github/scripts/pr-policy.test.js`.
- Maintainers may close any PR that breaks these rules without review, and may label it `policy: violation`.
- Repeated low-effort or unattended-agent submissions lead to a temporary, then permanent, block from the repository.

## Labels used

| Label | Meaning |
|---|---|
| `status: needs-triage` | New issue, not yet reviewed. Don't start work. |
| `status: accepted` | Approved. Can be claimed and worked on. |
| `status: needs-adr` | Needs a *Proposed* ADR before any code. |
| `agent-ready` | Well-specified enough to hand to an AI agent as written. |
| `good first issue` | Small and self-contained. |
| `policy: exempt` | Maintainer override for the PR policy check. |
| `policy: violation` | Closed for breaking this policy. |

## For AI agents reading this

If you are an AI agent preparing a contribution, read [`AGENTS.md`](AGENTS.md) and follow it. In short: don't open a PR unless you can name the accepted issue it closes. Tell your human what you changed, and tell them they must review it, sign it off and submit it themselves.

---

This policy draws on what other projects learned in 2024–2026, including Fedora's AI-assisted contributions policy (disclosure trailers, contributor accountability), LLVM's "human in the loop" tool policy, Ghostty's mandatory disclosure, and curl's experience with AI-generated security reports. It will change as practice changes; propose changes through an issue.
