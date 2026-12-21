package runview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/runlineage"
)

func TestInterruptedRunsNotice(t *testing.T) {
	recovery := func(run InterruptedRun) string { return "continue " + run.RunID }
	if notice := InterruptedRunsNotice(nil, recovery); notice != "" {
		t.Fatalf("notice without runs = %q", notice)
	}
	one := []InterruptedRun{{Project: "cap-e714", RunID: "R1", Counts: runlineage.Counts{Jobs: 13, Succeeded: 11, Failed: 1, Unfinished: 1}}}
	want := "1 run in this state directory was interrupted and waits to be continued or released: project cap-e714 run R1 (1 of 13 jobs unfinished, 1 failed); preview a new coordinator with: continue R1"
	if notice := InterruptedRunsNotice(one, recovery); notice != want {
		t.Fatalf("notice =\n%q\nwant\n%q", notice, want)
	}
	var many []InterruptedRun
	for index := range 7 {
		many = append(many, InterruptedRun{Project: fmt.Sprintf("p%d", index), RunID: fmt.Sprintf("R%d", index)})
	}
	many[1].Project = "two words\n"
	notice := InterruptedRunsNotice(many, recovery)
	for _, text := range []string{"7 runs in this state directory were interrupted", `project "two words\n" run R1 (no jobs recorded)`, "project p4 run R4", "and 2 more (rotari runs --interrupted lists them)", "for the oldest with: continue R0"} {
		if !strings.Contains(notice, text) {
			t.Errorf("notice lacks %q:\n%s", text, notice)
		}
	}
	if strings.Contains(notice, "run R5") || strings.Contains(notice, "\n") {
		t.Errorf("notice lists past its limit or spans lines:\n%s", notice)
	}
}
