package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
)

func TestProgrammeCommands(t *testing.T) {
	opts := wsOpts(t, WithLogLoader(logcsv.Load))
	trainingWS(t, opts)
	expect := func(args []string, wantCode int, wants ...string) string {
		t.Helper()
		code, out, errOut := runWith(t, opts, args...)
		if code != wantCode {
			t.Fatalf("%v: code %d\n%s%s", args, code, out, errOut)
		}
		for _, w := range wants {
			if !strings.Contains(out+errOut, w) {
				t.Errorf("%v lacks %q:\n%s%s", args, w, out, errOut)
			}
		}
		// Only the statement that tun3s doesn't judge safety may say "safe".
		rest := strings.ReplaceAll(out, app.SafetyStatement, "")
		rest = strings.ReplaceAll(rest, app.ProposalNote, "")
		for _, d := range []string{"doesn't judge whether a tune is safe", "Never call a change safe"} {
			rest = strings.ReplaceAll(rest, d, "")
		}
		if strings.Contains(strings.ToLower(rest), "safe") {
			t.Errorf("%v calls something safe:\n%s", args, out)
		}
		return out
	}
	expect([]string{"programme", "list"}, 0, "fix  Fix log issues", "wheelspin  Less wheelspin", "throttle  Throttle response", app.SafetyStatement)
	expect([]string{"programme", "status"}, 0, "No programme is running", app.SafetyStatement)
	expect([]string{"programme", "start", "nitrous"}, 1, "no such programme", "fix, wheelspin, throttle")
	expect([]string{"programme", "start", "throttle"}, 1, "sharper or softer")

	// A log without the channels the programme needs stops it with a
	// clear message, and changes nothing.
	expect([]string{"programme", "start", "wheelspin"}, 0, "Started Less wheelspin", "Not declared: fuel, hardware, condition, use", app.SafetyStatement)
	expect([]string{"programme", "start", "fix"}, 1, "already running")
	expect([]string{"programme", "step"}, 0, "step 1 (refused)", "The log has no speed channel", app.SafetyStatement)
	expect([]string{"programme", "step", "--prompt"}, 0, "This step is tun3s's own", "refused")
	expect([]string{"programme", "status"}, 0, "Less wheelspin", "running", "torque", "pedal", "halved")
	expect([]string{"programme", "stop", "--why", "no speed sensor"}, 0, "Stopped Less wheelspin after 2 steps: no speed sensor")

	// Fix log issues proposes conservative fixes from the training log.
	expect([]string{"programme", "start", "fix", "--fuel", "98 RON", "--hardware", "stock", "--condition", "good", "--use", "road"}, 0, "Started Fix log issues")
	expect([]string{"programme", "step"}, 0, "step 1 (step)", "Ignition advance", "lower only", "tun3s accept", app.SafetyStatement)
	expect([]string{"programme", "step", "--prompt"}, 0, "Programme: Fix log issues", "Declared about the car: fuel: 98 RON")
	expect([]string{"accept", "last", "p1"}, 0, "saved as")
	expect([]string{"programme", "status", "last"}, 0, "Fix log issues", "Proposals: ", "ignition")
	expect([]string{"programme", "stop"}, 0, "stopped by you")
	expect([]string{"programme", "stop"}, 1, "no programme is running")
}

func TestGuardrailsCommands(t *testing.T) {
	opts := wsOpts(t)
	expect := func(args []string, stdin string, wantCode int, wants ...string) {
		t.Helper()
		o := slices.Clone(opts)
		if stdin != "" {
			o = append(o, func(c *config) { c.stdin = strings.NewReader(stdin) })
		}
		code, out, errOut := runWith(t, o, args...)
		if code != wantCode {
			t.Fatalf("%v: code %d\n%s%s", args, code, out, errOut)
		}
		for _, w := range wants {
			if !strings.Contains(out+errOut, w) {
				t.Errorf("%v lacks %q:\n%s%s", args, w, out, errOut)
			}
		}
	}
	expect([]string{"guardrails"}, "", 0, "ignition", "at most 2° a step and 6° from stock in all", "4° a step and 10° from stock in all", "Never touched", app.SafetyStatement)
	expect([]string{"guardrails", "expert", "knock"}, "", 1, "use ignition, fuel")
	expect([]string{"guardrails", "expert", "ignition"}, "", 1, "give --step and --cap")
	expect([]string{"guardrails", "expert", "ignition", "--step", "5", "--cap", "8"}, "", 1, "hard ceiling")
	expect([]string{"guardrails", "expert", "ignition", "--step", "3", "--cap", "8"}, "yes\n", 1, "widen ignition timing to 3 a step and 8 in all")
	expect([]string{"guardrails", "expert", "ignition", "--step", "3", "--cap", "8"}, "widen ignition timing to 3 a step and 8 in all\n", 0, "Saved: ignition now 3° a step and 8° from stock in all")
	expect([]string{"guardrails", "expert", "fuel", "--step", "7", "--cap", "20"}, "widen fuelling to 7% a step and 20% in all\n", 0, "Saved: fuel now 7% of the current value a step")
	expect([]string{"guardrails"}, "", 0, "at most 3° a step and 8° from stock in all", "at most 7% of the current value a step")
	expect([]string{"guardrails", "expert", "ignition", "--clear"}, "", 0, "back to the defaults")
	expect([]string{"guardrails"}, "", 0, "at most 2° a step and 6° from stock in all")
}
