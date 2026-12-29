package executor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

const condorTestAttempt = "att_run-1-job-1-0"

// condorTestAd is the JSON a condor query prints for job 12.0 of the test
// attempt, with the attributes in extra.
func condorTestAd(extra string) string {
	return `[{"ClusterId": 12, "ProcId": 0, "RotariAttemptID": "` + condorTestAttempt + `", "GlobalJobId": "me@login1#12.0#1798512358", ` + extra + `}]`
}

// fakeCondor puts condor commands on PATH: each logs its arguments, and the
// queries print the files queue and history of the returned directory.
func fakeCondor(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logged := "#!/bin/sh\necho \"$(basename \"$0\") $*\" >> '" + dir + "/log'\n"
	writeExecutable(t, dir, "condor_submit", logged+"echo 'WARNING: something' >&2\necho '12.0 - 12.0'\n")
	writeExecutable(t, dir, "condor_q", logged+"cat '"+dir+"/queue' 2>/dev/null || true\n")
	writeExecutable(t, dir, "condor_history", logged+"cat '"+dir+"/history' 2>/dev/null || printf '[\\n]\\n'\n")
	for _, name := range []string{"condor_suspend", "condor_continue"} {
		writeExecutable(t, dir, name, logged)
	}
	writeExecutable(t, dir, "condor_rm", logged+"[ ! -f '"+dir+"/rm-fails' ] || { rm '"+dir+"/rm-fails'; echo 'schedd is busy' >&2; exit 1; }\nrm -f '"+dir+"/queue'\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func condorTestJob() model.JobSpec {
	return model.JobSpec{ID: "job-1", AttemptID: condorTestAttempt, Command: []string{"echo", "hello"}, LogMode: model.LogModeSeparate}
}

func TestCondorSubmitRecordsJobAndSchedd(t *testing.T) {
	dir := fakeCondor(t)
	writeTestFile(t, filepath.Join(dir, "queue"), condorTestAd(`"JobStatus": 1`))
	condor := NewCondor(testStore(), testLogf)
	condor.SubmissionSpacing = newSchedulerSubmissionGate(0)
	runDir, job := t.TempDir(), condorTestJob()
	handle, err := condor.Submit(runDir, job, []string{"request_gpus=1 +ProjectName='\"lab\"'", "requirements='Memory > 1 || true'"})
	if err != nil {
		t.Fatal(err)
	}
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := readCondorMetadata(testStore(), jobDir)
	if err != nil || handle.Native != "12.0" || metadata.CondorJobID != "12.0" || metadata.Schedd != "me@login1" || metadata.AttemptID != job.AttemptID {
		t.Fatalf("handle %+v, metadata %+v, %v", handle, metadata, err)
	}
	description, err := os.ReadFile(filepath.Join(jobDir, "condor.sub"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"executable = " + filepath.Join(jobDir, condorWrapperName) + "\n", "output = " + filepath.Join(jobDir, state.StdoutFileName) + "\n",
		"should_transfer_files = NO\n", "getenv = true\n", "request_gpus = 1\n", "+ProjectName = \"lab\"\n",
		"MY.RotariAttemptID = \"" + job.AttemptID + "\"\n", "periodic_remove = " + condorEnded + "\n",
		"requirements = " + condorNotStarted + " && (Memory > 1 || true)\nqueue\n",
	} {
		if !strings.Contains(string(description), want) {
			t.Errorf("submit description lacks %q:\n%s", want, description)
		}
	}

	for _, action := range []struct {
		run  func(string) error
		want string
	}{
		{condor.Suspend, "condor_suspend"}, {condor.Resume, "condor_continue"}, {condor.Cancel, "condor_rm"},
	} {
		if err := action.run(jobDir); err != nil {
			t.Fatal(err)
		}
		if log, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.HasSuffix(string(log), action.want+" -name me@login1 12.0\n") {
			t.Errorf("commands = %s; want %s for the job's schedd last", log, action.want)
		}
	}
	if _, err := condor.Reattach(runDir, job); err != nil {
		t.Errorf("reattach: %v", err)
	}
}

func TestCondorSubmitRemovesAJobItCannotIdentify(t *testing.T) {
	dir := fakeCondor(t)
	writeTestFile(t, filepath.Join(dir, "queue"), strings.Replace(condorTestAd(`"JobStatus": 1`), condorTestAttempt, "att_other", 1))
	condor := NewCondor(testStore(), nil)
	condor.SubmissionSpacing = newSchedulerSubmissionGate(0)
	_, err := condor.Submit(t.TempDir(), condorTestJob(), nil)
	if err == nil || !strings.Contains(err.Error(), "schedd could not be identified") || !strings.Contains(err.Error(), "rotari removed it") {
		t.Fatalf("err = %v", err)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.Contains(string(log), "condor_rm 12.0") {
		t.Fatalf("the job was left behind: %s", log)
	}
}

func TestCondorDescriptionTakesTextLiterally(t *testing.T) {
	job := condorTestJob()
	job.Name, job.EnvMode, job.LogMode = `a $(HOME) "b"`, model.EnvModeNone, model.LogModeMerge
	description, err := condorDescription(job, "/base $X/it's", "/work", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"output = /base $(DOLLAR)X/it's/output\n", "error = /base $(DOLLAR)X/it's/output\n",
		`batch_name = a $(DOLLAR)(HOME) "b" (rotari show ` + job.AttemptID + ")\n", "getenv = false\n",
	} {
		if !strings.Contains(description, want) {
			t.Errorf("description lacks %q:\n%s", want, description)
		}
	}
	for _, directory := range []string{"/work\nqueue 9", `/work\`, "/work "} {
		if _, err := condorDescription(job, "/base", directory, nil); err == nil {
			t.Errorf("working directory %q was accepted", directory)
		}
	}
}

func TestCondorOptionsRefusesWhatRotariSets(t *testing.T) {
	for _, option := range []string{
		"output=x", "Error=x", "executable=x", "+Cmd=x", "MY.Iwd=x", "my.PeriodicRemove=false", "periodic_remove=false",
		"getenv=false", "environment=A=1", "should_transfer_files=YES", "transfer_input_files=x", "TransferOutput=x", "stream_output=true",
		"max_retries=3", "JobMaxRetries=3", "on_exit_remove=false", "docker_image=x", "+Requirements=true", "requirements=", "+RotariAttemptID=x",
		"-name other", "-append x=y", "request_cpus", "'request_memory = 1'", "queue=3", "'rank=1\nqueue'", `'rank=1\'`,
	} {
		if commands, err := CondorOptions([]string{option}); err == nil {
			t.Errorf("option %q was accepted as %+v", option, commands)
		}
	}
	commands, err := CondorOptions([]string{"request_cpus=4 'request_memory=16 GB'", "+WantGPU=true", "accounting_group=lab", "hold=true"})
	if err != nil || len(commands) != 5 || commands[1].Value != "16 GB" {
		t.Fatalf("commands = %+v, %v", commands, err)
	}
}

func TestParseCondorJobID(t *testing.T) {
	if id, err := parseCondorJobID("12.0 - 12.0\n"); err != nil || id != "12.0" {
		t.Errorf("id = %q, %v", id, err)
	}
	for _, output := range []string{"", "12.0 - 12.4", "1 job(s) submitted to cluster 12.", "12"} {
		if id, err := parseCondorJobID(output); err == nil {
			t.Errorf("%q gave %q", output, id)
		}
	}
}

func TestParseCondorAdChecksTheJob(t *testing.T) {
	for _, empty := range []string{"", "\n", "[\n]\n"} {
		if _, ok, err := parseCondorAd([]byte(empty), "12.0", condorTestAttempt); ok || err != nil {
			t.Errorf("%q = %v, %v; want no job", empty, ok, err)
		}
	}
	ad := condorTestAd(`"JobStatus": 2`)
	if got, ok, err := parseCondorAd([]byte(ad), "12.0", condorTestAttempt); !ok || err != nil || got.JobStatus != condorRunning {
		t.Errorf("ad = %+v, %v, %v", got, ok, err)
	}
	for name, answer := range map[string]string{
		"another attempt": strings.Replace(ad, condorTestAttempt, "att_other", 1), "another job": strings.Replace(ad, `"ClusterId": 12`, `"ClusterId": 13`, 1),
		"cut off": "[\n", "not JSON": "Error: no schedd",
	} {
		if _, ok, err := parseCondorAd([]byte(answer), "12.0", condorTestAttempt); ok || err == nil {
			t.Errorf("%s = %v, %v; want an error", name, ok, err)
		}
	}
}

// The wait resolves a job from what HTCondor says of it. A job that started
// and is idle or held again is removed and fails, as is one HTCondor could
// not start; a hold the user placed is waited for.
func TestWaitCondorJob(t *testing.T) {
	for _, test := range []struct {
		name, queue, history, status string
		rmFails                      bool
		exitCode                     int
		wantError                    string
		removed                      bool
	}{
		{name: "evicted", queue: `"JobStatus": 1, "NumJobStarts": 1`, exitCode: 1, wantError: "evicted the job after it started", removed: true},
		{name: "evicted by the wrapper's record", queue: `"JobStatus": 1, "NumJobStarts": 0`, status: `{"phase":"cancelled","hosts":["n1"],"exit_code":143}`, exitCode: 1, wantError: "evicted the job", removed: true},
		{name: "evicted, first removal fails", queue: `"JobStatus": 1, "NumJobStarts": 1`, rmFails: true, exitCode: 1, wantError: "evicted the job", removed: true},
		{name: "held while running", queue: `"JobStatus": 5, "NumJobStarts": 1, "HoldReasonCode": 34, "HoldReason": "Job has gone over cgroup memory limit"`, exitCode: 1, wantError: "held the job after it started: Job has gone over cgroup memory limit", removed: true},
		{name: "cannot start", queue: `"JobStatus": 5, "NumJobStarts": 0, "HoldReasonCode": 7, "HoldReason": "Failed to open output"`, exitCode: 1, wantError: "could not start the job and held it: Failed to open output", removed: true},
		{name: "completed in queue", queue: `"JobStatus": 4, "NumJobStarts": 1, "ExitBySignal": false, "ExitCode": 3`, exitCode: 3},
		{name: "completed", history: `"JobStatus": 4, "ExitBySignal": false, "ExitCode": 0`},
		{name: "signal", history: `"JobStatus": 4, "ExitBySignal": true, "ExitSignal": 9`, exitCode: 137},
		{name: "evicted, removed by its policy", history: `"JobStatus": 3, "LastJobStatus": 1, "RemoveReason": "The job attribute PeriodicRemove expression 'x' evaluated to TRUE"`, exitCode: 1, wantError: "evicted the job after it started"},
		{name: "held, removed by its policy", history: `"JobStatus": 3, "LastJobStatus": 5, "LastHoldReason": "via condor_hold (by user me)", "RemoveReason": "The job attribute PeriodicRemove expression 'x' evaluated to TRUE"`, exitCode: 1, wantError: "held the job after it started: via condor_hold (by user me)"},
		{name: "removed with a stale exit code", history: `"JobStatus": 3, "ExitCode": 0, "RemoveReason": "via condor_rm (by user me)"`, exitCode: 1, wantError: "removed the job: via condor_rm (by user me)"},
		{name: "wrapper finished first", queue: `"JobStatus": 1, "NumJobStarts": 1`, status: `{"phase":"finished","hosts":["n1"],"exit_code":0}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, jobDir := fakeCondor(t), t.TempDir()
			for name, ad := range map[string]string{"queue": test.queue, "history": test.history} {
				if ad != "" {
					writeTestFile(t, filepath.Join(dir, name), condorTestAd(ad))
				}
			}
			if test.status != "" {
				writeTestFile(t, filepath.Join(jobDir, "status.json"), test.status)
			}
			if test.rmFails {
				writeTestFile(t, filepath.Join(dir, "rm-fails"), "")
			}
			metadata := condorJobMetadata{Executor: "condor", JobID: "job-1", AttemptID: condorTestAttempt, CondorJobID: "12.0", Schedd: "me@login1"}
			result := waitCondorJob(testStore(), jobDir, metadata, schedulerTiming{Sleep: func(time.Duration) {}})
			if result.ExitCode != test.exitCode || !strings.Contains(result.Error, test.wantError) || (test.wantError == "") != (result.Error == "") || result.OutcomeUnknown {
				t.Fatalf("result = %+v", result)
			}
			if test.status != "" && (len(result.Hosts) != 1 || result.Hosts[0] != "n1") {
				t.Errorf("hosts = %q, want the wrapper's", result.Hosts)
			}
			log, _ := os.ReadFile(filepath.Join(dir, "log"))
			if removed := strings.Contains(string(log), "condor_rm -name me@login1 12.0"); removed != test.removed {
				t.Errorf("removed = %v, want %v:\n%s", removed, test.removed, log)
			}
		})
	}
}

func TestCondorQueueStateWaitsForTheUsersHold(t *testing.T) {
	for _, code := range []int{condorHeldByUser, condorHeldAtSubmit} {
		query, failure := condorQueueState(condorAd{JobStatus: condorHeld, HoldReasonCode: code, HoldReason: "by\nuser"}, false)
		if failure != "" || query.State != "held" || query.Reason != "by user" || query.Terminal {
			t.Errorf("hold code %d = %+v, %q", code, query, failure)
		}
	}
	for status, want := range map[int]string{condorIdle: "pending", condorRunning: "running", condorTransferringOutput: "running", condorSuspended: "suspended", condorRemoved: "completing"} {
		if query, failure := condorQueueState(condorAd{JobStatus: status}, false); query.State != want || failure != "" || query.Terminal {
			t.Errorf("status %d = %+v, %q; want %s", status, query, failure, want)
		}
	}
	if query, _ := condorQueueState(condorAd{JobStatus: 9}, false); query.Err == nil {
		t.Error("an unknown JobStatus is not an error")
	}
}

// A second start of the wrapper does not run the command, and leaves a
// finished result alone.
func TestCondorWrapperRunsTheCommandOnce(t *testing.T) {
	for _, first := range []string{"exit 0", "kill -KILL $PPID"} {
		jobDir := t.TempDir()
		marker := filepath.Join(jobDir, "runs")
		job := condorTestJob()
		job.Command = []string{"sh", "-c", fmt.Sprintf("echo run >> '%s'; %s", marker, first)}
		wrapper := filepath.Join(jobDir, condorWrapperName)
		writeExecutable(t, jobDir, condorWrapperName, condorWrapperScript(job, jobDir, Prestart{}))
		_ = exec.Command("/bin/sh", wrapper).Run()
		if err := exec.Command("/bin/sh", wrapper).Run(); err == nil {
			t.Error("the second start succeeded")
		}
		if runs, _ := os.ReadFile(marker); string(runs) != "run\n" {
			t.Errorf("%s: the command ran %q", first, runs)
		}
		var status WrapperStatus
		data, err := os.ReadFile(filepath.Join(jobDir, "status.json"))
		if err != nil || json.Unmarshal(data, &status) != nil {
			t.Fatalf("status %s, %v", data, err)
		}
		finished := first == "exit 0"
		if status.Phase != "finished" || (status.ExitCode == 0) != finished || (status.Error == condorSecondStart) == finished {
			t.Errorf("%s: status = %+v", first, status)
		}
	}
}

func TestParseCondorMachines(t *testing.T) {
	nodes, err := parseCondorMachines([]byte(`[{"Machine":"n1","State":"Owner"},{"Machine":"n1","State":"Claimed"},{"Machine":"n2","State":"Drained"},{"Machine":"n3","State":"Unclaimed","Offline":true}]`))
	if err != nil || !nodes["n1"].Usable || nodes["n2"].Usable || nodes["n3"].Usable || nodes["n3"].State != "offline" {
		t.Fatalf("nodes = %+v, %v", nodes, err)
	}
	if nodes, err := parseCondorMachines(nil); err != nil || len(nodes) != 0 {
		t.Errorf("an empty pool = %+v, %v", nodes, err)
	}
	if _, err := parseCondorMachines([]byte("[")); err == nil {
		t.Error("cut-off JSON was accepted")
	}
}

// HTCondor refuses -name with a hostname that has no domain, which is the
// name of the schedd on such a host.
func TestCondorAsksItsOwnScheddWithoutADomainAsTheDefault(t *testing.T) {
	original := condorHostname
	t.Cleanup(func() { condorHostname = original })
	condorHostname = func() (string, error) { return "login1", nil }
	for schedd, want := range map[string]string{
		"":                   "",
		"login1":             "",
		"login2":             "-name login2",
		"me@login1":          "-name me@login1",
		"login1.example.org": "-name login1.example.org",
	} {
		if got := strings.Join(condorScheddArguments(schedd), " "); got != want {
			t.Errorf("arguments for %q = %q, want %q", schedd, got, want)
		}
	}
	condorHostname = func() (string, error) { return "", errors.New("no hostname") }
	if got := strings.Join(condorScheddArguments("login1"), " "); got != "-name login1" {
		t.Errorf("arguments without a hostname = %q", got)
	}
}
