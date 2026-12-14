package workbench

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// TestMouseThroughTview clicks through a real tview application on a
// simulated screen: a press on a menu title opens the menu, as in a
// terminal. Calling HandleMouse directly skips tview's own click rules.
func TestMouseThroughTview(t *testing.T) {
	s := NewShell(Sample())
	app := newApp(s, Settings{})
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(120, 40)
	app.SetScreen(screen)
	done := make(chan error, 1)
	go func() { done <- app.Run() }()
	defer func() {
		app.Stop()
		<-done
	}()

	// The titles' places are known once the first frame is drawn.
	x := -1
	for wait := time.Now().Add(2 * time.Second); x < 0 && time.Now().Before(wait); time.Sleep(10 * time.Millisecond) {
		got := make(chan int, 1)
		app.QueueUpdate(func() {
			at := -1
			for i := range 120 {
				if s.menuTitleAt(i, 0) == 1 { // Edit
					at = i
					break
				}
			}
			got <- at
		})
		x = <-got
	}
	if x < 0 {
		t.Fatal("no Edit title on the top row")
	}
	state := func() (inputMode, int) {
		got := make(chan [2]int, 1)
		app.QueueUpdate(func() {
			menu := -1
			if s.mb != nil {
				menu = s.mb.menu
			}
			got <- [2]int{int(s.input), menu}
		})
		r := <-got
		return inputMode(r[0]), r[1]
	}
	click := func(x, y int) {
		screen.InjectMouse(x, y, tcell.ButtonPrimary, tcell.ModNone)
		screen.InjectMouse(x, y, tcell.ButtonNone, tcell.ModNone)
	}
	click(x, 0)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if in, menu := state(); in == inputMenu && menu == 1 {
			break
		}
		if time.Now().After(deadline) {
			in, menu := state()
			t.Fatalf("a click on Edit should open it: input %v, menu %d", in, menu)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// A second click straight away (a "double click" to tview) still counts.
	click(x, 0)
	deadline = time.Now().Add(2 * time.Second)
	for {
		if in, _ := state(); in == inputNone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a second click on the open menu's title should close it")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
