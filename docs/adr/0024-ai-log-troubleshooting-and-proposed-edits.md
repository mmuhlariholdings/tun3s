# ADR-0024: AI log troubleshooting, proposed edits and tuning programmes

- Status: Accepted (2026-12-15, by the owner; the step limits stay placeholders until real logs are available)
- Date: 2026-12-15
- Amends: ADR-0018 rule 7 ("an explanation never edits anything") becomes "AI never edits; it may propose, and only the user applies". Everything else in ADR-0018 holds, and so does SPEC §9.6.

## Context
The owner wants to take AI further than explanations:

1. **Troubleshoot a log.** While viewing a log, ask what's wrong in it: knock, boost that misses its target, a lean mixture under load, heat soak, timing pulled.
2. **Edits from a log.** Ask the AI to change the tune to fix what the log shows. These changes should look different from the user's own, or first appear as hints the user reviews and accepts by hand.
3. **Smart Tune.** Hand tuning towards a goal over to the AI, driven by targets and a ramp, through programmes such as *Better launch*, *Less wheelspin* and *More power*. The owner also asked about a "hardcore" mode where everything is left to the AI.

What's at stake is different from explanations. A wrong explanation can mislead; a wrong edit can damage an engine, and a car that loses traction or power unexpectedly can hurt people. Much of what matters is invisible to tun3s and to any model: fuel quality, hardware, the engine's condition, the weather, the road, the quality of the logging tool's sensors. tun3s also promises (SPEC §9.6) not to judge whether a tune is safe, and it shouldn't start to pretend it can.

Three things make this workable:

- **tun3s never flashes** (ADR-0003). A person always moves a file to the car with another tool, so nothing an AI proposes reaches an engine without a human act.
- **The data is already structured.** Logs map to semantic channels (`rpm`, `load`, `boost_actual`, `boost_target`, `lambda`, `iat`, `wgdc`, `timing_cyl[n]`, `knock_cyl[n]`, `gear`, `speed`); `core/overlay` bins a log onto a table's axes; `core/explain` guesses what family a parameter belongs to (boost, fuelling, ignition, knock, torque, pedal, limiter, idle); `core/edit` has bounded operations; edits are undoable patches; workspaces keep revisions in git; parameters can be locked.
- **Code can check what a model says.** The model doesn't need to be trusted with limits if tun3s enforces them before anything is shown.

## Decision

### 1. Findings come from code first; the AI explains and proposes
A new `core/finding` package (stdlib only, offline, unit-tested) scans a log against its profile and returns **findings**: kind, severity, time windows, the channels involved, and the rpm/load cells where it happened. First kinds:

| Finding | Evidence |
|---|---|
| Knock / timing pulled | `knock_cyl[n]` or a drop in `timing_cyl[n]` beyond a threshold, per cylinder |
| Boost under- or overshoot | `boost_actual` vs `boost_target` beyond a tolerance for a minimum time |
| Wastegate at its limit | `wgdc` near 100 % while boost is under target |
| Lean under load | `lambda` / `afr` above a threshold above a load threshold |
| Heat soak | `iat` rising across pulls or above a threshold |
| Wheelspin | `rpm` rising faster than `speed` allows in a gear (needs `gear` and `speed`) |

Findings work **without AI**: a *Findings* panel in the log viewer lists them, and jumps to the time window and to the table cells (via the overlay). With AI on, *Troubleshoot this log* sends the findings, per-pull summaries and short windows around each event, never the whole log, plus the parameters involved, after the usual preview (ADR-0018 rule 3). The model explains; it doesn't invent the evidence.

### 2. AI never edits: it returns proposals that the user reviews
When asked for edits, the model must answer in a fixed structure (a JSON schema, so a free-text answer can't be applied by mistake). Each **proposal** names a parameter, the cells, the new values, the reason, and the findings it answers.

Every proposal goes through **guardrails in code** before the user sees it. One that fails is dropped and listed, with the reason:

- The parameter exists, isn't locked, and the new values are within the definition's limits and representable (SPEC §9.5, the inverse check).
- **Step limits** per family and per proposal: for example at most ±2° ignition, ±5 % fuel, ±50 hPa boost per cell per step. These are defaults in config and can be lowered, not raised past the hard ceilings.
- **Cumulative caps against stock** per family, so steps can't add up to an unbounded change.
- **Direction rules** for corrective programmes: fixing knock may only retard timing; fixing lean may only add fuel; fixing overshoot may only lower targets or duty.
- **Never touched by AI:** limiters (rev, speed, torque protection), knock-control and component-protection maps, and anything that disables an emissions system. These families are locked to AI.
- The cells changed match the findings' cells, give or take interpolation into neighbours.

Proposals are **not applied**. They form a layer over the tune:

- **Hints in the table:** proposed cells show in their own colour, with the proposed value and the change, alongside the current value.
- **Review:** per proposal, *accept*, *accept these cells* (a selection), *edit before accepting*, or *reject*. Nothing is accepted in bulk without opening each parameter, except proposals the user has already viewed.
- **Accepted means an ordinary edit** that keeps its provenance: undoable like any edit, marked in the change list with an AI badge and colour, recorded in the revision's commit message (an `AI-proposed:` trailer naming the model and the programme), and counted separately in the export summary, which asks to confirm AI-proposed changes explicitly.
- Proposals and the exchange that produced them are kept in the workspace (`proposals/`, committed), so a tune's history can always show what the AI suggested and what the user did with it.

Proposed edits need a workspace: without revisions there is no provenance.

### 3. Programmes drive a supervised loop, one step per log
A **programme** is a goal plus its rules: the parameter families it may touch, direction rules, step limits, cumulative caps, the log channels it needs, what counts as a clean log, and when to stop. A programme runs as a loop the user drives:

1. **Declare.** Before the first step, the user states what tun3s can't know: fuel (octane, ethanol), hardware (stock or upgraded turbo, intercooler, intake, exhaust, fuel pump), the engine's condition, and where the car will be driven. These narrow the caps and go into every prompt. Missing answers mean the conservative caps.
2. **Log.** The user logs the pulls the programme asks for (it says which gear, rpm range and conditions).
3. **Check.** Code checks the log is usable (the required channels, enough samples) and **clean**: no knock beyond threshold, lambda at target, IAT within range. A log that isn't clean turns the programme into *fix it first*, which may only make the tune more conservative.
4. **Propose.** The AI proposes **one step**, within the step and cumulative limits, through the guardrails of §2.
5. **Review and flash.** The user reviews and accepts, saves a revision and flashes it with their own tool.
6. **Repeat or stop.** The next log is compared with the last. A regression (new knock, lean, overshoot) produces a *back off* proposal to the previous revision's values. The programme stops at its target, its caps, or the user's word.

First programmes, from least to most risk:

| Programme | Goal | May touch | Direction |
|---|---|---|---|
| Fix log issues | Clear the findings | Families named by the findings | More conservative only |
| Less wheelspin | Smoother torque delivery in low gears | Torque, boost and pedal maps by gear | Mostly reduce |
| Better launch | Faster launches, controlled slip | Launch, torque and boost by gear and speed | Both, small steps |
| Throttle response | Pedal-to-torque feel | Pedal maps | Both |
| More power | Raise output within caps | Boost targets, timing, fuel | Increase, ramped |

*More power* needs knock and lambda channels, a declared fuel and hardware, and clean logs between steps, and its caps are the tightest by default.

### 4. No "hardcore" mode that skips review
There is no mode in which the AI applies edits, chains steps without a log in between, or lifts the never-touched families. The closest thing is **expert bounds**: the user may widen step limits and caps per family themselves, up to fixed hard ceilings, by typing a confirmation that names the family and the new limit. Every proposal is still reviewed, every step still needs a clean log, and limiters, knock control and emissions systems stay off-limits.

Reasons: an unattended model can't see the engine, so it can't do better than the guardrails, only worse; tun3s's value rests on people trusting it with their cars; and a mode sold as "leave it to the AI" invites exactly the use where the missing factors matter most.

### 5. What doesn't change
- tun3s doesn't judge whether a tune is safe (SPEC §9.6). Guardrails reduce some risks; the UI must never call a proposal "safe". Every proposal, programme screen and export with AI-proposed changes says so plainly, as does the `--help` text.
- AI stays opt-in, only on request, with a preview of what is sent (ADR-0018). Logs are summarised, not sent whole.
- No emissions-defeat programmes or proposals, and nothing that targets a specific ECU's checksum (ADR-0007).
- `core` stays offline: findings and guardrails are pure code, testable without a provider.

## Consequences
- Three milestones, each useful on its own: M10 *Log findings and troubleshooting*, M11 *AI-proposed edits*, M12 *Tuning programmes* (SPEC §10).
- `core/image` patches gain a **source** (user, paste, AI proposal) so provenance survives undo, saving and diffs; the change list and the diff view gain an AI colour in every theme.
- Guardrail limits live in code with defaults in `config.yaml`; tests check that no proposal outside them can be accepted, by any path (TUI, CLI, paste).
- The prompts grow (findings, summaries, declared context), and so do provider costs; the preview shows the size.
- Model output varies between runs. Proposals are stored with their inputs, so a step can be reviewed later, but not reproduced exactly.
- The step limits in this ADR are placeholders; real values need tuning experience and sample logs from the owner's cars (SPEC open question 1).

## Alternatives considered
- **Let the AI edit directly, with undo.** Simplest, but an unseen edit can reach a flash, and undo depends on the user noticing.
- **Rule-based autotune only, no AI.** Code can already propose some fixes (retard where knock was logged, scale fuel by lambda error), as fuel-trim autotune tools do. It's predictable and offline, but narrow. Worth building as the baseline the AI is compared with; M11 can offer both.
- **A hardcore mode with a disclaimer.** Rejected in §4: a disclaimer doesn't add any of the information the AI is missing.
