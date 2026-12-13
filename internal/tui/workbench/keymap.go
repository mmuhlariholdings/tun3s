package workbench

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

// Keymap overrides (ADR-0017 §8): every key below is a named action, and
// config.yaml's keymap: section can give an action another key, e.g.
//
//	keymap:
//	  table.overlay: w
//	  palette: ctrl+k
//
// An override sends the action's default key, so the handlers stay the
// single place each key's behaviour lives. The default key keeps working
// unless another override takes it.

// keyAction is a remappable action: its name, context and default key.
type keyAction struct {
	name, ctx, key string
}

// Contexts: global keys work wherever no dialog is open; list keys in the
// parameter list; table keys in a table tab.
const (
	ctxGlobal = "global"
	ctxList   = "list"
	ctxTable  = "table"
)

var keyActions = []keyAction{
	{"palette", ctxGlobal, ":"},
	{"palette.alt", ctxGlobal, "ctrl+p"},
	{"menu", ctxGlobal, "space"},
	{"filter", ctxGlobal, "/"},
	{"help", ctxGlobal, "?"},
	{"quit", ctxGlobal, "q"},
	{"undo", ctxGlobal, "u"},
	{"redo", ctxGlobal, "U"},
	{"tab.prev", ctxGlobal, "{"},
	{"tab.next", ctxGlobal, "}"},
	{"tab.close", ctxGlobal, "x"},
	{"zoom", ctxGlobal, "z"},

	{"list.down", ctxList, "j"},
	{"list.up", ctxList, "k"},
	{"list.fold", ctxList, "h"},
	{"list.open", ctxList, "l"},
	{"list.top", ctxList, "g"},
	{"list.bottom", ctxList, "G"},
	{"list.group", ctxList, "o"},

	{"table.left", ctxTable, "h"},
	{"table.down", ctxTable, "j"},
	{"table.up", ctxTable, "k"},
	{"table.right", ctxTable, "l"},
	{"table.row.start", ctxTable, "H"},
	{"table.row.end", ctxTable, "L"},
	{"table.last", ctxTable, "G"},
	{"table.select", ctxTable, "v"},
	{"table.select.row", ctxTable, "V"},
	{"table.mode.next", ctxTable, "m"},
	{"table.mode.prev", ctxTable, "M"},
	{"table.overlay", ctxTable, "o"},
	{"table.overlay.settings", ctxTable, "O"},
	{"table.plot", ctxTable, "P"},
	{"table.set", ctxTable, "="},
	{"table.add", ctxTable, "+"},
	{"table.subtract", ctxTable, "-"},
	{"table.multiply", ctxTable, "*"},
	{"table.percent", ctxTable, "%"},
	{"table.step.up", ctxTable, "]"},
	{"table.step.down", ctxTable, "["},
	{"table.interpolate", ctxTable, "i"},
	{"table.smooth", ctxTable, "S"},
	{"table.copy", ctxTable, "y"},
	{"table.paste", ctxTable, "p"},
	{"table.revert", ctxTable, "r"},
}

// parseKey normalises a key: one printable character, "space", or
// "ctrl+" and a letter. ok is false for anything else.
func parseKey(s string) (string, bool) {
	if s != " " {
		s = strings.TrimSpace(s)
	}
	switch low := strings.ToLower(s); {
	case low == "space" || s == " ":
		return "space", true
	case strings.HasPrefix(low, "ctrl+") && len(low) == 6 && low[5] >= 'a' && low[5] <= 'z':
		return low, true
	case utf8.RuneCountInString(s) == 1 && s != "\t":
		return s, true
	}
	return "", false
}

// keyOf names a key event in parseKey's notation, or "".
func keyOf(ev *tcell.EventKey) string {
	switch {
	case ev.Key() == tcell.KeyRune && ev.Rune() == ' ':
		return "space"
	case ev.Key() == tcell.KeyRune:
		return string(ev.Rune())
	case ev.Key() >= tcell.KeyCtrlA && ev.Key() <= tcell.KeyCtrlZ:
		return "ctrl+" + string(rune('a'+ev.Key()-tcell.KeyCtrlA))
	}
	return ""
}

// eventFor is the key event for a key in parseKey's notation.
func eventFor(key string) *tcell.EventKey {
	switch {
	case key == "space":
		return tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModNone)
	case strings.HasPrefix(key, "ctrl+"):
		return tcell.NewEventKey(tcell.KeyCtrlA+tcell.Key(key[5]-'a'), 0, tcell.ModCtrl)
	}
	r, _ := utf8.DecodeRuneInString(key)
	return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)
}

// buildKeymap turns config.yaml's keymap into a translation table, context
// and pressed key → default key, and lists the entries it had to ignore:
// unknown actions, keys it can't read and two actions given one key.
func buildKeymap(m map[string]string) (map[string]string, []string) {
	byName := map[string]keyAction{}
	defaults := map[string]string{} // context|default key → action
	for _, a := range keyActions {
		byName[a.name] = a
		defaults[a.ctx+"|"+a.key] = a.name
	}
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	out := map[string]string{}
	taken := map[string]string{} // context|key → action
	var problems []string
	for _, n := range names {
		a, ok := byName[n]
		if !ok {
			problems = append(problems, fmt.Sprintf("keymap: no action called %q (tun3s keys lists them)", n))
			continue
		}
		k, ok := parseKey(m[n])
		if !ok {
			problems = append(problems, fmt.Sprintf("keymap: %s: %q is not a key (use one character, space or ctrl+letter)", n, m[n]))
			continue
		}
		// Defaults keep working, so an override must not take another
		// action's default key where both are live. A list or table action
		// may take a global key, which then means it in that context only.
		owner := ""
		for _, ctx := range shadowed(a.ctx) {
			if d, ok := defaults[ctx+"|"+k]; ok && d != n {
				owner = d
			}
		}
		if owner != "" {
			problems = append(problems, fmt.Sprintf("keymap: %s: %s is %s's key", n, k, owner))
			continue
		}
		clash := ""
		for _, ctx := range overlapping(a.ctx) {
			if other, ok := taken[ctx+"|"+k]; ok {
				clash = other
			}
		}
		if clash != "" {
			problems = append(problems, fmt.Sprintf("keymap: %s and %s both want %s; %s keeps it", clash, n, k, clash))
			continue
		}
		taken[a.ctx+"|"+k] = n
		if k != a.key {
			out[a.ctx+"|"+k] = a.key
		}
	}
	return out, problems
}

// shadowed lists the contexts whose default keys an override in ctx would
// take over: a global key is live everywhere, a list or table key only in
// its own context.
func shadowed(ctx string) []string {
	if ctx == ctxGlobal {
		return []string{ctxGlobal, ctxList, ctxTable}
	}
	return []string{ctx}
}

// overlapping lists the contexts whose keys are live together with ctx's.
func overlapping(ctx string) []string {
	if ctx == ctxGlobal {
		return []string{ctxGlobal, ctxList, ctxTable}
	}
	return []string{ctx, ctxGlobal}
}

// remap translates a pressed key through the overrides for where focus is.
func (s *Shell) remap(ev *tcell.EventKey) *tcell.EventKey {
	if len(s.keys) == 0 {
		return ev
	}
	k := keyOf(ev)
	if k == "" {
		return ev
	}
	ctx := ""
	if s.focus == focusNav {
		ctx = ctxList
	} else if t := s.activeTab(); t != nil && t.ed != nil {
		ctx = ctxTable
	}
	for _, c := range []string{ctx, ctxGlobal} {
		if d, ok := s.keys[c+"|"+k]; ok && c != "" {
			return eventFor(d)
		}
	}
	return ev
}

// KeymapLines lists every remappable action, its context and its key with
// the overrides applied, for tun3s keys.
func KeymapLines(overrides map[string]string) []string {
	var out []string
	for _, a := range keyActions {
		key := a.key
		if k, ok := parseKey(overrides[a.name]); ok {
			key = k + " (default " + a.key + ")"
		}
		out = append(out, fmt.Sprintf("%-24s %-7s %s", a.name, a.ctx, key))
	}
	return out
}
