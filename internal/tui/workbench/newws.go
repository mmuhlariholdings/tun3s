package workbench

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// newWS is the new-workspace form: a name and the files to import. Each file
// field is filled from the file picker.
type newWS struct {
	name  string
	def   string
	stock string
	rom   string // empty: start from the stock ROM
	logs  []string
	field int
	err   string
}

const (
	nwName = iota
	nwDef
	nwStock
	nwROM
	nwLogs
	nwCreate
	nwFields
)

// newWorkspace opens the new-workspace form.
func (s *Shell) newWorkspace() {
	if h := s.host(); h.Env == nil || h.ReadDir == nil {
		s.toastWarn("Workspaces aren't available here: run tun3s init NAME.")
		return
	}
	s.confirmClean(func() {
		s.nw = &newWS{}
		s.input = inputNewWS
	})
}

func (s *Shell) newWSKey(ev *tcell.EventKey) {
	nw := s.nw
	nw.err = ""
	pick := func(title string, set func(string)) {
		s.openPicker(title, func(p string) {
			set(p)
			s.pickDir = filepath.Dir(p)
			nw.field = min(nw.field+1, nwCreate)
		})
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		s.nw, s.input = nil, inputNone
	case tcell.KeyUp, tcell.KeyBacktab, tcell.KeyCtrlP:
		nw.field = (nw.field + nwFields - 1) % nwFields
	case tcell.KeyDown, tcell.KeyTab, tcell.KeyCtrlN:
		nw.field = (nw.field + 1) % nwFields
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		switch nw.field {
		case nwName:
			if r := []rune(nw.name); len(r) > 0 {
				nw.name = string(r[:len(r)-1])
			}
		case nwDef:
			nw.def = ""
		case nwStock:
			nw.stock = ""
		case nwROM:
			nw.rom = ""
		case nwLogs:
			if len(nw.logs) > 0 {
				nw.logs = nw.logs[:len(nw.logs)-1]
			}
		}
	case tcell.KeyEnter:
		switch nw.field {
		case nwName:
			nw.field = nwDef
		case nwDef:
			pick("Definition (.xdf)", func(p string) { nw.def = p })
		case nwStock:
			pick("Stock ROM", func(p string) { nw.stock = p })
		case nwROM:
			pick("ROM to tune", func(p string) { nw.rom = p })
		case nwLogs:
			pick("Add a datalog", func(p string) { nw.logs = append(nw.logs, p); nw.field = nwLogs - 1 })
		case nwCreate:
			s.createWorkspace()
		}
	case tcell.KeyRune:
		if nw.field == nwName && ev.Rune() != ' ' {
			nw.name += string(ev.Rune())
		}
	}
}

// createWorkspace checks the files, creates the workspace, imports them
// and opens it. Nothing is created when a file can't be read.
func (s *Shell) createWorkspace() {
	nw, h := s.nw, s.host()
	fail := func(field int, msg string) { nw.field, nw.err = field, msg }
	switch {
	case nw.name == "":
		fail(nwName, "Give the workspace a name.")
		return
	case nw.def == "":
		fail(nwDef, "Choose the definition (.xdf) for this ECU.")
		return
	case nw.stock == "":
		fail(nwStock, "Choose the stock ROM: tun3s compares every change with it.")
		return
	}
	rom := nw.rom
	if rom == "" {
		rom = nw.stock
	}
	if _, err := app.Open(h.Loaders, nw.def, rom); err != nil {
		fail(nwDef, "Can't open: "+err.Error()+".")
		return
	}
	if rom != nw.stock {
		sess, _ := app.Open(h.Loaders, nw.def, rom)
		if err := sess.OpenStock(h.Loaders, nw.stock); err != nil {
			fail(nwStock, "Can't compare: "+err.Error()+".")
			return
		}
	}
	w, err := app.Init(*h.Env, nw.name, "", "")
	if err != nil {
		fail(nwName, "Can't create it: "+err.Error()+".")
		return
	}
	steps := []func() error{
		func() error { _, err := w.ImportBin(nw.stock, true); return err },
		func() error { _, _, err := w.ImportXDF(nw.def); return err },
	}
	if rom != nw.stock {
		steps = append(steps, func() error { _, err := w.ImportBin(rom, false); return err })
	}
	for _, l := range nw.logs {
		steps = append(steps, func() error { _, _, err := w.ImportLog(l, "", nil); return err })
	}
	for _, step := range steps {
		if err := step(); err != nil {
			fail(nwCreate, "Created "+nw.name+", but an import failed: "+err.Error()+".")
			return
		}
	}
	s.nw = nil
	s.input = inputNone
	s.reloadWorkspace(w, "Created the workspace "+w.Config.Name+": Space w saves a revision.")
	if h.AddRecent != nil {
		_ = h.AddRecent(app.RecentSession{Workspace: w.Config.Name})
	}
}

func (s *Shell) drawNewWS(screen tcell.Screen, area rect) {
	nw := s.nw
	r := s.dialog(screen, area, "New workspace", 15)
	in := rect{r.x + 2, r.y + 1, r.w - 4, r.h - 2}
	home := s.host().Home
	file := func(p, empty string) string {
		if p == "" {
			return empty
		}
		return shortDir(p, home)
	}
	logs := "none · Enter adds one"
	if len(nw.logs) > 0 {
		names := make([]string, len(nw.logs))
		for i, l := range nw.logs {
			names[i] = filepath.Base(l)
		}
		logs = strings.Join(names, ", ")
	}
	name := nw.name
	if nw.field == nwName {
		name += "▏"
	}
	rows := [][2]string{
		{"Name", name},
		{"Definition", file(nw.def, "Enter to choose a .xdf")},
		{"Stock ROM", file(nw.stock, "Enter to choose the stock .bin")},
		{"ROM to tune", file(nw.rom, "the stock ROM · Enter to choose another")},
		{"Logs", logs},
	}
	y := in.y
	putStr(screen, in.x, y, in.w, "tun3s copies these files into the workspace; it never changes them.", fgbg(colDim, colPopupBG), tview.AlignLeft)
	y += 2
	for i, row := range rows {
		bg := colPopupBG
		if i == nw.field {
			bg = colSelectBG
		}
		putStr(screen, in.x, y, in.w, "", fgbg(colText, bg), tview.AlignLeft)
		putStr(screen, in.x+1, y, 13, row[0], fgbg(colInfo, bg), tview.AlignLeft)
		col := colText
		if row[1] == "" || strings.HasPrefix(row[1], "Enter") || strings.HasPrefix(row[1], "none") || strings.HasPrefix(row[1], "the stock") {
			col = colDim
		}
		putStr(screen, in.x+15, y, in.w-16, row[1], fgbg(col, bg), tview.AlignLeft)
		y++
	}
	y++
	bg := colPopupBG
	if nw.field == nwCreate {
		bg = colSelectBG
	}
	putStr(screen, in.x, y, 18, " Create workspace ", fgbg(colAccent, bg).Bold(true), tview.AlignLeft)
	y += 2
	if nw.err != "" {
		for _, l := range wrap(nw.err, in.w) {
			if y >= in.y+in.h {
				break
			}
			putStr(screen, in.x, y, in.w, l, fgbg(colError, colPopupBG), tview.AlignLeft)
			y++
		}
		return
	}
	if dir := s.host().Env; dir != nil && dir.Registry != nil && nw.name != "" {
		putStr(screen, in.x, y, in.w, fmt.Sprintf("Saved in %s", shortDir(filepath.Join(dir.Registry.Root(), nw.name), home)), fgbg(colDim, colPopupBG), tview.AlignLeft)
	}
}
