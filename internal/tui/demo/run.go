package demo

import (
	"context"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Run starts the demo TUI and blocks until the user quits or ctx is cancelled.
func Run(ctx context.Context) error {
	app := tview.NewApplication()
	s := NewShell(Sample())
	s.Quit = app.Stop
	app.SetRoot(s.Root(), true)
	app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		s.HandleKey(ev)
		return nil
	})
	app.EnableMouse(true)
	app.SetMouseCapture(func(ev *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
		x, y := ev.Position()
		s.HandleMouse(action, x, y)
		return nil, action
	})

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
