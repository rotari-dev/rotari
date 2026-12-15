package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestAppendRunWarningJournalsOnlyIntoAStartedJournal(t *testing.T) {
	base := t.TempDir()
	paths := ProjectPaths{RunsDir: filepath.Join(base, "runs")}
	runDir := filepath.Join(paths.RunsDir, "r1")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := AppendRunWarning(paths, "r1", "too early"); err == nil {
		t.Fatal("a warning created the journal the supervisor had not started")
	}
	if _, err := os.Stat(filepath.Join(runDir, ProgressFileName)); !os.IsNotExist(err) {
		t.Fatalf("journal exists after a refused warning: %v", err)
	}
	journal, err := NewProgressJournal(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := journal.Append(model.ProgressEvent{Progress: true, Message: "=== Run started ==="}); err != nil {
		t.Fatal(err)
	}
	if err := AppendRunWarning(paths, "../r1", "escape"); err == nil {
		t.Fatal("a run ID with a separator was accepted")
	}
	for _, message := range []string{"first", "webhook said \x1b[31mred\x1b[0m\r\nsecond line", strings.Repeat("x", 5000)} {
		if err := AppendRunWarning(paths, "r1", message); err != nil {
			t.Fatal(err)
		}
	}
	if err := journal.Append(WarningEvent("r1", "last")); err != nil {
		t.Fatal(err)
	}
	warnings, err := ReadRunWarnings(runDir, 3)
	if err != nil {
		t.Fatal(err)
	}
	if warnings.Count != 4 || len(warnings.Recent) != 3 || warnings.Recent[2] != "last" {
		t.Fatalf("warnings = %d, %q; want 4 with the last 3 kept", warnings.Count, warnings.Recent)
	}
	if got := warnings.Recent[0]; got != "webhook said [31mred[0m\nsecond line" {
		t.Fatalf("warning text = %q, want control characters removed", got)
	}
	if got := warnings.Recent[1]; len(got) > runWarningLimit+len("…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("a long warning was not cut: %d bytes", len(got))
	}
	if none, err := ReadRunWarnings(filepath.Join(paths.RunsDir, "r2"), 3); err != nil || none.Count != 0 {
		t.Fatalf("a run without a journal: %+v, %v", none, err)
	}
}
