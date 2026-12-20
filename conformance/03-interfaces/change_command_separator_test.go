package interfaces

import (
	"bytes"
	"os"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestChangeRejectsSplitWordsAsACommandAlongsideEdits(t *testing.T) {
	covers(t, "CLI-54")
	e := support.NewEnv(t)
	project := "command-separator"
	job := support.AddedJobID(t, e.MustRotari(
		"add", "-p", project, "--job-name", "train", "--executor", "slurm",
		"--executor-option=--mem=32G", "--", "true",
	))
	paths, err := state.ResolveProjectPaths(e.Base, project)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}

	result := e.Rotari(
		"change", "-p", project, "--job-id", job,
		"--set-executor-option=--mem=64G", "64G", "--dry-run",
	)
	after, err := os.ReadFile(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if result.Code == 0 {
		t.Fatalf("ambiguous change succeeded; stdout=%s stderr=%s", result.Stdout, result.Stderr)
	}
	if !bytes.Equal(after, before) {
		t.Fatalf("ambiguous change modified the queue:\nbefore %s\nafter  %s", before, after)
	}

	explicit := e.MustRotari(
		"change", "-p", project, "--job-id", job,
		"--set-executor-option=--mem=64G", "--", "echo", "--dry-run",
	)
	if explicit.Code != 0 {
		t.Fatalf("explicit command separator change failed: %s", explicit)
	}
	updated, err := state.ReadQueueFile(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Commands) != 1 || len(updated.Commands[0].Command) != 2 ||
		updated.Commands[0].Command[0] != "echo" || updated.Commands[0].Command[1] != "--dry-run" ||
		len(updated.Commands[0].ExecutorOptions) != 1 || updated.Commands[0].ExecutorOptions[0] != "--mem=64G" {
		t.Fatalf("explicitly separated change = %+v, want the option edit and literal command arguments", updated.Commands)
	}

	e.MustRotari("change", "-p", project, "--job-id", job, "printf", "command-only")
	updated, err = state.ReadQueueFile(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Commands) != 1 || len(updated.Commands[0].Command) != 2 ||
		updated.Commands[0].Command[0] != "printf" || updated.Commands[0].Command[1] != "command-only" {
		t.Fatalf("command-only change without -- = %+v, want the replacement to remain compatible", updated.Commands)
	}
}
