package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

func TestPromptProposals(t *testing.T) {
	w, s, l := trainingWorkspace(t, nil)
	req, err := w.PromptProposals(s, l)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Findings from tun3s's offline checks (2)",
		"### Ignition advance (Ignition timing, °)",
		"Rule: fixing knock may only retard timing (values may only go down).",
		"Limits: at most 2° a step and 6° from stock in all",
		"### Lambda target (Fuelling, λ)",
		"at most 5% of the current value a step",
		"row\\col",
	} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, req.Prompt)
		}
	}
	for _, never := range []string{"Rev limiter", "Speed limiter", ".csv", ".bin", string([]byte{'/'}) + "logs"} {
		if strings.Contains(req.Prompt, never) {
			t.Errorf("prompt has %q", never)
		}
	}
	if req.Schema == "" || !strings.Contains(req.Preview(), "answer format (JSON schema)") || !strings.Contains(req.System, "Never call a change safe") {
		t.Error("schema or system prompt")
	}
}

func TestSaveAIProposals(t *testing.T) {
	w, s, l := trainingWorkspace(t, nil)
	req, err := w.PromptProposals(s, l)
	if err != nil {
		t.Fatal(err)
	}
	// Ignition advance row 7 (4500 rpm), columns 8 and 9 (90, 100 %): stock
	// 34-2.5c+0.5r → 18.5 and 16 there.
	answer := "```json\n" + `{"proposals":[
	 {"parameter":"Ignition advance","cells":[{"row":7,"col":8,"value":17.5},{"row":7,"col":9,"value":15}],"reason":"Knock at 4500 rpm under load: 1° less.","findings":["Knock","Made up"]},
	 {"parameter":"Lambda target","cells":[{"row":8,"col":9,"value":0.6}],"reason":"Far too rich a step.","findings":["Lean at full throttle"]},
	 {"parameter":"Rev limiter","cells":[{"row":1,"col":1,"value":7000}],"reason":"More revs.","findings":[]},
	 {"parameter":"Boost target","cells":[{"row":1,"col":1,"value":1200}],"reason":"Not offered.","findings":[]},
	 {"parameter":"Ignition advance","cells":[{"row":40,"col":1,"value":10}],"reason":"Off the table.","findings":[]}
	],"notes":"Check the fuel pump."}` + "\n```"
	set, err := w.SaveAIProposals(s, l, req, app.AIAnswer{Text: answer, Model: "fake-model"})
	if err != nil {
		t.Fatal(err)
	}
	if set.Source != app.SourceAI || set.SourceText() != "AI (fake-model)" || set.Notes != "Check the fuel pump." || set.Prompt != req.Prompt || set.Answer != answer {
		t.Errorf("set: %+v", set)
	}
	if len(set.Proposals) != 1 {
		t.Fatalf("proposals: %+v\ndropped: %+v", set.Proposals, set.Dropped)
	}
	p := set.Proposals[0]
	if p.Param != "Ignition advance" || len(p.Cells) != 2 || p.Cells[0].Row != 6 || p.Cells[0].Col != 7 || p.Cells[0].New != 17.5 || len(p.Findings) != 1 || p.Findings[0] != "Knock" {
		t.Errorf("kept: %+v", p)
	}
	whys := map[string]string{}
	for _, d := range set.Dropped {
		whys[d.Param] += d.Why + " | "
	}
	for param, want := range map[string]string{
		"Lambda target":    "a step",
		"Rev limiter":      "may never touch limiters",
		"Boost target":     "wasn't one of the parameters offered",
		"Ignition advance": "outside the table",
	} {
		if !strings.Contains(whys[param], want) {
			t.Errorf("%s dropped for %q, want %q", param, whys[param], want)
		}
	}
	// Accepting it applies the AI's values, marked as AI-proposed.
	if _, err := w.Accept(s, set, "p1", nil, nil); err != nil {
		t.Fatal(err)
	}
	marks, _ := w.Provenance(s, nil)
	for _, m := range marks {
		for _, mk := range m {
			if mk.Source != "AI (fake-model)" {
				t.Errorf("mark %+v", mk)
			}
		}
	}

	// Answers not in the format asked save nothing.
	for _, bad := range []string{"Retard the timing by 2°.", `{"proposals":[],"notes":"","extra":1}`, `{"proposals":[],"notes":""} more`} {
		if _, err := w.SaveAIProposals(s, l, req, app.AIAnswer{Text: bad, Model: "m"}); !errors.Is(err, app.ErrBadAnswer) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	sets, _ := w.ProposalSets()
	if len(sets) != 1 {
		t.Errorf("%d sets saved", len(sets))
	}
}
