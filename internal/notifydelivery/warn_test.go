package notifydelivery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/state"
)

// A delivery warning reaches the run's journal, where show, wait, the Web run
// page, and bug-report list a run's warnings, besides notify-command.log.
func TestWarnJournalsTheWarningOfARunWithAJournal(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "20261215-000000-abcdef01")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, state.ProgressFileName), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var also []string
	Warn(runDir, func(format string, args ...any) { also = append(also, format) }, "webhook notification failed: %s", "503")

	warnings, err := state.ReadRunWarnings(runDir, 20)
	if err != nil {
		t.Fatal(err)
	}
	if warnings.Count != 1 || len(warnings.Recent) != 1 || !strings.Contains(warnings.Recent[0], "webhook notification failed: 503") {
		t.Fatalf("journal warnings = %+v, want the delivery warning", warnings)
	}
	log, err := os.ReadFile(filepath.Join(runDir, CommandLogName))
	if err != nil || !strings.Contains(string(log), "webhook notification failed: 503") {
		t.Fatalf("notify-command.log = %q, %v", log, err)
	}
	if len(also) != 1 {
		t.Fatalf("also called %d times (%q), want only the warning itself", len(also), also)
	}
}

// A run without a journal keeps the warning in notify-command.log, without a
// second warning about the journal.
func TestWarnWithoutAJournalKeepsTheCommandLog(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "20261215-000000-abcdef02")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var also []string
	Warn(runDir, func(format string, args ...any) { also = append(also, format) }, "command failed")
	if _, err := os.Stat(filepath.Join(runDir, state.ProgressFileName)); !os.IsNotExist(err) {
		t.Fatalf("journal created: %v", err)
	}
	if len(also) != 1 {
		t.Fatalf("also called %d times (%q), want only the warning itself", len(also), also)
	}
}
