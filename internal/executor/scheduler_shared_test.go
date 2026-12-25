package executor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestSplitShellWords(t *testing.T) {
	got, err := splitShellWords(`-p "short queue" --constraint='fast\ node' --exclusive`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "short queue", "--constraint=fast\\ node", "--exclusive"}
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("word %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSplitShellWordsHandlesQuotingStyles(t *testing.T) {
	words, err := splitShellWords(`--partition "gpu queue" --constraint='a b' escaped\ value`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--partition", "gpu queue", "--constraint=a b", "escaped value"}
	if len(words) != len(want) {
		t.Fatalf("got %#v, want %#v", words, want)
	}
	for i := range want {
		if words[i] != want[i] {
			t.Errorf("word %d: got %q, want %q", i, words[i], want[i])
		}
	}
}

func TestSplitShellWordsRejectsUnterminatedInput(t *testing.T) {
	for _, input := range []string{`"unterminated`, `trailing\`, `unterminated'`} {
		if _, err := splitShellWords(input); err == nil {
			t.Errorf("splitShellWords(%q) returned nil error", input)
		}
	}
}

func TestExpandShellOptions(t *testing.T) {
	expanded, err := ExpandShellOptions([]string{"-p gpu", "--cpus-per-task=2"})
	want := []string{"-p", "gpu", "--cpus-per-task=2"}
	if err != nil || len(expanded) != len(want) {
		t.Fatalf("ExpandShellOptions = %#v, %v", expanded, err)
	}
	for i := range want {
		if expanded[i] != want[i] {
			t.Fatalf("ExpandShellOptions = %#v, want %#v", expanded, want)
		}
	}
}

func TestClassifySchedulerSubmissionFailure(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		err    error
		output string
		want   schedulerSubmissionFailureKind
	}{
		{name: "controller unavailable", err: errors.New("exit status 1"), output: "sbatch: error: controller unavailable", want: schedulerSubmissionTransient},
		{name: "transport refusal", err: errors.New("exit status 1"), output: "qsub: connection refused", want: schedulerSubmissionTransient},
		{name: "unreadable configuration", err: errors.New("exit status 1"), output: "sbatch: error: Invalid user for SlurmUser slurm, ignored\nsbatch: fatal: Unable to process configuration file", want: schedulerSubmissionTransient},
		{name: "response lost", err: errors.New("exit status 1"), output: "sbatch: connection reset", want: schedulerSubmissionAmbiguous},
		{name: "invalid partition", err: errors.New("exit status 1"), output: "sbatch: error: invalid partition", want: schedulerSubmissionPermanent},
		{name: "authorization", err: errors.New("exit status 1"), output: "bsub: permission denied", want: schedulerSubmissionPermanent},
		{name: "missing binary", err: exec.ErrNotFound, want: schedulerSubmissionPermanent},
		{name: "command timeout", err: errors.New("sbatch timed out after 30s"), want: schedulerSubmissionAmbiguous},
		{name: "missing job id", err: errors.New("qsub returned an empty job id"), want: schedulerSubmissionAmbiguous},
		{name: "unknown failure", err: errors.New("exit status 1"), output: "scheduler rejected request", want: schedulerSubmissionPermanent},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := classifySchedulerSubmissionFailure(testCase.err, []byte(testCase.output)); got != testCase.want {
				t.Fatalf("classifySchedulerSubmissionFailure(%v, %q) = %d, want %d", testCase.err, testCase.output, got, testCase.want)
			}
		})
	}
}

// TestClassifySchedulerSubmissionFailureRetriesUnresolvableCommand tells a
// scheduler command that PATH still names but cannot reach, such as a symlink
// into a mount that stopped responding, from one that is not installed.
func TestClassifySchedulerSubmissionFailureRetriesUnresolvableCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "unmounted", "sbatch"), filepath.Join(dir, "sbatch")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "qsub"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, testCase := range []struct {
		command string
		want    schedulerSubmissionFailureKind
	}{
		{command: "sbatch", want: schedulerSubmissionTransient},
		{command: "qsub", want: schedulerSubmissionPermanent},
		{command: "bsub", want: schedulerSubmissionPermanent},
	} {
		t.Run(testCase.command, func(t *testing.T) {
			output, err := exec.Command(testCase.command).CombinedOutput()
			if !errors.Is(err, exec.ErrNotFound) {
				t.Fatalf("%s error = %v, want exec.ErrNotFound", testCase.command, err)
			}
			if got := classifySchedulerSubmissionFailure(err, output); got != testCase.want {
				t.Fatalf("classifySchedulerSubmissionFailure(%v) = %d, want %d", err, got, testCase.want)
			}
		})
	}
}

// TestSchedulerSubmissionRetryWarnsTheRun reports each retry as a warning of
// the run, and not as a log line, once a run gives the executor its warnf.
func TestSchedulerSubmissionRetryWarnsTheRun(t *testing.T) {
	runDir, job := t.TempDir(), model.JobSpec{ID: "job"}
	if err := os.Mkdir(filepath.Join(runDir, job.ID), 0o755); err != nil {
		t.Fatal(err)
	}
	var logs, warnings []string
	slurm := NewSlurm(testStore(), nil).WithWarnf(func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) }).(Slurm)
	policy := slurm.SubmissionRetry
	policy.RetryLimit, policy.Timing = 1, schedulerTiming{Sleep: func(time.Duration) {}, Jitter: func(delay time.Duration) time.Duration { return delay }}
	calls := 0
	if _, err := policy.submitJobs(testStore(), func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }, runDir, []model.JobSpec{job}, "slurm", func() ([]byte, error) {
		calls++
		if calls == 1 {
			return []byte("sbatch: error: Batch job submission failed: Unable to contact slurm controller (connect failure)\n"), errors.New("exit status 1")
		}
		return []byte("123\n"), nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 0 || len(warnings) != 1 || !strings.HasPrefix(warnings[0], "slurm submission failed; retry 1/1 in 1s: ") || !strings.Contains(warnings[0], "Unable to contact slurm controller") {
		t.Fatalf("logs = %q, warnings = %q; want one warning and no log line", logs, warnings)
	}
}

// TestSchedulerSubmissionRetryReportsExhaustedRetries keeps the original
// error and says how many retries failed and how to allow more, and logs each
// retry with the failure that caused it.
func TestSchedulerSubmissionRetryReportsExhaustedRetries(t *testing.T) {
	failure := errors.New("exit status 1")
	runDir, job := t.TempDir(), model.JobSpec{ID: "job"}
	jobDir := filepath.Join(runDir, job.ID)
	if err := os.Mkdir(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var logs []string
	policy := schedulerSubmissionRetryPolicy{
		RetryLimit: 2, InitialDelay: time.Second, MaxDelay: 30 * time.Second,
		Timing: schedulerTiming{
			Sleep:  func(time.Duration) {},
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	}
	calls := 0
	_, err := policy.submitJobs(testStore(), func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }, runDir, []model.JobSpec{job}, "slurm", func() ([]byte, error) {
		calls++
		return []byte("sbatch: error: Batch job submission failed: Unable to contact slurm controller (connect failure)\n"), failure
	})
	if calls != 3 || !errors.Is(err, failure) {
		t.Fatalf("calls/error = %d/%v, want 3 calls and the original error", calls, err)
	}
	for _, want := range []string{"still failing after 2 retries", "--slurm-submit-retry-limit", "ROTARI_RUN_SLURM_SUBMIT_RETRY_LIMIT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want %q", err, want)
		}
	}
	if len(logs) != 2 || !strings.Contains(logs[0], "retry scheduler=slurm attempt=1/2 delay=1s") || !strings.Contains(logs[0], "Unable to contact slurm controller") {
		t.Fatalf("retry logs = %q, want each retry with its failure", logs)
	}
	events := readSchedulerEvents(t, jobDir)
	if len(events) != 3 {
		t.Fatalf("repeated submission failures were not all recorded: %+v", events)
	}
	for i, event := range events {
		wantState, wantDelay := "retrying", (time.Second << i).String()
		if i == 2 {
			wantState, wantDelay = "failed", ""
		}
		if event.Query != "submit" || event.Attempt != i+1 || event.RetryLimit != 2 ||
			event.State != wantState || event.Delay != wantDelay ||
			!strings.Contains(event.Error, "Unable to contact slurm controller") {
			t.Errorf("submission %d = %+v", i+1, event)
		}
	}
}

func TestSchedulerSubmissionLogFailureStopsRetries(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("full=%t", full), func(t *testing.T) {
			runDir, job := t.TempDir(), model.JobSpec{ID: "job"}
			jobDir := filepath.Join(runDir, job.ID)
			if err := os.Mkdir(jobDir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(jobDir, state.SchedulerEventsFileName)
			if full {
				if err := os.WriteFile(path, []byte(strings.Repeat("x", schedulerEventsSizeLimit)), 0o600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
			policy := schedulerSubmissionRetryPolicy{
				RetryLimit: 2,
				Timing:     schedulerTiming{Sleep: func(time.Duration) { t.Fatal("retried without saving the failure") }},
			}
			failure := errors.New("controller unavailable")
			calls := 0
			output, err := policy.submitJobs(testStore(), nil, runDir, []model.JobSpec{job}, "slurm", func() ([]byte, error) {
				calls++
				return []byte("sbatch failed"), failure
			})
			if calls != 1 || !errors.Is(err, failure) || !strings.Contains(err.Error(), "failed to record slurm submission failure") || string(output) != "sbatch failed" {
				t.Fatalf("calls/output/error = %d/%q/%v", calls, output, err)
			}
		})
	}
}

type schedulerSubmissionRetryTestCase struct {
	name      string
	firstErr  error
	firstText string
	wantCalls int
	wantSleep []time.Duration
}

func TestSchedulerSubmissionRetryRetriesOnlyTransientFailures(t *testing.T) {
	for _, testCase := range []schedulerSubmissionRetryTestCase{
		{name: "transient", firstErr: errors.New("exit status 1"), firstText: "controller unavailable", wantCalls: 3, wantSleep: []time.Duration{time.Second, 2 * time.Second}},
		{name: "permanent", firstErr: errors.New("exit status 1"), firstText: "invalid partition", wantCalls: 1},
		{name: "ambiguous", firstErr: errors.New("submit timed out after 30s"), wantCalls: 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assertSchedulerSubmissionRetry(t, testCase)
		})
	}
}

func assertSchedulerSubmissionRetry(t *testing.T, testCase schedulerSubmissionRetryTestCase) {
	t.Helper()
	calls := 0
	var sleeps []time.Duration
	var logs []string
	var events []SchedulerEvent
	policy := schedulerSubmissionRetryPolicy{
		RetryLimit: 2, InitialDelay: time.Second, MaxDelay: 30 * time.Second,
		Timing: schedulerTiming{
			Sleep:  func(delay time.Duration) { sleeps = append(sleeps, delay) },
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	}
	output, err := policy.submit(func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }, "slurm", func(event SchedulerEvent) error {
		events = append(events, event)
		return nil
	}, submissionRetryAttempt(&calls, testCase))
	assertSchedulerSubmissionRetryResult(t, testCase, output, err)
	if calls != testCase.wantCalls || !sameDurations(sleeps, testCase.wantSleep) {
		t.Fatalf("calls/sleeps = %d/%v, want %d/%v", calls, sleeps, testCase.wantCalls, testCase.wantSleep)
	}
	if len(logs) != len(testCase.wantSleep) {
		t.Fatalf("retry logs = %q, want %d entries", logs, len(testCase.wantSleep))
	}
	wantEvents := min(testCase.wantCalls, 2)
	if len(events) != wantEvents {
		t.Fatalf("failure events = %+v, want %d", events, wantEvents)
	}
	for _, event := range events {
		wantState := "failed"
		if testCase.wantCalls > 1 {
			wantState = "retrying"
		}
		if event.State != wantState || !strings.Contains(event.Error, testCase.firstErr.Error()) || !strings.Contains(event.Error, testCase.firstText) {
			t.Fatalf("failure event = %+v", event)
		}
	}
}

func submissionRetryAttempt(calls *int, testCase schedulerSubmissionRetryTestCase) func() ([]byte, error) {
	return func() ([]byte, error) {
		*calls++
		if *calls <= 2 {
			return []byte(testCase.firstText), testCase.firstErr
		}
		return []byte("12345\n"), nil
	}
}

func assertSchedulerSubmissionRetryResult(t *testing.T, testCase schedulerSubmissionRetryTestCase, output []byte, err error) {
	t.Helper()
	if testCase.wantCalls == 1 {
		if err == nil {
			t.Fatal("submit succeeded, want original error")
		}
		return
	}
	if err != nil || string(output) != "12345\n" {
		t.Fatalf("submit = %q, %v; want success", output, err)
	}
}

func TestSchedulerSubmissionGateSpacesPerScheduler(t *testing.T) {
	now := time.Date(2026, time.September, 25, 12, 0, 0, 0, time.UTC)
	var sleeps []time.Duration
	gate := newSchedulerSubmissionGate(100 * time.Millisecond)
	gate.timing = schedulerTiming{
		Now: func() time.Time { return now },
		Sleep: func(delay time.Duration) {
			sleeps = append(sleeps, delay)
			now = now.Add(delay)
		},
	}

	gate.wait("slurm", 0)
	gate.wait("slurm", 0)
	gate.wait("pbs", 0)
	gate.wait("slurm", 0)

	want := []time.Duration{100 * time.Millisecond, 100 * time.Millisecond}
	if !sameDurations(sleeps, want) {
		t.Fatalf("submission spacing sleeps = %v, want %v", sleeps, want)
	}
}

func TestSchedulerSubmissionGateSharesReservationsAcrossRunIntervals(t *testing.T) {
	now := time.Date(2026, time.September, 25, 12, 0, 0, 0, time.UTC)
	var sleeps []time.Duration
	gate := newSchedulerSubmissionGate(100 * time.Millisecond)
	gate.timing = schedulerTiming{
		Now: func() time.Time { return now },
		Sleep: func(delay time.Duration) {
			sleeps = append(sleeps, delay)
			now = now.Add(delay)
		},
	}

	gate.wait("slurm", time.Second)
	gate.wait("slurm", 100*time.Millisecond)

	if !sameDurations(sleeps, []time.Duration{time.Second}) {
		t.Fatalf("shared run spacing sleeps = %v, want [1s]", sleeps)
	}
}

func TestWaitForSchedulerResultUsesAccountingWhenQueueQueryIsUnavailable(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	queueQueries := 0
	accountingQueries := 0

	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"echo", "hi"}, schedulerPollingPolicy{
		AccountingWait: time.Second, PollInterval: time.Millisecond,
		UnavailableError: "scheduler status is unavailable",
		JobState: func() schedulerQuery {
			queueQueries++
			return schedulerQuery{}
		},
		Accounting: func() schedulerAccounting {
			accountingQueries++
			return schedulerAccounting{Status: WrapperStatus{Phase: "finished", ExitCode: 7, Error: "accounting failed"}, Resolved: true}
		},
	})

	if result.ExitCode != 7 || result.Error != "accounting failed" {
		t.Fatalf("result = %+v, want accounting result", result)
	}
	if queueQueries != 1 || accountingQueries != 1 {
		t.Fatalf("queue/accounting queries = %d/%d, want 1/1", queueQueries, accountingQueries)
	}
	status, ok := LoadWrapperStatus(store, filepath.Join(jobDir, "status.json"))
	if !ok || status.Phase != "finished" || status.ExitCode != 7 {
		t.Fatalf("persisted status = %#v, ok=%v", status, ok)
	}
}

func TestWaitForSchedulerResultFailsAfterAccountingDeadline(t *testing.T) {
	queueQueries := 0
	accountingQueries := 0
	result := waitForSchedulerResult(testStore(), t.TempDir(), "job-1", []string{"echo", "hi"}, schedulerPollingPolicy{
		AccountingWait: -time.Second, PollInterval: time.Millisecond,
		UnavailableError: "scheduler status is unavailable",
		JobState: func() schedulerQuery {
			queueQueries++
			return schedulerQuery{}
		},
		Accounting: func() schedulerAccounting {
			accountingQueries++
			return schedulerAccounting{}
		},
	})

	if result.ExitCode != 1 || result.Error != "scheduler status is unavailable" {
		t.Fatalf("result = %+v, want unavailable status error", result)
	}
	if queueQueries != 1 || accountingQueries != 1 {
		t.Fatalf("queue/accounting queries = %d/%d, want 1/1", queueQueries, accountingQueries)
	}
}

func TestWaitForSchedulerResultUsesInjectedTiming(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	statusPath := filepath.Join(jobDir, "status.json")
	now := time.Date(2026, time.September, 25, 12, 0, 0, 0, time.UTC)
	var sleeps []time.Duration

	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"echo", "hi"}, schedulerPollingPolicy{
		AccountingWait: time.Second, PollInterval: 250 * time.Millisecond,
		UnavailableError: "scheduler status is unavailable",
		JobState:         func() schedulerQuery { return schedulerQuery{State: "running"} },
		Accounting:       func() schedulerAccounting { return schedulerAccounting{} },
		Timing: schedulerTiming{
			Now: func() time.Time { return now },
			Sleep: func(delay time.Duration) {
				sleeps = append(sleeps, delay)
				_ = state.WriteJSON(statusPath, WrapperStatus{Phase: "finished", ExitCode: 0})
			},
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	})

	if result.ExitCode != 0 || result.Error != "" {
		t.Fatalf("result = %+v, want successful wrapper result", result)
	}
	if len(sleeps) != 1 || sleeps[0] != 250*time.Millisecond {
		t.Fatalf("sleeps = %v, want [250ms]", sleeps)
	}
	var status SchedulerStatus
	if err := store.ReadJSON(filepath.Join(jobDir, "scheduler_status.json"), &status); err != nil || status.UpdatedAt != "2026-09-25T12:00:00Z" {
		t.Fatalf("scheduler status = %#v, %v; want the injected time", status, err)
	}
	for _, event := range readSchedulerEvents(t, jobDir) {
		if event.At != "2026-09-25T12:00:00Z" {
			t.Fatalf("event %#v, want the injected time", event)
		}
	}
}

// A queue query failure long after an earlier one must get its own
// accounting wait, not the deadline left from the first.
func TestWaitForSchedulerResultRestartsAccountingWaitAfterQueueReportsJob(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	statusPath := filepath.Join(jobDir, "status.json")
	now := time.Date(2026, time.September, 25, 12, 0, 0, 0, time.UTC)
	queryCalls := 0

	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"echo", "hi"}, schedulerPollingPolicy{
		AccountingWait: time.Minute, PollInterval: time.Second,
		UnavailableError: "scheduler status is unavailable",
		JobState: func() schedulerQuery {
			queryCalls++
			if queryCalls == 2 {
				return schedulerQuery{State: "running"}
			}
			return schedulerQuery{Err: errTestSchedulerQuery}
		},
		Accounting: func() schedulerAccounting { return schedulerAccounting{Err: errTestSchedulerQuery} },
		Timing: schedulerTiming{
			Now: func() time.Time { return now },
			Sleep: func(time.Duration) {
				switch queryCalls {
				case 2:
					now = now.Add(time.Hour)
				case 3:
					_ = state.WriteJSON(statusPath, WrapperStatus{Phase: "finished", ExitCode: 0})
				}
			},
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	})

	if result.ExitCode != 0 || result.Error != "" {
		t.Fatalf("result = %+v, want the wrapper result", result)
	}
}

// The 2026-12-10 Slurm report: squeue and sacct both failed for longer than
// the accounting wait while the job kept running, and the job was recorded
// as failed with the unavailable error before its wrapper reported success.
// A failed query says nothing about whether the job left the queue, so
// waiting continues until the wrapper or the scheduler gives a result.
func TestWaitForSchedulerResultKeepsWaitingThroughQueryFailures(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	statusPath := filepath.Join(jobDir, "status.json")
	start := time.Date(2026, time.December, 10, 10, 48, 38, 0, time.UTC)
	now := start
	queueQueries := 0

	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"train"}, schedulerPollingPolicy{
		AccountingWait: time.Minute, PollInterval: time.Second,
		UnavailableError: "scheduler status is unavailable",
		JobState: func() schedulerQuery {
			queueQueries++
			return schedulerQuery{Err: errTestSchedulerQuery}
		},
		Accounting: func() schedulerAccounting { return schedulerAccounting{Err: errTestSchedulerQuery} },
		Timing: schedulerTiming{
			Now: func() time.Time { return now },
			Sleep: func(delay time.Duration) {
				now = now.Add(delay)
				if now.Sub(start) > 30*time.Minute {
					_ = state.WriteJSON(statusPath, WrapperStatus{Phase: "finished", ExitCode: 0})
				}
			},
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	})

	if result.ExitCode != 0 || result.Error != "" {
		t.Fatalf("result = %+v, want the wrapper's success after the query outage", result)
	}
	if queueQueries < 60 {
		t.Fatalf("queue queries = %d, want polling to continue through the outage", queueQueries)
	}
}

// Once the queue has answered that the job is gone, query failures neither
// complete the accounting wait nor restart it: the job fails on the first
// poll after the wait at which the queue again answers that it is gone.
func TestWaitForSchedulerResultCompletesAccountingWaitOnlyWhenQueueAnswers(t *testing.T) {
	jobDir := t.TempDir()
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	queries := 0

	result := waitForSchedulerResult(testStore(), jobDir, "job-1", []string{"train"}, schedulerPollingPolicy{
		AccountingWait: time.Minute, PollInterval: time.Second,
		UnavailableError: "scheduler status is unavailable",
		JobState: func() schedulerQuery {
			queries++
			if queries == 1 || queries >= 5 {
				return schedulerQuery{}
			}
			return schedulerQuery{Err: errTestSchedulerQuery}
		},
		Accounting: func() schedulerAccounting { return schedulerAccounting{} },
		Timing: schedulerTiming{
			Now:    func() time.Time { return now },
			Sleep:  func(time.Duration) { now = now.Add(time.Minute) },
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	})

	if result.ExitCode != 1 || result.Error != "scheduler status is unavailable" {
		t.Fatalf("result = %+v, want the unavailable error", result)
	}
	if queries != 5 {
		t.Fatalf("queries = %d, want failure on the 5th query, the first to answer after the outage", queries)
	}
}

func TestSchedulerTimingDefaultsUseIdentityJitter(t *testing.T) {
	timing := (schedulerTiming{}).withDefaults()
	if timing.Now == nil || timing.Sleep == nil || timing.Jitter == nil {
		t.Fatalf("timing defaults = %#v, want all functions", timing)
	}
	if got := timing.Jitter(3 * time.Second); got != 3*time.Second {
		t.Fatalf("default jitter = %s, want 3s", got)
	}
}

func TestWaitForSchedulerResultBacksOffAfterRepeatedQueryFailures(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	statusPath := filepath.Join(jobDir, "status.json")
	now := time.Date(2026, time.September, 25, 12, 0, 0, 0, time.UTC)
	var sleeps, jitterInputs []time.Duration

	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"echo", "hi"}, schedulerPollingPolicy{
		AccountingWait: time.Minute, PollInterval: time.Second,
		UnavailableError: "scheduler status is unavailable",
		JobState:         func() schedulerQuery { return schedulerQuery{Err: errTestSchedulerQuery} },
		Accounting:       func() schedulerAccounting { return schedulerAccounting{Err: errTestSchedulerQuery} },
		Timing: schedulerTiming{
			Now: func() time.Time { return now },
			Sleep: func(delay time.Duration) {
				sleeps = append(sleeps, delay)
				now = now.Add(delay)
				if len(sleeps) == 3 {
					_ = state.WriteJSON(statusPath, WrapperStatus{Phase: "finished", ExitCode: 0})
				}
			},
			Jitter: func(delay time.Duration) time.Duration {
				jitterInputs = append(jitterInputs, delay)
				return delay
			},
		},
	})

	if result.ExitCode != 0 {
		t.Fatalf("result = %+v, want successful wrapper result", result)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	if !sameDurations(sleeps, want) || !sameDurations(jitterInputs, want) {
		t.Fatalf("sleeps/jitter inputs = %v/%v, want %v", sleeps, jitterInputs, want)
	}
}

func TestWaitForSchedulerResultResetsBackoffAfterSuccessfulQuery(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	statusPath := filepath.Join(jobDir, "status.json")
	now := time.Date(2026, time.September, 25, 12, 0, 0, 0, time.UTC)
	queryCalls := 0
	var sleeps []time.Duration

	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"echo", "hi"}, schedulerPollingPolicy{
		AccountingWait: time.Minute, PollInterval: time.Second,
		UnavailableError: "scheduler status is unavailable",
		JobState: func() schedulerQuery {
			queryCalls++
			if queryCalls <= 2 {
				return schedulerQuery{Err: errTestSchedulerQuery}
			}
			return schedulerQuery{State: "running"}
		},
		Accounting: func() schedulerAccounting { return schedulerAccounting{Err: errTestSchedulerQuery} },
		Timing: schedulerTiming{
			Now: func() time.Time { return now },
			Sleep: func(delay time.Duration) {
				sleeps = append(sleeps, delay)
				now = now.Add(delay)
				if len(sleeps) == 3 {
					_ = state.WriteJSON(statusPath, WrapperStatus{Phase: "finished", ExitCode: 0})
				}
			},
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	})

	if result.ExitCode != 0 {
		t.Fatalf("result = %+v, want successful wrapper result", result)
	}
	want := []time.Duration{time.Second, 2 * time.Second, time.Second}
	if !sameDurations(sleeps, want) {
		t.Fatalf("sleeps = %v, want %v", sleeps, want)
	}
}

func TestSchedulerPollingDelayIsBounded(t *testing.T) {
	policy := schedulerPollingPolicy{PollInterval: time.Second}
	timing := schedulerTiming{Jitter: func(delay time.Duration) time.Duration { return delay }}
	if got := policy.pollingDelay(10, timing); got != schedulerPollingBackoffMax {
		t.Fatalf("polling delay = %s, want %s", got, schedulerPollingBackoffMax)
	}
	if got := policy.pollingDelay(1, schedulerTiming{Jitter: func(time.Duration) time.Duration { return time.Minute }}); got != schedulerPollingBackoffMax {
		t.Fatalf("jittered polling delay = %s, want %s", got, schedulerPollingBackoffMax)
	}
}

func sameDurations(left, right []time.Duration) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func TestSlurmArrayWrapperWritesFinishedTaskStatus(t *testing.T) {
	store := testStore()
	for _, testCase := range []struct {
		name         string
		taskVariable string
	}{
		{name: "slurm", taskVariable: "SLURM_ARRAY_TASK_ID"},
		{name: "pbs", taskVariable: "PBS_ARRAY_INDEX"},
		{name: "lsf", taskVariable: "LSB_JOBINDEX"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			helperDir := installTestRotari(t)
			t.Setenv("PATH", helperDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			runDir := t.TempDir()
			task := 1
			jobDir := filepath.Join(runDir, "array-1")
			job := model.JobSpec{
				ID: "array-1", LogMode: model.LogModeSeparate, ArrayGroup: "array", ArrayTaskID: &task, ArrayFirst: 1, ArrayLast: 1,
				Command: []string{"sh", "-c", "printf task-output; printf task-error >&2; exit 0"},
				Output:  []string{filepath.Join(runDir, "external", "combined.log")},
				Environment: []string{
					"ROTARI_ARRAY_TASK_ID=1",
					model.EnvJobDir + "=" + jobDir,
				},
			}
			wrapper := filepath.Join(runDir, "wrapper.sh")
			if err := os.WriteFile(wrapper, []byte(mustArrayWrapperScript(t, []model.JobSpec{job}, testCase.taskVariable)), 0o755); err != nil {
				t.Fatal(err)
			}
			command := exec.Command("sh", wrapper)
			command.Env = append(os.Environ(), testCase.taskVariable+"=1")
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("wrapper failed: %v, output=%s", err, output)
			}
			status, ok := LoadWrapperStatus(store, filepath.Join(jobDir, "status.json"))
			if !ok || status.Phase != "finished" || status.ExitCode != 0 {
				t.Fatalf("status = %#v, ok=%v", status, ok)
			}
			stdout, err := os.ReadFile(filepath.Join(jobDir, state.StdoutFileName))
			if err != nil || string(stdout) != "task-output" {
				t.Fatalf("stdout = %q, err=%v; want task stdout in job directory", stdout, err)
			}
			stderr, err := os.ReadFile(filepath.Join(jobDir, state.StderrFileName))
			if err != nil || string(stderr) != "task-error" {
				t.Fatalf("stderr = %q, err=%v; want task stderr in job directory", stderr, err)
			}
			external, err := os.ReadFile(filepath.Join(runDir, "external", "combined.log"))
			if err != nil || !strings.Contains(string(external), "task-output") || !strings.Contains(string(external), "task-error") {
				t.Fatalf("external output = %q, err=%v; want merged task output", external, err)
			}
		})
	}
}

func TestSchedulerQueryGateSpacesQueries(t *testing.T) {
	gate := newSchedulerSubmissionGate(200 * time.Millisecond)
	var slept []time.Duration
	now := time.Unix(0, 0)
	gate.timing = schedulerTiming{Now: func() time.Time { return now }, Sleep: func(delay time.Duration) { slept = append(slept, delay) }}
	for range 3 {
		gate.wait("query", 0)
	}
	if len(slept) != 2 || slept[0] != 200*time.Millisecond || slept[1] != 400*time.Millisecond {
		t.Fatalf("sleeps = %v, want queries spaced 200ms apart", slept)
	}
}

// A retry's Wait must read its own attempt's status, not the job directory's
// or an earlier attempt's, for every scheduler executor.
func TestSchedulerWaitReadsItsAttemptStatus(t *testing.T) {
	store := testStore()
	for _, name := range []string{"slurm", "pbs", "sge", "lsf"} {
		t.Run(name, func(t *testing.T) {
			runDir := t.TempDir()
			job := model.JobSpec{ID: "job-1", AttemptID: "att-1", Command: []string{"true"}}
			attemptDir, err := state.AttemptJobDir(runDir, job)
			if err != nil {
				t.Fatal(err)
			}
			earlier, err := state.AttemptJobDir(runDir, model.JobSpec{ID: job.ID, AttemptID: "att-0"})
			if err != nil {
				t.Fatal(err)
			}
			for dir, code := range map[string]int{filepath.Join(runDir, job.ID): 1, earlier: 1, attemptDir: 7} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := state.WriteJSON(filepath.Join(dir, "status.json"), WrapperStatus{Phase: "finished", ExitCode: code}); err != nil {
					t.Fatal(err)
				}
			}
			executor, _ := NewRegistry(store, testLogf).Lookup(name)
			if result := executor.Wait(runDir, JobHandle{Job: job, Native: "123"}); result.ExitCode != 7 {
				t.Fatalf("%s Wait = %#v, want the attempt's exit 7", name, result)
			}
		})
	}
}

// A scheduler that keeps no accounting record of a job deleted before it
// started, as Grid Engine does, leaves nothing but the queue's history: when
// the job was only ever pending and its wrapper never wrote a status, the
// result says it left the queue before starting instead of "unavailable".
func TestWaitForSchedulerResultReportsJobThatLeftQueueBeforeStarting(t *testing.T) {
	for _, test := range []struct {
		name    string
		states  []string
		started bool
		want    string
	}{
		{name: "only pending", states: []string{"pending", "pending"}, want: "left the queue before it started"},
		{name: "never seen", want: "left the queue before it started"},
		{name: "seen running", states: []string{"pending", "running"}, want: "scheduler status is unavailable"},
		{name: "wrapper started", states: []string{"pending"}, started: true, want: "scheduler status is unavailable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := testStore()
			jobDir := t.TempDir()
			if test.started {
				if err := state.WriteJSON(filepath.Join(jobDir, "status.json"), WrapperStatus{Phase: "running"}); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Date(2026, time.November, 13, 12, 0, 0, 0, time.UTC)
			queries := 0
			result := waitForSchedulerResult(store, jobDir, "job-1", []string{"true"}, schedulerPollingPolicy{
				AccountingWait: time.Minute, PollInterval: time.Second,
				UnavailableError: "scheduler status is unavailable",
				NotStartedError:  "left the queue before it started",
				JobState: func() schedulerQuery {
					queries++
					if queries <= len(test.states) {
						return schedulerQuery{State: test.states[queries-1]}
					}
					return schedulerQuery{}
				},
				Accounting: func() schedulerAccounting { return schedulerAccounting{} },
				Timing: schedulerTiming{
					Now:    func() time.Time { return now },
					Sleep:  func(delay time.Duration) { now = now.Add(30 * time.Second) },
					Jitter: func(delay time.Duration) time.Duration { return delay },
				},
			})
			if result.ExitCode != 1 || result.Error != test.want {
				t.Fatalf("result = %+v, want exit 1 and %q", result, test.want)
			}
		})
	}
}

func TestWaitForSchedulerResultMarksUnobservableOutcomeUnknown(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	now := time.Date(2026, time.December, 11, 12, 0, 0, 0, time.UTC)
	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"true"}, schedulerPollingPolicy{
		AccountingWait: time.Second, PollInterval: time.Millisecond,
		UnavailableError: "scheduler status is unavailable",
		JobState:         func() schedulerQuery { return schedulerQuery{} },
		Accounting:       func() schedulerAccounting { return schedulerAccounting{Err: errors.New("accounting unavailable")} },
		Timing: schedulerTiming{
			Now:    func() time.Time { return now },
			Sleep:  func(delay time.Duration) { now = now.Add(2 * time.Second) },
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	})
	if result.ExitCode != 1 || result.Error != "scheduler status is unavailable" {
		t.Fatalf("result = %+v, want the unavailable outcome and non-zero exit", result)
	}
	if !result.OutcomeUnknown {
		t.Fatalf("result = %+v, want OutcomeUnknown", result)
	}
	if got := model.ResultStatus(result, true); got != "unknown" {
		t.Fatalf("ResultStatus() = %q, want unknown", got)
	}
}

func TestWaitForSchedulerResultUsesCancelMarkerWhenSchedulerForgetsJob(t *testing.T) {
	store := testStore()
	jobDir := t.TempDir()
	if err := RecordCancellation(jobDir); err != nil {
		t.Fatal(err)
	}
	queueQueries := 0
	result := waitForSchedulerResult(store, jobDir, "job-1", []string{"true"}, schedulerPollingPolicy{
		AccountingWait: -time.Second, PollInterval: time.Millisecond,
		UnavailableError: "scheduler status is unavailable",
		JobState: func() schedulerQuery {
			queueQueries++
			if queueQueries == 1 {
				return schedulerQuery{State: "running"}
			}
			return schedulerQuery{}
		},
		Accounting: func() schedulerAccounting { return schedulerAccounting{} },
	})
	if result.ExitCode == 0 || !model.IsCancelledError(result.Error) || result.OutcomeUnknown {
		t.Fatalf("result = %+v, want a known cancelled result", result)
	}
	if queueQueries != 2 {
		t.Fatalf("queue queries = %d, want the running report before the job disappeared", queueQueries)
	}
	if got := LoadSchedulerStatus(store, jobDir); got != model.StatusCancelled {
		t.Fatalf("scheduler status = %q, want %q", got, model.StatusCancelled)
	}
}

// TestWaitForSchedulerResultKeepsTheWrapperStartOverAccounting resolves a job
// from accounting after its wrapper recorded the start, as when a hung node
// is killed before the wrapper can finish or when the wrapper recorded a
// cancel: the persisted status and the result keep the hosts and start the
// wrapper recorded, so host and start filters still find the attempt, and
// the GPU count it found, so the attempt's GPU time stays known.
func TestWaitForSchedulerResultKeepsTheWrapperStartOverAccounting(t *testing.T) {
	for _, phase := range []string{"running", "cancelled"} {
		t.Run(phase, func(t *testing.T) {
			store := testStore()
			jobDir := t.TempDir()
			statusPath := filepath.Join(jobDir, "status.json")
			gpus := 2
			if err := store.WriteJSON(statusPath, WrapperStatus{Phase: phase, Hosts: []string{"gpu12"}, StartedAt: "2026-12-09T01:02:03Z", GPUs: &gpus, GPUsSource: GPUsFromSlurm}); err != nil {
				t.Fatal(err)
			}
			result := waitForSchedulerResult(store, jobDir, "job-1", []string{"train"}, schedulerPollingPolicy{
				AccountingWait: time.Second, PollInterval: time.Millisecond,
				JobState: func() schedulerQuery { return schedulerQuery{} },
				Accounting: func() schedulerAccounting {
					return schedulerAccounting{Status: WrapperStatus{Phase: "finished", ExitCode: 143, Error: "CANCELLED", FinishedAt: "2026-12-09T02:00:00Z"}, Resolved: true}
				},
			})
			if result.ExitCode != 143 || result.Error != "CANCELLED" || !slices.Equal(result.Hosts, []string{"gpu12"}) {
				t.Fatalf("result = %+v, want the accounting result on gpu12", result)
			}
			status, ok := LoadWrapperStatus(store, statusPath)
			want := WrapperStatus{Phase: "finished", ExitCode: 143, Error: "CANCELLED", Hosts: []string{"gpu12"}, StartedAt: "2026-12-09T01:02:03Z", FinishedAt: "2026-12-09T02:00:00Z", GPUs: &gpus, GPUsSource: GPUsFromSlurm}
			if !ok || !reflect.DeepEqual(status, want) {
				t.Fatalf("persisted status = %#v, ok=%v, want %#v", status, ok, want)
			}
		})
	}
}

func mustArrayWrapperScript(t *testing.T, jobs []model.JobSpec, taskVariable string) string {
	t.Helper()
	script, err := schedulerArrayWrapperScript(jobs, taskVariable)
	if err != nil {
		t.Fatal(err)
	}
	return script
}

// TestArrayWrapperRefusesATaskItCannotPlace: a scheduler array task without
// the job directory its environment should name, or without a valid ID or
// task ID, is an error, not a task run in a guessed directory or left out of
// the script to exit without a status.
func TestArrayWrapperRefusesATaskItCannotPlace(t *testing.T) {
	task := 1
	valid := model.JobSpec{ID: "job-1", ArrayTaskID: &task, Command: []string{"true"}, Environment: []string{model.EnvJobDir + "=/run/job-1"}}
	if _, err := schedulerArrayWrapperScript([]model.JobSpec{valid}, "TASK"); err != nil {
		t.Fatalf("a complete task: %v", err)
	}
	noDir := valid
	noDir.Environment = []string{"ROTARI_RUN_DIR=/run"}
	badID := valid
	badID.ID = "../job-1"
	noTask := valid
	noTask.ArrayTaskID = nil
	for name, job := range map[string]model.JobSpec{"no job directory": noDir, "invalid ID": badID, "no task ID": noTask} {
		script, err := schedulerArrayWrapperScript([]model.JobSpec{valid, job}, "TASK")
		if err == nil {
			t.Errorf("%s: no error; script:\n%s", name, script)
		}
	}
}

// arrayTaskEnvironment is the job directory variable the engine gives each
// scheduler array task (run.PrepareJobEnvironments).
func arrayTaskEnvironment(runDir, id string) []string {
	return []string{model.EnvJobDir + "=" + filepath.Join(runDir, id)}
}

// TestWaitForSchedulerResultWaitsForTheWrapperAfterATerminalQueueState
// checks that a terminal queue state does not settle the job while the
// wrapper's status or accounting may still appear (an NFS attribute cache,
// slurmdbd lag): the job settles from the wrapper when it appears within
// the accounting wait, and from the queue state only once the wait is over.
func TestWaitForSchedulerResultWaitsForTheWrapperAfterATerminalQueueState(t *testing.T) {
	for _, wrapperAppears := range []bool{true, false} {
		t.Run(fmt.Sprintf("wrapper appears=%t", wrapperAppears), func(t *testing.T) {
			jobDir := t.TempDir()
			statusPath := filepath.Join(jobDir, "status.json")
			now := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC)
			var waited time.Duration
			result := waitForSchedulerResult(testStore(), jobDir, "job-1", []string{"train"}, schedulerPollingPolicy{
				AccountingWait: 60 * time.Second, PollInterval: 10 * time.Second,
				UnavailableError: "scheduler status is unavailable",
				JobState:         func() schedulerQuery { return schedulerQuery{State: "failed", Terminal: true} },
				Accounting:       func() schedulerAccounting { return schedulerAccounting{} },
				Timing: schedulerTiming{
					Now: func() time.Time { return now },
					Sleep: func(delay time.Duration) {
						now = now.Add(delay)
						waited += delay
						if wrapperAppears && waited >= 20*time.Second {
							_ = state.WriteJSON(statusPath, WrapperStatus{Phase: "finished", ExitCode: 7, Hosts: []string{"node-3"}})
						}
					},
					Jitter: func(delay time.Duration) time.Duration { return delay },
				},
			})
			if wrapperAppears {
				if result.ExitCode != 7 || len(result.Hosts) != 1 || result.Hosts[0] != "node-3" {
					t.Fatalf("result = %+v, want the wrapper's exit code 7 and host", result)
				}
				return
			}
			if result.Error != "failed" || waited < 60*time.Second {
				t.Fatalf("result = %+v after %v, want the queue's failed state once the 60s wait is over", result, waited)
			}
		})
	}
}

// TestWaitForSchedulerResultKeepsATerminalQueueStateTheQueueForgets checks
// that a terminal queue state still settles the job when the queue purges it
// before the accounting wait ends, that the evidence keeps that state, and
// that a job the queue showed active again since does not end with it.
func TestWaitForSchedulerResultKeepsATerminalQueueStateTheQueueForgets(t *testing.T) {
	for _, test := range []struct {
		name        string
		states      []string
		wantError   string
		wantUnknown bool
	}{
		{name: "purged", states: []string{"running", "node_fail", ""}, wantError: "node_fail"},
		{name: "requeued, then purged", states: []string{"node_fail", "running", ""}, wantError: "unavailable", wantUnknown: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			now := time.Date(2026, time.December, 26, 12, 0, 0, 0, time.UTC)
			polls := 0
			result := waitForSchedulerResult(testStore(), t.TempDir(), "job-1", []string{"train"}, schedulerPollingPolicy{
				SlurmJobID: "123", AccountingWait: time.Minute, PollInterval: 10 * time.Second, UnavailableError: "unavailable",
				JobState: func() schedulerQuery {
					state := test.states[min(polls, len(test.states)-1)]
					polls++
					return schedulerQuery{State: state, Terminal: slurmTerminalStates[strings.ToUpper(state)]}
				},
				Accounting: func() schedulerAccounting { return schedulerAccounting{} },
				Timing: schedulerTiming{
					Now:    func() time.Time { return now },
					Sleep:  func(delay time.Duration) { now = now.Add(delay) },
					Jitter: func(delay time.Duration) time.Duration { return delay },
				},
			})
			if result.ExitCode != 1 || result.Error != test.wantError || result.OutcomeUnknown != test.wantUnknown {
				t.Fatalf("result = %+v, want error %q, unknown %t", result, test.wantError, test.wantUnknown)
			}
			if test.wantUnknown {
				return
			}
			if result.Slurm == nil || result.Slurm.Source != "squeue" || result.Slurm.Squeue == nil || result.Slurm.Squeue.State != test.wantError {
				t.Fatalf("evidence = %+v, want squeue's %s", result.Slurm, test.wantError)
			}
		})
	}
}

// A job still queued past its pending limit, counted from its recorded
// submission, is cancelled once and fails as not started; one that started
// before the limit, or has no limit, is never cancelled.
func TestWaitForSchedulerResultCancelsAJobPastItsPendingLimit(t *testing.T) {
	submitted := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name         string
		limit        string
		startsAfter  time.Duration
		wantCancelAt time.Duration
		// stop asks from the start to stop the job unstarted.
		stop string
		// accounted makes accounting report the cancelled job.
		accounted bool
	}{
		{name: "queued past the limit", limit: "10m", startsAfter: time.Hour, wantCancelAt: 10 * time.Minute},
		{name: "queued past the limit, cancelled in accounting", limit: "10m", startsAfter: time.Hour, wantCancelAt: 10 * time.Minute, accounted: true},
		{name: "asked to stop", stop: "used up", startsAfter: time.Hour, wantCancelAt: 0, accounted: true},
		{name: "asked to stop once started", stop: "used up", startsAfter: 0, wantCancelAt: -1},
		{name: "started in time", limit: "10m", startsAfter: 5 * time.Minute, wantCancelAt: -1},
		{name: "no limit", limit: "", startsAfter: time.Hour, wantCancelAt: -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := testStore()
			jobDir := t.TempDir()
			record := map[string]string{"submitted_at": submitted.Format(time.RFC3339)}
			if test.limit != "" {
				record["pending_limit"] = test.limit
			}
			if err := state.WriteJSON(filepath.Join(jobDir, "job.json"), record); err != nil {
				t.Fatal(err)
			}
			if test.stop != "" {
				if err := RequestUnstartedStop(store, jobDir, test.stop); err != nil {
					t.Fatal(err)
				}
			}
			now := submitted
			cancelledAt := time.Duration(-1)
			cancels := 0
			result := waitForSchedulerResult(store, jobDir, "job-1", []string{"probe"}, schedulerPollingPolicy{
				AccountingWait: time.Minute, PollInterval: 30 * time.Second, UnavailableError: "unavailable",
				Timing: schedulerTiming{Now: func() time.Time { return now }, Sleep: func(delay time.Duration) { now = now.Add(delay) }},
				JobState: func() schedulerQuery {
					elapsed := now.Sub(submitted)
					switch {
					case cancels > 0:
						return schedulerQuery{}
					case elapsed >= test.startsAfter+time.Minute:
						return schedulerQuery{}
					case elapsed >= test.startsAfter:
						return schedulerQuery{State: "running"}
					}
					return schedulerQuery{State: "pending", Reason: "Resources"}
				},
				Accounting: func() schedulerAccounting {
					if cancels > 0 {
						if test.accounted {
							return schedulerAccounting{Status: WrapperStatus{Phase: "cancelled", ExitCode: 1, Error: "cancelled"}, Resolved: true}
						}
						return schedulerAccounting{}
					}
					return schedulerAccounting{Status: WrapperStatus{Phase: "finished", ExitCode: 0}, Resolved: true}
				},
				Cancel: func() error {
					cancels++
					cancelledAt = now.Sub(submitted)
					return nil
				},
			})
			if test.wantCancelAt < 0 {
				if cancels != 0 || result.ExitCode != 0 {
					t.Fatalf("cancels = %d, result = %+v; want the job to run", cancels, result)
				}
				return
			}
			if cancels != 1 || cancelledAt < test.wantCancelAt || cancelledAt > test.wantCancelAt+30*time.Second {
				t.Fatalf("cancelled %d times, at %s; want once at %s", cancels, cancelledAt, test.wantCancelAt)
			}
			want := PendingLimitMessage("10m")
			if test.stop != "" {
				want = test.stop
			}
			if result.ExitCode != 1 || result.Error != want || result.OutcomeUnknown {
				t.Fatalf("result = %+v, want the failure %q", result, want)
			}
			if status, ok := LoadWrapperStatus(store, filepath.Join(jobDir, "status.json")); !ok || status.Phase != "finished" || status.Error != want {
				t.Fatalf("status.json = %+v, want the same failure", status)
			}
		})
	}
}
