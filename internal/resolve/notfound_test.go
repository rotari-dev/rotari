package resolve

import (
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// notFoundFixture makes project demo with three finished runs: the oldest
// holds job old-agg named agg, and the two newer ones are both named again.
func notFoundFixture(t *testing.T) (string, state.ProjectPaths) {
	t.Helper()
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	runs := []struct {
		id, name string
		commands []model.QueuedCommand
	}{
		{"20261201-000000-00000001", "first", []model.QueuedCommand{{ID: "old-agg", Name: "agg", Command: []string{"true"}}}},
		{"20261202-000000-00000002", "again", []model.QueuedCommand{{ID: "mid", Name: "mid", Command: []string{"true"}}}},
		{"20261203-000000-00000003", "again", []model.QueuedCommand{{ID: "new", Name: "new", Command: []string{"true"}}}},
	}
	for _, run := range runs {
		runDir := filepath.Join(paths.RunsDir, run.id)
		if err := state.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: run.commands}); err != nil {
			t.Fatal(err)
		}
		if err := state.WriteJSON(filepath.Join(runDir, "context.json"), model.RunContext{}); err != nil {
			t.Fatal(err)
		}
		if err := state.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: run.id, RunName: run.name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "finished", LastRunID: runs[2].id}); err != nil {
		t.Fatal(err)
	}
	return baseDir, paths
}

func TestRunIDNotFoundNamesRunsOfThatName(t *testing.T) {
	_, paths := notFoundFixture(t)
	for requested, want := range map[string]string{
		"nope":  `run "nope" not found in project "demo"`,
		"first": `run "first" not found in project "demo"; "first" is the name of run 20261201-000000-00000001: use --run-id 20261201-000000-00000001 (MCP run_id)`,
		"again": `run "again" not found in project "demo"; "again" is the name of runs 20261203-000000-00000003, 20261202-000000-00000002 (newest first): pass one to --run-id (MCP run_id)`,
		"a/b":   `run "a/b" not found in project "demo"`,
	} {
		if _, err := RunID(paths, requested); err == nil || err.Error() != want {
			t.Errorf("RunID(%q) error = %v, want %q", requested, err, want)
		}
	}
}

func TestJobIDNotFoundNamesNamesAndOlderRuns(t *testing.T) {
	baseDir, paths := notFoundFixture(t)
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "q1", Name: "queued", Command: []string{"true"}}}}); err != nil {
		t.Fatal(err)
	}
	scope := Scope{BaseDir: baseDir, Pinned: true}
	for jobID, want := range map[string]string{
		"nope":    `job ID "nope" not found in queues or latest runs`,
		"queued":  `job ID "queued" not found in queues or latest runs; "queued" is a job name, and --job-id takes only job IDs: select it with --job-name (MCP job_name)`,
		"old-agg": `job ID "old-agg" not found in queues or latest runs; job "old-agg" is in run 20261201-000000-00000001: use --run-id 20261201-000000-00000001 (MCP run_id)`,
		"agg":     `job ID "agg" not found in queues or latest runs; "agg" is a job name, and --job-id takes only job IDs: a job of that name is in run 20261201-000000-00000001: use --run-id 20261201-000000-00000001 with --job-name (MCP run_id and job_name)`,
	} {
		if _, err := QueuedOrLatestJobIDs(scope, "demo", []string{jobID}); err == nil || err.Error() != want {
			t.Errorf("QueuedOrLatestJobIDs(%q) error = %v,\nwant %q", jobID, err, want)
		}
	}
	if _, err := LatestJobIDs(scope, "demo", []string{"old-agg"}); err == nil || err.Error() != `job ID "old-agg" not found in latest runs; job "old-agg" is in run 20261201-000000-00000001: use --run-id 20261201-000000-00000001 (MCP run_id)` {
		t.Errorf("LatestJobIDs(old-agg) error = %v", err)
	}
}
