package workbench

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sahilm/fuzzy"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
)

// Host opens files from disk for the workbench (M7). cli fills it in from
// the infra that cmd/tun3s injects; a nil field turns its feature off.
type Host struct {
	Loaders   app.Loaders
	LoadLog   func(path string) (*datalog.Frame, error)
	ReadDir   func(dir string) ([]app.DirEntry, error)
	Recent    func() ([]app.RecentSession, error)
	AddRecent func(app.RecentSession) error
	Env       *app.Env                  // workspaces; nil without a home directory
	Save      app.Saver                 // writes the working ROM of sessions opened here
	Dir       string                    // where the picker starts: the working directory
	Home      string                    // for ~ in typed paths
	Training  func() (*Training, error) // the training car and missions; nil where there are none
}

// role is what an opened file becomes.
type role int

const (
	roleROM   role = iota // the ROM to edit
	roleStock             // the ROM to compare against
	roleDef               // the definition
	roleLog               // a datalog
)

var roleText = map[role]string{
	roleROM:   "Edit it as the ROM",
	roleStock: "Compare against it as the stock ROM",
	roleDef:   "Read the ROM with it as the definition",
	roleLog:   "Open it as a log",
}

var roleKeys = map[role]rune{roleROM: 'r', roleStock: 's', roleDef: 'd', roleLog: 'l'}

// guessRole picks the likely role from the file name.
func guessRole(path string) role {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xdf":
		return roleDef
	case ".csv", ".txt", ".log", ".tsv":
		return roleLog
	}
	return roleROM
}

// known reports whether the picker lists a file without "all files".
func known(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".xdf", ".bin", ".ori", ".rom", ".mod", ".ecu", ".dat", ".csv", ".txt", ".log", ".tsv":
		return true
	}
	return false
}

// pickItem is one row of the picker.
type pickItem struct {
	label  string
	path   string
	dir    bool
	up     bool // the parent folder
	recent bool
	size   int64
}

// picker is the Ctrl+O file browser.
type picker struct {
	dir     string
	entries []app.DirEntry
	recent  []string
	query   string
	sel     int
	off     int
	all     bool   // list every file, not only the known types
	err     string // why the folder can't be listed
	rows    int    // list rows at the last draw

	choosing string // the file whose role is being chosen
	roles    []role
	roleSel  int

	// fixed, when set, is the only role: the new-workspace form picks a
	// file for one field and gets it back here.
	fixed func(path string)
	title string
}

func (s *Shell) host() *Host {
	if s.st.Host == nil {
		return &Host{}
	}
	return s.st.Host
}

// openFiles opens the file picker.
func (s *Shell) openFiles() {
	s.openPicker("Open a file", nil)
}

func (s *Shell) openPicker(title string, fixed func(string)) {
	h := s.host()
	if h.ReadDir == nil {
		s.toastWarn("Opening files isn't available here: run tun3s open or tun3s.")
		return
	}
	dir := s.pickDir
	if dir == "" {
		dir = h.Dir
	}
	if dir == "" {
		dir = "."
	}
	pk := &picker{dir: dir, fixed: fixed, title: title}
	if h.Recent != nil && fixed == nil {
		if list, err := h.Recent(); err == nil {
			pk.recent = recentFiles(list)
		}
	}
	s.pk = pk
	s.loadDir(dir)
	s.input = inputFiles
}

// recentFiles lists the files of recent sessions, newest first, once each.
func recentFiles(list []app.RecentSession) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range list {
		for _, p := range []string{r.ROM, r.Def, r.Stock} {
			if p != "" && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func (s *Shell) loadDir(dir string) {
	pk := s.pk
	es, err := s.host().ReadDir(dir)
	if err != nil {
		pk.err = "Can't list " + dir + ": " + err.Error()
		return
	}
	pk.dir, pk.entries, pk.err = dir, es, ""
	pk.query, pk.sel, pk.off = "", 0, 0
	s.pickDir = dir
}

// items are the picker's rows: recent files (before any typing), the parent
// folder, then the folder's entries, filtered by the query.
func (pk *picker) items() []pickItem {
	var out []pickItem
	q := strings.TrimSpace(pk.query)
	if q == "" {
		for _, p := range pk.recent {
			out = append(out, pickItem{label: filepath.Base(p), path: p, recent: true})
		}
		if parent := filepath.Dir(pk.dir); parent != pk.dir {
			out = append(out, pickItem{label: "..", path: parent, dir: true, up: true})
		}
	}
	var shown []app.DirEntry
	for _, e := range pk.entries {
		if e.Dir || pk.all || known(e.Name) {
			shown = append(shown, e)
		}
	}
	if q != "" {
		names := make([]string, len(shown))
		for i, e := range shown {
			names[i] = e.Name
		}
		var ms []app.DirEntry
		for _, m := range fuzzy.Find(q, names) {
			ms = append(ms, shown[m.Index])
		}
		shown = ms
	}
	for _, e := range shown {
		out = append(out, pickItem{label: e.Name, path: filepath.Join(pk.dir, e.Name), dir: e.Dir, size: e.Size})
	}
	return out
}

func (s *Shell) closePicker() {
	s.pk, s.input = nil, inputNone
	if s.nw != nil {
		s.input = inputNewWS // back to the form the picker was opened from
	}
}

func (s *Shell) filesKey(ev *tcell.EventKey) {
	pk := s.pk
	if pk.choosing != "" {
		s.roleKey(ev)
		return
	}
	items := pk.items()
	switch ev.Key() {
	case tcell.KeyEscape:
		s.closePicker()
	case tcell.KeyUp, tcell.KeyCtrlP:
		pk.sel = max(0, pk.sel-1)
	case tcell.KeyDown, tcell.KeyCtrlN:
		pk.sel = min(len(items)-1, pk.sel+1)
	case tcell.KeyPgUp:
		pk.sel = max(0, pk.sel-max(1, pk.rows-1))
	case tcell.KeyPgDn:
		pk.sel = min(len(items)-1, pk.sel+max(1, pk.rows-1))
	case tcell.KeyHome:
		pk.sel = 0
	case tcell.KeyEnd:
		pk.sel = len(items) - 1
	case tcell.KeyTab, tcell.KeyCtrlA:
		pk.all = !pk.all
		pk.sel, pk.off = 0, 0
	case tcell.KeyCtrlU:
		pk.query, pk.sel = "", 0
	case tcell.KeyLeft:
		if pk.query == "" {
			s.loadDir(filepath.Dir(pk.dir))
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if r := []rune(pk.query); len(r) > 0 {
			pk.query, pk.sel = string(r[:len(r)-1]), 0
		} else {
			s.loadDir(filepath.Dir(pk.dir))
		}
	case tcell.KeyRight:
		if pk.sel < len(items) && items[pk.sel].dir {
			s.loadDir(items[pk.sel].path)
		}
	case tcell.KeyEnter:
		if p, ok := s.typedPath(); ok {
			s.pickPath(p)
			return
		}
		if len(items) == 0 {
			return
		}
		it := items[clamp(pk.sel, 0, len(items)-1)]
		if it.dir {
			s.loadDir(it.path)
			return
		}
		s.pickPath(it.path)
	case tcell.KeyRune:
		pk.query += string(ev.Rune())
		pk.sel = 0
	}
}

// typedPath is the query as a path, when it looks like one: it starts with
// / or ~/, or is relative and holds a separator.
func (s *Shell) typedPath() (string, bool) {
	q := strings.TrimSpace(s.pk.query)
	switch {
	case q == "":
		return "", false
	case q == "~" || strings.HasPrefix(q, "~/"):
		if s.host().Home == "" {
			return "", false
		}
		return filepath.Join(s.host().Home, q[1:]), true
	case filepath.IsAbs(q):
		return filepath.Clean(q), true
	case strings.ContainsRune(q, '/'):
		return filepath.Join(s.pk.dir, q), true
	}
	return "", false
}

// pickPath goes into a folder, or picks a file.
func (s *Shell) pickPath(p string) {
	pk := s.pk
	if _, err := s.host().ReadDir(p); err == nil {
		s.loadDir(p)
		return
	}
	if pk.fixed != nil {
		done := pk.fixed
		s.closePicker()
		done(p)
		return
	}
	pk.choosing, pk.roles = p, s.rolesFor()
	pk.roleSel = 0
	g := guessRole(p)
	for i, r := range pk.roles {
		if r == g {
			pk.roleSel = i
		}
	}
}

// rolesFor lists what a picked file can become in this session.
func (s *Shell) rolesFor() []role {
	out := []role{roleROM}
	if s.be != nil || s.paths.rom != "" {
		out = append(out, roleStock)
	}
	out = append(out, roleDef)
	if s.host().LoadLog != nil || s.workspace() != nil {
		out = append(out, roleLog)
	}
	return out
}

func (s *Shell) roleKey(ev *tcell.EventKey) {
	pk := s.pk
	run := func(r role) {
		path := pk.choosing
		s.closePicker()
		s.openAs(r, path)
	}
	switch {
	case ev.Key() == tcell.KeyEscape, ev.Key() == tcell.KeyBackspace, ev.Key() == tcell.KeyBackspace2:
		pk.choosing = ""
	case ev.Key() == tcell.KeyUp, ev.Key() == tcell.KeyCtrlP, ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		pk.roleSel = max(0, pk.roleSel-1)
	case ev.Key() == tcell.KeyDown, ev.Key() == tcell.KeyCtrlN, ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		pk.roleSel = min(len(pk.roles)-1, pk.roleSel+1)
	case ev.Key() == tcell.KeyEnter:
		run(pk.roles[pk.roleSel])
	case ev.Key() == tcell.KeyRune:
		for _, r := range pk.roles {
			if roleKeys[r] == ev.Rune() {
				run(r)
				return
			}
		}
	}
}

// --- opening ------------------------------------------------------------------

// sessionPaths are the files of a session opened from disk, so a read-only
// session (a definition with no ROM yet) can grow into an editable one.
type sessionPaths struct {
	def, rom, stock string
}

// openAs opens path in role r. Unsaved edits are never dropped silently:
// changes that would replace the ROM in memory ask first.
func (s *Shell) openAs(r role, path string) {
	if r == roleLog {
		s.openLogFile(path)
		return
	}
	if w := s.workspace(); w != nil {
		s.confirmClean(func() { s.importInto(w, r, path) })
		return
	}
	if s.be != nil {
		sess := s.be.s
		switch r {
		case roleStock:
			if err := sess.OpenStock(s.host().Loaders, path); err != nil {
				s.toastWarn("Can't compare with " + filepath.Base(path) + ": " + err.Error() + ".")
				return
			}
			s.reopen(sess, "Comparing with "+filepath.Base(path)+".")
		case roleDef:
			if err := sess.SwitchDefinition(s.host().Loaders, path); err != nil {
				s.toastWarn("Can't read " + filepath.Base(path) + ": " + err.Error() + ".")
				return
			}
			s.reopen(sess, "Reading the ROM with "+filepath.Base(path)+"; your edits are kept.")
		case roleROM:
			p := sessionPaths{def: sess.DefPath, rom: path, stock: sess.StockPath}
			s.confirmClean(func() { s.openPaths(p) })
		}
		return
	}
	p := s.paths
	switch r {
	case roleROM:
		p.rom = path
	case roleStock:
		p.stock = path
	case roleDef:
		p.def = path
	}
	if p.def == "" {
		s.paths = p
		s.toastInfo("Now open a definition (.xdf) to read " + filepath.Base(path) + " with: Ctrl+O.")
		return
	}
	s.openPaths(p)
}

// openPaths replaces the session with one opened from files.
func (s *Shell) openPaths(p sessionPaths) {
	h := s.host()
	sess, err := app.Open(h.Loaders, p.def, p.rom)
	if err != nil {
		s.toastWarn("Can't open: " + err.Error() + ".")
		return
	}
	note := ""
	if p.stock != "" && sess.Image != nil {
		if err := sess.OpenStock(h.Loaders, p.stock); err != nil {
			note = " Not comparing with " + filepath.Base(p.stock) + ": " + err.Error() + "."
			p.stock = ""
		}
	}
	msg := "Opened " + filepath.Base(p.def) + "."
	if p.rom != "" {
		msg = "Opened " + filepath.Base(p.rom) + " with " + filepath.Base(p.def) + "."
	}
	s.reopen(sess, msg+note)
	s.paths = p
	if h.AddRecent != nil {
		_ = h.AddRecent(app.RecentSession{Def: p.def, ROM: p.rom, Stock: p.stock})
	}
}

// reopen rebuilds the workbench on sess, keeping the open logs.
func (s *Shell) reopen(sess *app.Session, msg string) {
	save := s.host().Save
	if s.be != nil {
		save = s.be.save
	}
	n := NewSessionShell(sess, save)
	n.paths = sessionPaths{def: sess.DefPath, rom: sess.BinPath, stock: sess.StockPath}
	s.replaceWith(n)
	s.toastInfo(msg)
}

// replaceWith swaps in another workbench, keeping the settings, the open
// logs and what the application needs (Quit, the root primitive).
func (s *Shell) replaceWith(n *Shell) {
	for _, p := range s.ds.Params {
		if p.Kind == KindLog && !s.ds.Demo && !n.ds.hasLog(p) { // the demo's sample log stays in the demo
			n.ds.Params = append(n.ds.Params, p)
		}
	}
	n.nav.refresh()
	n.Quit, n.root, n.screen = s.Quit, s.root, s.screen
	n.st, n.keys, n.keysBack, n.coloursChecked = s.st, s.keys, s.keysBack, s.coloursChecked
	n.pickDir, n.ms = s.pickDir, s.ms
	*s = *n
	s.nav.hits = s.hasHits // bound to s, not the discarded n
}

// hasLog reports whether the dataset already lists p, or a log of the same
// name (a workspace's own copy of it).
func (d *Dataset) hasLog(p *Param) bool {
	for _, q := range d.Params {
		if q == p || q.Kind == KindLog && q.Name == p.Name {
			return true
		}
	}
	return false
}

// logNamed is the dataset's log called name, or nil.
func (d *Dataset) logNamed(name string) *Param {
	for _, q := range d.Params {
		if q.Kind == KindLog && q.Name == name {
			return q
		}
	}
	return nil
}

// openLogFile opens a datalog in the log viewer; in a workspace it is
// imported first, so the overlay can use it.
func (s *Shell) openLogFile(path string) {
	if w := s.workspace(); w != nil {
		if _, _, err := w.ImportLog(path, "", nil); err != nil {
			s.toastWarn("Can't import " + filepath.Base(path) + ": " + err.Error() + ".")
			return
		}
	}
	load := s.host().LoadLog
	if load == nil {
		s.toastInfo("Imported " + filepath.Base(path) + ": O overlays it on a table.")
		return
	}
	f, err := load(path)
	if err != nil {
		s.toastWarn("Can't read " + filepath.Base(path) + ": " + err.Error() + ".")
		return
	}
	if s.ds.Launcher { // nothing else open: the log viewer
		s.replaceWith(NewShell(LogDataset(f)))
		s.open(s.ds.Params[0])
		s.toastInfo("Opened " + filepath.Base(path) + ".")
		return
	}
	p := s.ds.logNamed(f.Name)
	if p == nil {
		p = &Param{
			Name: f.Name, Category: "Logs", Kind: KindLog, Log: f,
			Desc: "Imported datalog. tun3s only reads the file; it never changes it.",
		}
		s.ds.Params = append(s.ds.Params, p)
		s.nav.refresh()
	}
	s.open(p)
	s.toastInfo("Opened " + filepath.Base(path) + ".")
}

// importInto imports a file into the workspace in its role and reopens the
// workbench on the result.
func (s *Shell) importInto(w *app.Workspace, r role, path string) {
	var err error
	switch r {
	case roleROM:
		_, err = w.ImportBin(path, false)
	case roleStock:
		_, err = w.ImportBin(path, true)
	case roleDef:
		_, _, err = w.ImportXDF(path)
	case roleLog:
		s.openLogFile(path)
		return
	}
	if err != nil {
		s.toastWarn("Can't import " + filepath.Base(path) + ": " + err.Error() + ".")
		return
	}
	s.reloadWorkspace(w, "Imported "+filepath.Base(path)+" as the "+map[role]string{roleROM: "ROM", roleStock: "stock ROM", roleDef: "definition"}[r]+".")
}

func (s *Shell) reloadWorkspace(w *app.Workspace, msg string) {
	ns, err := w.Session()
	if err != nil {
		s.toastWarn("Can't reopen the workspace: " + err.Error() + ".")
		return
	}
	save := s.host().Save
	if s.be != nil {
		save = s.be.save
	}
	s.replaceWith(NewWorkspaceShell(w, ns, save))
	s.toastInfo(msg)
}

// --- unsaved edits --------------------------------------------------------------

// confirmClean runs next now if nothing is unsaved; otherwise it asks
// whether to save first, discard, or cancel.
func (s *Shell) confirmClean(next func()) {
	if s.be == nil || !s.be.s.Dirty() {
		next()
		return
	}
	s.confirmNext, s.input = next, inputConfirm
}

func (s *Shell) confirmKey(ev *tcell.EventKey) {
	next := s.confirmNext
	switch {
	case ev.Key() == tcell.KeyEscape, ev.Key() == tcell.KeyRune && ev.Rune() == 'n':
		s.input, s.confirmNext = inputNone, nil
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'd':
		s.input, s.confirmNext = inputNone, nil
		next()
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'w':
		s.input, s.confirmNext = inputNone, nil
		if !s.saveQuietly() {
			return
		}
		next()
	}
}

// saveQuietly saves the edits without a dialog: a revision with the
// generated message in a workspace, else the working ROM.
func (s *Shell) saveQuietly() bool {
	if w := s.be.ws; w != nil {
		ch, err := w.Pending(s.be.s)
		if err == nil {
			_, _, err = w.SaveRevision(s.be.s, app.DefaultMessage(ch))
		}
		if err != nil {
			s.toastWarn("Not saved: " + err.Error() + ".")
			return false
		}
		return true
	}
	path := s.be.s.SavePath()
	if err := s.be.s.Save(s.be.save, path); err != nil {
		s.toastWarn("Not saved: " + err.Error() + ".")
		return false
	}
	return true
}

func (s *Shell) drawConfirm(screen tcell.Screen, area rect) {
	r := s.dialog(screen, area, "Unsaved changes", 7)
	n := len(s.welcome.changes)
	what := "the working ROM (" + filepath.Base(s.be.s.SavePath()) + ")"
	if s.be.ws != nil {
		what = "a revision"
	}
	lines := []string{
		fmt.Sprintf("This replaces the ROM you're editing, which has unsaved changes (%s from stock).", plural(n, "change")),
		"",
	}
	y := r.y + 1
	for _, l := range lines {
		for _, w := range wrap(l, r.w-4) {
			putStr(screen, r.x+2, y, r.w-4, w, fgbg(colText, colPopupBG), tview.AlignLeft)
			y++
		}
	}
	putStr(screen, r.x+2, r.y+r.h-2, r.w-4, "w save as "+what+" first · d discard them · Esc cancel", fgbg(colAccent, colPopupBG), tview.AlignLeft)
}

// --- drawing -----------------------------------------------------------------

func (s *Shell) drawPicker(screen tcell.Screen, area rect) {
	pk := s.pk
	items := pk.items()
	h := min(area.h-2, 22)
	r := s.dialog(screen, area, pk.title, h)
	in := rect{r.x + 2, r.y + 1, r.w - 4, r.h - 2}

	// The folder, shortened from the left to fit.
	dir := pk.dir
	if s.host().Home != "" && strings.HasPrefix(dir, s.host().Home) {
		dir = "~" + strings.TrimPrefix(dir, s.host().Home)
	}
	if w := in.w - 2; textWidth(dir) > w {
		dir = "…" + string([]rune(dir)[textWidth(dir)-w+1:])
	}
	putStr(screen, in.x, in.y, in.w, dir, fgbg(colInfo, colPopupBG), tview.AlignLeft)

	// Query.
	qy := in.y + 1
	x := text(screen, in.x, qy, "› ", fgbg(colAccent, colPopupBG))
	if pk.query == "" {
		screen.SetContent(x, qy, '▏', nil, fgbg(colAccent, colPopupBG))
		text(screen, x+1, qy, "type to filter, or a path", fgbg(colQuiet, colPopupBG))
	} else {
		end := text(screen, x, qy, pk.query, fgbg(colText, colPopupBG))
		screen.SetContent(end, qy, '▏', nil, fgbg(colAccent, colPopupBG))
	}
	filter := "known types"
	if pk.all {
		filter = "all files"
	}
	text(screen, in.x+in.w-textWidth(filter), qy, filter, fgbg(colDim, colPopupBG))

	list := rect{r.x + 1, qy + 2, r.w - 2, in.y + in.h - 1 - (qy + 2)}
	for i := r.x + 1; i < r.x+r.w-1; i++ {
		screen.SetContent(i, qy+1, '─', nil, fgbg(colQuiet, colPopupBG))
	}
	pk.rows = list.h
	if pk.err != "" {
		for i, l := range wrap(pk.err, in.w) {
			putStr(screen, in.x, list.y+i, in.w, l, fgbg(colAccent, colPopupBG), tview.AlignLeft)
		}
	}
	if len(items) == 0 && pk.err == "" {
		putStr(screen, in.x, list.y, in.w, "Nothing here matches. Tab shows all files.", fgbg(colDim, colPopupBG), tview.AlignLeft)
	}
	pk.sel = clamp(pk.sel, 0, max(0, len(items)-1))
	if pk.sel < pk.off {
		pk.off = pk.sel
	} else if pk.sel >= pk.off+list.h {
		pk.off = pk.sel - list.h + 1
	}
	pk.off = clamp(pk.off, 0, max(0, len(items)-list.h))
	for i := pk.off; i < min(len(items), pk.off+list.h); i++ {
		it := items[i]
		y := list.y + i - pk.off
		bg := colPopupBG
		if i == pk.sel {
			bg = colSelectBG
		}
		putStr(screen, list.x, y, list.w, "", fgbg(colText, bg), tview.AlignLeft)
		icon, right := "·", ""
		switch {
		case it.recent:
			icon, right = "★", shortDir(filepath.Dir(it.path), s.host().Home)
		case it.up:
			icon = "↰"
		case it.dir:
			icon = "▸"
		default:
			right = sizeText(it.size)
		}
		label := it.label
		if it.dir && !it.up {
			label += "/"
		}
		// A long folder is cut from the left, so the name always has room.
		if max := list.w/2 - 1; textWidth(right) > max {
			rs := []rune(right)
			right = "…" + string(rs[len(rs)-max+1:])
		}
		cx := text(screen, list.x+1, y, icon+" ", fgbg(colInfo, bg))
		putStr(screen, cx, y, list.w-4-textWidth(right)-2, label, fgbg(colText, bg), tview.AlignLeft)
		if right != "" {
			text(screen, list.x+list.w-1-textWidth(right), y, right, fgbg(colDim, bg))
		}
	}
	putStr(screen, in.x, r.y+r.h-2, in.w, "Enter open · Backspace up a folder · Tab all files · Esc close", fgbg(colDim, colPopupBG), tview.AlignLeft)

	if pk.choosing != "" {
		s.drawRoles(screen, area)
	}
}

func (s *Shell) drawRoles(screen tcell.Screen, area rect) {
	pk := s.pk
	w := min(52, area.w-8)
	h := len(pk.roles) + 4
	r := rect{area.x + (area.w-w)/2, area.y + (area.h-h)/2, w, h}
	panel(screen, r, true, colPopupBG)
	panelTitle(screen, r.x+1, r.y, "Open "+filepath.Base(pk.choosing), fgbg(colText, colPopupBG).Bold(true))
	for i, ro := range pk.roles {
		y := r.y + 1 + i
		bg := colPopupBG
		if i == pk.roleSel {
			bg = colSelectBG
		}
		putStr(screen, r.x+1, y, r.w-2, "", fgbg(colText, bg), tview.AlignLeft)
		x := text(screen, r.x+2, y, string(roleKeys[ro]), fgbg(colAccent, bg).Bold(true))
		putStr(screen, x+2, y, r.w-6, roleText[ro], fgbg(colText, bg), tview.AlignLeft)
	}
	putStr(screen, r.x+2, r.y+r.h-2, r.w-4, "Enter or the letter · Esc back", fgbg(colDim, colPopupBG), tview.AlignLeft)
}

func shortDir(dir, home string) string {
	if home != "" && strings.HasPrefix(dir, home) {
		return "~" + strings.TrimPrefix(dir, home)
	}
	return dir
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
