package workbench

import (
	"context"
	"path/filepath"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// launchItem is one choice on the launcher: start something, or reopen a
// recent session.
type launchItem struct {
	icon, label, detail string
	run                 func()
}

// NewLauncherShell builds the workbench with nothing open yet: tun3s with
// no workspace. Its start screen offers a new workspace, the file picker,
// the demo and recent sessions.
func NewLauncherShell() *Shell {
	s := NewShell(&Dataset{Launcher: true})
	s.showNav, s.showInspector, s.focus = false, false, focusMain
	s.welcome.launch = []launchItem{}
	return s
}

// RunLauncher starts the workbench on the launcher.
func RunLauncher(ctx context.Context, st Settings) error {
	return run(ctx, NewLauncherShell(), st)
}

// RunNewWorkspace starts the workbench on the launcher with the
// new-workspace form open: tun3s init with no NAME. Esc leaves the form for
// the launcher.
func RunNewWorkspace(ctx context.Context, st Settings) error {
	s := NewLauncherShell()
	s.Configure(st)
	s.newWorkspace()
	return run(ctx, s, st)
}

// buildLauncher fills the launcher's list. It runs once the settings, and so
// the host, are known.
func (s *Shell) buildLauncher() {
	items := []launchItem{
		{icon: "+", label: "New workspace", detail: "name it, choose the definition and ROMs", run: s.newWorkspace},
		{icon: "▤", label: "Open files", detail: "Ctrl+O · a ROM and definition, or a log", run: s.openFiles},
		{icon: "◇", label: "Try the demo", detail: "synthetic data: nothing is written", run: func() {
			s.replaceWith(NewShell(Sample()))
			s.toastInfo("The demo: synthetic data, nothing is written. Ctrl+O opens your own files.")
		}},
	}
	h := s.host()
	if h.Training != nil {
		items = append(items, launchItem{icon: "◎", label: "Missions", detail: "learn on the training car: nothing real is at risk", run: s.openMissions})
	}
	if h.Recent != nil {
		if list, err := h.Recent(); err == nil {
			for _, r := range list {
				items = append(items, launchItem{icon: "★", label: r.Label(), detail: recentDetail(r), run: func() { s.reopenRecent(r) }})
			}
		}
	}
	s.welcome.launch = items
	s.welcome.sel = clamp(s.welcome.sel, 0, len(items)-1)
}

func recentDetail(r app.RecentSession) string {
	if r.Workspace != "" {
		return "workspace"
	}
	if r.ROM == "" {
		return filepath.Dir(r.Def)
	}
	return filepath.Dir(r.ROM)
}

// reopenRecent opens a recent session again.
func (s *Shell) reopenRecent(r app.RecentSession) {
	h := s.host()
	if r.Workspace == "" {
		s.openPaths(sessionPaths{def: r.Def, rom: r.ROM, stock: r.Stock})
		return
	}
	if h.Env == nil {
		s.toastWarn("Workspaces aren't available here.")
		return
	}
	w, err := app.OpenWorkspace(*h.Env, r.Workspace)
	if err != nil {
		s.toastWarn("Can't open " + r.Workspace + ": " + err.Error() + ".")
		return
	}
	s.reloadWorkspace(w, "Opened the workspace "+w.Config.Name+".")
	if h.AddRecent != nil {
		_ = h.AddRecent(r)
	}
}

func (w *welcome) drawLauncher(screen tcell.Screen, r rect, focused bool) {
	y := r.y
	putStr(screen, r.x, y, r.w, "tun3s", fg(colText).Bold(true), tview.AlignLeft)
	putStr(screen, r.x, y+1, r.w, "Your tunes, in your terminal. Nothing is open yet.", fg(colDim), tview.AlignLeft)
	y += 3
	labelW := 18
	for _, it := range w.launch {
		labelW = max(labelW, textWidth(it.label)+2)
	}
	labelW = min(labelW, max(18, r.w/2))
	rows := min(len(w.launch), max(0, r.y+r.h-y-1))
	w.page = rows
	if w.sel < w.off {
		w.off = w.sel
	} else if w.sel >= w.off+rows {
		w.off = w.sel - rows + 1
	}
	w.off = clamp(w.off, 0, max(0, len(w.launch)-rows))
	w.rowsRect = rect{r.x, y, r.w, rows}
	for i := w.off; i < w.off+rows; i++ {
		it := w.launch[i]
		bg := colBG
		if i == w.sel {
			bg = colSelectLo
			if focused {
				bg = colSelectBG
			}
		}
		putStr(screen, r.x, y, r.w, "", fgbg(colText, bg), tview.AlignLeft)
		x := text(screen, r.x+1, y, it.icon+" ", fgbg(colAccent, bg))
		putStr(screen, x, y, labelW, it.label, fgbg(colText, bg), tview.AlignLeft)
		putStr(screen, x+labelW, y, max(0, r.x+r.w-x-labelW), it.detail, fgbg(colDim, bg), tview.AlignLeft)
		y++
	}
}
