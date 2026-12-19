package jobstatus

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func testStore() state.Store {
	return state.NewStore(0o700, 0o600)
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeSchedulerState(t *testing.T, jobDir, value string) {
	t.Helper()
	executor.WriteSchedulerStatus(testStore(), jobDir, value, time.Now())
}

func TestReadAttemptFallbackChain(t *testing.T) {
	tests := []struct {
		name      string
		status    string
		wrapper   string
		scheduler string
		want      Source
		wantCode  int
	}{
		{name: "none", want: SourceNone},
		{name: "status file wins", status: "7\n", wrapper: `{"phase":"finished","exit_code":3}`, scheduler: "failed", want: SourceStatus, wantCode: 7},
		{name: "terminal wrapper", wrapper: `{"phase":"finished","exit_code":3}`, scheduler: "completed", want: SourceWrapper, wantCode: 3},
		{name: "wrapper finished_at marker", wrapper: `{"phase":"running","exit_code":4,"finished_at":"2026-09-18T00:00:00Z"}`, want: SourceWrapper, wantCode: 4},
		{name: "running wrapper falls back to scheduler", wrapper: `{"phase":"running"}`, scheduler: "failed", want: SourceScheduler, wantCode: 1},
		{name: "completed scheduler", scheduler: "COMPLETED", want: SourceScheduler, wantCode: 0},
		{name: "running scheduler", scheduler: "RUNNING", want: SourceNone},
		{name: "invalid status file", status: "oops", want: SourceNone},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			jobDir := t.TempDir()
			if test.status != "" {
				writeFile(t, filepath.Join(jobDir, "status"), test.status)
			}
			if test.wrapper != "" {
				writeFile(t, filepath.Join(jobDir, "status.json"), test.wrapper)
			}
			if test.scheduler != "" {
				writeSchedulerState(t, jobDir, test.scheduler)
			}
			attempt := ReadAttempt(testStore(), jobDir)
			if attempt.Source != test.want || attempt.ExitCode != test.wantCode {
				t.Fatalf("ReadAttempt() = source %d exit %d, want source %d exit %d", attempt.Source, attempt.ExitCode, test.want, test.wantCode)
			}
			if attempt.Finished() != (test.want != SourceNone) {
				t.Fatalf("Finished() = %v", attempt.Finished())
			}
		})
	}
}

func TestReadAttemptKeepsNonTerminalWrapper(t *testing.T) {
	jobDir := t.TempDir()
	writeFile(t, filepath.Join(jobDir, "status.json"), `{"phase":"running","hosts":["node1"]}`)
	attempt := ReadAttempt(testStore(), jobDir)
	if attempt.Finished() || !attempt.HasWrapper || attempt.Wrapper.Phase != "running" {
		t.Fatalf("ReadAttempt() = %#v, want unfinished attempt with wrapper phase", attempt)
	}
	if _, ok := attempt.Result(model.JobSpec{ID: "job-1"}); ok {
		t.Fatal("unfinished attempt returned a result")
	}
}

func TestAttemptResultCarriesWrapperDetails(t *testing.T) {
	jobDir := t.TempDir()
	writeFile(t, filepath.Join(jobDir, "status.json"), `{"phase":"finished","exit_code":2,"error":"boom","hosts":["node1"]}`)
	job := model.JobSpec{ID: "job-1", Command: []string{"false"}}
	result, ok := ReadAttempt(testStore(), jobDir).Result(job)
	want := model.JobResult{ID: "job-1", Command: []string{"false"}, ExitCode: 2, Error: "boom", Hosts: []string{"node1"}}
	if !ok || !reflect.DeepEqual(result, want) {
		t.Fatalf("Result() = %#v, %v, want %#v", result, ok, want)
	}

	writeFile(t, filepath.Join(jobDir, "status"), "0\n")
	result, ok = ReadAttempt(testStore(), jobDir).Result(job)
	if !ok || result.ExitCode != 0 || result.Error != "" || !reflect.DeepEqual(result.Hosts, []string{"node1"}) {
		t.Fatalf("Result() from status file = %#v, %v, want exit 0 with wrapper hosts and no wrapper error", result, ok)
	}

	// A local attempt's status file repeats its finished wrapper's code, so
	// the wrapper's error, such as a failed check before the command, holds.
	writeFile(t, filepath.Join(jobDir, "status"), "2\n")
	result, ok = ReadAttempt(testStore(), jobDir).Result(job)
	if !ok || !reflect.DeepEqual(result, want) {
		t.Fatalf("Result() from a status file agreeing with the wrapper = %#v, %v, want %#v", result, ok, want)
	}
}

func TestReadAttemptAppliesRequiredOutputCheck(t *testing.T) {
	jobDir := t.TempDir()
	writeFile(t, filepath.Join(jobDir, "status"), "0\n")
	check := model.OutputCheck{
		MissingExpected: []string{"optional.csv"},
		MissingRequired: []string{"required.csv"},
	}
	if err := state.WriteJSON(filepath.Join(jobDir, model.OutputCheckFileName), check); err != nil {
		t.Fatal(err)
	}
	attempt := ReadAttempt(testStore(), jobDir)
	result, ok := attempt.Result(model.JobSpec{ID: "job", Command: []string{"true"}})
	if !ok || attempt.Source != SourceOutputCheck || result.ExitCode == 0 ||
		!reflect.DeepEqual(result.MissingWritten, check.MissingExpected) ||
		!reflect.DeepEqual(result.RequiredWrittenMissing, check.MissingRequired) ||
		!reflect.DeepEqual(model.FailureKinds(result), []string{model.FailureKindMissingWritten}) {
		t.Fatalf("attempt result = %#v, %v; attempt=%#v", result, ok, attempt)
	}
	if _, known := result.KnownExitCode(); known {
		t.Fatalf("synthetic failure reported a process exit code: %+v", result)
	}
}

func TestReadAttemptFailsClosedWhenRequiredOutputWasNotChecked(t *testing.T) {
	jobDir := t.TempDir()
	writeFile(t, filepath.Join(jobDir, "status"), "0\n")
	attempt := ReadAttempt(testStore(), jobDir)
	result, ok := attempt.Result(model.JobSpec{
		ID: "job", RequireWritten: []string{"required.csv"},
	})
	if !ok || result.ExitCode == 0 || !reflect.DeepEqual(result.RequiredWrittenMissing, []string{"required.csv"}) ||
		!strings.Contains(result.WrittenError, "output check record is missing") ||
		!strings.Contains(result.Error, "could not be verified") {
		t.Fatalf("attempt result = %#v, %v; attempt=%#v", result, ok, attempt)
	}
	if _, known := result.KnownExitCode(); known {
		t.Fatalf("unverified required output reported a process exit code: %+v", result)
	}
	warning, ok := attempt.Result(model.JobSpec{ID: "job", ExpectWritten: []string{"optional.csv"}})
	if !ok || warning.ExitCode != 0 || !strings.Contains(warning.WrittenError, "output check record is missing") {
		t.Fatalf("unverified warning-only output = %#v, %v; want success with an inspection warning", warning, ok)
	}
}

func TestReadAttemptJudgesOutputsTheRunLeftUnchecked(t *testing.T) {
	work := t.TempDir()
	attemptDir := filepath.Join(t.TempDir(), "run", "job", "attempts", "att-0")
	if err := os.MkdirAll(attemptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := model.JobSpec{ID: "job", Command: []string{"true"}, WorkingDirectory: work,
		ExpectWritten: []string{"optional.csv"}, RequireWritten: []string{"$ROTARI_JOB_DIR/summary.json", "out/$SEED.csv"},
		Environment: []string{"SEED=7"}}
	if err := state.WriteJSON(filepath.Join(attemptDir, "command.json"), spec); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attemptDir, "status"), "0\n")
	listing := func(found ...string) {
		writeFile(t, filepath.Join(attemptDir, state.DeclaredWrittenFileName), strings.Join(found, "\n")+"\n")
	}

	listing(">0", ">1", filepath.Join(attemptDir, "summary.json"), ">2", filepath.Join(work, "out", "7.csv"))
	attempt := ReadAttempt(testStore(), attemptDir)
	result, ok := attempt.Result(spec)
	if !ok || result.ExitCode != 0 || attempt.Source != SourceStatus || result.Error != "" ||
		!reflect.DeepEqual(result.MissingWritten, []string{"optional.csv"}) || len(result.RequiredWrittenMissing) != 0 {
		t.Fatalf("written outputs: result = %#v, %v; attempt=%#v", result, ok, attempt)
	}
	if empty, ok := attempt.Result(model.JobSpec{}); !ok || empty.ExitCode != 0 {
		t.Fatalf("written outputs without the spec = %#v, %v, want the same success", empty, ok)
	}

	listing(">0", ">1", filepath.Join(attemptDir, "summary.json"), ">2")
	attempt = ReadAttempt(testStore(), attemptDir)
	result, ok = attempt.Result(model.JobSpec{})
	if !ok || result.ExitCode == 0 || attempt.Source != SourceOutputCheck ||
		!reflect.DeepEqual(result.RequiredWrittenMissing, []string{"out/$SEED.csv"}) {
		t.Fatalf("missing required output: result = %#v, %v; attempt=%#v", result, ok, attempt)
	}
	if _, err := os.Stat(filepath.Join(attemptDir, model.OutputCheckFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reading the attempt recorded a verdict: %v", err)
	}

	// The run judges before it records the final result, so readers leave
	// an attempt with one as the run recorded it.
	finalPath := filepath.Join(attemptDir, state.FinalResultFileName)
	if err := state.WriteJSON(finalPath, model.JobResult{ID: "job"}); err != nil {
		t.Fatal(err)
	}
	attempt = ReadAttempt(testStore(), attemptDir)
	if result, ok := attempt.Result(model.JobSpec{}); !ok || result.ExitCode != 0 || attempt.Source != SourceStatus {
		t.Fatalf("recorded final result: result = %#v, %v; attempt=%#v, want the run's success unjudged", result, ok, attempt)
	}
	if err := os.Remove(finalPath); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(attemptDir, "command.json"), "{")
	result, ok = ReadAttempt(testStore(), attemptDir).Result(spec)
	if !ok || result.ExitCode == 0 || !strings.Contains(result.WrittenError, "output check record is missing and the attempt's command is unreadable") {
		t.Fatalf("unreadable command: result = %#v, %v, want the unverified failure naming the command", result, ok)
	}
}

func TestReadAttemptTreatsUnreadableOutputCheckAsUnknown(t *testing.T) {
	jobDir := t.TempDir()
	writeFile(t, filepath.Join(jobDir, "status"), "0\n")
	writeFile(t, filepath.Join(jobDir, model.OutputCheckFileName), "{")
	attempt := ReadAttempt(testStore(), jobDir)
	result, ok := attempt.Result(model.JobSpec{ID: "job"})
	if !ok || !result.OutcomeUnknown || attempt.Source != SourceOutputCheckUnknown || result.Error == "" {
		t.Fatalf("attempt result = %#v, %v; attempt=%#v", result, ok, attempt)
	}
}

func TestReadStatusFileRejectsUnsafeDirectory(t *testing.T) {
	if _, ok := ReadStatusFile(""); ok {
		t.Fatal("ReadStatusFile() accepted an empty directory")
	}
}

func TestWrapperTerminalUsesFinishedAtMarker(t *testing.T) {
	if !WrapperTerminal(executor.WrapperStatus{Phase: "running", FinishedAt: "2026-09-18T00:00:00Z"}) {
		t.Fatal("status with finished_at was not treated as terminal")
	}
	if WrapperTerminal(executor.WrapperStatus{Phase: "running"}) {
		t.Fatal("running status without finished_at was treated as terminal")
	}
}

// TestListAttemptsReadsEachAttemptsOwnHostsAndTimes checks that every
// attempt reports the hosts and times of its own status files, oldest
// first and numbered from 1, so a retry that moved to another host leaves
// the first host visible.
func TestListAttemptsReadsEachAttemptsOwnHostsAndTimes(t *testing.T) {
	runDir := t.TempDir()
	runID := "20261209-120000-abcdef12"
	job := model.JobSpec{ID: "job-a", Command: []string{"true"}}
	first := state.MakeAttemptID(runID, job.ID, 0)
	second := state.MakeAttemptID(runID, job.ID, 1)
	firstDir := filepath.Join(runDir, job.ID, "attempts", first)
	writeFile(t, filepath.Join(firstDir, "submitted_at"), "2026-12-09T03:00:00Z\n")
	writeFile(t, filepath.Join(firstDir, "status.json"), `{"phase":"finished","exit_code":7,"hosts":["gpu12"],"started_at":"2026-12-09T03:00:05Z","finished_at":"2026-12-09T03:10:00Z"}`)
	secondDir := filepath.Join(runDir, job.ID, "attempts", second)
	writeFile(t, filepath.Join(secondDir, "submitted_at"), "2026-12-09T03:11:00Z\n")
	writeFile(t, filepath.Join(secondDir, "status.json"), `{"phase":"running","hosts":["gpu07"],"started_at":"2026-12-09T03:11:04Z"}`)

	got := ListAttempts(testStore(), runDir, job)
	if len(got) != 2 {
		t.Fatalf("ListAttempts() = %+v, want two attempts", got)
	}
	older, latest := got[0], got[1]
	if older.ID != first || older.Number != 1 || !reflect.DeepEqual(older.Hosts, []string{"gpu12"}) || older.StartedAt != "2026-12-09T03:00:05Z" || older.FinishedAt != "2026-12-09T03:10:00Z" {
		t.Fatalf("older attempt = %+v", older)
	}
	if older.Result == nil || older.Result.ExitCode != 7 || older.Result.AttemptID != first {
		t.Fatalf("older attempt result = %+v, want exit 7 of %s", older.Result, first)
	}
	if latest.ID != second || latest.Number != 2 || !reflect.DeepEqual(latest.Hosts, []string{"gpu07"}) || latest.StartedAt != "2026-12-09T03:11:04Z" || latest.FinishedAt != "" || latest.Result != nil {
		t.Fatalf("latest attempt = %+v, want a running attempt on gpu07", latest)
	}
}
