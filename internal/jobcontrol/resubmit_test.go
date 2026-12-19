package jobcontrol

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// answerResubmits stands in for the run's coordinator: it answers each
// request in runDir with answer until the test ends, and returns the
// requests it saw.
func answerResubmits(t *testing.T, store state.Store, runDir string, answer func(model.ResubmitRequest) model.ResubmitResponse) <-chan model.ResubmitRequest {
	t.Helper()
	seen := make(chan model.ResubmitRequest, 8)
	stop := make(chan struct{})
	done := make(chan struct{})
	t.Cleanup(func() {
		close(stop)
		<-done
	})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
			requests, errs, err := store.PendingResubmitRequests(runDir)
			if err != nil {
				t.Errorf("PendingResubmitRequests: %v", err)
				return
			}
			for index, request := range requests {
				if errs[index] != nil {
					t.Errorf("request %s unreadable: %v", request.ID, errs[index])
					return
				}
				seen <- request
				response := answer(request)
				response.ID = request.ID
				if err := store.WriteResubmitResponse(runDir, response); err != nil {
					t.Errorf("WriteResubmitResponse: %v", err)
					return
				}
			}
		}
	}()
	return seen
}

func fastResubmitPolling(t *testing.T) {
	t.Helper()
	poll, timeout := resubmitPoll, resubmitAnswerTimeout
	resubmitPoll, resubmitAnswerTimeout = 5*time.Millisecond, 5*time.Second
	t.Cleanup(func() { resubmitPoll, resubmitAnswerTimeout = poll, timeout })
}

func TestResubmitTargetsExpandArraysAndAttempts(t *testing.T) {
	fixture := newActiveRunFixture(t)
	attempt := state.MakeAttemptID(testRunID, "on-slurm", 0)
	targets, err := fixture.controller.resubmitTargets(fixture.runDir, testRunID, []string{"grid", attempt, "grid-2", "done"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"grid-1", "grid-2", "grid-3", "on-slurm", "done"}; !reflect.DeepEqual(targets, want) {
		t.Fatalf("targets = %v, want %v", targets, want)
	}
	for _, ids := range [][]string{
		{"missing"},
		{"../done"},
		{state.MakeAttemptID("20260101-000000-00000000", "done", 0)},
	} {
		if _, err := fixture.controller.resubmitTargets(fixture.runDir, testRunID, ids); err == nil {
			t.Fatalf("resubmitTargets(%v) accepted a job outside the run", ids)
		}
	}
}

func TestResubmitStopsTheJobsTheRunWillResubmit(t *testing.T) {
	fastResubmitPolling(t)
	fixture := newActiveRunFixture(t)
	seen := answerResubmits(t, fixture.controller.Store, fixture.runDir, func(request model.ResubmitRequest) model.ResubmitResponse {
		return model.ResubmitResponse{Targets: []model.ResubmitTarget{
			{JobID: "on-pbs", Action: model.ResubmitStopping},
			{JobID: "done", Action: model.ResubmitSkipped, Reason: "it succeeded"},
		}}
	})
	message, targets, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"on-pbs", "done"}, ResubmitOptions{Cancel: true, ExecutorOptions: []string{"--exclude=node12"}}, CancelFromCLI)
	if err != nil {
		t.Fatalf("Resubmit: %v", err)
	}
	request := <-seen
	if !request.Cancel || !reflect.DeepEqual(request.JobIDs, []string{"on-pbs", "done"}) || !reflect.DeepEqual(request.ExecutorOptions, []string{"--exclude=node12"}) || request.Source != string(CancelFromCLI) {
		t.Fatalf("request = %#v", request)
	}
	if len(targets) != 2 || !reflect.DeepEqual(fixture.pbs.cancelled, []string{"on-pbs"}) {
		t.Fatalf("targets = %v, pbs cancelled = %v", targets, fixture.pbs.cancelled)
	}
	for _, want := range []string{"on-pbs: stopping, then resubmitting", "done: skipped: it succeeded", "rotari change", "--executor-option=--exclude=node12"} {
		if !strings.Contains(message, want) {
			t.Fatalf("message lacks %q:\n%s", want, message)
		}
	}
}

func TestResubmitFailsWhenNothingWasResubmitted(t *testing.T) {
	fastResubmitPolling(t)
	fixture := newActiveRunFixture(t)
	answerResubmits(t, fixture.controller.Store, fixture.runDir, func(request model.ResubmitRequest) model.ResubmitResponse {
		return model.ResubmitResponse{Targets: []model.ResubmitTarget{{JobID: "on-pbs", Action: model.ResubmitSkipped, Reason: "it is running; add --cancel to stop and resubmit it"}}}
	})
	message, targets, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"on-pbs"}, ResubmitOptions{}, CancelFromCLI)
	if err == nil || !strings.Contains(err.Error(), "no selected job was resubmitted") {
		t.Fatalf("Resubmit error = %v", err)
	}
	if len(targets) != 1 || !strings.Contains(message, "add --cancel") || len(fixture.pbs.cancelled) != 0 {
		t.Fatalf("targets = %v, message = %q, cancelled = %v", targets, message, fixture.pbs.cancelled)
	}
}

func TestResubmitReportsTheRunsRefusal(t *testing.T) {
	fastResubmitPolling(t)
	fixture := newActiveRunFixture(t)
	answerResubmits(t, fixture.controller.Store, fixture.runDir, func(request model.ResubmitRequest) model.ResubmitResponse {
		return model.ResubmitResponse{Error: "run " + testRunID + " has finished; resubmit acts only on the active run, so use rotari retry"}
	})
	_, _, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"on-pbs"}, ResubmitOptions{}, CancelFromCLI)
	if err == nil || !strings.Contains(err.Error(), "has finished") || !strings.Contains(err.Error(), "rotari retry -b") {
		t.Fatalf("Resubmit error = %v", err)
	}
}

// A run that ends without answering is an error with the retry hint, never
// a success.
func TestResubmitFailsWhenTheRunEndsUnanswered(t *testing.T) {
	fastResubmitPolling(t)
	fixture := newActiveRunFixture(t)
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = os.Remove(fixture.paths.LockFile)
	}()
	_, _, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"on-pbs"}, ResubmitOptions{}, CancelFromCLI)
	if err == nil || !strings.Contains(err.Error(), "no longer running") || !strings.Contains(err.Error(), "rotari retry") {
		t.Fatalf("Resubmit error = %v", err)
	}
}

func TestResubmitWithoutAnActiveRunNamesRetry(t *testing.T) {
	fixture := newActiveRunFixture(t)
	if err := os.Remove(fixture.paths.LockFile); err != nil {
		t.Fatal(err)
	}
	_, _, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"on-pbs"}, ResubmitOptions{ExecutorOptions: []string{"--exclude=node 12"}}, CancelFromCLI)
	if err == nil || !strings.Contains(err.Error(), "rotari retry -b") || !strings.Contains(err.Error(), "-j on-pbs") || !strings.Contains(err.Error(), "--executor-option='--exclude=node 12'") {
		t.Fatalf("Resubmit error = %v", err)
	}
	if _, _, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", nil, ResubmitOptions{}, CancelFromCLI); err == nil {
		t.Fatal("Resubmit accepted an empty selection")
	}
}

// changeLines returns the lines of text that are rotari change commands.
func changeLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "rotari change ") {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestResubmitNamesTheChangeForEachResubmittedCommand checks the commands
// that keep resubmit options for the next run: one rotari change per queued
// command, since change takes one job ID, naming an array rather than its
// tasks, and only for jobs the run resubmits. The run consumed the queue,
// so the first restores the run with --run-id; a later one would replace
// the first's change.
func TestResubmitNamesTheChangeForEachResubmittedCommand(t *testing.T) {
	fastResubmitPolling(t)
	fixture := newActiveRunFixture(t)
	answerResubmits(t, fixture.controller.Store, fixture.runDir, func(request model.ResubmitRequest) model.ResubmitResponse {
		return model.ResubmitResponse{Targets: []model.ResubmitTarget{
			{JobID: "grid-1", Action: model.ResubmitReopened},
			{JobID: "grid-3", Action: model.ResubmitWaiting},
			{JobID: "on-pbs", Action: model.ResubmitReopened},
			{JobID: "done", Action: model.ResubmitSkipped, Reason: "it succeeded"},
		}}
	})
	message, _, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"grid", "on-pbs", "done"}, ResubmitOptions{ExecutorOptions: []string{"--exclude=node12"}}, CancelFromCLI)
	if err != nil {
		t.Fatalf("Resubmit: %v", err)
	}
	project := "-b " + fixture.baseDir + " -p demo"
	want := []string{
		"rotari change " + project + " --run-id " + testRunID + " --job-id grid --executor-option=--exclude=node12",
		"rotari change " + project + " --job-id on-pbs --executor-option=--exclude=node12",
	}
	if got := changeLines(message); !reflect.DeepEqual(got, want) {
		t.Fatalf("change commands = %q, want %q\n%s", got, want, message)
	}
}

// TestResubmitAfterTheRunNamesTheChangeForItsJobs checks the hint for a
// run that has finished: its change commands name the requested jobs'
// queued commands, restoring the latest run when the queue is empty and
// editing the queue as it is otherwise.
func TestResubmitAfterTheRunNamesTheChangeForItsJobs(t *testing.T) {
	fixture := newActiveRunFixture(t)
	if err := os.Remove(fixture.paths.LockFile); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(fixture.paths.MetaFile, model.Meta{Phase: "finished", LastRunID: testRunID}); err != nil {
		t.Fatal(err)
	}
	project := "-b " + fixture.baseDir + " -p demo"
	attempt := state.MakeAttemptID(testRunID, "on-slurm", 0)
	options := ResubmitOptions{ExecutorOptions: []string{"--exclude=node12"}}
	_, _, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"grid-2", attempt}, options, CancelFromCLI)
	want := []string{
		"rotari change " + project + " --run-id " + testRunID + " --job-id grid --executor-option=--exclude=node12",
		"rotari change " + project + " --job-id on-slurm --executor-option=--exclude=node12",
	}
	if err == nil || !reflect.DeepEqual(changeLines(err.Error()), want) {
		t.Fatalf("Resubmit error = %v, want change commands %q", err, want)
	}

	if err := state.WriteJSON(fixture.paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "grid", Command: []string{"true"}, Array: &model.ArraySpec{First: 1, Last: 3}}}}); err != nil {
		t.Fatal(err)
	}
	_, _, err = fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"grid-2"}, options, CancelFromCLI)
	want = []string{"rotari change " + project + " --job-id grid --executor-option=--exclude=node12"}
	if err == nil || !reflect.DeepEqual(changeLines(err.Error()), want) {
		t.Fatalf("Resubmit error with a queue = %v, want change commands %q", err, want)
	}
}

// Jobs the run gives the options without stopping them count as acted on
// and are named so; skipped jobs alone make the request fail.
func TestResubmitReportsJobsUpdatedInPlace(t *testing.T) {
	fastResubmitPolling(t)
	fixture := newActiveRunFixture(t)
	submitted := "it has been submitted to its executor; add --cancel to stop it and run it again with the new options"
	answerResubmits(t, fixture.controller.Store, fixture.runDir, func(request model.ResubmitRequest) model.ResubmitResponse {
		targets := []model.ResubmitTarget{{JobID: "on-slurm", Action: model.ResubmitSkipped, Reason: submitted}}
		if len(request.JobIDs) > 1 {
			targets = append(targets, model.ResubmitTarget{JobID: "waiting", Action: model.ResubmitUpdated})
		}
		return model.ResubmitResponse{Targets: targets}
	})
	options := ResubmitOptions{ExecutorOptions: []string{"--partition=long"}}
	message, _, err := fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"on-slurm", "waiting"}, options, CancelFromCLI)
	if err != nil {
		t.Fatalf("Resubmit: %v", err)
	}
	for _, want := range []string{"waiting: updated: not submitted yet; its next attempt takes the new options", "on-slurm: skipped: " + submitted} {
		if !strings.Contains(message, want) {
			t.Fatalf("message lacks %q:\n%s", want, message)
		}
	}
	project := "-b " + fixture.baseDir + " -p demo"
	if got, want := changeLines(message), []string{"rotari change " + project + " --run-id " + testRunID + " --job-id waiting --executor-option=--partition=long"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("change commands = %q, want %q", got, want)
	}
	if len(fixture.slurm.cancelled) != 0 {
		t.Fatalf("cancelled = %v, want no stop", fixture.slurm.cancelled)
	}
	_, _, err = fixture.controller.Resubmit(fixture.baseDir, "demo", "", []string{"on-slurm"}, options, CancelFromCLI)
	if err == nil || err.Error() != "no selected job was resubmitted or updated" {
		t.Fatalf("Resubmit of a submitted job alone: error = %v", err)
	}
}

// UnfinishedJobs lists the jobs of the active run that the given queued
// commands define and that have no final result, naming an array whose
// tasks all qualify; ResubmitCommand gives them options.
func TestUnfinishedJobsOfTheActiveRun(t *testing.T) {
	fixture := newActiveRunFixture(t)
	for _, jobID := range []string{"done", "grid-2"} {
		if err := state.WriteJSON(filepath.Join(fixture.runDir, jobID, state.FinalResultFileName), model.JobResult{ID: jobID}); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := UnfinishedJobs(fixture.paths, []string{"on-slurm", "done", "grid", "waiting", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	want := []RunJobs{{RunID: testRunID, Jobs: map[string][]string{"on-slurm": {"on-slurm"}, "grid": {"grid-1", "grid-3"}, "waiting": {"waiting"}}}}
	if !reflect.DeepEqual(runs, want) {
		t.Fatalf("UnfinishedJobs = %#v, want %#v", runs, want)
	}
	if err := os.Remove(filepath.Join(fixture.runDir, "grid-2", state.FinalResultFileName)); err != nil {
		t.Fatal(err)
	}
	if runs, err := UnfinishedJobs(fixture.paths, []string{"grid"}); err != nil || !reflect.DeepEqual(runs[0].Jobs, map[string][]string{"grid": {"grid"}}) {
		t.Fatalf("UnfinishedJobs of an array none of whose tasks finished = %#v, %v", runs, err)
	}
	command := ResubmitCommand(fixture.paths, testRunID, []string{"on-slurm", "grid"}, []string{"--partition=long", "--exclude=node 12"})
	if want := "rotari resubmit -b " + fixture.baseDir + " -p demo --run-id " + testRunID + " --executor-option=--partition=long --executor-option='--exclude=node 12' on-slurm grid"; command != want {
		t.Fatalf("ResubmitCommand = %q, want %q", command, want)
	}
	if err := os.Remove(fixture.paths.LockFile); err != nil {
		t.Fatal(err)
	}
	if runs, err := UnfinishedJobs(fixture.paths, []string{"on-slurm"}); err != nil || len(runs) != 0 {
		t.Fatalf("UnfinishedJobs without an active run = %#v, %v", runs, err)
	}
}
