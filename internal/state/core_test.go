package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestAttemptIDRoundTripAndDirectories(t *testing.T) {
	runID := "20260924-120000-abcdef01"
	attemptID := MakeAttemptID(runID, "job-1", 2)
	payload, err := DecodeAttemptID(attemptID)
	if err != nil || payload.RunID != runID || payload.JobID != "job-1" || payload.Number != 2 {
		t.Fatalf("DecodeAttemptID() = %#v, %v", payload, err)
	}
	runDir := filepath.Join(t.TempDir(), runID)
	job := model.JobSpec{ID: "job-1", AttemptID: attemptID}
	want := filepath.Join(runDir, "job-1", "attempts", attemptID)
	if got, err := AttemptJobDir(runDir, job); err != nil || got != want {
		t.Fatalf("AttemptJobDir() = %q, %v; want %q", got, err, want)
	}
	if _, err := SpecificAttemptJobDir(runDir, "job-1", "../bad"); err == nil {
		t.Fatal("SpecificAttemptJobDir() accepted unsafe attempt ID")
	}
}

func TestValidatedStateFileAllowsJobLogs(t *testing.T) {
	jobDir := t.TempDir()
	for _, name := range []string{"output", StdoutFileName, StderrFileName} {
		got, err := ValidatedStateFile(jobDir, name)
		if err != nil || got != filepath.Join(jobDir, name) {
			t.Errorf("ValidatedStateFile(%q) = %q, %v", name, got, err)
		}
	}
}

func TestValidatedStateFileAllowsCoordinatorOwnership(t *testing.T) {
	runDir := t.TempDir()
	got, err := ValidatedStateFile(runDir, RunCoordinatorOwnershipFileName)
	if err != nil || got != filepath.Join(runDir, RunCoordinatorOwnershipFileName) {
		t.Fatalf("ValidatedStateFile() = %q, %v", got, err)
	}
}

func TestLatestAttemptIDSelectsHighestValidAttempt(t *testing.T) {
	runID := "20260924-120000-abcdef01"
	runDir := filepath.Join(t.TempDir(), runID)
	attemptsDir := filepath.Join(runDir, "job-1", "attempts")
	if err := os.MkdirAll(attemptsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{MakeAttemptID(runID, "job-1", 1), MakeAttemptID(runID, "job-1", 3), "att-other-job-9", "invalid"} {
		if err := os.Mkdir(filepath.Join(attemptsDir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, err := LatestAttemptID(runDir, "job-1")
	if err != nil || got != MakeAttemptID(runID, "job-1", 3) {
		t.Fatalf("LatestAttemptID() = %q, %v", got, err)
	}
}

func TestContextAndFinalizeRun(t *testing.T) {
	store := NewStore(0o700, 0o600)
	runDir := filepath.Join(t.TempDir(), "run-1")
	input := model.RunContext{CWD: "/work", Hostname: "host-1"}
	if err := SaveContext(store, runDir, input); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadContext(store, runDir)
	if err != nil || loaded.CWD != input.CWD || loaded.Hostname != input.Hostname {
		t.Fatalf("LoadContext() = %#v, %v", loaded, err)
	}
	meta, err := FinalizeRun(model.Meta{}, "run-1", 3, time.Date(2026, 9, 24, 1, 2, 3, 0, time.FixedZone("JST", 9*60*60)))
	if err != nil || meta.Phase != "finished" || meta.LastRunID != "run-1" || meta.LastRunExitCode != 3 || meta.UpdatedAt != "2026-09-23T16:02:03Z" {
		t.Fatalf("FinalizeRun() = %#v, %v", meta, err)
	}
	if _, err := FinalizeRun(model.Meta{}, "", 0, time.Time{}); err == nil {
		t.Fatal("FinalizeRun() accepted empty run ID")
	}
}

func TestFinalizeConcurrentRunKeepsItsSiblingAndStartOrder(t *testing.T) {
	before := model.Meta{
		Phase: model.ConcurrentProjectPhase, LastRunID: "newer",
		Runs: map[string]model.RunLifecycle{
			"older": {Phase: "running"},
			"newer": {Phase: "cancelling"},
		},
	}
	after, err := FinalizeRun(before, "older", 7, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if after.Phase != model.ConcurrentProjectPhase || after.LastRunID != "newer" || after.LastRunExitCode != 0 ||
		after.Runs["older"].Phase != "finished" || after.Runs["newer"].Phase != "cancelling" {
		t.Fatalf("finalization changed a sibling or the latest start: %#v", after)
	}
	if before.Runs["older"].Phase != "running" {
		t.Fatal("finalization mutated the original metadata snapshot")
	}
	if _, err := FinalizeRun(before, "missing", 0, time.Now()); err == nil {
		t.Fatal("finalization accepted a run with no lifecycle record")
	}
}

func TestRunLockPathSeparatesOwnersAndRejectsSeparators(t *testing.T) {
	paths, err := ResolveProjectPaths(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(paths.MetaFile, model.Meta{Phase: model.ConcurrentProjectPhase}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"run-1", "run-2"} {
		path, err := RunLockPath(paths, id)
		if err != nil || path != filepath.Join(paths.ProjectDir, "run-locks", id) {
			t.Fatalf("RunLockPath(%q) = %q, %v", id, path, err)
		}
	}
	for _, id := range []string{"", "..", "a/b", `a\b`} {
		if _, err := RunLockPath(paths, id); err == nil {
			t.Fatalf("RunLockPath accepted %q", id)
		}
	}
	if err := WriteJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: "legacy"}); err != nil {
		t.Fatal(err)
	}
	if path, err := RunLockPath(paths, "legacy"); err != nil || path != paths.LockFile {
		t.Fatalf("legacy lock path = %q, %v", path, err)
	}
}

func TestResolveProjectNamePrecedence(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(ProjectNameEnv, "from-env")
	if got, err := ResolveProjectName(baseDir, "from-cli"); err != nil || got != "from-cli" {
		t.Fatalf("CLI project name = %q, %v", got, err)
	}
	if got, err := ResolveProjectName(baseDir, ""); err != nil || got != "from-env" {
		t.Fatalf("environment project name = %q, %v", got, err)
	}
	t.Setenv(ProjectNameEnv, "")
	if err := os.MkdirAll(filepath.Join(baseDir, "projects", "only"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveProjectName(baseDir, ""); err != nil || got != "only" {
		t.Fatalf("single project name = %q, %v", got, err)
	}
	// A project's smoke runs (rotari run --smoke) do not make it one of
	// several projects, but a smoke project of another project does.
	if err := os.MkdirAll(filepath.Join(baseDir, "projects", "only"+SmokeProjectSuffix), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveProjectName(baseDir, ""); err != nil || got != "only" {
		t.Fatalf("project name beside its smoke project = %q, %v", got, err)
	}
	if err := os.MkdirAll(filepath.Join(baseDir, "projects", "other"+SmokeProjectSuffix), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveProjectName(baseDir, ""); err == nil || !strings.Contains(err.Error(), "other.smoke") {
		t.Fatalf("another project's smoke project: %v, want the multiple-projects error", err)
	}
}

func TestResolveBaseDirDefaultIgnoresEnvironmentOverride(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)
	stateHome := t.TempDir()
	envBase := t.TempDir()
	t.Setenv(xdgStateHomeEnv, stateHome)
	t.Setenv(BaseDirEnv, envBase)

	got, err := ResolveBaseDirDefault()
	want := filepath.Join(stateHome, "rotari")
	if err != nil || got != want {
		t.Fatalf("ResolveBaseDirDefault() = %q, %v; want %q", got, err, want)
	}
	if err := os.Mkdir(filepath.Join(workspace, ".rotari-state"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveBaseDirDefault()
	if err != nil || got != filepath.Join(workspace, ".rotari-state") {
		t.Fatalf("ResolveBaseDirDefault() with local state = %q, %v", got, err)
	}
}

func TestResolveProjectPathsUsesProjectLayout(t *testing.T) {
	paths, err := ResolveProjectPaths("/state", "demo")
	if err != nil {
		t.Fatal(err)
	}
	if paths.ProjectDir != "/state/projects/demo" || paths.QueueFile != "/state/projects/demo/queue.json" || paths.RunsDir != "/state/projects/demo/runs" {
		t.Fatalf("paths = %#v", paths)
	}
	if _, err := ResolveProjectPaths("/state", "../demo"); err == nil {
		t.Fatal("ResolveProjectPaths() accepted unsafe project name")
	}
}
