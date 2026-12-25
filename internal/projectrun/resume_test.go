package projectrun

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestBuildResumePlanReattachesActiveSGEAttempt(t *testing.T) {
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job", Executor: "sge", Command: []string{"true"}}
	job.AttemptID = state.MakeAttemptID(filepath.Base(runDir), job.ID, 0)
	attemptDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(attemptDir, state.DirectoryMode()); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	for path, value := range map[string]any{
		filepath.Join(attemptDir, "submission_intent.json"): model.SubmissionIntent{
			Version: model.SubmissionIntentVersion, AttemptID: job.AttemptID, Origin: model.AttemptOriginFirst,
		},
		filepath.Join(attemptDir, "job.json"): map[string]any{
			"executor": "sge", "job_id": job.ID, "attempt_id": job.AttemptID, "sge_job_id": "12345",
		},
		filepath.Join(attemptDir, "status.json"): map[string]any{"phase": "running"},
	} {
		if err := store.WriteJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}

	plan, err := buildResumePlan(store, runDir, []model.JobSpec{job}, []model.RecoveryExecution{{
		JobID: job.ID, AttemptID: job.AttemptID, Backend: "sge", State: "active",
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Attempts) != 1 || plan.Attempts[0].Job.AttemptID != job.AttemptID || plan.Attempts[0].Result != nil {
		t.Fatalf("resume attempts = %+v; want active attempt %s", plan.Attempts, job.AttemptID)
	}
	counts := plan.AttemptCounts[job.ID]
	if counts.AttemptsStarted != 1 || counts.NextAttemptNumber != 1 || counts.ResubmittedAttempts != 0 {
		t.Fatalf("attempt counts = %+v; want one started attempt and next number 1", counts)
	}
}

func TestBuildResumePlanDoesNotRepeatRecordedFinalResult(t *testing.T) {
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job", Command: []string{"true"}, AttemptID: state.MakeAttemptID(filepath.Base(runDir), "job", 0)}
	attemptDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(attemptDir, state.DirectoryMode()); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	for path, value := range map[string]any{
		filepath.Join(attemptDir, "status.json"):             map[string]any{"phase": "finished", "exit_code": 0},
		filepath.Join(attemptDir, state.FinalResultFileName): model.JobResult{ID: job.ID, AttemptID: job.AttemptID, Command: job.Command},
	} {
		if err := store.WriteJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := buildResumePlan(store, runDir, []model.JobSpec{job}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Attempts) != 0 || plan.CompletedResult[job.ID].ExitCode != 0 ||
		plan.CompletedResult[job.ID].AttemptID != job.AttemptID {
		t.Fatalf("resume plan = %+v; want one recorded completed result and no reattach", plan)
	}
}

func TestBuildResumePlanAdvancesPastUndispatchedAttempt(t *testing.T) {
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job", Command: []string{"true"}, AttemptID: state.MakeAttemptID(filepath.Base(runDir), "job", 0)}
	attemptDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(attemptDir, state.DirectoryMode()); err != nil {
		t.Fatal(err)
	}
	plan, err := buildResumePlan(state.NewStore(state.DirectoryMode(), state.FileMode()), runDir, []model.JobSpec{job}, nil, []string{job.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Attempts) != 0 || plan.AttemptCounts[job.ID].NextAttemptNumber != 1 {
		t.Fatalf("resume plan = %+v; want next attempt number 1 and no reattach", plan)
	}
}

// TestBuildResumePlanRunsAReopenedJobAgain continues a run whose coordinator
// stopped after it took a resubmit request and before the job's next attempt
// started: the job runs again instead of keeping the result it was to
// replace, without using a retry.
func TestBuildResumePlanRunsAReopenedJobAgain(t *testing.T) {
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job", Command: []string{"false"}, AttemptID: state.MakeAttemptID(filepath.Base(runDir), "job", 0)}
	attemptDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(attemptDir, state.DirectoryMode()); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	for path, value := range map[string]any{
		filepath.Join(attemptDir, "status.json"):             map[string]any{"phase": "finished", "exit_code": 1},
		filepath.Join(attemptDir, state.FinalResultFileName): model.JobResult{ID: job.ID, AttemptID: job.AttemptID, Command: job.Command, ExitCode: 1},
	} {
		if err := store.WriteJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	service := &resubmitService{runDir: runDir, runner: Runner{Store: store}}
	service.reopened(job.ID)
	plan, err := buildResumePlan(store, runDir, []model.JobSpec{job}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	counts := plan.AttemptCounts[job.ID]
	if len(plan.Attempts) != 0 || len(plan.CompletedResult) != 0 || counts.NextAttemptNumber != 1 || counts.AttemptsStarted != 1 || counts.ResubmittedAttempts != 1 {
		t.Fatalf("resume plan = %+v; want the job to start attempt 1", plan)
	}
}
