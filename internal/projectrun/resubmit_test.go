package projectrun

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

// fakeResubmitEngine answers each request the service forwards as the
// engine does: it calls resubmitting for each accepted job before it
// replies.
func fakeResubmitEngine(service *resubmitService, action string) {
	go func() {
		for request := range service.requests {
			targets := make([]model.ResubmitTarget, 0, len(request.JobIDs))
			for _, id := range request.JobIDs {
				service.resubmitting(id, action, request)
				targets = append(targets, model.ResubmitTarget{JobID: id, Action: action})
			}
			request.Reply <- targets
		}
	}()
}

func awaitResubmitResponse(t *testing.T, store state.Store, runDir, requestID string) model.ResubmitResponse {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		response, ok, err := store.LoadResubmitResponse(runDir, requestID)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			return response
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("request %s was not answered", requestID)
	return model.ResubmitResponse{}
}

// A request with executor options is answered and its options kept: the
// engine records them through resubmitting before it replies, which must
// not wait for the service that is waiting for the reply.
func TestResubmitServiceKeepsTheOptionsOfAcceptedJobs(t *testing.T) {
	store := state.NewStore(0o700, 0o600)
	runDir := t.TempDir()
	executors := map[string]string{"gpu": "slurm", "hold": "local"}
	service, err := Runner{Store: store}.startResubmits(runDir, func(jobID string) string { return executors[jobID] })
	if err != nil {
		t.Fatal(err)
	}
	fakeResubmitEngine(service, model.ResubmitReopened)
	defer func() {
		service.close("run-1")
		close(service.requests)
	}()
	request := model.ResubmitRequest{ID: "20260101-000000.000000001-1", Source: "cli", JobIDs: []string{"gpu", "hold"}, ExecutorOptions: []string{"--exclude=node12"}}
	if err := store.WriteResubmitRequest(runDir, request); err != nil {
		t.Fatal(err)
	}
	response := awaitResubmitResponse(t, store, runDir, request.ID)
	want := []model.ResubmitTarget{
		{JobID: "hold", Action: model.ResubmitSkipped, Reason: "the local executor takes no executor options"},
		{JobID: "gpu", Action: model.ResubmitReopened},
	}
	if response.Error != "" || !reflect.DeepEqual(response.Targets, want) {
		t.Fatalf("response = %#v, want targets %#v", response, want)
	}
	if got := service.extraOptions("gpu"); !reflect.DeepEqual(got, []string{"--exclude=node12"}) {
		t.Fatalf("extraOptions(gpu) = %v", got)
	}
	if saved, err := store.LoadResubmitOptions(runDir); err != nil || !reflect.DeepEqual(saved, map[string][]string{"gpu": {"--exclude=node12"}}) {
		t.Fatalf("saved options = %v, %v", saved, err)
	}
}

// Requests left when the engine has ended are refused, naming retry, and
// never left unanswered.
func TestResubmitServiceRefusesRequestsLeftAtTheEnd(t *testing.T) {
	store := state.NewStore(0o700, 0o600)
	runDir := t.TempDir()
	service, err := Runner{Store: store}.startResubmits(runDir, func(string) string { return "slurm" })
	if err != nil {
		t.Fatal(err)
	}
	// No engine takes the request, as after the engine has ended.
	request := model.ResubmitRequest{ID: "20260101-000000.000000001-1", JobIDs: []string{"gpu"}}
	if err := store.WriteResubmitRequest(runDir, request); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * resubmitPollInterval)
	service.close("run-1")
	response := awaitResubmitResponse(t, store, runDir, request.ID)
	if response.Error == "" || len(response.Targets) != 0 {
		t.Fatalf("response = %#v, want a refusal", response)
	}
}

// A Slurm job a request with options skips because it was submitted is
// named with scontrol update, which changes it in place while it is
// pending, with its Slurm job ID when its attempt recorded one.
func TestResubmitServiceNamesScontrolUpdateForSubmittedSlurmJobs(t *testing.T) {
	store := state.NewStore(0o700, 0o600)
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "gpu"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "gpu", "job.json"), []byte(`{"slurm_job_id": "4242"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	executors := map[string]string{"gpu": "slurm", "cpu": "slurm", "grid": "sge"}
	service, err := Runner{Store: store}.startResubmits(runDir, func(jobID string) string { return executors[jobID] })
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for request := range service.requests {
			targets := make([]model.ResubmitTarget, 0, len(request.JobIDs))
			for _, id := range request.JobIDs {
				targets = append(targets, model.ResubmitTarget{JobID: id, Action: model.ResubmitSkipped, Reason: run.SubmittedSkipReason})
			}
			request.Reply <- targets
		}
	}()
	defer func() {
		service.close("run-1")
		close(service.requests)
	}()
	request := model.ResubmitRequest{ID: "20260101-000000.000000001-1", Source: "cli", JobIDs: []string{"gpu", "cpu", "grid"}, ExecutorOptions: []string{"--partition=long"}}
	if err := store.WriteResubmitRequest(runDir, request); err != nil {
		t.Fatal(err)
	}
	response := awaitResubmitResponse(t, store, runDir, request.ID)
	want := []model.ResubmitTarget{
		{JobID: "gpu", Action: model.ResubmitSkipped, Reason: run.SubmittedSkipReason + "; while it is pending in Slurm, scontrol update JobId=4242 can change it in place"},
		{JobID: "cpu", Action: model.ResubmitSkipped, Reason: run.SubmittedSkipReason + "; while it is pending in Slurm, scontrol update can change it in place"},
		{JobID: "grid", Action: model.ResubmitSkipped, Reason: run.SubmittedSkipReason},
	}
	if response.Error != "" || !reflect.DeepEqual(response.Targets, want) {
		t.Fatalf("response = %#v, want targets %#v", response, want)
	}
}
