package executor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestSubmitPBSJobWithFakePBS(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "qsub-args")
	writeExecutable(t, binDir, "qsub", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
printf '123.headnode\n'
`, argumentsPath))

	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })

	runDir := t.TempDir()
	job := model.JobSpec{ID: "abc123def", AttemptID: "att_run-1-abc123-0", LogMode: model.LogModeSeparate, Command: []string{"echo", "hello"}}
	metadata, err := submitPBSJob(testStore(), testLogf, runDir, job, []string{"-l select=1:ncpus=2"})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.PBSJobID != "123.headnode" {
		t.Fatalf("job id = %q, want 123.headnode", metadata.PBSJobID)
	}
	arguments, err := os.ReadFile(argumentsPath)
	if err != nil {
		t.Fatal(err)
	}
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-N\nrotari-abc123de", "-o\n" + filepath.Join(jobDir, state.StdoutFileName), "-e\n" + filepath.Join(jobDir, state.StderrFileName)} {
		if !strings.Contains(string(arguments), want+"\n") {
			t.Errorf("qsub arguments = %q, want %q", arguments, want)
		}
	}
	if !strings.Contains(string(arguments), "-V\n") {
		t.Fatalf("qsub arguments = %q, want default -V", arguments)
	}
	wrapper, err := os.ReadFile(filepath.Join(jobDir, "pbs-wrapper.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wrapper), "echo") {
		t.Fatalf("wrapper does not contain command: %s", wrapper)
	}
	data, err := os.ReadFile(filepath.Join(jobDir, "job.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["executor"] != "pbs" {
		t.Fatalf("job metadata executor = %v, want pbs", raw["executor"])
	}
	if _, ok := raw["executors"]; ok {
		t.Fatal("job metadata uses obsolete executors key")
	}
	job.ID = "none-job"
	job.EnvMode = model.EnvModeNone
	if _, err := submitPBSJob(testStore(), testLogf, runDir, job, nil); err != nil {
		t.Fatal(err)
	}
	arguments, err = os.ReadFile(argumentsPath)
	if err != nil || strings.Contains(string(arguments), "-V\n") {
		t.Fatalf("NONE qsub arguments = %q, err=%v; want no -V", arguments, err)
	}
}

func TestSubmitPBSJobFailureDoesNotRetryOrRecordJob(t *testing.T) {
	binDir := t.TempDir()
	callsPath := filepath.Join(t.TempDir(), "qsub-calls")
	writeExecutable(t, binDir, "qsub", fmt.Sprintf("#!/bin/sh\nprintf x >> %q\nprintf 'invalid queue\\n' >&2\nexit 1\n", callsPath))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	runDir := t.TempDir()
	job := model.JobSpec{ID: "job-1", Command: []string{"echo", "hello"}}
	if _, err := submitPBSJob(testStore(), testLogf, runDir, job, nil); err == nil {
		t.Fatal("submitPBSJob succeeded, want scheduler error")
	}
	calls, err := os.ReadFile(callsPath)
	if err != nil || string(calls) != "x" {
		t.Fatalf("qsub calls = %q, err=%v; want one call", calls, err)
	}
	if _, err := os.Stat(filepath.Join(runDir, job.ID, "job.json")); !os.IsNotExist(err) {
		t.Fatalf("job metadata exists after failed submission: %v", err)
	}
}

func TestSubmitPBSArrayWithFakePBS(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "qsub-array-args")
	writeExecutable(t, binDir, "qsub", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
printf '123[].server\n'
`, argumentsPath))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	runDir := t.TempDir()
	taskOne, taskTwo := 1, 2
	jobs := []model.JobSpec{
		{ID: "array-1", ArrayGroup: "array", ArrayTaskID: &taskOne, ArrayFirst: 1, ArrayLast: 2, Command: []string{"echo", "hello"}, Environment: []string{"ROTARI_ARRAY_TASK_ID=1", "ROTARI_JOB_DIR=" + filepath.Join(runDir, "array-1")}},
		{ID: "array-2", ArrayGroup: "array", ArrayTaskID: &taskTwo, ArrayFirst: 1, ArrayLast: 2, Command: []string{"echo", "hello"}, Environment: []string{"ROTARI_ARRAY_TASK_ID=2", "ROTARI_JOB_DIR=" + filepath.Join(runDir, "array-2")}},
	}
	handles, err := submitPBSArray(testStore(), testLogf, runDir, jobs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(handles) != 2 || handles[0].Native != "123.server[1]" || handles[1].Native != "123.server[2]" {
		t.Fatalf("handles = %#v", handles)
	}
	arguments, err := os.ReadFile(argumentsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(arguments), "-J\n1-2\n") {
		t.Fatalf("qsub arguments = %q", arguments)
	}
	if !strings.Contains(string(arguments), "-N\nrotari-array\n") {
		t.Fatalf("qsub arguments = %q, want the array named after its job", arguments)
	}
	if !strings.Contains(string(arguments), "-V\n") {
		t.Fatalf("qsub arguments = %q, want array default -V", arguments)
	}
	if !strings.Contains(string(arguments), "-o\n/dev/null\n") {
		t.Fatalf("qsub arguments = %q, want PBS output files disabled", arguments)
	}
	wrapper, err := os.ReadFile(filepath.Join(runDir, "array-pbs-array-wrapper.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wrapper), `case "$PBS_ARRAY_INDEX"`) {
		t.Fatalf("PBS wrapper missing array variable: %s", wrapper)
	}
	jobs[0].EnvMode = model.EnvModeNone
	jobs[1].EnvMode = model.EnvModeNone
	if _, err := submitPBSArray(testStore(), testLogf, runDir, jobs, nil); err != nil {
		t.Fatal(err)
	}
	arguments, err = os.ReadFile(argumentsPath)
	if err != nil || strings.Contains(string(arguments), "-V\n") {
		t.Fatalf("NONE array qsub arguments = %q, err=%v; want no -V", arguments, err)
	}
	wrapper, err = os.ReadFile(filepath.Join(runDir, "array-pbs-array-wrapper.sh"))
	if err != nil || !strings.Contains(string(wrapper), "env -i ") {
		t.Fatalf("NONE array wrapper = %q, err=%v; want clean task environment", wrapper, err)
	}
}

func TestPBSStatusCommandsWithFakePBS(t *testing.T) {
	binDir := t.TempDir()
	writeExecutable(t, binDir, "qstat", `#!/bin/sh
if [ "$1" = "-xf" ]; then
    printf '    exit_status = 1\n'
elif [ "$1" = "-f" ]; then
	printf '    job_state = Q\n    comment = Not Running: Insufficient amount of reso\n\turce: ngpus\n    etime = Wed Dec 16 10:00:00 2026\n'
else
    exit 1
fi
`)
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })

	active, err := pbsJobActive("123.headnode")
	if err != nil || !active {
		t.Fatalf("pbsJobActive = %v, %v; want true, nil", active, err)
	}
	state, reason, err := pbsJobState("123.headnode")
	if err != nil || state != "pending" || reason != "Not Running: Insufficient amount of resource: ngpus" {
		t.Fatalf("pbsJobState = %q, %q, %v; want pending, the comment joined across its wrapped line, nil", state, reason, err)
	}
	exitCode, _, ok, err := pbsAccounting("123.headnode")
	if err != nil || !ok || exitCode != 1 {
		t.Fatalf("pbsAccounting = %d, %v, %v; want 1, true, nil", exitCode, ok, err)
	}
}

// qstat -f exits non-zero for a job PBS no longer queues: Torque and OpenPBS
// without job history no longer know its ID, and OpenPBS with job history
// says it has finished. Either answers that the job has left the queue,
// unlike a failure to reach the server.
func TestPBSJobStateReadsUnknownJobAsLeftQueue(t *testing.T) {
	for _, test := range []struct {
		name    string
		stderr  string
		wantErr bool
	}{
		{name: "Torque purged job", stderr: "qstat: Unknown Job Id Error 123.headnode"},
		{name: "OpenPBS purged job", stderr: "qstat: Unknown Job Id 123.headnode"},
		{name: "OpenPBS finished job", stderr: "qstat: 123.headnode Job has finished, use -x or -H to obtain historical job information"},
		{name: "server unreachable", stderr: "Connection refused\nqstat: cannot connect to server headnode (errno=15010)", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			binDir := t.TempDir()
			writeExecutable(t, binDir, "qstat", fmt.Sprintf("#!/bin/sh\necho %s >&2\nexit 153\n", ShellQuote(test.stderr)))
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			state, _, err := pbsJobState("123.headnode")
			if state != "" || (err != nil) != test.wantErr {
				t.Fatalf("pbsJobState = %q, %v; want no state and error=%v", state, err, test.wantErr)
			}
		})
	}
}

// The OpenPBS records are trimmed from qstat -xf output of the OpenPBS
// container the scheduler integration workflow runs.
func TestPBSAccountingReadsTorqueAndOpenPBSRecords(t *testing.T) {
	for _, test := range []struct {
		name      string
		record    string
		wantCode  int
		wantError string
		wantOK    bool
	}{
		{name: "Torque exit status", record: "    job_state = C\n    exit_status = 3\n", wantCode: 3, wantOK: true},
		{name: "OpenPBS finished job", record: "    job_state = F\n    substate = 92\n    Exit_status = 4\n", wantCode: 4, wantOK: true},
		{name: "PBS kills the job by signal", record: "    job_state = F\n    substate = 93\n    Exit_status = 265\n", wantCode: 137, wantOK: true},
		{name: "shell reports a signal", record: "    job_state = C\n    exit_status = 139\n", wantCode: 139, wantOK: true},
		{name: "exit status above any signal", record: "    job_state = C\n    exit_status = 400\n", wantCode: 400, wantOK: true},
		{name: "OpenPBS job deleted while queued", record: "    job_state = F\n    Hold_Types = u\n    substate = 91\n    Variable_List = PBS_O_HOME=/home/u,\n", wantCode: 1, wantError: "cancelled", wantOK: true},
		{name: "OpenPBS job deleted while running", record: "    job_state = F\n    substate = 91\n    Exit_status = 271\n", wantCode: 271, wantError: "cancelled", wantOK: true},
		{name: "no record yet", record: "    job_state = Q\n    substate = 10\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			binDir := t.TempDir()
			writeExecutable(t, binDir, "qstat", fmt.Sprintf("#!/bin/sh\nprintf '%%s' %s\n", ShellQuote(test.record)))
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			exitCode, errorText, ok, err := pbsAccounting("8.server")
			if err != nil || ok != test.wantOK || exitCode != test.wantCode || errorText != test.wantError {
				t.Fatalf("pbsAccounting = %d, %q, %v, %v; want %d, %q, %v, nil", exitCode, errorText, ok, err, test.wantCode, test.wantError, test.wantOK)
			}
		})
	}
}

func TestPBSExecutorSuspendsAndResumesJob(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "qsig-args")
	writeExecutable(t, binDir, "qsig", fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$@\" >> %q\n", argumentsPath))
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })

	jobDir := t.TempDir()
	if err := state.WriteJSON(filepath.Join(jobDir, "job.json"), pbsJobMetadata{Executor: "pbs", PBSJobID: "123.headnode"}); err != nil {
		t.Fatal(err)
	}
	pbs := PBS{Store: testStore()}
	if err := pbs.Suspend(jobDir); err != nil {
		t.Fatal(err)
	}
	if err := pbs.Resume(jobDir); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(argumentsPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(args) != "-s\nsuspend\n123.headnode\n-s\nresume\n123.headnode\n" {
		t.Fatalf("qsig arguments = %q", args)
	}
}

func TestPBSReportsMissingSchedulerBinaries(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	jobDir := t.TempDir()
	if err := state.WriteJSON(filepath.Join(jobDir, "job.json"), pbsJobMetadata{Executor: "pbs", PBSJobID: "123.headnode"}); err != nil {
		t.Fatal(err)
	}
	pbs := PBS{Store: testStore()}
	if err := pbs.Suspend(jobDir); err == nil || !strings.Contains(err.Error(), "not installed on this host") {
		t.Fatalf("Suspend error = %v, want a hint that qsig is missing on this host", err)
	}
	if err := pbs.Cancel(jobDir); err == nil || !strings.Contains(err.Error(), "not installed on this host") {
		t.Fatalf("Cancel error = %v, want a hint that qdel is missing on this host", err)
	}
}

func TestWaitPBSJobUsesWrapperStatus(t *testing.T) {
	store := testStore()
	runDir := t.TempDir()
	job := pbsJobMetadata{Executor: "pbs", JobID: "job-1", Command: []string{"echo", "hi"}, PBSJobID: "123.headnode"}
	jobDir := filepath.Join(runDir, job.JobID)
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(jobDir, "status.json"), WrapperStatus{Phase: "finished", ExitCode: 7, Error: "failed"}); err != nil {
		t.Fatal(err)
	}

	result := waitPBSJob(store, runDir, job)
	if result.ExitCode != 7 || result.Error != "failed" {
		t.Fatalf("result = %+v, want exit 7 and failed", result)
	}
}

// TestSubmitPBSOneTaskArrayAsAJob submits an array of one task: qsub refuses
// "-J 1-1", as a range must grow, so the task goes as a plain job.
func TestSubmitPBSOneTaskArrayAsAJob(t *testing.T) {
	binDir := t.TempDir()
	argumentsPath := filepath.Join(t.TempDir(), "qsub-args")
	writeExecutable(t, binDir, "qsub", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
case " $* " in *" -J "*) echo 'fake qsub: the -J range must grow' >&2; exit 2 ;; esac
printf '123.server\n'
`, argumentsPath))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	runDir := t.TempDir()
	task := 3
	jobs := []model.JobSpec{{ID: "array-3", ArrayGroup: "array", ArrayTaskID: &task, ArrayFirst: 3, ArrayLast: 3, Command: []string{"echo", "hello"}, Environment: []string{"ROTARI_ARRAY_TASK_ID=3", "ROTARI_JOB_DIR=" + filepath.Join(runDir, "array-3")}}}
	pbs := NewPBS(testStore(), testLogf)
	handles, err := pbs.SubmitArray(runDir, jobs, []string{"-q", "short"})
	if err != nil {
		t.Fatal(err)
	}
	if len(handles) != 1 || handles[0].Native != "123.server" || handles[0].Job.ID != "array-3" {
		t.Fatalf("handles = %#v", handles)
	}
	if arguments, err := os.ReadFile(argumentsPath); err != nil || !strings.Contains(string(arguments), "-q\nshort\n") {
		t.Fatalf("qsub arguments = %q, %v", arguments, err)
	}
	if metadata, err := readPBSMetadata(testStore(), filepath.Join(runDir, "array-3")); err != nil || metadata.PBSJobID != "123.server" {
		t.Fatalf("job metadata = %+v, %v", metadata, err)
	}
	wrapper, err := os.ReadFile(filepath.Join(runDir, "array-3", "pbs-wrapper.sh"))
	if err != nil || !strings.Contains(string(wrapper), "ROTARI_ARRAY_TASK_ID='3'") {
		t.Fatalf("the wrapper does not set the task's environment (%v):\n%s", err, wrapper)
	}
	if _, err := pbs.SubmitArray(runDir, jobs, []string{"-J", "1-9"}); err == nil || !strings.Contains(err.Error(), "must not include -J") {
		t.Fatalf("an array option: error = %v", err)
	}
}
