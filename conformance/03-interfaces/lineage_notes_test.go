package interfaces

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestLineageNotesFollowSummary(t *testing.T) {
	covers(t, "CLI-4", "RUN-16")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	lines := make([]string, 100)
	for index := range lines {
		lines[index] = fmt.Sprintf("lineage-note-%03d", index+1)
	}
	e.MustRotari("notes", "add", "--page", run.RunID, strings.Join(lines, "\n"))
	e.MustRotari("notes", "add", "--page", run.BadAttempt, "attempt note")
	output := e.MustRotari("lineage", run.RunID).Stdout
	first40 := strings.Split(output, "\n")
	if len(first40) < 40 {
		t.Fatalf("lineage output has %d lines, want at least 40:\n%s", len(first40), output)
	}
	header := strings.Join(first40[:40], "\n")
	for _, want := range []string{"Summary:", "Failures by cause:", "error"} {
		if !strings.Contains(header, want) {
			t.Errorf("first 40 lines do not contain %q:\n%s", want, header)
		}
	}
	firstNote := strings.Index(output, lines[0])
	if firstNote < 0 || strings.Index(output, "Summary:") > firstNote ||
		strings.Index(output, "Failures by cause:") > firstNote {
		t.Fatalf("lineage summary or causes did not precede the note:\n%s", output)
	}
	for _, marker := range []string{lines[0], lines[len(lines)-1]} {
		if got := strings.Count(output, marker); got != 1 {
			t.Errorf("note marker %q occurs %d times, want once", marker, got)
		}
	}
	if !strings.Contains(output, "attempt note") {
		t.Fatalf("lineage omitted the attempt note:\n%s", output)
	}
	comparison := e.MustRotari("lineage", run.RunID, run.RunID).Stdout
	summary := strings.Index(comparison, "Summary:")
	fromNote := strings.Index(comparison, "Note (from):")
	toNote := strings.Index(comparison, "Note (to):")
	if summary < 0 || fromNote <= summary || toNote <= fromNote ||
		!strings.Contains(comparison, "attempt note") ||
		strings.Count(comparison, "attempt note") != 2 {
		t.Fatalf("same-run comparison omitted or misplaced notes with no changed jobs:\n%s", comparison)
	}
}
