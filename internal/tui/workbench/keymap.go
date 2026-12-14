package workbench

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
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
// An action with no default key can still be given one; its override runs
// the action directly (see runKeyAction).
type keyAction struct {
	name, ctx, key string
}

// keyNameAliases are action names from before ADR-0022 that still work in
// config.yaml: menubar was F10, and is now the menu on Space.
var keyNameAliases = map[string]string{"menubar": "menu"}

// runKeyAction runs an action that has no default key.
func (s *Shell) runKeyAction(name string) {
	if name == "help.centre" {
		s.openLearn()
	}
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
	{"back", ctxGlobal, "esc"},
	{"pane.next", ctxGlobal, "tab"},
	{"pane.prev", ctxGlobal, "backtab"},
	{"open.file", ctxGlobal, "ctrl+o"},
	{"save", ctxGlobal, "ctrl+s"},
	{"help.centre", ctxGlobal, ""}, // no default key: the Learn menu has it (ADR-0022)
	{"cursor.up", ctxGlobal, "up"},
	{"cursor.down", ctxGlobal, "down"},
	{"cursor.left", ctxGlobal, "left"},
	{"cursor.right", ctxGlobal, "right"},
	{"page.up", ctxGlobal, "pgup"},
	{"page.down", ctxGlobal, "pgdn"},
	{"page.top", ctxGlobal, "home"},
	{"page.bottom", ctxGlobal, "end"},
	{"confirm", ctxGlobal, "enter"},
	{"erase", ctxGlobal, "backspace"},

	{"list.down", ctxList, "j"},
	{"list.up", ctxList, "k"},
	{"list.fold", ctxList, "h"},
	{"list.open", ctxList, "l"},
	{"list.top", ctxList, "g"},
	{"list.bottom", ctxList, "G"},
	{"list.group", ctxList, "c"},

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

// namedKeys are the keys a remap can name besides characters (ADR-0020).
var namedKeys = map[string]tcell.Key{
	"esc": tcell.KeyEscape, "tab": tcell.KeyTab, "backtab": tcell.KeyBacktab, "enter": tcell.KeyEnter,
	"backspace": tcell.KeyBackspace2, "up": tcell.KeyUp, "down": tcell.KeyDown, "left": tcell.KeyLeft,
	"right": tcell.KeyRight, "pgup": tcell.KeyPgUp, "pgdn": tcell.KeyPgDn, "home": tcell.KeyHome, "end": tcell.KeyEnd,
	"f1": tcell.KeyF1, "f2": tcell.KeyF2, "f3": tcell.KeyF3, "f4": tcell.KeyF4, "f5": tcell.KeyF5, "f6": tcell.KeyF6,
	"f7": tcell.KeyF7, "f8": tcell.KeyF8, "f9": tcell.KeyF9, "f10": tcell.KeyF10, "f11": tcell.KeyF11, "f12": tcell.KeyF12,
}

// keyAliases are other spellings of named keys; terminals send ctrl+i, ctrl+m
// and ctrl+h as Tab, Enter and Backspace.
var keyAliases = map[string]string{
	"escape": "esc", "return": "enter", "bs": "backspace", "shift+tab": "backtab", "pageup": "pgup", "pagedown": "pgdn",
	"ctrl+i": "tab", "ctrl+m": "enter", "ctrl+h": "backspace",
}

// parseKey normalises a key: one printable character, "space",
// "ctrl+" or "alt+" and a letter, or a named key. ok is false for
// anything else.
func parseKey(s string) (string, bool) {
	if s != " " {
		s = strings.TrimSpace(s)
	}
	low := strings.ToLower(s)
	if a, ok := keyAliases[low]; ok {
		low = a
	}
	switch {
	case low == "space" || s == " ":
		return "space", true
	case namedKeys[low] != 0:
		return low, true
	case strings.HasPrefix(low, "ctrl+") && len(low) == 6 && low[5] >= 'a' && low[5] <= 'z':
		return low, true
	case strings.HasPrefix(low, "alt+") && len(low) == 5 && low[4] >= 'a' && low[4] <= 'z':
		return low, true
	case utf8.RuneCountInString(s) == 1 && s != "\t":
		return s, true
	}
	return "", false
}

// keyOf names a key event in parseKey's notation, or "".
func keyOf(ev *tcell.EventKey) string {
	for name, k := range namedKeys {
		if ev.Key() == k {
			return name
		}
	}
	switch {
	case ev.Key() == tcell.KeyBackspace:
		return "backspace"
	case ev.Key() == tcell.KeyRune && ev.Modifiers()&tcell.ModAlt != 0:
		if r := unicode.ToLower(ev.Rune()); r >= 'a' && r <= 'z' {
			return "alt+" + string(r)
		}
		return ""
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
	if k, ok := namedKeys[key]; ok {
		return tcell.NewEventKey(k, 0, tcell.ModNone)
	}
	switch {
	case key == "space":
		return tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModNone)
	case strings.HasPrefix(key, "ctrl+"):
		return tcell.NewEventKey(tcell.KeyCtrlA+tcell.Key(key[5]-'a'), 0, tcell.ModCtrl)
	case strings.HasPrefix(key, "alt+"):
		return tcell.NewEventKey(tcell.KeyRune, rune(key[4]), tcell.ModAlt)
	}
	r, _ := utf8.DecodeRuneInString(key)
	return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)
}

// keyLabel is how a key in parseKey's notation is shown: Ctrl+G, Alt+M,
// Esc, F10, PgUp, or the character.
func keyLabel(key string) string {
	switch {
	case key == "backtab":
		return "Shift+Tab"
	case key == "pgup":
		return "PgUp"
	case key == "pgdn":
		return "PgDn"
	case key == "backspace":
		return "BS"
	case key == "up", key == "down", key == "left", key == "right":
		return map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}[key]
	case strings.HasPrefix(key, "ctrl+"):
		return "Ctrl+" + strings.ToUpper(key[5:])
	case strings.HasPrefix(key, "alt+"):
		return "Alt+" + strings.ToUpper(key[4:])
	case namedKeys[key] != 0, key == "space":
		return strings.ToUpper(key[:1]) + key[1:]
	}
	return key
}

// labelKey reads a shown key back into parseKey's notation: "Ctrl+O",
// "Esc", "F1", "x".
func labelKey(label string) (string, bool) {
	switch label {
	case "^P":
		return "ctrl+p", true
	case "^O":
		return "ctrl+o", true
	case "BS":
		return "backspace", true
	case "Shift+Tab":
		return "backtab", true
	}
	if utf8.RuneCountInString(label) == 1 {
		return label, true
	}
	return parseKey(label)
}

// buildKeymap turns config.yaml's keymap into a translation table, context
// and pressed key → default key, and lists the entries it had to ignore:
// unknown actions, keys it can't read and two actions given one key.
func buildKeymap(m map[string]string) (map[string]string, []string) {
	byName := map[string]keyAction{}
	defaults := map[string]string{} // context|default key → action
	for _, a := range keyActions {
		byName[a.name] = a
		if a.key != "" {
			defaults[a.ctx+"|"+a.key] = a.name
		}
	}
	renamed := map[string]string{}
	for n, k := range m {
		if to, ok := keyNameAliases[n]; ok {
			if _, both := m[to]; !both {
				n = to
			}
		}
		renamed[n] = k
	}
	m = renamed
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
			problems = append(problems, fmt.Sprintf("keymap: %s: %q is not a key (use one character, space, ctrl+letter, alt+letter or a named key such as esc, tab or f2)", n, m[n]))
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
		switch {
		case a.key == "":
			out[a.ctx+"|"+k] = "@" + n // runs the action itself
		case k != a.key:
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
// It returns nil when the override ran an action with no default key.
func (s *Shell) remap(ev *tcell.EventKey) *tcell.EventKey {
	if len(s.keys) == 0 {
		return ev
	}
	k := keyOf(ev)
	if k == "" {
		return ev
	}
	ctx := s.keyCtx()
	for _, c := range []string{ctx, ctxGlobal} {
		if d, ok := s.keys[c+"|"+k]; ok && c != "" {
			if name, ok := strings.CutPrefix(d, "@"); ok {
				s.toast = ""
				s.runKeyAction(name)
				return nil
			}
			return eventFor(d)
		}
	}
	return ev
}

// keyCtx is the keymap context where focus is, or "".
func (s *Shell) keyCtx() string {
	if s.focus == focusNav {
		return ctxList
	}
	if t := s.activeTab(); t != nil && (t.ed != nil || t.hx == nil && t.p.Kind <= KindFlag) {
		return ctxTable // the edit keys work on scalars and flags too
	}
	return ""
}

// remapDialog translates a key pressed in a dialog or overlay (ADR-0020
// point 3): a remapped back key closes it as Esc does. Characters are
// never translated there, so they can still be typed.
func (s *Shell) remapDialog(ev *tcell.EventKey) *tcell.EventKey {
	if len(s.keys) == 0 || ev.Key() == tcell.KeyRune && ev.Modifiers()&tcell.ModAlt == 0 {
		return ev
	}
	// Only keys that stand for named keys (back, panes, cursor, paging,
	// the menu bar): ctrl+k for the palette must not move a list.
	if d, ok := s.keys[ctxGlobal+"|"+keyOf(ev)]; ok && namedKeys[d] != 0 {
		return eventFor(d)
	}
	return ev
}

// shownKey is the key to show for a default key: the override that sends
// it, if there is one (ADR-0020 point 5).
func (s *Shell) shownKey(def string) string {
	// Where focus is first, then anywhere: the menus list table keys too.
	ctxs := []string{s.keyCtx(), ctxGlobal, ctxTable, ctxList}
	for _, ctx := range ctxs {
		if k, ok := s.keysBack[ctx+"|"+def]; ok {
			return k
		}
	}
	return def
}

// showKeys rewrites a key hint such as "Ctrl+O", "Esc" or "U  Ctrl+R" with
// the user's keys. Parts it can't read are kept as they are.
func (s *Shell) showKeys(label string) string {
	if len(s.keysBack) == 0 {
		return label
	}
	if rest, ok := strings.CutPrefix(label, "Space "); ok { // a Space menu key
		return s.showKeys("Space") + " " + rest
	}
	parts := strings.Split(label, " ") // "= + - * %", "U  Ctrl+R"
	for i, p := range parts {
		if k, ok := labelKey(p); ok && p != "" {
			if shown := s.shownKey(k); shown != k {
				parts[i] = keyLabel(shown)
			}
		}
	}
	return strings.Join(parts, " ")
}

// KeymapLines lists every remappable action, its context and its key with
// the overrides applied, for tun3s keys.
func KeymapLines(overrides map[string]string) []string {
	var out []string
	for _, a := range keyActions {
		key, def := a.key, a.key
		if def == "" {
			key, def = "-", "none"
		}
		over, ok := overrides[a.name]
		for old, to := range keyNameAliases {
			if to == a.name && !ok {
				over, ok = overrides[old]
			}
		}
		if k, ok := parseKey(over); ok {
			key = k + " (default " + def + ")"
		}
		out = append(out, fmt.Sprintf("%-24s %-7s %s", a.name, a.ctx, key))
	}
	return out
}
