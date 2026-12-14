# ADR-0023: An AI menu, and turning AI off deletes the key

- Status: Accepted
- Date: 2026-12-14
- Amends: ADR-0022 (decision 6: the menus and their letters); ADR-0018 is unchanged and gains one rule

## Context
M9 put the AI actions at the end of the Learn menu, with *Set up AI explanations* last. The owner asked for AI to have a menu of its own, from which it can be turned on, its model changed, its key set or replaced, and turned off again. Because AI is opt-in, the first thing the menu offers while AI is off should be turning it on. And turning it off should leave nothing behind: no key and no settings.

Before this, turning AI off (`tun3s ai disable`, or the form's toggle) only set `enabled: false`. The key file stayed in the config directory, so turning it off didn't undo turning it on.

## Decision
1. **An AI menu, `a`, between Learn and Help.** The menus are `f e v t l a h`, so AI actions are `Space a` and a letter.
2. **What it lists depends on whether AI is on.**
   - *Off:* `e` turn on AI explanations… (first), then `x` `X` `w`, which copy the same prompts to the clipboard for any chat app (ADR-0018's fallback).
   - *On:* `x` explain this change · `X` explain all changes · `w` what is this parameter? · `m` change the model… · `k` replace the key… · `t` test the connection · `d` turn off AI and delete the key….
   
   The palette (`Ctrl+P`) offers the same items as the menu at that moment. Learn keeps the offline *What is this parameter?* (`a`); its AI items move to the AI menu.
3. **Turning on is a form.** It asks for a key (masked) and a model (default `claude-opus-5-5`), and won't turn AI on without a key from the form, the key file or `ANTHROPIC_API_KEY`. *Test connection* saves the form, turning AI on, and checks the key with no tune data. The form has no on/off toggle: turning off is its own item, because it deletes things.
4. **Turning off deletes, after asking.** `Space a d` says what will go and waits for `y`; `Esc` keeps everything. It removes the `ai:` section from `config.yaml` (enabled, provider, model) and deletes the key file, and stops a request in flight. `tun3s ai disable` does the same without asking, since typing the command is the request. Notes already saved in workspaces stay: they are the user's records. A key in `ANTHROPIC_API_KEY` belongs to the user's shell and can't be removed by tun3s; both the workbench and the CLI say so when one is set.

## Consequences
- Turning AI off returns tun3s to a fresh install's state for AI, which is what an opt-in promise implies. Turning it on again means entering the key again.
- One more menu title: the bar is `File Edit View Table Learn AI Help`, 44 columns, which still fits at 80 columns (ADR-0021).
- The menu bar gains items that are listed only in some states (an action's `when`). The test that each menu item has a unique letter checks both states.
- `Space l x`, `Space l X`, `Space l w` and `Space l s` from M9 are now `Space a x`, `Space a X`, `Space a w` and `Space a e`. M9 was released in the same week, so this is documented and not aliased.

## Alternatives considered
- **Keep AI under Learn.** One menu fewer, but turning on, changing the model and turning off don't belong with the help centre and missions, and the owner asked for a menu.
- **Turning off keeps the key, with a separate "delete the key".** Easier to turn back on, but leaves a credential on disk after the user said no to AI, which is the opposite of opt-in.
