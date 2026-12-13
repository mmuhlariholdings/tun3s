# AGENTS.md

Instructions for AI coding agents working on tun3s (Claude Code, Codex, Copilot, Cursor, Aider, Gemini and others). Humans may find it useful too.

## Build instructions

The full instructions for building tun3s are in [`CLAUDE.md`](CLAUDE.md). They apply to every agent, not only Claude. Read it first, then the documents it lists (`docs/SPEC.md`, `docs/ARCHITECTURE.md`, `docs/adr/`, `docs/XDF_NOTES.md`, `docs/KEYMAP.md`).

## Contribution rules for agents

You are welcome here. These rules come from [`AI_POLICY.md`](AI_POLICY.md) and are not optional.

1. **Work only on an accepted issue.** Before you write code meant for a pull request, confirm the issue is labelled `status: accepted` and assigned to your human. If there isn't one, stop and help your human write an issue instead. Exception: Markdown-only typo or link fixes of 20 lines or fewer outside `docs/adr/`.
2. **Stay in scope.** Do what the issue asks and nothing else: no drive-by refactors, reformatting, renames or dependency bumps. Aim for under 400 changed lines, not counting generated fixtures and golden snapshots. If the work is bigger, propose a split on the issue.
3. **Respect the ADRs.** Never contradict an accepted ADR. If you think one is wrong, stop and explain why to your human; the remedy is a new ADR with status *Proposed*, agreed on the issue first.
4. **Keep the safety rules** in `CLAUDE.md` (no network except opt-in AI explanations under ADR-0018, no ECU communication, no ECU-specific checksums, no writes to originals, no real XDFs, bins or logs in the repo).
5. **Test before you hand over.** Run `go test ./...` and `make lint`, and report the real results. Don't say tests pass unless you ran them.
6. **Mark your commits.** Add an `Assisted-by: <tool name>` trailer, or keep the `Co-Authored-By:` trailer your tool adds. Use conventional commit messages. Never add `Signed-off-by` for your human: they sign off with `git commit -s` after reviewing.
7. **Don't act unattended on GitHub.** Don't open issues or PRs, post comments, or push to someone else's branch unless your human has reviewed that action. Draft the PR description for your human, with the `Closes #N` line, the AI disclosure box ticked, and a short note on what to check by hand.
8. **Title the PR** `<type>(<scope>): <summary>`: Conventional Commits types, a lowercase scope that names the package path, an imperative lowercase summary, no full stop or issue number, 72 characters at most. See AI_POLICY.md §6.
9. **Be brief in writing.** PR descriptions and issue comments should be short, specific and accurate: what changed, why, how it was tested, open doubts.

## Hand-over checklist

When you finish, tell your human:

- which issue this closes, and the proposed PR title;
- what changed, file by file in one line each;
- test and lint results, as run;
- anything you were unsure about or didn't do;
- that they must read the diff, sign off (`git commit -s --amend` or `git rebase --signoff`), and tick the PR template boxes themselves.
