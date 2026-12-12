<!--
Read AI_POLICY.md first. The PR policy check reads this template, so keep the headings and box labels as they are.
Title: <type>(<scope>): <summary>, e.g. feat(core/codec): decode s16 LE tables
  types: feat fix docs test refactor perf build ci chore revert; lowercase imperative summary,
  no full stop, no issue number, 72 characters at most.
PRs without an issue labelled `status: accepted` are closed without review
(except Markdown-only fixes of 20 lines or fewer outside docs/adr/).
-->

Closes #

## What and why

<!-- A few sentences, written or edited by you. -->

## How I tested it

<!-- Commands you ran and what you checked by hand. Call out any golden snapshot changes. -->

## AI disclosure

Tick exactly one:

- [ ] No AI used
- [ ] AI-assisted: I wrote it, with AI suggestions or chat help
- [ ] AI-generated: an agent wrote most of it, and I directed and reviewed it

Tools used (if any):

## Checklist

- [ ] I have read and understood every changed line and can explain it without help
- [ ] `make test` and `make lint` pass locally
- [ ] This PR stays within the linked issue's scope and follows the accepted ADRs
- [ ] No real XDFs, bins, logs or personal data are included
- [ ] Every commit is signed off (`git commit -s`)
