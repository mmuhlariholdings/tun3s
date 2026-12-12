# ADR-0001: Record architecture decisions

- Status: Accepted
- Date: 2026-12-12

## Context
The project will be built in large part by AI coding sessions that start without memory of earlier ones. Decisions need to be written down where every session will read them.

## Decision
Use lightweight ADRs (Michael Nygard format) in `docs/adr/NNNN-title.md`. A new significant decision gets a new ADR. A reversed decision gets a new ADR that marks the old one *Superseded by ADR-XXXX*. ADRs are never edited after acceptance except to change their status.

## Consequences
- `CLAUDE.md` tells every session to read the ADRs before changing architecture, and to propose a new ADR rather than silently deviating.
- There is a small overhead for each decision.
