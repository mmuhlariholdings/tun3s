package workbench

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestProgrammesTab(t *testing.T) {
	hs, ws := trainingHarness(t, 120, 40)
	hs.press("<Space>ap")
	hs.wantTab("Programmes")
	hs.wantScreen("Tuning programmes", "Fix log issues", "Less wheelspin", "Throttle response", "unanswered questions halve the limits", "tun3s doesn't check whether a tune is safe")

	// Throttle response needs a feel.
	hs.press("jj<Enter>")
	hs.wantToast("sharper or softer")

	// Less wheelspin on a log without a speed channel: a clear message.
	hs.press("k<Enter>")
	hs.wantToast("half the limits")
	hs.wantScreen("Less wheelspin · running · step 1 next", "Not declared: fuel, hardware, condition, use")
	hs.press("n")
	hs.wantToast("no speed channel")
	hs.wantScreen("refused")
	hs.press("N")
	hs.wantToast("no speed channel") // tun3s's own step: no model asked
	hs.press("X")
	hs.wantToast("Stopped Less wheelspin")
	hs.wantScreen("Last run: Less wheelspin, stopped after 2 steps")

	// Fix log issues, with the fuel declared: a step with proposals.
	hs.press("gjjj<Enter>98 RON<Enter>")
	hs.wantScreen("98 RON")
	hs.press("kkkk<Enter>")
	run, err := ws.ActiveRun()
	if err != nil || run.Programme != "fix" || run.Declared.Fuel != "98 RON" {
		t.Fatalf("run %+v %v", run, err)
	}
	hs.press("n")
	hs.wantToast("r reviews 2 proposals")
	hs.press("r")
	hs.wantTab("Proposals")
	hs.wantScreen("programme (step)", "Ignition advance")
	if strings.Contains(strings.ToLower(hs.screen()), "safe to") {
		t.Error("a proposal is never called safe")
	}
}

func TestGoldenProgrammes(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, v := range []struct{ name, keys string }{
			{"programmes", "<Space>ap"},
			{"programmes-running", "<Space>ap<Enter>n"},
		} {
			name := fmt.Sprintf("%s-%dx%d", v.name, size[0], size[1])
			t.Run(name, func(t *testing.T) {
				resetTheme(t)
				hs, _ := trainingHarness(t, size[0], size[1])
				got := hs.press(v.keys).screen()
				got = revTime.ReplaceAllString(revHash.ReplaceAllString(got, "#######"), "YYYY-MM-DD hh:mm")
				golden(t, filepath.Join("..", "..", "..", "testdata", "golden", "workbench", name+".txt"), got)
			})
		}
	}
}
