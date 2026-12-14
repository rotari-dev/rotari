package queueops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// TestAddRegistersTheBaseDirOnlyWhenApplied adds a job to a new project as a
// dry run and then for real; only the applied add registers its basedir.
func TestAddRegistersTheBaseDirOnlyWhenApplied(t *testing.T) {
	baseDir := t.TempDir()
	var registered []string
	editor := testEditor()
	editor.RegisterBaseDir = func(baseDir string) error {
		registered = append(registered, baseDir)
		return nil
	}

	add := func(guard project.Guard) {
		t.Helper()
		editor.Guard = guard
		if _, err := editor.Add(baseDir, "fresh", []model.QueuedCommand{{Command: []string{"true"}}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	add(project.Guard{DryRun: true})
	if len(registered) != 0 {
		t.Fatalf("a dry run registered %q", registered)
	}
	add(project.Guard{})
	if len(registered) != 1 || registered[0] != baseDir {
		t.Fatalf("registered %q, want %q", registered, baseDir)
	}
}

func TestAddWarnsAboutRecentDeclaredOutputsInOtherProjects(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "earlier")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(paths.QueueFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{
		ID: "earlier-job", Name: "earlier", Command: []string{"write"},
		WorkingDirectory: "/work", RequireWritten: []string{"results/result.csv"},
	}}}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, state.DefaultMeta()); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	editor := testEditor()
	editor.Warn = func(warning string) { warnings = append(warnings, warning) }
	_, err = editor.Add(baseDir, "later", []model.QueuedCommand{{
		Name: "later", Command: []string{"write"},
		WorkingDirectory: "/work", ExpectWritten: []string{"results/result.csv"},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "earlier") {
		t.Fatalf("warnings = %q, want other-project output collision", warnings)
	}
}

func TestAddWarnsWhenDeclaredOutputsCanOverlap(t *testing.T) {
	baseDir := t.TempDir()
	var warnings []string
	editor := testEditor()
	editor.Warn = func(warning string) { warnings = append(warnings, warning) }
	_, err := editor.Add(baseDir, "outputs", []model.QueuedCommand{
		{Name: "first", Command: []string{"write-a"}, ExpectWritten: []string{"results/*.csv"}},
		{Name: "second", Command: []string{"write-b"}, RequireWritten: []string{"results/result.csv"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "may name the same output") {
		t.Fatalf("warnings = %q, want one declared-output collision", warnings)
	}
}
