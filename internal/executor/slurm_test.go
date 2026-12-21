package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestSubmitSlurmJobWithFakeSlurm(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "sbatch-args")
	writeExecutable(t, binDir, "sbatch", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
printf '12345;fake-host\n'
`, argumentsPath))
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })

	baseDir := t.TempDir()
	runDir := filepath.Join(baseDir, "projects", "demo", "runs", "run-1")
	job := model.JobSpec{ID: "abc123", AttemptID: "att_run-1-abc123-0", LogMode: model.LogModeSeparate, Command: []string{"echo", "hello"}}
	metadata, err := submitSlurmJob(testStore(), testLogf, runDir, job, []string{"-p short --cpus-per-task=2"})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.SlurmJobID != "12345" {
		t.Fatalf("job id = %q, want 12345", metadata.SlurmJobID)
	}
	if metadata.SubmittedAt == "" {
		t.Fatal("submitted_at is empty")
	}
	if !strings.Contains(metadata.Command[0], "echo") {
		t.Fatalf("unexpected command: %#v", metadata.Command)
	}
	wrapper, err := os.ReadFile(filepath.Join(runDir, "abc123", "attempts", "att_run-1-abc123-0", "slurm-wrapper.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wrapper), "echo") {
		t.Fatalf("wrapper does not contain command: %s", wrapper)
	}
	arguments, err := os.ReadFile(argumentsPath)
	if err != nil {
		t.Fatal(err)
	}
	wantShowCommand := "--job-name=rotari show att_run-1-abc123-0 (echo hello)"
	if !strings.Contains(string(arguments), wantShowCommand+"\n") {
		t.Fatalf("sbatch arguments = %q, want %q", arguments, wantShowCommand)
	}
	jobDir := filepath.Join(runDir, job.ID, "attempts", job.AttemptID)
	for _, want := range []string{"--output=" + filepath.Join(jobDir, state.StdoutFileName), "--error=" + filepath.Join(jobDir, state.StderrFileName)} {
		if !strings.Contains(string(arguments), want+"\n") {
			t.Errorf("sbatch arguments = %q, want %q", arguments, want)
		}
	}
	if !strings.Contains(string(arguments), "--export=ALL\n") {
		t.Fatalf("sbatch arguments = %q, want default --export=ALL", arguments)
	}
	job.ID = "none-job"
	job.EnvMode = model.EnvModeNone
	if _, err := submitSlurmJob(testStore(), testLogf, runDir, job, nil); err != nil {
		t.Fatal(err)
	}
	arguments, err = os.ReadFile(argumentsPath)
	if err != nil || !strings.Contains(string(arguments), "--export=NONE\n") {
		t.Fatalf("NONE sbatch arguments = %q, err=%v", arguments, err)
	}
}

func TestSlurmJobNameTruncatesCommandToSchedulerLimit(t *testing.T) {
	job := model.JobSpec{
		AttemptID: "att_run-1-job-0",
		Command:   []string{"python", strings.Repeat("あ", 80)},
	}
	got := schedulerJobName(job)
	if len(got) > schedulerMaxJobNameBytes {
		t.Fatalf("job name length = %d bytes, want at most %d: %q", len(got), schedulerMaxJobNameBytes, got)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("job name is not valid UTF-8: %q", got)
	}
	if !strings.HasPrefix(got, "rotari show "+job.AttemptID+" (python ") || !strings.HasSuffix(got, "...)") {
		t.Fatalf("job name = %q, want attempt, command preview, and truncation marker", got)
	}
}

func TestSlurmWithRunSettingsCopiesSubmissionPolicy(t *testing.T) {
	base := NewSlurm(testStore(), testLogf)
	configured, ok := base.WithRunSettings(RunSettings{SubmitInterval: 250 * time.Millisecond, SubmitRetryLimit: 4}).(Slurm)
	if !ok {
		t.Fatalf("configured executor = %T, want Slurm", configured)
	}
	if configured.SubmissionRetry.RetryLimit != 4 || configured.SubmissionInterval != 250*time.Millisecond || configured.SubmissionSpacing != schedulerSubmissionSpacing {
		t.Fatalf("configured Slurm = %#v", configured)
	}
	if base.SubmissionRetry.RetryLimit != schedulerSubmissionRetries.RetryLimit || base.SubmissionSpacing != schedulerSubmissionSpacing {
		t.Fatalf("base Slurm was mutated: %#v", base)
	}
}

func TestSubmitSlurmJobFailureDoesNotRetryOrRecordJob(t *testing.T) {
	binDir := t.TempDir()
	callsPath := filepath.Join(t.TempDir(), "sbatch-calls")
	writeExecutable(t, binDir, "sbatch", fmt.Sprintf("#!/bin/sh\nprintf x >> %q\nprintf 'invalid partition\\n' >&2\nexit 1\n", callsPath))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	runDir := t.TempDir()
	job := model.JobSpec{ID: "job-1", Command: []string{"echo", "hello"}}
	if _, err := submitSlurmJob(testStore(), testLogf, runDir, job, nil); err == nil {
		t.Fatal("submitSlurmJob succeeded, want scheduler error")
	}
	calls, err := os.ReadFile(callsPath)
	if err != nil || string(calls) != "x" {
		t.Fatalf("sbatch calls = %q, err=%v; want one call", calls, err)
	}
	if _, err := os.Stat(filepath.Join(runDir, job.ID, "job.json")); !os.IsNotExist(err) {
		t.Fatalf("job metadata exists after failed submission: %v", err)
	}
}

func TestSubmitSlurmJobRetriesTransientFailure(t *testing.T) {
	oldRetryPolicy := schedulerSubmissionRetries
	var sleeps []time.Duration
	schedulerSubmissionRetries = schedulerSubmissionRetryPolicy{
		RetryLimit: 2, InitialDelay: time.Second, MaxDelay: 30 * time.Second,
		Timing: schedulerTiming{
			Sleep:  func(delay time.Duration) { sleeps = append(sleeps, delay) },
			Jitter: func(delay time.Duration) time.Duration { return delay },
		},
	}
	t.Cleanup(func() { schedulerSubmissionRetries = oldRetryPolicy })

	binDir := t.TempDir()
	callsPath := filepath.Join(t.TempDir(), "sbatch-calls")
	script := fmt.Sprintf("#!/bin/sh\nprintf x >> %q\nif [ \"$(wc -c < %q)\" -eq 1 ]; then\n    printf 'controller unavailable\\n' >&2\n    exit 1\nfi\nprintf '12345;fake-host\\n'\n", callsPath, callsPath)
	writeExecutable(t, binDir, "sbatch", script)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var logs []string
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job-1", Command: []string{"echo", "hello"}}
	metadata, err := submitSlurmJob(testStore(), func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }, runDir, job, nil)
	if err != nil || metadata.SlurmJobID != "12345" {
		t.Fatalf("submitSlurmJob = %#v, %v; want job ID 12345", metadata, err)
	}
	calls, err := os.ReadFile(callsPath)
	if err != nil || string(calls) != "xx" {
		t.Fatalf("sbatch calls = %q, err=%v; want two calls", calls, err)
	}
	if !sameDurations(sleeps, []time.Duration{time.Second}) {
		t.Fatalf("retry sleeps = %v, want [1s]", sleeps)
	}
	if len(logs) != 2 || !strings.Contains(logs[0], "retry scheduler=slurm attempt=1/2 delay=1s") || !strings.Contains(logs[0], "controller unavailable") {
		t.Fatalf("submit logs = %q, want retry progress entry and submission entry", logs)
	}
}

// withDefaultSchedulerSubmissionRetries keeps the default retry count and
// backoff while recording the sleeps instead of taking them.
func withDefaultSchedulerSubmissionRetries(t *testing.T, sleep func(time.Duration)) {
	t.Helper()
	oldRetryPolicy := schedulerSubmissionRetries
	schedulerSubmissionRetries.Timing = schedulerTiming{
		Sleep:  sleep,
		Jitter: func(delay time.Duration) time.Duration { return delay },
	}
	t.Cleanup(func() { schedulerSubmissionRetries = oldRetryPolicy })
}

// TestSubmitSlurmJobOutlastsUnreadableConfiguration retries an sbatch that
// cannot read slurm.conf for a while, as when its shared mount stalls, by
// default.
func TestSubmitSlurmJobOutlastsUnreadableConfiguration(t *testing.T) {
	var sleeps []time.Duration
	withDefaultSchedulerSubmissionRetries(t, func(delay time.Duration) { sleeps = append(sleeps, delay) })

	binDir := t.TempDir()
	callsPath := filepath.Join(t.TempDir(), "sbatch-calls")
	script := fmt.Sprintf("#!/bin/sh\nprintf x >> %q\nif [ \"$(wc -c < %q)\" -le 5 ]; then\n    echo 'sbatch: error: Invalid user for SlurmUser slurm, ignored' >&2\n    echo 'sbatch: fatal: Unable to process configuration file' >&2\n    exit 1\nfi\nprintf '12345;fake-host\\n'\n", callsPath, callsPath)
	writeExecutable(t, binDir, "sbatch", script)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	metadata, err := submitSlurmJob(testStore(), testLogf, t.TempDir(), model.JobSpec{ID: "job-1", Command: []string{"echo", "hello"}}, nil)
	if err != nil || metadata.SlurmJobID != "12345" {
		t.Fatalf("submitSlurmJob = %#v, %v; want job ID 12345", metadata, err)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	if !sameDurations(sleeps, want) {
		t.Fatalf("retry sleeps = %v, want %v", sleeps, want)
	}
}

// TestSubmitSlurmJobWaitsForUnreachableSbatch retries while the PATH entry
// for sbatch is a symlink whose target cannot be reached.
func TestSubmitSlurmJobWaitsForUnreachableSbatch(t *testing.T) {
	binDir, slurmDir := t.TempDir(), filepath.Join(t.TempDir(), "slurm-bin")
	if err := os.Symlink(filepath.Join(slurmDir, "sbatch"), filepath.Join(binDir, "sbatch")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	var sleeps []time.Duration
	withDefaultSchedulerSubmissionRetries(t, func(delay time.Duration) {
		if len(sleeps) == 0 {
			if err := os.Mkdir(slurmDir, 0o755); err != nil {
				t.Error(err)
			}
			writeExecutable(t, slurmDir, "sbatch", "#!/bin/sh\nprintf '12345;fake-host\\n'\n")
		}
		sleeps = append(sleeps, delay)
	})

	metadata, err := submitSlurmJob(testStore(), testLogf, t.TempDir(), model.JobSpec{ID: "job-1", Command: []string{"echo", "hello"}}, nil)
	if err != nil || metadata.SlurmJobID != "12345" {
		t.Fatalf("submitSlurmJob = %#v, %v; want job ID 12345", metadata, err)
	}
	if !sameDurations(sleeps, []time.Duration{time.Second}) {
		t.Fatalf("retry sleeps = %v, want [1s]", sleeps)
	}
}

func TestSubmitSlurmArrayWithFakeSlurm(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "sbatch-array-args")
	writeExecutable(t, binDir, "sbatch", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
printf '54321;fake-host\n'
`, argumentsPath))
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath)

	runDir := filepath.Join(t.TempDir(), "runs", "run-1")
	taskOne, taskTwo := 1, 2
	jobs := []model.JobSpec{
		{ID: "array-1", ArrayGroup: "array", ArrayTaskID: &taskOne, ArrayFirst: 1, ArrayLast: 2, Command: []string{"echo", "hello"}, Environment: []string{"ROTARI_ARRAY_TASK_ID=1", "ROTARI_JOB_DIR=" + filepath.Join(runDir, "array-1")}},
		{ID: "array-2", ArrayGroup: "array", ArrayTaskID: &taskTwo, ArrayFirst: 1, ArrayLast: 2, Command: []string{"echo", "hello"}, Environment: []string{"ROTARI_ARRAY_TASK_ID=2", "ROTARI_JOB_DIR=" + filepath.Join(runDir, "array-2")}},
	}
	handles, err := submitSlurmArray(testStore(), testLogf, runDir, jobs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(handles) != 2 || handles[0].Native != "54321_1" || handles[1].Native != "54321_2" {
		t.Fatalf("handles = %#v", handles)
	}
	arguments, err := os.ReadFile(argumentsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(arguments), "--array=1-2\n") {
		t.Fatalf("sbatch arguments = %q, want native array range", arguments)
	}
	if !strings.Contains(string(arguments), "--job-name=rotari:array\n") {
		t.Fatalf("sbatch arguments = %q, want the array named after its job", arguments)
	}
	if !strings.Contains(string(arguments), "--export=ALL\n") {
		t.Fatalf("sbatch arguments = %q, want array default --export=ALL", arguments)
	}
	if !strings.Contains(string(arguments), "--output=/dev/null\n") || !strings.Contains(string(arguments), "--error=/dev/null\n") {
		t.Fatalf("sbatch arguments = %q, want Slurm output files disabled", arguments)
	}
	wrapper, err := os.ReadFile(filepath.Join(runDir, "array-array-wrapper.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wrapper), "ROTARI_ARRAY_TASK_ID='1'") || !strings.Contains(string(wrapper), "job_dir='"+filepath.Join(runDir, "array-1")+"'") || strings.Contains(string(wrapper), `job_dir="$ROTARI_JOB_DIR"`) {
		t.Fatalf("array wrapper missing task environment: %s", wrapper)
	}
	jobs[0].EnvMode = model.EnvModeNone
	jobs[1].EnvMode = model.EnvModeNone
	if _, err := submitSlurmArray(testStore(), testLogf, runDir, jobs, nil); err != nil {
		t.Fatal(err)
	}
	arguments, err = os.ReadFile(argumentsPath)
	if err != nil || !strings.Contains(string(arguments), "--export=NONE\n") {
		t.Fatalf("NONE array sbatch arguments = %q, err=%v", arguments, err)
	}
	wrapper, err = os.ReadFile(filepath.Join(runDir, "array-array-wrapper.sh"))
	if err != nil || !strings.Contains(string(wrapper), "env -i ") {
		t.Fatalf("NONE array wrapper = %q, err=%v; want clean task environment", wrapper, err)
	}
}

func TestSubmitSlurmSparseArrayWithFakeSlurm(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "sbatch-sparse-array-args")
	writeExecutable(t, binDir, "sbatch", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
printf '54321;fake-host\n'
`, argumentsPath))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	runDir := filepath.Join(t.TempDir(), "runs", "run-1")
	taskOne, taskThree, taskFour := 1, 3, 4
	jobs := []model.JobSpec{
		{ID: "array-1", ArrayGroup: "array", ArrayTaskID: &taskOne, ArrayFirst: 1, ArrayLast: 4, Command: []string{"echo", "hello"}, Environment: arrayTaskEnvironment(runDir, "array-1")},
		{ID: "array-3", ArrayGroup: "array", ArrayTaskID: &taskThree, ArrayFirst: 1, ArrayLast: 4, Command: []string{"echo", "hello"}, Environment: arrayTaskEnvironment(runDir, "array-3")},
		{ID: "array-4", ArrayGroup: "array", ArrayTaskID: &taskFour, ArrayFirst: 1, ArrayLast: 4, Command: []string{"echo", "hello"}, Environment: arrayTaskEnvironment(runDir, "array-4")},
	}
	if _, err := submitSlurmArray(testStore(), testLogf, runDir, jobs, nil); err != nil {
		t.Fatal(err)
	}
	arguments, err := os.ReadFile(argumentsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(arguments), "--array=1,3,4\n") {
		t.Fatalf("sbatch arguments = %q, want sparse native array", arguments)
	}
}

func TestSlurmStatusCommandsWithFakeSlurm(t *testing.T) {
	binDir := t.TempDir()
	writeExecutable(t, binDir, "squeue", "#!/bin/sh\nprintf 'PENDING|QOSMaxJobsPerUserLimit\\n'\n")
	writeExecutable(t, binDir, "sacct", "#!/bin/sh\nprintf 'FAILED|1:0\\n'\n")
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })

	active, err := slurmJobActive("12345")
	if err != nil || !active {
		t.Fatalf("slurmJobActive = %v, %v; want true, nil", active, err)
	}
	state, reason, err := slurmJobState("12345")
	if err != nil || state != "pending" || reason != "QOSMaxJobsPerUserLimit" {
		t.Fatalf("slurmJobState = %q, %q, %v; want pending, QOSMaxJobsPerUserLimit, nil", state, reason, err)
	}
	record := slurmAccounting("12345")
	if record.Err != nil || !record.Resolved || record.Status.ExitCode != 1 || record.Status.Phase != "failed" {
		t.Fatalf("slurmAccounting = %+v; want exit 1, failed, resolved, no error", record)
	}
}

func TestWaitSlurmJobUsesWrapperStatus(t *testing.T) {
	store := testStore()
	runDir := t.TempDir()
	job := slurmJobMetadata{Executor: "slurm", JobID: "job-1", Command: []string{"echo", "hi"}, SlurmJobID: "12345"}
	jobDir := filepath.Join(runDir, job.JobID)
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(jobDir, "status.json"), WrapperStatus{Phase: "finished", ExitCode: 8, Error: "failed", Hosts: []string{"compute-01", "compute-02"}}); err != nil {
		t.Fatal(err)
	}

	result := waitSlurmJob(store, runDir, job)
	if result.ExitCode != 8 || result.Error != "failed" || len(result.Hosts) != 2 || result.Hosts[1] != "compute-02" {
		t.Fatalf("result = %+v, want exit 8 and failed", result)
	}
}

func TestSlurmAccountingKeepsUnknownAllocationFactsUnknown(t *testing.T) {
	signal := parseSlurmAccounting([]byte("FAILED|0:9|ks602|1"))
	if signal.Status.ExitCode != 137 || signal.Slurm.SacctExitCode != "0:9" {
		t.Errorf("signal accounting lost the raw or shell exit code: %+v", signal)
	}
	for _, row := range []string{"FAILED|1:0", "FAILED|1:0|None assigned|", "FAILED|1:0|Unknown|Unknown", "FAILED|1:0|gpu[1-2]|-1"} {
		record := parseSlurmAccounting([]byte(row))
		if !record.Resolved || record.Status.ExitCode != 1 || record.Slurm.ElapsedSeconds != nil || record.Slurm.SingleNode() != "" {
			t.Errorf("%s: %+v", row, record)
		}
	}
}

func TestWaitSlurmJobFailureBoundariesWithFakeSlurm(t *testing.T) {
	store := testStore()
	oldAccountingWait := slurmAccountingWait
	oldPollInterval := slurmPollInterval
	slurmAccountingWait = 20 * time.Millisecond
	slurmPollInterval = time.Millisecond
	t.Cleanup(func() {
		slurmAccountingWait = oldAccountingWait
		slurmPollInterval = oldPollInterval
	})

	for _, testCase := range []struct {
		name       string
		statusJSON string
		squeue     string
		squeueCode int
		sacct      string
		sacctCode  int
		wantCode   int
		wantError  string
		wantSource string
	}{
		{
			name:       "accounting and wrapper unavailable",
			squeue:     "",
			sacctCode:  1,
			wantCode:   1,
			wantError:  "Slurm accounting result and wrapper status are unavailable",
			wantSource: "unavailable",
		},
		{
			name:   "squeue confirmed node failure before accounting was available",
			squeue: "NODE_FAIL", sacctCode: 1, wantCode: 1, wantError: "node_fail", wantSource: "squeue",
		},
		{
			name:       "squeue fails like a down slurmctld falls back to accounting",
			squeueCode: 1,
			sacct:      "FAILED|7:0\n",
			wantCode:   7,
			wantError:  "failed",
		},
		{
			name:       "corrupted wrapper status falls back to accounting",
			statusJSON: "{not-json",
			squeue:     "",
			sacct:      "FAILED|7:0\n",
			wantCode:   7,
			wantError:  "failed",
		},
		{
			name:      "accounting names the signal that ended the job",
			squeue:    "",
			sacct:     "FAILED|0:6",
			wantCode:  134,
			wantError: "failed",
		},
		{
			name:      "accounting keeps the exit code over a signal",
			squeue:    "",
			sacct:     "FAILED|2:15",
			wantCode:  2,
			wantError: "failed",
		},
		{
			name:      "accounting code that is not a signal number",
			squeue:    "",
			sacct:     "OUT_OF_MEMORY|0:125",
			wantCode:  1,
			wantError: "out_of_memory",
		},
		{
			name:      "node failure without a code",
			squeue:    "",
			sacct:     "NODE_FAIL|0:0",
			wantCode:  1,
			wantError: "node_fail",
		},
		{
			name:      "cancelled while running names its signal",
			squeue:    "",
			sacct:     "CANCELLED by 22156|0:15",
			wantCode:  143,
			wantError: "cancelled",
		},
		{
			name:      "cancelled while pending reports exit code zero",
			squeue:    "",
			sacct:     "CANCELLED by 22156|0:0\n",
			wantCode:  1,
			wantError: "cancelled",
		},
		{
			name:      "timeout without an exit code",
			squeue:    "",
			sacct:     "TIMEOUT|0:0\n",
			wantCode:  1,
			wantError: "timeout",
		},
		{
			name:       "scheduler gone but wrapper finished",
			statusJSON: `{"phase":"finished","exit_code":3,"error":"wrapper-failed"}`,
			squeue:     "",
			sacctCode:  1,
			wantCode:   3,
			wantError:  "wrapper-failed",
			wantSource: "wrapper",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			binDir := t.TempDir()
			if testCase.squeueCode == 0 {
				writeExecutable(t, binDir, "squeue", fmt.Sprintf("#!/bin/sh\nprintf '%%s' %q\n", testCase.squeue))
			} else {
				writeExecutable(t, binDir, "squeue", fmt.Sprintf("#!/bin/sh\nprintf '%%s' %q\nexit %d\n", testCase.squeue, testCase.squeueCode))
			}
			if testCase.sacctCode == 0 {
				writeExecutable(t, binDir, "sacct", fmt.Sprintf("#!/bin/sh\nprintf '%%s' %q\n", testCase.sacct))
			} else {
				writeExecutable(t, binDir, "sacct", fmt.Sprintf("#!/bin/sh\nprintf '%%s' %q\nexit %d\n", testCase.sacct, testCase.sacctCode))
			}
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			runDir := t.TempDir()
			job := slurmJobMetadata{Executor: "slurm", JobID: "job-1", Command: []string{"echo", "hi"}, SlurmJobID: "12345"}
			jobDir := filepath.Join(runDir, job.JobID)
			if err := os.MkdirAll(jobDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if testCase.statusJSON != "" {
				if err := os.WriteFile(filepath.Join(jobDir, "status.json"), []byte(testCase.statusJSON), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			result := waitSlurmJob(store, runDir, job)
			if result.ExitCode != testCase.wantCode || result.Error != testCase.wantError {
				t.Fatalf("result = %+v, want exit %d error %q", result, testCase.wantCode, testCase.wantError)
			}
			evidence := result.Slurm
			if evidence == nil || evidence.JobID != job.SlurmJobID || !reflect.DeepEqual(ReadSchedulerSnapshot(store, jobDir).Slurm, evidence) {
				t.Fatalf("lost Slurm identity/observations: result=%+v, saved=%+v", evidence, ReadSchedulerSnapshot(store, jobDir))
			}
			if testCase.wantSource == "wrapper" {
				if evidence.Squeue != nil || evidence.Sacct != nil || evidence.WrapperExitCode == nil || *evidence.WrapperExitCode != testCase.wantCode {
					t.Fatalf("unexpected wrapper evidence: %+v", evidence)
				}
				return
			}
			if evidence.Squeue == nil || evidence.Sacct == nil || evidence.WrapperExitCode != nil {
				t.Fatalf("unexpected scheduler evidence: %+v", evidence)
			}
			switch testCase.wantSource {
			case "unavailable":
				if _, known := result.KnownExitCode(); known || model.ResultStatus(result, true) != "unknown" || evidence.Squeue.State != "missing" || evidence.Sacct.State != "unavailable" || evidence.Sacct.Error == "" {
					t.Fatalf("unproven outcome/evidence: %+v, squeue=%+v, sacct=%+v", result, evidence.Squeue, evidence.Sacct)
				}
			case "squeue":
				if _, known := result.KnownExitCode(); known || model.ResultStatus(result, true) != "failed" || evidence.Squeue.State != testCase.wantError {
					t.Fatalf("terminal squeue state is proof of failure, not of an exit code: %+v", result)
				}
			default:
				if evidence.Sacct.State != testCase.wantError || evidence.Source != "sacct" || (testCase.squeueCode != 0 && evidence.Squeue.Error == "") {
					t.Fatalf("accounting result/evidence: %+v, squeue=%+v, sacct=%+v", result, evidence.Squeue, evidence.Sacct)
				}
			}
		})
	}
}

func TestWaitSlurmJobUsesWrapperStatusAfterSchedulerStillRunning(t *testing.T) {
	store := testStore()
	oldAccountingWait := slurmAccountingWait
	oldPollInterval := slurmPollInterval
	slurmAccountingWait = 20 * time.Millisecond
	slurmPollInterval = time.Millisecond
	t.Cleanup(func() {
		slurmAccountingWait = oldAccountingWait
		slurmPollInterval = oldPollInterval
	})

	runDir := t.TempDir()
	job := slurmJobMetadata{Executor: "slurm", JobID: "job-1", Command: []string{"echo", "hi"}, SlurmJobID: "12345"}
	jobDir := filepath.Join(runDir, job.JobID)
	if err := os.MkdirAll(jobDir, 0o700); err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(jobDir, "status.json")

	binDir := t.TempDir()
	writeExecutable(t, binDir, "squeue", fmt.Sprintf(`#!/bin/sh
printf 'RUNNING\n'
cat > %q <<'JSON'
{"phase":"finished","exit_code":4,"error":"wrapper-finished"}
JSON
`, statusPath))
	writeExecutable(t, binDir, "sacct", "#!/bin/sh\nexit 1\n")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	result := waitSlurmJob(store, runDir, job)
	if result.ExitCode != 4 || result.Error != "wrapper-finished" {
		t.Fatalf("result = %+v, want wrapper status after scheduler running", result)
	}
	if got := LoadSchedulerStatus(store, jobDir); got != "running" {
		t.Fatalf("scheduler status = %q, want running", got)
	}
}

// sacct still reports a job that squeue cannot show, for example while
// slurmctld is overloaded, as RUNNING; that is not a result.
func TestWaitSlurmJobKeepsWaitingWhileAccountingReportsActive(t *testing.T) {
	store := testStore()
	oldAccountingWait := slurmAccountingWait
	oldPollInterval := slurmPollInterval
	slurmAccountingWait = 20 * time.Millisecond
	slurmPollInterval = time.Millisecond
	t.Cleanup(func() {
		slurmAccountingWait = oldAccountingWait
		slurmPollInterval = oldPollInterval
	})

	for _, testCase := range []struct {
		name       string
		squeueCode int
		sacct      string
		wantState  string
	}{
		{name: "squeue fails while running", squeueCode: 1, sacct: "RUNNING|0:0", wantState: "running"},
		{name: "squeue empty while running", sacct: "RUNNING|0:0", wantState: "running"},
		{name: "squeue fails while pending", squeueCode: 1, sacct: "PENDING|0:0", wantState: "pending"},
		{name: "squeue fails while requeued", squeueCode: 1, sacct: "REQUEUED|0:0", wantState: "requeued"},
		{name: "squeue fails while suspended", squeueCode: 1, sacct: "SUSPENDED|0:0", wantState: "suspended"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runDir := t.TempDir()
			job := slurmJobMetadata{Executor: "slurm", JobID: "job-1", Command: []string{"echo", "hi"}, SlurmJobID: "12345"}
			jobDir := filepath.Join(runDir, job.JobID)
			if err := os.MkdirAll(jobDir, 0o700); err != nil {
				t.Fatal(err)
			}
			statusPath := filepath.Join(jobDir, "status.json")
			countPath := filepath.Join(t.TempDir(), "sacct-count")

			binDir := t.TempDir()
			writeExecutable(t, binDir, "squeue", fmt.Sprintf("#!/bin/sh\nexit %d\n", testCase.squeueCode))
			writeExecutable(t, binDir, "sacct", fmt.Sprintf(`#!/bin/sh
echo x >> %q
if [ "$(wc -l < %q)" -ge 3 ]; then
    printf '%%s\n' '{"phase":"finished","exit_code":5,"error":"wrapper-finished"}' > %q
fi
printf '%%s\n' %q
`, countPath, countPath, statusPath, testCase.sacct))
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			result := waitSlurmJob(store, runDir, job)
			if result.ExitCode != 5 || result.Error != "wrapper-finished" {
				t.Fatalf("result = %+v, want the wrapper result after accounting reported %s", result, testCase.sacct)
			}
			if got := LoadSchedulerStatus(store, jobDir); got != testCase.wantState {
				t.Fatalf("scheduler status = %q, want %q", got, testCase.wantState)
			}
		})
	}
}

// The 2026-12-10 report, replayed through squeue and sacct: both failed to
// read the Slurm configuration for longer than the accounting wait, and the
// running job must still get the result its wrapper writes afterwards.
func TestWaitSlurmJobKeepsWaitingWhileSlurmCommandsFail(t *testing.T) {
	store := testStore()
	oldAccountingWait := slurmAccountingWait
	oldPollInterval := slurmPollInterval
	slurmAccountingWait = 20 * time.Millisecond
	slurmPollInterval = time.Millisecond
	t.Cleanup(func() {
		slurmAccountingWait = oldAccountingWait
		slurmPollInterval = oldPollInterval
	})

	runDir := t.TempDir()
	job := slurmJobMetadata{Executor: "slurm", JobID: "job-1", Command: []string{"train"}, SlurmJobID: "19792185"}
	jobDir := filepath.Join(runDir, job.JobID)
	if err := os.MkdirAll(jobDir, 0o700); err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(jobDir, "status.json")
	countPath := filepath.Join(t.TempDir(), "squeue-count")
	binDir := t.TempDir()
	writeExecutable(t, binDir, "squeue", fmt.Sprintf(`#!/bin/sh
echo x >> %q
if [ "$(wc -l < %q)" -ge 8 ]; then
    printf '%%s\n' '{"phase":"finished","exit_code":0}' > %q
fi
echo 'squeue: error: Invalid user for SlurmUser slurm, ignored' >&2
echo 'squeue: fatal: Unable to process configuration file' >&2
exit 1
`, countPath, countPath, statusPath))
	writeExecutable(t, binDir, "sacct", "#!/bin/sh\necho 'sacct: fatal: Unable to process configuration file' >&2\nexit 1\n")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	result := waitSlurmJob(store, runDir, job)
	if result.ExitCode != 0 || result.Error != "" {
		t.Fatalf("result = %+v, want the wrapper's success after squeue and sacct recover", result)
	}
}

// squeue exits non-zero with "Invalid job id specified" once slurmctld has
// forgotten an ended job. Unlike a failure to reach slurmctld, that answers
// that the job has left the queue.
func TestSlurmJobStateReadsInvalidJobIDAsLeftQueue(t *testing.T) {
	for _, test := range []struct {
		name    string
		stderr  string
		wantErr bool
	}{
		{name: "purged job", stderr: "slurm_load_jobs error: Invalid job id specified"},
		{name: "controller timeout", stderr: "slurm_load_jobs error: Socket timed out on send/recv operation", wantErr: true},
		{name: "configuration unreadable", stderr: "squeue: fatal: Unable to process configuration file", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			binDir := t.TempDir()
			writeExecutable(t, binDir, "squeue", fmt.Sprintf("#!/bin/sh\necho %s >&2\nexit 1\n", ShellQuote(test.stderr)))
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			state, _, err := slurmJobState("12345")
			if state != "" || (err != nil) != test.wantErr {
				t.Fatalf("slurmJobState = %q, %v; want no state and error=%v", state, err, test.wantErr)
			}
		})
	}
}

func TestParseSlurmExitCode(t *testing.T) {
	cases := map[string]int{"0:0": 0, "1:0": 1, "2:15": 2, "invalid": 1, "0:9": 137, "0:6": 134, "0:11": 139, "0:125": 0, "0:invalid": 0}
	for input, want := range cases {
		if got := parseSlurmExitCode(input); got != want {
			t.Errorf("parseSlurmExitCode(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestSubmitSlurmArrayPassesArrayConcurrency(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "sbatch-throttled-array-args")
	writeExecutable(t, binDir, "sbatch", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
printf '54321;fake-host\n'
`, argumentsPath))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	runDir := filepath.Join(t.TempDir(), "runs", "run-1")
	for _, test := range []struct {
		tasks []int
		want  string
	}{
		{tasks: []int{0, 1, 2}, want: "--array=0-2%2\n"},
		{tasks: []int{0, 2}, want: "--array=0,2%2\n"},
	} {
		jobs := make([]model.JobSpec, 0, len(test.tasks))
		for _, task := range test.tasks {
			task := task
			id := fmt.Sprintf("array-%d", task)
			jobs = append(jobs, model.JobSpec{ID: id, ArrayGroup: "array", ArrayTaskID: &task, ArrayFirst: 0, ArrayLast: 2, ArrayConcurrency: 2, Command: []string{"true"}, Environment: arrayTaskEnvironment(runDir, id)})
		}
		if _, err := submitSlurmArray(testStore(), testLogf, runDir, jobs, nil); err != nil {
			t.Fatal(err)
		}
		arguments, err := os.ReadFile(argumentsPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(arguments), test.want) {
			t.Fatalf("sbatch arguments = %q, want %q", arguments, test.want)
		}
	}
	if !(Slurm{}).SupportsArrayThrottle() {
		t.Fatal("Slurm must report that it limits native arrays")
	}
}
