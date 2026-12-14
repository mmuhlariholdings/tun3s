package workbench

import (
	"context"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
)

// Run starts the workbench on the demo data and blocks until the user quits or ctx is cancelled.
func Run(ctx context.Context, st Settings) error { return run(ctx, NewShell(Sample()), st) }

// RunLog opens an imported log in the log viewer.
func RunLog(ctx context.Context, f *datalog.Frame, st Settings) error {
	s := NewShell(LogDataset(f))
	s.open(s.ds.Params[0])
	return run(ctx, s, st)
}

func run(ctx context.Context, s *Shell, st Settings) error {
	app := newApp(s, st)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			app.Stop()
		case <-done:
		}
	}()
	return app.Run()
}

// newApp builds the tview application that drives s: every key and mouse
// event goes to the shell.
func newApp(s *Shell, st Settings) *tview.Application {
	s.Configure(st)
	app := tview.NewApplication()
	s.Quit = app.Stop
	s.post = func(f func()) { app.QueueUpdateDraw(f) }
	app.SetRoot(s.Root(), true)
	app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		s.HandleKey(ev)
		return nil
	})
	app.EnableMouse(true)
	app.SetMouseCapture(func(ev *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
		if ev == nil {
			return nil, action
		}
		x, y := ev.Position()
		switch action {
		case tview.MouseLeftDown:
			// A press is the click: tview turns a press and release into a
			// click only when nothing moved in between, and a second click
			// within half a second into a double click.
			s.HandleMouse(tview.MouseLeftClick, x, y)
		case tview.MouseScrollUp, tview.MouseScrollDown:
			s.HandleMouse(action, x, y)
		}
		// Hand the event back: tview passes the same event to each action
		// of one mouse report (move, then press, then release), and a nil
		// here would hide it from the rest. The root is a plain box, so
		// tview does nothing more with it than focus it.
		return ev, action
	})
	return app
}

// RunSession opens the workbench on a session's definition and ROM, to edit
// it. save writes the working ROM; nil makes saving report an error.
func RunSession(ctx context.Context, s *app.Session, save app.Saver, st Settings) error {
	return run(ctx, NewSessionShell(s, save), st)
}

// RunWorkspace opens the workbench on a workspace's session: saving makes
// a revision, and the revisions and export views are available.
func RunWorkspace(ctx context.Context, w *app.Workspace, s *app.Session, save app.Saver, st Settings) error {
	return run(ctx, NewWorkspaceShell(w, s, save), st)
}
