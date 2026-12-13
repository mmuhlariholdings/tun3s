# ADR-0010: k9s interaction model with action-based, remappable keymap

- Status: Superseded by ADR-0017
- Date: 2026-12-12

## Context
The product exists because the k9s interaction model is good: resource lists reached by `:` commands, `/` filters, drill-down stacks, single-key actions advertised in the header. Users will expect k9s muscle memory to work.

## Decision
- **Resource lists** are a generic `ResourceList` view driven by a `ResourceSpec` (columns, row source, sort, actions). Tables, Scalars, Flags, All, Diff, Revisions and Logs are all specs, not separate implementations.
- **Navigation stack:** Enter pushes, Esc pops, `:cmd` resets the root. Breadcrumbs reflect the stack.
- **Actions:** keys map to named actions (`table.multiply`, `nav.back`), and views declare which actions they handle and their hint text. The header shows hints for the active view, like k9s.
- **Remapping:** `config.yaml` `keymap:` overrides bindings per action. Conflicts are reported on startup.
- **Where k9s conventions don't fit**, we keep the closest k9s analogue and record the difference in KEYMAP.md. Example: `d` is *describe* (as in k9s), while delete has no binding because parameters can't be deleted; `Ctrl+d` is unused.

## Consequences
- New list views are cheap to add.
- Every action can also be reached by name through `:action <name>` (M6), which makes testing and scripting straightforward.
