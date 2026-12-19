package coordination

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestJobOutlivesKilledSupervisor(t *testing.T) {
	covers(t, "DUR-1", "DUR-2", "DUR-3", "DUR-4", "DUR-8")
	e := support.NewEnv(t)
	jobID := e.OrphanRun("p", "sleep 2; exit 7")
	interrupted := e.MustRotari("show", "-p", "p").Stdout
	if !strings.Contains(interrupted, "Lifecycle: interrupted") || !strings.Contains(interrupted, "running (recorded)") || !strings.Contains(interrupted, "Client: unknown") {
		t.Errorf("interrupted run does not distinguish lifecycle, recorded job phase, and unknown client state:\n%s", interrupted)
	}
	if rows := e.MustRotari("jobs", "--basedir", e.Base, "p", "--format", "%s").Stdout; !strings.Contains(rows, "running (recorded)") {
		t.Errorf("jobs omitted the interrupted run's recorded attempt: %s", rows)
	}
	e.JobExitStatus("p", jobID)
	updated := e.MustRotari("show", "-p", "p").Stdout
	if !strings.Contains(updated, "Lifecycle: interrupted") || !strings.Contains(updated, "failed") {
		t.Errorf("interrupted run did not reflect the wrapper's later terminal status:\n%s", updated)
	}
	if rows := e.MustRotari("jobs", "--basedir", e.Base, "p", "--format", "%s").Stdout; !strings.Contains(rows, "failed") {
		t.Errorf("jobs does not report failure: %s", rows)
	}
	if state := e.RunLifecycle("p", e.LastRunID("p")); state != "interrupted" {
		t.Errorf("state %q, want interrupted", state)
	}
}

func TestRecoveryLeavesJobsRunning(t *testing.T) {
	covers(t, "DUR-6")
	e := support.NewEnv(t)
	jobID := e.OrphanRun("p", "sleep 3; exit 7")
	result := e.Rotari("unlock", "p")
	preview := "rotari continue --run-id " + e.LastRunID("p") + " --dry-run"
	if result.Code != 1 || !strings.Contains(result.Stderr, "execution_active") || !strings.Contains(result.Stderr, preview) || !strings.Contains(result.Stdout, "execution=active") {
		t.Fatalf("unlock with a live execution: %s", result)
	}
	if alive := support.JobProcesses(t, e.Root, jobID); alive != 1 {
		t.Fatalf("refused recovery stopped job: %d processes", alive)
	}
	e.JobExitStatus("p", jobID)
}

func TestContinueReattachesInterruptedLocalRun(t *testing.T) {
	covers(t, "ADOPT-1", "ADOPT-4", "DUR-4", "DUR-6", "CLI-45")
	e := support.NewEnv(t)
	jobID := e.OrphanRun("p", "sleep 4; exit 0")
	runID := e.LastRunID("p")

	preview := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json")
	var assessment struct {
		Allowed bool `json:"allowed"`
		Actions struct {
			Monitor int `json:"monitor"`
		} `json:"actions"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &assessment); err != nil {
		t.Fatalf("decode continue preview %q: %v", preview.Stdout, err)
	}
	if !assessment.Allowed || assessment.Actions.Monitor != 1 {
		t.Fatalf("continue preview did not allow and inventory the active attempt: %s", preview.Stdout)
	}
	if count := support.JobProcesses(t, e.Root, jobID); count != 1 {
		t.Fatalf("continue preview changed the active job count: %d", count)
	}

	e.MustRotari("continue", "-p", "p", "--run-id", runID, "--async")
	// A takeover hands the run on; it does not end it, so the reattached
	// attempt is not measured to the takeover as an attempt of an ended run.
	var shown struct {
		Jobs []struct {
			Attempts []struct {
				Status       string `json:"status"`
				FinishedAt   string `json:"finished_at"`
				EndEstimated bool   `json:"end_estimated"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", "p", "--run-id", runID, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("decode show --json %q: %v", output, err)
	}
	if len(shown.Jobs) != 1 || len(shown.Jobs[0].Attempts) != 1 {
		t.Fatalf("show --json after continue lists unexpected attempts: %s", output)
	}
	if attempt := shown.Jobs[0].Attempts[0]; attempt.EndEstimated {
		t.Fatalf("continued run's attempt is measured to an estimated end as if the run had ended: %+v", attempt)
	}
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		state := e.RunLifecycle("p", runID)
		return state == "finished", "continued run lifecycle is " + state
	})
	if count := support.JobProcesses(t, e.Root, jobID); count != 0 {
		t.Fatalf("continued run left %d local job processes", count)
	}
	show := e.MustRotari("show", "-p", "p", "--job-id", jobID)
	wantAttemptID := "att_" + runID + "-" + jobID + "-0"
	if !strings.Contains(show.Stdout, "success") || !strings.Contains(show.Stdout, "Attempt ID: "+wantAttemptID) {
		t.Fatalf("continued run did not finish the original attempt:\n%s", show.Stdout)
	}
	var notices []struct {
		RunID string `json:"run_id"`
		Title string `json:"title"`
	}
	output = e.MustRotari("notifications", "--basedir", e.Base, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &notices); err != nil {
		t.Fatalf("decode notifications %q: %v", output, err)
	}
	continued := 0
	for _, notice := range notices {
		if notice.RunID == runID && notice.Title == "rotari: run continued" {
			continued++
		}
	}
	if continued != 1 {
		t.Fatalf("continued notification count = %d, want 1", continued)
	}
	paths, err := state.ResolveProjectPaths(e.Base, "p")
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, runID)
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	owner, err := store.LoadCoordinatorOwnership(runDir)
	if err != nil || owner.Generation != 1 {
		t.Fatalf("continued coordinator ownership = %+v, %v; want generation 1", owner, err)
	}
}

func TestContinueRequiresAttestationForUnknownCoordinator(t *testing.T) {
	covers(t, "ADOPT-2")
	e := support.NewEnv(t)
	jobID := e.OrphanRun("p", "sleep 3; exit 7")
	runID := e.LastRunID("p")
	paths, err := state.ResolveProjectPaths(e.Base, "p")
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, runID)
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	context, err := state.LoadContext(store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.Host = "another-host.invalid"
	if err := state.SaveContext(store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.Host = "another-host.invalid"
	if err := store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}

	unattested := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json")
	var refused struct {
		Allowed     bool   `json:"allowed"`
		RefusalCode string `json:"refusal_code"`
	}
	if err := json.Unmarshal([]byte(unattested.Stdout), &refused); err != nil {
		t.Fatalf("decode refused preview %q: %v", unattested.Stdout, err)
	}
	if refused.Allowed || refused.RefusalCode != "coordinator_unknown" {
		t.Fatalf("unattested continuation preview = %s", unattested.Stdout)
	}
	attested := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json", "--assume-stopped")
	var allowed struct {
		Allowed bool `json:"allowed"`
	}
	if err := json.Unmarshal([]byte(attested.Stdout), &allowed); err != nil {
		t.Fatalf("decode attested preview %q: %v", attested.Stdout, err)
	}
	if !allowed.Allowed {
		t.Fatalf("attested continuation remained refused: %s", attested.Stdout)
	}
	e.JobExitStatus("p", jobID)
}

func TestContinueRefusesLiveCoordinator(t *testing.T) {
	covers(t, "ADOPT-2")
	e := support.NewEnv(t)
	jobID := support.AddedJobID(t, e.MustRotari("add", "-p", "p", "--", "sh", "-c", "sleep 3; exit 7"))
	e.MustRotari("run", "-p", "p", "--async")
	runID := e.LastRunID("p")
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, jobID) == 1, "the live-coordinator test job did not start"
	})

	preview := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json")
	var assessment struct {
		Allowed     bool   `json:"allowed"`
		RefusalCode string `json:"refusal_code"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &assessment); err != nil {
		t.Fatalf("decode live-coordinator preview %q: %v", preview.Stdout, err)
	}
	if assessment.Allowed || assessment.RefusalCode != "coordinator_live" {
		t.Fatalf("live coordinator did not refuse continuation: %s", preview.Stdout)
	}
	e.JobExitStatus("p", jobID)
}

func TestContinueRequiresEnvironmentAcceptance(t *testing.T) {
	covers(t, "ADOPT-3")
	e := support.NewEnv(t)
	const variable = "CONFORMANCE_CONTINUE_ENV"
	e.Setenv(variable, "original")
	jobID := e.OrphanRun("p", "sleep 3; exit 7")
	runID := e.LastRunID("p")
	e.Setenv(variable, "changed")

	unaccepted := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json")
	var refused struct {
		Allowed            bool     `json:"allowed"`
		RefusalCode        string   `json:"refusal_code"`
		EnvironmentChanged []string `json:"environment_changed"`
	}
	if err := json.Unmarshal([]byte(unaccepted.Stdout), &refused); err != nil {
		t.Fatalf("decode unaccepted preview %q: %v", unaccepted.Stdout, err)
	}
	if refused.Allowed || refused.RefusalCode != "environment_changed" ||
		len(refused.EnvironmentChanged) != 1 || refused.EnvironmentChanged[0] != variable {
		t.Fatalf("changed environment was not refused by name: %s", unaccepted.Stdout)
	}
	accepted := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json", "--accept-environment-change")
	var allowed struct {
		Allowed bool `json:"allowed"`
	}
	if err := json.Unmarshal([]byte(accepted.Stdout), &allowed); err != nil {
		t.Fatalf("decode accepted preview %q: %v", accepted.Stdout, err)
	}
	if !allowed.Allowed {
		t.Fatalf("accepted environment remained refused: %s", accepted.Stdout)
	}
	e.JobExitStatus("p", jobID)
}

func TestContinueRefusesUnknownExecution(t *testing.T) {
	covers(t, "ADOPT-5")
	e := support.NewEnv(t)
	jobID := e.OrphanRun("p", "sleep 3; exit 7")
	runID := e.LastRunID("p")
	paths, err := state.ResolveProjectPaths(e.Base, "p")
	if err != nil {
		t.Fatal(err)
	}
	attemptDir := filepath.Join(paths.RunsDir, runID, jobID, "attempts", state.MakeAttemptID(runID, jobID, 0))
	jobPath := filepath.Join(attemptDir, "job.json")
	data, err := os.ReadFile(jobPath)
	if err != nil {
		t.Fatal(err)
	}
	var identity map[string]any
	if err := json.Unmarshal(data, &identity); err != nil {
		t.Fatal(err)
	}
	identity["process_start"] = "not-the-recorded-process"
	if err := state.WriteJSON(jobPath, identity); err != nil {
		t.Fatal(err)
	}

	preview := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json")
	var assessment struct {
		Allowed     bool   `json:"allowed"`
		RefusalCode string `json:"refusal_code"`
		Actions     struct {
			Uncertain int `json:"uncertain"`
		} `json:"actions"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &assessment); err != nil {
		t.Fatalf("decode uncertain preview %q: %v", preview.Stdout, err)
	}
	if assessment.Allowed || assessment.RefusalCode != "execution_uncertain" || assessment.Actions.Uncertain == 0 {
		t.Fatalf("uncertain execution was not refused: %s", preview.Stdout)
	}
	e.JobExitStatus("p", jobID)
}
