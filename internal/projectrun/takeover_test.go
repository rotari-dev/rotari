package projectrun

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestTakeoverFencesStoppedCoordinatorAndAdvancesGeneration(t *testing.T) {
	runner, paths := testRunner(t)
	var continued []int
	var registered []int
	runner.RegisterRun = func(paths state.ProjectPaths, runID string) error {
		record, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, runID))
		if err != nil {
			return err
		}
		registered = append(registered, record.Coordinator.Generation)
		return nil
	}
	runner.RunContinued = func(_ state.ProjectPaths, _ string, generation int, assumedStopped bool) {
		if assumedStopped {
			t.Error("stopped coordinator was recorded as attested")
		}
		continued = append(continued, generation)
	}
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if len(registered) != 1 || registered[0] != 0 {
		t.Fatalf("registered generations after Begin = %v, want [0]", registered)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.ProcessStart = "not-the-current-process"
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.ProcessStart = "not-the-current-process"
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	lockPath, err := state.RunLockPath(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock.PID = -1
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}

	revision, err := project.RecoveryRevision(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "status.json"), []byte(`{"late":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Takeover(paths, TakeoverOptions{
		RunID: "run-1", ExpectedGeneration: 0, ExpectedRevision: revision,
	}); err == nil || !strings.Contains(err.Error(), "changed since its continuation preview") {
		t.Fatalf("Takeover() with a stale revision error = %v; want a stale-preview refusal", err)
	}

	taken, err := runner.Takeover(paths, TakeoverOptions{RunID: "run-1", ExpectedGeneration: 0})
	if err != nil {
		t.Fatal(err)
	}
	if taken.Generation != 1 {
		t.Fatalf("generation = %d, want 1", taken.Generation)
	}
	if len(continued) != 1 || continued[0] != 1 {
		t.Fatalf("continued generations = %v, want [1]", continued)
	}
	if len(registered) != 2 || registered[1] != 1 {
		t.Fatalf("registered generations after takeover = %v, want [0 1]", registered)
	}
	lock, err = state.LoadLock(lockPath)
	if err != nil || lock.Generation != 1 || lock.PID != os.Getpid() {
		t.Fatalf("new run lock = %+v, %v", lock, err)
	}
	owner, err = runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil || owner.Generation != 1 || owner.PID != os.Getpid() {
		t.Fatalf("new owner = %+v, %v", owner, err)
	}
	context, err = state.LoadContext(runner.Store, runDir)
	if err != nil || context.Coordinator.Generation != 1 || context.Recovery == nil ||
		context.Recovery.CoordinatorState != "stopped" || context.Recovery.Action != "continue" {
		t.Fatalf("takeover context = %+v, %v", context, err)
	}
	if err := runner.runLockOwnershipError(paths, "run-1"); err == nil ||
		!strings.Contains(err.Error(), "run lock is generation 1") {
		t.Fatalf("previous coordinator ownership check = %v; want it fenced by generation 1", err)
	}
}

func TestOwnershipIsFencedByGenerationNotRunLockFields(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	lockPath := testRunLockPath(t, paths, "run-1")
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	original := lock
	lock.Host, lock.PID, lock.PIDNamespace = "elsewhere", lock.PID+1, "pid:[0]"
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}
	if err := runner.runLockOwnershipError(paths, "run-1"); err != nil {
		t.Fatalf("an edited run lock of the same generation fenced the live coordinator: %v", err)
	}
	lock.Generation++
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}
	if err := runner.runLockOwnershipError(paths, "run-1"); err == nil ||
		!strings.Contains(err.Error(), "run lock is generation 1") {
		t.Fatalf("ownership check with a later lock generation = %v; want it fenced", err)
	}
	if err := state.WriteJSON(lockPath, original); err != nil {
		t.Fatal(err)
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.Generation++
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	if err := runner.runLockOwnershipError(paths, "run-1"); err == nil ||
		!strings.Contains(err.Error(), "coordinator ownership is generation 1") {
		t.Fatalf("ownership check with a later owner generation = %v; want it fenced", err)
	}
}

func TestTakeoverRefusesLiveCoordinator(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Takeover(paths, TakeoverOptions{RunID: "run-1", ExpectedGeneration: 0, AssumeStopped: true}); err == nil ||
		!strings.Contains(err.Error(), "coordinator is live") {
		t.Fatalf("Takeover() error = %v; want a live-coordinator refusal", err)
	}
}

func TestTakeoverRequiresAttestationForUnknownCoordinator(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.Host = "other-host.invalid"
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.Host = "other-host.invalid"
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	lockPath, err := state.RunLockPath(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock.PID = -1
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Takeover(paths, TakeoverOptions{RunID: "run-1", ExpectedGeneration: 0}); err == nil ||
		!strings.Contains(err.Error(), "use --assume-stopped") {
		t.Fatalf("Takeover() error = %v; want an attestation requirement", err)
	}
	if _, err := runner.Takeover(paths, TakeoverOptions{
		RunID: "run-1", ExpectedGeneration: 0, AssumeStopped: true,
	}); err != nil {
		t.Fatalf("Takeover() with attestation: %v", err)
	}
}

func TestTakeoverPersistsExecutionEvidence(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.ProcessStart = "not-the-current-process"
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.ProcessStart = "not-the-current-process"
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	lockPath, err := state.RunLockPath(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock.PID = -1
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}
	evidence := []model.RecoveryExecution{{JobID: "job", Backend: "sge", State: "active", NativeID: "12345"}}
	if _, err := runner.Takeover(paths, TakeoverOptions{
		RunID: "run-1", ExpectedGeneration: 0, Executions: evidence,
	}); err != nil {
		t.Fatal(err)
	}
	context, err = state.LoadContext(runner.Store, runDir)
	if err != nil || context.Recovery == nil || len(context.Recovery.Executions) != 1 ||
		context.Recovery.Executions[0].NativeID != "12345" {
		t.Fatalf("persisted recovery evidence = %+v, %v", context.Recovery, err)
	}
}

func TestTakeoverRestoresStateWhenRegistrationFails(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.ProcessStart = "not-the-current-process"
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.ProcessStart = "not-the-current-process"
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	lockPath, err := state.RunLockPath(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock.PID = -1
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}

	beforeContext, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	beforeOwner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	beforeLock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	runner.RegisterRun = func(state.ProjectPaths, string) error {
		return errors.New("registration failed")
	}

	if _, err := runner.Takeover(paths, TakeoverOptions{RunID: "run-1", ExpectedGeneration: 0}); err == nil ||
		!strings.Contains(err.Error(), "registration failed") {
		t.Fatalf("Takeover() error = %v; want registration failure", err)
	}
	afterContext, err := state.LoadContext(runner.Store, runDir)
	if err != nil || !reflect.DeepEqual(afterContext, beforeContext) {
		t.Fatalf("context after failed takeover = %+v, %v; want original %+v", afterContext, err, beforeContext)
	}
	afterOwner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil || !reflect.DeepEqual(afterOwner, beforeOwner) {
		t.Fatalf("owner after failed takeover = %+v, %v; want original %+v", afterOwner, err, beforeOwner)
	}
	afterLock, err := state.LoadLock(lockPath)
	if err != nil || !reflect.DeepEqual(afterLock, beforeLock) {
		t.Fatalf("lock after failed takeover = %+v, %v; want original %+v", afterLock, err, beforeLock)
	}
}

func TestTakeoverKeepsPreviousCoordinatorFencedWhenRollbackFails(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		t.Fatal(err)
	}
	context.Coordinator.ProcessStart = "not-the-current-process"
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		t.Fatal(err)
	}
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		t.Fatal(err)
	}
	owner.ProcessStart = "not-the-current-process"
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	lockPath, err := state.RunLockPath(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock.PID = -1
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}
	runner.RegisterRun = func(_ state.ProjectPaths, _ string) error {
		contextPath := state.ContextPath(runDir)
		if err := os.Remove(contextPath); err != nil {
			return err
		}
		if err := os.Mkdir(contextPath, 0o755); err != nil {
			return err
		}
		return errors.New("registration failed")
	}

	_, err = runner.Takeover(paths, TakeoverOptions{RunID: "run-1", ExpectedGeneration: 0})
	if err == nil || !strings.Contains(err.Error(), "kept the new coordinator generation to keep the previous coordinator fenced") {
		t.Fatalf("Takeover() error = %v; want an explicit fenced rollback failure", err)
	}
	owner, err = runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil || owner.Generation != 1 {
		t.Fatalf("owner after failed rollback = %+v, %v; want generation 1 to fence the old coordinator", owner, err)
	}
	lock, err = state.LoadLock(lockPath)
	if err != nil || lock.Generation != 0 {
		t.Fatalf("lock after failed rollback = %+v, %v; want restored generation 0", lock, err)
	}
	lock.PID = os.Getpid()
	if err := state.WriteJSON(lockPath, lock); err != nil {
		t.Fatal(err)
	}
	if err := runner.runLockOwnershipError(paths, "run-1"); err == nil ||
		!strings.Contains(err.Error(), "coordinator ownership is generation 1") {
		t.Fatalf("old coordinator ownership check = %v; want it fenced by generation 1", err)
	}
}
