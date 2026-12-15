# ADR-0018: Opt-in AI explanations over the network

- Status: Accepted (amended by ADR-0024: AI may propose edits that the user reviews and applies; it never edits)
- Date: 2026-12-13
- Amends: the "no network" rule in SPEC NFR-6, CLAUDE.md and SECURITY.md (ADR-0003 itself is unchanged)

## Context
The project owner asked for an assistant that explains changes: what one parameter's edit does, what a whole set of changes adds up to (a Stage 1 against stock, say), and what kind of parameter something is when the XDF says little, for example whether it's a stock map or one of the definition's "Custom map" template slots. They want to add their own API key, pick a model, and start with Claude.

That needs a network call to a model provider. Today the project promises the opposite in several places:

- SPEC NFR-6: "No network access at runtime; no telemetry".
- CLAUDE.md safety rules: "No network calls, telemetry or ECU or vehicle communication of any kind (ADR-0003)".
- SECURITY.md lists "anything that causes a network connection" as in scope for reports.
- The website FAQ: "tun3s makes no network connections at all".

ADR-0003 is about ECU and vehicle communication; it says nothing about other networks. The "no network" rule grew out of it and is stated as a safety rule, so changing it needs a decision, not a quiet exception.

What's at stake: tune data is private and sometimes commercially sensitive (a tuner's maps are their work). An explanation that's wrong can be believed. And the offline promise is part of why people trust a tool that edits engine calibrations.

## Decision
Allow exactly one kind of network call, under these rules. Everything else stays offline.

1. **Off by default, and off until configured.** No code path opens a connection unless `config.yaml` has an `ai:` section with `enabled: true` *and* a key is available. A build or a fresh install makes no connections, as today.
2. **Only on an explicit request.** A call happens when the user asks for an explanation (a palette action, a key in the diff or start screen, or `tun3s explain`). Nothing runs in the background: no prefetching, no automatic explanations, no telemetry, no update checks.
3. **The user sees what is sent.** Before the first request in a session, and whenever they ask, tun3s shows the exact text it will send. What goes is limited to definition metadata and values: parameter names, descriptions, categories, units, axes, stock and current values or a summary of the changed cells, and the vehicle label. Never the ROM bytes, file paths, the workspace's git history or anything outside the parameters in question.
4. **The key never enters a workspace.** It comes from an environment variable (`ANTHROPIC_API_KEY` for Claude), or a key file in the config directory created with mode 0600. It is never written to `config.yaml`, a workspace, a log or an error message. A keychain integration would be a new dependency and needs its own approval.
5. **Provider behind a port.** `app` defines an `Explainer` interface (request in, text out); `infra/ai` implements it for Claude and is injected by `cmd/tun3s`, like every other infra component (ADR-0012). `core` stays stdlib-only and offline. Other providers can be added behind the same port later.
6. **Model is configurable**, with a current Claude model as the default (`claude-opus-5-5` at the time of writing). The user can name any model their key can use.
7. **Explanations are advice, labelled as such.** Every answer is marked as AI-generated, says that it can be wrong, and repeats SPEC §9.6: tun3s doesn't judge whether a tune is safe. An explanation never edits anything.
8. **Answers can be kept.** An explanation can be saved as a note in the workspace (plain text, committed with the revision) so it needn't be asked for again. Nothing is cached silently.
9. **Dependency.** The Claude client is the official Go SDK, `github.com/anthropics/anthropic-sdk-go/v2`, which CLAUDE.md requires the owner to approve. The alternative is a small `net/http` client in `infra/ai` with no new dependency; we prefer the SDK because it tracks API changes and handles retries.
10. **The docs change with it.** SPEC NFR-6, the CLAUDE.md and AGENTS.md safety rules, SECURITY.md and the website FAQ are reworded to "no network access except opt-in AI explanations you configure and request (ADR-0018)".

## Consequences
- The offline promise becomes conditional. It holds for anyone who doesn't configure AI, and tests check that no connection is attempted without the config and key (an `http.RoundTripper` that fails the test).
- `internal/archtest` gains a rule: only `infra/ai` may import `net/http` or the SDK.
- Tests use a fake `Explainer`; CI never calls a provider. A real-provider test is opt-in, like `TUN3S_REAL_FIXTURES`.
- Users pay their provider directly for what they ask. tun3s holds no account and sees no data.
- Offline help (the learning centre and parameter heuristics in SPEC M8) doesn't depend on this ADR and is built first; AI explanations add to it.

## Alternatives considered
- **Stay offline; export a prompt.** tun3s writes the same context to the clipboard or a file and the user pastes it into a chat app. No network code and no key handling, but the user does the round trip by hand. Worth building anyway as the fallback when AI is off.
- **Local models only** (an Ollama-style endpoint on localhost). Keeps data on the machine but still needs network code, and the quality of small local models for this domain is unknown. Can be another provider behind the same port.
