package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestWriteRunSummaryKeepsLongNotesAfterSummary(t *testing.T) {
	lines := make([]string, 100)
	for index := range lines {
		lines[index] = fmt.Sprintf("lineage-note-%03d", index+1)
	}
	noteText := strings.Join(lines, "\n")
	summary := runlineage.RunSummary{
		Run: runlineage.RunInfo{
			ID: "run-1",
			Notes: []model.Note{{
				CreatedAt: "2026-01-01T00:00:00Z", Text: noteText,
			}},
		},
		Counts:    runlineage.Counts{Jobs: 1, Failed: 1},
		Diagnoses: []runlineage.DiagnosisCount{{Name: "OOM", Count: 1}},
	}
	var output bytes.Buffer
	writeRunSummary(&output, state.ProjectPaths{ProjectName: "demo"}, summary, "")
	text := output.String()
	linesOut := strings.Split(text, "\n")
	if len(linesOut) < 40 {
		t.Fatalf("lineage output has %d lines, want at least 40", len(linesOut))
	}
	first40 := strings.Join(linesOut[:40], "\n")
	for _, want := range []string{"Summary:", "OOM"} {
		if !strings.Contains(first40, want) {
			t.Errorf("first 40 lines do not contain %q:\n%s", want, first40)
		}
	}

	firstNote := strings.Index(text, lines[0])
	if firstNote < 0 || strings.Index(text, "Summary:") > firstNote || strings.Index(text, "OOM") > firstNote {
		t.Fatalf("summary or diagnosis did not precede the note:\n%s", text)
	}
	for _, marker := range []string{lines[0], lines[len(lines)-1]} {
		if got := strings.Count(text, marker); got != 1 {
			t.Errorf("note marker %q occurs %d times, want once", marker, got)
		}
	}
}

func TestWriteRunDiffKeepsNotesAfterSummary(t *testing.T) {
	result := runlineage.Result{
		From: runlineage.RunInfo{
			ID: "from",
			Notes: []model.Note{{
				CreatedAt: "2026-01-01T00:00:00Z", Text: "from note",
			}},
		},
		To: runlineage.RunInfo{
			ID: "to",
			Notes: []model.Note{{
				CreatedAt: "2026-01-02T00:00:00Z", Text: "to note",
			}},
		},
		Jobs: []runlineage.JobDiff{{
			Name: "train", FromID: "train-from", ToID: "train-to",
			FromStatus: "failed", ToStatus: "success",
			Transition: runlineage.TransitionFixed,
		}},
	}
	var output bytes.Buffer
	writeRunDiff(&output, state.ProjectPaths{ProjectName: "demo"}, result, true)
	text := output.String()
	summary := strings.Index(text, "Summary:")
	fromNote := strings.Index(text, "Note (from):")
	toNote := strings.Index(text, "Note (to):")
	if summary < 0 || fromNote <= summary || toNote <= fromNote {
		t.Fatalf("comparison notes did not follow summary in side order:\n%s", text)
	}
	if !strings.Contains(text, "from note") || !strings.Contains(text, "to note") {
		t.Fatalf("comparison omitted a side's note:\n%s", text)
	}
}
