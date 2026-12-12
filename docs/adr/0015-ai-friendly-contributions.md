# ADR-0015: AI-friendly contributions, with issue-first and human accountability

- Status: Accepted
- Date: 2026-12-12

## Context
tun3s is built mostly by AI coding sessions working from the spec, the ADRs and `CLAUDE.md` (ADR-0001). The repository is opening to public contributions, and we want to welcome contributors who use AI tools too. AI makes large, plausible-looking changes cheap to produce, while review stays expensive. Projects that accepted AI contributions without rules saw unreviewable PRs, unattended agent spam and fabricated security reports. Projects that banned AI outright lost contributors and can't verify the ban anyway.

## Decision
1. tun3s says openly, in the README, the website and `AI_POLICY.md`, that it is AI-built and welcomes AI-assisted contributions.
2. **Issue first:** every PR must close an issue labelled `status: accepted`. The only exception is Markdown-only fixes of 20 lines or fewer outside `docs/adr/`.
3. **Disclosure:** the PR template asks for one of *No AI*, *AI-assisted* or *AI-generated*. Commits carry an `Assisted-by:` (or the tool's `Co-Authored-By:`) trailer.
4. **Human accountability:** a human submits, understands, tests and signs off (DCO) every change, and answers review comments. Unattended agents may not open issues or PRs, or post comments.
5. **Scaling:** maintainers label well-specified issues `agent-ready`. PRs stay small (about 400 changed lines, excluding generated files). First-time contributors may have 1 open PR, others 3.
6. **Agent instructions** live in `CLAUDE.md`, and in `AGENTS.md`, which points at it, so every tool finds the same rules.
7. **Enforcement:** a `pull_request_target` workflow runs `.github/scripts/pr-policy.js` from the base branch. It checks the linked issue, the disclosure, the checklist and the sign-offs, using a read-only token. Maintainers can override it with `policy: exempt`.

## Consequences
- Contributors need one extra round trip (issue, then acceptance) before coding. That's deliberate: it moves design discussion ahead of code.
- Review effort goes to small, scoped, tested changes from people who can explain them.
- Maintainers must triage issues promptly, or the queue stalls.
- Disclosure relies on honesty. The check can verify that the boxes are ticked, not that they are true.
- The labels in `AI_POLICY.md` must exist in the GitHub repository.
