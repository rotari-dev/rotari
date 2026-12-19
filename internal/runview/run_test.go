package runview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestInterruptionRecoveryQuotesRunID(t *testing.T) {
	recovery := InterruptionRecovery("run one", "")
	for _, command := range []string{
		"rotari continue --run-id 'run one' --dry-run\n",
		"rotari continue --run-id 'run one'\n",
		"rotari unlock --run-id 'run one'\n",
		"rotari run --unfinished --run-id 'run one'",
	} {
		if !strings.Contains(recovery, command) {
			t.Errorf("missing %q in recovery:\n%s", command, recovery)
		}
	}
}

func TestInterruptionDistinguishesUnsubmittedTasksFromPartialAttempts(t *testing.T) {
	paths := state.ProjectPaths{RunsDir: t.TempDir()}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	store := state.NewStore(0o700, 0o600)
	commands := model.Queue{Commands: []model.QueuedCommand{
		{ID: "array", Command: []string{"true"}, Array: &model.ArraySpec{First: 1, Last: 2}},
		{ID: "matrix-one", Command: []string{"true"}, Matrix: &model.MatrixSpec{GroupID: "matrix", Values: []model.MatrixValue{{Name: "seed", Value: "1"}}}},
		{ID: "partial", Command: []string{"true"}},
	}}
	if err := store.WriteJSON(filepath.Join(runDir, "commands.json"), commands); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(runDir, "partial", "command.json"), model.JobSpec{ID: "partial", Executor: "local"}); err != nil {
		t.Fatal(err)
	}
	details, err := LoadInterruption(paths, "run-1", nil)
	if err != nil || details.NeverSubmitted == nil || *details.NeverSubmitted != 3 ||
		details.Running == nil || *details.Running != 0 || details.Unknown == nil || *details.Unknown != 1 ||
		!strings.Contains(details.Message, "stop reason was not recorded") {
		t.Fatalf("interruption = %+v, %v", details, err)
	}
}

func TestInterruptionCountsProducingJobsOnceAcrossCarriedAttempts(t *testing.T) {
	paths := state.ProjectPaths{RunsDir: t.TempDir()}
	assessment := project.ExecutionAssessment{
		NeverSubmitted: []string{"pending"},
		Executions: []model.RecoveryExecution{
			{RunID: "run-2", JobID: "pending", State: "unknown"},
			{RunID: "run-1", JobID: "carried", State: "stopped"},
			{RunID: "run-1", JobID: "carried", State: "unknown"},
			{RunID: "run-1", JobID: "carried", State: "active"},
			{RunID: "run-1", JobID: "carried", State: "stopped"},
			{RunID: "run-2", JobID: "retrying", State: "stopped"},
			{RunID: "run-2", JobID: "retrying", State: "unknown"},
			{RunID: "run-2", JobID: "retrying", State: "stopped"},
		},
	}
	details, err := LoadInterruption(paths, "run-2", &assessment)
	if err != nil || details.NeverSubmitted == nil || *details.NeverSubmitted != 1 ||
		details.Running == nil || *details.Running != 1 || details.Unknown == nil || *details.Unknown != 1 {
		t.Fatalf("attempts were counted as separate jobs: %+v, %v", details, err)
	}
}

func TestLoadRunResolvesSummaryStatuses(t *testing.T) {
	paths := state.ProjectPaths{RunsDir: t.TempDir()}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(0o700, 0o600)
	if err := store.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{
		{ID: "failed", Name: "failed", Command: []string{"false"}},
		{ID: "success", Name: "success", Command: []string{"true"}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{
		RunID:   "run-1",
		RunName: "experiment",
		Results: []model.JobResult{
			{ID: "failed", ExitCode: 1},
			{ID: "success", ExitCode: 0},
		},
	}); err != nil {
		t.Fatal(err)
	}

	run, err := LoadRun(paths, "run-1", store)
	if err != nil {
		t.Fatal(err)
	}
	if run.Name != "experiment" || len(run.Jobs) != 2 {
		t.Fatalf("run = %+v", run)
	}
	if run.Jobs[0].Status != runlineage.StatusFailed || run.Jobs[1].Status != runlineage.StatusSuccess {
		t.Fatalf("job statuses = %+v", run.Jobs)
	}
}

func TestLoadRunDoesNotCarryAnewlyBlockedJob(t *testing.T) {
	paths := state.ProjectPaths{RunsDir: t.TempDir()}
	runDir := filepath.Join(paths.RunsDir, "run-2")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(0o700, 0o600)
	origin := &model.JobOrigin{RunID: "run-1", JobID: "job-1", Status: "success"}
	if err := store.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{
		{ID: "job-1", Name: "job", Command: []string{"false"}, Origin: origin},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{Results: []model.JobResult{
		{ID: "job-1", ExitCode: 1, Error: "blocked by failed dependency"},
	}}); err != nil {
		t.Fatal(err)
	}

	run, err := LoadRun(paths, "run-2", store)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Jobs) != 1 || run.Jobs[0].Status != runlineage.StatusBlocked || run.Jobs[0].Carried {
		t.Fatalf("job = %+v, want blocked and not carried", run.Jobs)
	}
}

func TestLoadRunMarksFinalResultsOfAnActiveRun(t *testing.T) {
	paths := state.ProjectPaths{RunsDir: t.TempDir()}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	store := state.NewStore(0o700, 0o600)
	if err := store.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{
		{ID: "final", Name: "final", Command: []string{"false"}},
		{ID: "retrying", Name: "retrying", Command: []string{"false"}},
		{ID: "running", Name: "running", Command: []string{"sleep", "9"}},
		{ID: "after", Name: "after", Command: []string{"true"}, DependsOnFinished: []string{"final", "retrying"}},
	}}); err != nil {
		t.Fatal(err)
	}
	// No summary yet: two jobs have failed, and only "final" has no retry left.
	for _, jobID := range []string{"final", "retrying"} {
		if err := os.MkdirAll(filepath.Join(runDir, jobID), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, jobID, "status"), []byte("3\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oom := []model.RuleDiagnosis{{Name: "CUDA/GPU memory exhausted", Evidence: "CUDA out of memory"}}
	if err := store.WriteJSON(filepath.Join(runDir, "final", state.FinalResultFileName), model.JobResult{ID: "final", ExitCode: 3, DiagnosisStatus: model.DiagnosisMatched, Diagnoses: oom}); err != nil {
		t.Fatal(err)
	}

	run, err := LoadRun(paths, "run-1", store)
	if err != nil {
		t.Fatal(err)
	}
	jobs := map[string]runlineage.Job{}
	for _, job := range run.Jobs {
		jobs[job.Spec.ID] = job
	}
	if job := jobs["final"]; !job.Final || job.Status != runlineage.StatusFailed || job.Result.ExitCode != 3 || len(job.Result.Diagnoses) != 1 ||
		job.DiagnosisStatus != model.DiagnosisMatched || len(job.Diagnoses) != 1 || job.Diagnoses[0] != oom[0].Name {
		t.Errorf("final job = %+v, want a final failure with its diagnosis", job)
	}
	// The diagnosis counts read the diagnosis the failure groups do.
	if counts := runlineage.SummarizeDiagnoses(run); len(counts) != 1 || counts[0].Name != oom[0].Name || counts[0].Count != 1 {
		t.Errorf("SummarizeDiagnoses() = %+v, want the final job's diagnosis counted once", counts)
	}
	if groups := runlineage.FailureGroups(run); len(groups) != 2 || groups[0].Cause != oom[0].Name && groups[1].Cause != oom[0].Name {
		t.Errorf("FailureGroups() = %+v, want the final job grouped by its diagnosis", groups)
	}
	if job := jobs["retrying"]; job.Final || job.Status != runlineage.StatusFailed {
		t.Errorf("retrying job = %+v, want a failure that is not final", job)
	}
	if job := jobs["running"]; job.Final || job.Status != runlineage.StatusUnfinished {
		t.Errorf("running job = %+v, want unfinished and not final", job)
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		t.Fatal(err)
	}
	waits := NewWaitSnapshot(nil, true)
	waits.Observe(jobs["after"].Spec, jobstatus.ReadJob(store, filepath.Join(runDir, "after"), model.JobResult{}, false))
	reasons, err := waits.Reasons(store, runDir, files)
	if err != nil || reasons["after"] != (Wait{Reason: "dependency: retrying", Kind: model.WaitDependency}) || reasons["retrying"].Reason != "" {
		t.Errorf("waiting for a final result: %v, %v", reasons, err)
	}
}

func TestPreviousRunFollowsStartOrder(t *testing.T) {
	paths := state.ProjectPaths{ProjectName: "demo", RunsDir: t.TempDir()}
	// Both runs start in the same second and the later one's ID sorts first,
	// so only the load samples order them.
	first, second := "20260101-000000-bbbbbbbb", "20260101-000000-aaaaaaaa"
	for runID, at := range map[string]string{first: "2026-01-01T00:00:00.1Z", second: "2026-01-01T00:00:00.9Z"} {
		if err := os.MkdirAll(filepath.Join(paths.RunsDir, runID), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(paths.RunsDir, runID, state.LoadSamplesFileName), []byte(`{"at":"`+at+`","one":1,"five":1,"fifteen":1}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := PreviousRun(paths, second); err != nil || got != first {
		t.Fatalf("PreviousRun(second) = %q, %v; want %q", got, err, first)
	}
	if _, err := PreviousRun(paths, first); err == nil {
		t.Fatal("PreviousRun(first) found an earlier run")
	}
}

// TestLoadRunOfAStartingRunHasNoJobsYet loads a run that holds the
// project's lock but has not written its jobs, as one does right after an
// async start, and a run in the same state that is no longer active.
func TestLoadRunOfAStartingRunHasNoJobsYet(t *testing.T) {
	paths, err := state.ResolveProjectPaths(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]any{
		paths.LockFile: model.LockInfo{PID: os.Getpid(), RunID: "starting", Host: host},
		paths.MetaFile: model.Meta{Phase: "running", LastRunID: "starting"},
	} {
		if err := state.WriteJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, runID := range []string{"starting", "abandoned"} {
		if err := os.MkdirAll(filepath.Join(paths.RunsDir, runID), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	store := state.NewStore(0o700, 0o600)
	if run, err := LoadRun(paths, "starting", store); err != nil || run.ID != "starting" || len(run.Jobs) != 0 {
		t.Fatalf("LoadRun(starting) = %+v, %v; want the run with no jobs yet", run, err)
	}
	if _, err := LoadRun(paths, "abandoned", store); err == nil {
		t.Fatal("LoadRun of an inactive run without commands.json succeeded")
	}
}
