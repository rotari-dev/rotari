package interfaces

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// failureGroupsView is the part of a failure group every view must agree on.
type failureGroupsView []struct {
	Kind      string `json:"kind"`
	Cause     string `json:"cause"`
	Count     int    `json:"count"`
	ExitCodes []int  `json:"exit_codes"`
	Example   struct {
		Evidence string `json:"evidence"`
	} `json:"example"`
	// Hosts counts the group's failures by host.
	Hosts []struct {
		Host  string `json:"host"`
		Count int    `json:"count"`
	} `json:"hosts"`
	Jobs []struct {
		ID string `json:"id"`
	} `json:"jobs"`
}

func TestFailureGroupsAgreeAcrossViews(t *testing.T) {
	covers(t, "CLI-4")
	e := support.NewEnv(t)
	project := "causes"
	// Tasks 1 and 3 run out of memory with different exit codes, task 2
	// raises a ValueError, task 4 succeeds, a separate job times out, and
	// another fails with output that no rule recognizes, so its group shows
	// its last output line.
	e.MustRotari("add", "-p", project, "--job-name", "train", "--array", "1-4", "--", "sh", "-c",
		`case $ROTARI_ARRAY_TASK_ID in
1) echo "torch.OutOfMemoryError: CUDA out of memory" >&2; exit 1;;
3) echo "torch.OutOfMemoryError: CUDA out of memory" >&2; exit 3;;
2) echo "ValueError: bad learning rate" >&2; exit 2;;
esac`)
	e.MustRotari("add", "-p", project, "--job-name", "slow", "--timeout", "1s", "--", "sleep", "5")
	e.MustRotari("add", "-p", project, "--job-name", "nan", "--", "sh", "-c", `echo "step 1"; echo "loss became NaN at step 2" >&2; echo; exit 5`)
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("run with failing jobs should exit 1: %s", result)
	}
	var shown struct {
		RunID    string            `json:"run_id"`
		Failures failureGroupsView `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shown); err != nil || shown.RunID == "" {
		t.Fatalf("show --json did not describe the run: %v", err)
	}
	var lineage struct {
		Failures failureGroupsView `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", project, "--json", shown.RunID).Stdout), &lineage); err != nil {
		t.Fatal(err)
	}
	var web struct {
		LineageSummary struct {
			Failures failureGroupsView `json:"failures"`
		} `json:"lineage_summary"`
	}
	body := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + url.QueryEscape(project) + "&run_id=" + url.QueryEscape(shown.RunID)).Body
	if err := json.Unmarshal([]byte(body), &web); err != nil {
		t.Fatal(err)
	}

	var causes []string
	for _, group := range shown.Failures {
		causes = append(causes, group.Kind+":"+group.Cause)
	}
	if want := []string{"diagnosis:CUDA/GPU memory exhausted", "diagnosis:Python type or value error", "timeout:timeout", "error:error"}; !reflect.DeepEqual(causes, want) {
		t.Fatalf("show --json causes = %q, want %q\n%+v", causes, want, shown.Failures)
	}
	if oom := shown.Failures[0]; oom.Count != 2 || !reflect.DeepEqual(oom.ExitCodes, []int{1, 3}) || len(oom.Jobs) != 2 {
		t.Fatalf("OOM group = %+v, want tasks 1 and 3 with exit codes 1 and 3", oom)
	}
	if nan := shown.Failures[3]; nan.Example.Evidence != "loss became NaN at step 2" {
		t.Fatalf("error group example = %q, want the job's last output line", nan.Example.Evidence)
	}
	// The local executor runs every job on this host.
	if host, err := os.Hostname(); err != nil {
		t.Fatal(err)
	} else if oom := shown.Failures[0]; len(oom.Hosts) != 1 || oom.Hosts[0].Host != host || oom.Hosts[0].Count != 2 {
		t.Errorf("OOM group hosts = %+v, want %s ×2", oom.Hosts, host)
	}
	if !reflect.DeepEqual(lineage.Failures, shown.Failures) {
		t.Errorf("lineage --json failures differ from show --json:\nlineage %+v\nshow    %+v", lineage.Failures, shown.Failures)
	}
	if !reflect.DeepEqual(web.LineageSummary.Failures, shown.Failures) {
		t.Errorf("Web API failures differ from show --json:\nweb  %+v\nshow %+v", web.LineageSummary.Failures, shown.Failures)
	}
	for name, text := range map[string]string{
		"show":    e.MustRotari("show", "-p", project, "--run-id", shown.RunID).Stdout,
		"lineage": e.MustRotari("lineage", "-p", project, shown.RunID).Stdout,
	} {
		for _, want := range []string{"Failures by cause:", "2 CUDA/GPU memory exhausted (exit 1,3): train[1,3]", "1 timeout (exit 124): slow",
			"1 error (exit 5): nan", "e.g. loss became NaN at step 2"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s output does not contain %q:\n%s", name, want, text)
			}
		}
	}
}

// TestFailuresWithoutOutputAreDiagnosed runs jobs that print nothing of their
// own: the wrapper's shell reports a missing command or a signal, and a code
// passed on from a child leaves only the exit code. A failure with no
// conventional code stays unrecognized.
func TestFailuresWithoutOutputAreDiagnosed(t *testing.T) {
	covers(t, "NOT-5")
	e := support.NewEnv(t)
	project := "silent"
	e.MustRotari("add", "-p", project, "--job-name", "silent-missing", "--", "rotari-conformance-no-such-command")
	e.MustRotari("add", "-p", project, "--job-name", "silent-stopped", "--", "sh", "-c", `kill -TERM $$`)
	e.MustRotari("add", "-p", project, "--job-name", "silent-passed", "--", "sh", "-c", "exit 137")
	e.MustRotari("add", "-p", project, "--job-name", "silent-crashed", "--", "sh", "-c", `kill -SEGV $$`)
	e.MustRotari("add", "-p", project, "--job-name", "silent-plain", "--", "sh", "-c", "exit 3")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("run with failing jobs should exit 1: %s", result)
	}
	var shown struct {
		Failures failureGroupsView `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	want := map[int]struct{ kind, cause string }{
		127: {"diagnosis", "Command or executable not found"},
		143: {"diagnosis", "Process terminated by signal"},
		137: {"diagnosis", "Process killed"},
		139: {"diagnosis", "Segmentation fault"},
		3:   {"error", "error"},
	}
	if len(shown.Failures) != len(want) {
		t.Fatalf("failure groups = %+v, want one per job", shown.Failures)
	}
	for _, group := range shown.Failures {
		if len(group.ExitCodes) != 1 {
			t.Fatalf("group %+v, want one exit code", group)
		}
		expected, ok := want[group.ExitCodes[0]]
		if !ok || group.Kind != expected.kind || group.Cause != expected.cause {
			t.Errorf("group %+v, want %+v", group, expected)
		}
	}
	// --filter-diagnosis recomputes from the current rules, --filter-failure-cause
	// reads the saved result, and the failure kind reads the exit code.
	all := []string{"silent-missing", "silent-stopped", "silent-passed", "silent-crashed", "silent-plain"}
	for _, test := range []struct {
		args []string
		want []string
	}{
		{args: []string{"--filter-diagnosis", "process-killed"}, want: []string{"silent-passed"}},
		{args: []string{"--filter-diagnosis", "command-or-executable-not-found"}, want: []string{"silent-missing"}},
		{args: []string{"--filter-failure-cause", "segmentation-fault"}, want: []string{"silent-crashed"}},
		{args: []string{"--filter-failure-kind", "signal"}, want: []string{"silent-stopped", "silent-passed", "silent-crashed"}},
	} {
		table := e.MustRotari(append([]string{"show", "-p", project}, test.args...)...).Stdout
		for _, name := range all {
			if listed := strings.Contains(table, name); listed != slices.Contains(test.want, name) {
				t.Errorf("show %v lists %s = %v, want jobs %v:\n%s", test.args, name, listed, test.want, table)
			}
		}
	}
}

// TestMemoryDiagnosesAreFailureKindOOM runs jobs whose only sign of running out
// of memory is a line in their log, with an error that is just their exit
// code. The memory rule that diagnoses each one gives it the failure kind oom,
// host memory and GPU memory alike, so --filter-failure-kind oom selects them
// in show and retry; a job with another error is not oom.
func TestMemoryDiagnosesAreFailureKindOOM(t *testing.T) {
	covers(t, "SEL-11")
	e := support.NewEnv(t)
	project := "memory"
	e.MustRotari("add", "-p", project, "--job-name", "mem-python", "--", "sh", "-c", "echo 'Traceback (most recent call last):'; echo MemoryError; exit 1")
	e.MustRotari("add", "-p", project, "--job-name", "mem-gpu", "--", "sh", "-c", "echo 'RuntimeError: CUDA out of memory. Tried to allocate 2.00 GiB'; exit 1")
	e.MustRotari("add", "-p", project, "--job-name", "plain-failure", "--", "sh", "-c", "echo 'ValueError: bad input'; exit 3")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("run with failing jobs should exit 1: %s", result)
	}
	want := []string{"mem-python", "mem-gpu"}
	all := append(want, "plain-failure")
	for _, args := range [][]string{
		{"show", "-p", project, "--filter-failure-kind", "oom"},
		{"retry", "-p", project, "--filter-failure-kind", "oom", "--dry-run"},
	} {
		out := e.MustRotari(args...).Stdout
		for _, name := range all {
			if listed := strings.Contains(out, name); listed != slices.Contains(want, name) {
				t.Errorf("%v lists %s = %v, want jobs %v:\n%s", args, name, listed, want, out)
			}
		}
	}
}

// TestStartupNodeHintFollowsTheJobsOwnOptions: jobs with their own
// executor options do not take a retry's --executor-option, so the startup
// node hint, in show -j, show, and the Web, says to add --exclude to theirs.
func TestStartupNodeHintFollowsTheJobsOwnOptions(t *testing.T) {
	covers(t, "CLI-36")
	bin := t.TempDir()
	for name, script := range map[string]string{
		"sbatch": "echo 12345",
		"squeue": "exit 0",
		"sacct": `case "$*" in
*State,ExitCode,NodeList,ElapsedRaw*) echo 'FAILED|1:0|ks602|1' ;;
*) echo 'FAILED|1:0' ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "own-options"
	id := support.AddedJobID(t, cluster.MustRotari("add", "-p", project, "-e", "slurm", "--executor-option=--partition=gpu", "--array", "1-2", "--", "train"))
	if result := cluster.Rotari("run", "-p", project, "--quiet"); result.Code != 1 {
		t.Fatalf("expected a failed array: %s", result)
	}
	runID := e.LastRunID(project)
	const hint = "Possible node issue: 2 jobs failed at startup without logs on ks602. Consider excluding it by adding --exclude=ks602 to the jobs' executor options"
	for view, out := range map[string]string{
		"show -j": e.MustRotari("show", "-p", project, "-j", id+"-1").Stdout,
		"show":    e.MustRotari("show", "-p", project).Stdout,
		"Web":     e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + runID).Body,
	} {
		if !strings.Contains(out, hint) || strings.Contains(out, "on retry with --executor-option=--exclude") {
			t.Errorf("%s does not suggest adding --exclude to the jobs' own options:\n%s", view, out)
		}
	}
}

func TestSlurmStartupFailuresNameNodeAndElapsedTime(t *testing.T) {
	covers(t, "CLI-36", "CLI-4", "DUR-10", "CLI-34")
	bin := t.TempDir()
	for name, script := range map[string]string{
		"sbatch": "echo 12345",
		"squeue": "exit 0",
		"sacct": `case "$*" in
*State,ExitCode,NodeList,ElapsedRaw*) ;;
*) echo 'FAILED|1:0'; exit 0 ;;
esac
case "$*" in
*12345_1*) echo 'FAILED|1:0|ks602|1' ;;
*12345_2*) echo 'FAILED|1:0|ks602|5' ;;
*12345_3*) echo 'FAILED|1:0|ks602|6' ;;
*) echo 'FAILED|1:0|ks603|0' ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "startup"
	id := support.AddedJobID(t, cluster.MustRotari("add", "-p", project, "-e", "slurm", "--array", "1-4", "--", "train"))
	const hint = "Possible node issue: 2 jobs failed at startup without logs on ks602. Consider excluding it on retry with --executor-option=--exclude=ks602"
	gate := filepath.Join(e.Root, "done")
	cluster.MustRotari("add", "-p", project, "--", "sh", "-c", `while [ ! -f "$1" ]; do sleep 0.05; done`, "sh", gate)
	cluster.MustRotari("run", "-p", project, "--async", "--quiet")
	runID := e.LastRunID(project)
	t.Cleanup(func() { _ = e.Rotari("cancel", "-r", runID, "--wait") })
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		out := e.Rotari("show", "-r", runID, "-j", id+"-1", "--no-logs").Stdout
		return strings.Contains(out, hint), out
	})
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if result := cluster.Rotari("wait", "-r", runID, "--timeout", "15s"); result.Code != 1 {
		t.Fatalf("expected failed array: %s", result)
	}
	for _, test := range []struct{ task, want string }{
		{"1", "Failed at startup (1s), no logs, node ks602"},
		{"2", "Failed at startup (5s), no logs, node ks602"},
		{"3", "Failed after 6s, no logs, node ks602"},
		{"4", "Failed at startup (0s), no logs, node ks603"},
	} {
		out := e.MustRotari("show", "-p", project, "-j", id+"-"+test.task).Stdout
		if !strings.Contains(out, test.want) || strings.Contains(out, hint) != (test.task == "1" || test.task == "2") {
			t.Errorf("expected %q and a node warning only for the two short failures on ks602:\n%s", test.want, out)
		}
	}
	for _, extra := range [][]string{nil, {"--no-logs"}} {
		out := e.MustRotari(append([]string{"show", "-r", runID, "-j", id + "-1"}, extra...)...).Stdout
		for _, want := range []string{"sacct State=FAILED ExitCode=1:0", "before writing logs", "a node issue is possible", hint} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in %s", want, out)
			}
		}
	}
	for view, out := range map[string]string{
		"show":    e.MustRotari("show", "-p", project).Stdout,
		"lineage": e.MustRotari("lineage", "-p", project, runID).Stdout,
		"Web":     e.HTTPGet(e.StartWeb() + "/api/run?project_name=startup&run_id=" + runID).Body,
	} {
		if !strings.Contains(out, hint) || strings.Contains(out, "without logs on ks603") || !strings.Contains(out, "Failed at startup (1s), no logs, node ks602") {
			t.Errorf("%s: incorrect node diagnosis:\n%s", view, out)
		}
	}
	var shown struct {
		Jobs []struct {
			Evidence struct {
				ExitCode string `json:"sacct_exit_code"`
				NodeList string `json:"node_list"`
				Seconds  *int64 `json:"elapsed_seconds"`
			} `json:"evidence"`
		} `json:"jobs"`
	}
	out := e.MustRotari("show", "-p", project, "-j", id+"-1", "--json").Stdout
	if err := json.Unmarshal([]byte(out), &shown); err != nil || len(shown.Jobs) != 1 {
		t.Fatalf("job view: %v: %s", err, out)
	}
	if got := shown.Jobs[0].Evidence; got.ExitCode != "1:0" || got.NodeList != "ks602" || got.Seconds == nil || *got.Seconds != 1 {
		t.Errorf("missing job accounting evidence: %s", out)
	}
	if filtered := e.MustRotari("show", "-p", project, "--filter-host", "ks603").Stdout; !strings.Contains(filtered, id+"-4") || strings.Contains(filtered, "Possible node issue") {
		t.Errorf("filtered view used failures on another node: %s", filtered)
	}
	dir := filepath.Join(e.Base, "projects", project, "runs", runID, id+"-1", "attempts", lastAttemptID(t, e, project, id+"-1"))
	if err := os.WriteFile(filepath.Join(dir, "stderr"), []byte("late error\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := e.MustRotari("show", "-p", project, "-j", id+"-1", "--stream", "stdout").Stdout; strings.Contains(out, "no logs") || strings.Contains(out, hint) {
		t.Errorf("empty selected stream hid a nonempty stderr: %s", out)
	}
}

func TestSlurmOutOfMemoryAccountingAppearsInFailureDiagnosis(t *testing.T) {
	covers(t, "NOT-5", "CLI-4", "CLI-36", "DUR-10")
	bin := t.TempDir()
	for name, script := range map[string]string{
		"sbatch": "echo 12345",
		"squeue": "exit 0",
		"sacct": `case "$*" in
*JobID,State,MaxRSS,ReqMem*) echo '12345|OUT_OF_MEMORY|50.1G|48Gn' ;;
*State,ExitCode,NodeList,ElapsedRaw*) echo 'OUT_OF_MEMORY|137:0|ks602|30' ;;
*) echo 'OUT_OF_MEMORY|137:0' ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := support.NewEnv(t)
	e.UseShortMaster()
	cluster := e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "slurm-oom"
	jobID := support.AddedJobID(t, cluster.MustRotari("add", "-p", project, "-e", "slurm", "--", "train"))
	if result := cluster.Rotari("run", "-p", project, "--quiet"); result.Code != 1 {
		t.Fatalf("run with Slurm OOM accounting should fail: %s", result)
	}
	runID := e.LastRunID(project)
	const (
		stateEvidence  = "OUT_OF_MEMORY"
		memoryEvidence = "MaxRSS 50.1G > ReqMem 48G"
	)
	for view, output := range map[string]string{
		"show":    e.MustRotari("show", "-p", project).Stdout,
		"lineage": e.MustRotari("lineage", "-p", project, runID).Stdout,
		"Web":     e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + runID).Body,
	} {
		output = strings.ReplaceAll(output, `\u003e`, ">")
		if !strings.Contains(output, stateEvidence) || !strings.Contains(output, memoryEvidence) {
			t.Errorf("%s omitted Slurm OOM evidence:\n%s", view, output)
		}
	}
	jsonOutput := e.MustRotari("show", "-p", project, "--json").Stdout
	for _, want := range []string{stateEvidence, `"max_rss":"50.1G"`, `"req_mem":"48Gn"`, `"memory_exceeded":true`} {
		if !strings.Contains(jsonOutput, want) {
			t.Errorf("show --json omitted %q:\n%s", want, jsonOutput)
		}
	}
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	if code, output, stderr := mcpCLICall(t, e, e.Root, "show", map[string]any{
		"cwd": e.Root, "project": project, "run_id": runID, "job_id": jobID,
	}); code != 0 || !strings.Contains(output, stateEvidence) || !strings.Contains(output, memoryEvidence) {
		t.Errorf("MCP show omitted Slurm OOM evidence (code %d):\nstdout: %s\nstderr: %s", code, output, stderr)
	}
	filtered := e.MustRotari("show", "-p", project, "--filter-diagnosis", "slurm-memory-limit-exceeded").Stdout
	if !strings.Contains(filtered, jobID) {
		t.Errorf("current diagnosis filter omitted the accounting-only OOM job %s:\n%s", jobID, filtered)
	}
	retry := e.MustRotari("retry", "-p", project, "--filter-failure-kind", "oom", "--dry-run").Stdout
	if !strings.Contains(retry, jobID) {
		t.Errorf("OOM-kind retry selection omitted %s:\n%s", jobID, retry)
	}
}

// nodeFailuresView is the part of a host's tally every view must agree on.
type nodeFailuresView []struct {
	Host          string `json:"host"`
	Failed        int    `json:"failed"`
	QuickFailed   int    `json:"quick_failed"`
	Succeeded     int    `json:"succeeded"`
	Suggestion    string `json:"suggestion"`
	ExcludeOption string `json:"exclude_option"`
}

// TestFailuresByNodeSuggestExcludingANodeWhereJobsFailedQuickly runs an
// array that fake Slurm commands place on two nodes: three tasks fail within
// seconds on gpu12, while on gpu07 one succeeds and one fails after minutes.
// lineage, its JSON, and the Web API count each node's failures, and only
// gpu12 gets a suggestion to exclude it. While the run is active lineage
// prints a resubmit, which as printed and confirmed submits the node's three
// tasks again excluding it, and once the run has finished a retry preview,
// which as printed selects only those tasks, failed there again. A probe
// command stands beside the suggestion all along and, as printed, submits one
// probe to the node, in a partition that has it, for what those tasks needed.
func TestFailuresByNodeSuggestExcludingANodeWhereJobsFailedQuickly(t *testing.T) {
	covers(t, "CLI-48", "CLI-62")
	bin, submissions := t.TempDir(), t.TempDir()
	for name, script := range map[string]string{
		"sbatch": fmt.Sprintf(`n=$(ls %[1]q | grep -c '^sbatch-' || true)
n=$((n + 1))
printf '%%s\n' "$@" > %[1]q/sbatch-$n
echo $((12344 + n))`, submissions),
		"squeue": "exit 0",
		"sinfo": `args="$*"
printf 'gpu07|idle|main*|up\ngpu12|idle|big|up\n' | grep "^${args##*--nodes=}|"`,
		"sacct": `case "$*" in
*12345_4*) state='COMPLETED|0:0'; node='gpu07|300' ;;
*12345_5*) state='FAILED|1:0'; node='gpu07|400' ;;
*12345_2*) state='FAILED|1:0'; node='gpu12|2' ;;
*12345_3*) state='FAILED|1:0'; node='gpu12|3' ;;
*) state='FAILED|1:0'; node='gpu12|1' ;;
esac
case "$*" in
*NodeList,ElapsedRaw*) echo "$state|$node" ;;
*) echo "$state" ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "nodes"
	array := support.AddedJobID(t, cluster.MustRotari("add", "-p", project, "-e", "slurm", "--assume-gpus", "2", "--array", "1-5", "--", "train"))
	gate := filepath.Join(e.Root, "done")
	cluster.MustRotari("add", "-p", project, "--", "sh", "-c", `while [ ! -f "$1" ]; do sleep 0.05; done`, "sh", gate)
	cluster.MustRotari("run", "-p", project, "--async", "--quiet")
	runID := e.LastRunID(project)
	t.Cleanup(func() { _ = e.Rotari("cancel", "-r", runID, "--wait") })

	const (
		tally      = "  gpu12: 3 failed (3 within 60s), 0 succeeded\n"
		suggestion = "    fix: Possible node issue: 3 jobs failed within 60s on gpu12, where no job succeeded or ran longer, while jobs on other hosts did. Consider excluding it on retry with --executor-option=--exclude=gpu12.\n"
	)
	resubmit := "    resubmit: rotari resubmit --run-id '" + runID + "' --filter-host 'gpu12' --executor-option='--exclude=gpu12'\n"
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		out := e.Rotari("lineage", "-p", project, runID).Stdout
		return strings.Contains(out, "Failures by node:\n"+tally+suggestion+resubmit), out
	})
	// lineage counts a failure from the attempt's status; the run answers a
	// resubmit of it as running until it has finalized the attempt.
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		for _, task := range []string{"1", "2", "3"} {
			if ok, why := e.Finalized(project, runID, array+"-"+task); !ok {
				return false, why
			}
		}
		return true, ""
	})
	// The printed resubmit, confirmed, submits the node's jobs again with
	// the option.
	resubmitted := cluster.MustRotari(append(shellFields(strings.TrimPrefix(strings.TrimSpace(resubmit), "resubmit: rotari ")), "--yes")...).Stdout
	if strings.Count(resubmitted, ": resubmitted") != 3 {
		t.Errorf("printed resubmit did not resubmit gpu12's three tasks:\n%s", resubmitted)
	}
	// The run answers a resubmit before it submits the jobs again.
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		args, err := os.ReadFile(filepath.Join(submissions, "sbatch-2"))
		return err == nil && strings.Contains(string(args), "--array=1,2,3\n") && strings.Contains(string(args), "--exclude=gpu12\n"),
			fmt.Sprintf("resubmission arguments = %q (%v), want tasks 1-3 with --exclude=gpu12", args, err)
	})
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if result := cluster.Rotari("wait", "-r", runID, "--timeout", "15s"); result.Code != 1 {
		t.Fatalf("expected failed array: %s", result)
	}

	out := e.MustRotari("lineage", "-p", project, runID).Stdout
	_, rest, _ := strings.Cut(out, "Failures by node:\n")
	var lines []string
	for _, line := range strings.Split(rest, "\n") {
		if !strings.HasPrefix(line, "  ") {
			break
		}
		lines = append(lines, line)
	}
	section := strings.Join(lines, "\n")
	retry := "    retry: rotari retry --project-name '" + project + "' --filter-host 'gpu12' --executor-option='--exclude=gpu12' --dry-run"
	probe := "    probe: rotari probe-hosts --executor 'slurm' --hosts 'gpu12' --require-gpus '1' --require-writable '" + e.Root + "'"
	if want := tally + suggestion + retry + "\n" + probe + "\n    not checked: error\n  gpu07: 1 failed (0 within 60s), 1 succeeded"; section != want {
		t.Fatalf("lineage failures by node =\n%s\nwant\n%s\nin\n%s", section, want, out)
	}
	preview := e.MustRotari(shellFields(strings.TrimPrefix(retry, "    retry: rotari "))...).Stdout
	if !strings.Contains(preview, "would execute 3 of 6 job(s)") {
		t.Errorf("printed retry previews more or less than gpu12's three failed tasks:\n%s", preview)
	}
	before, err := os.ReadDir(submissions)
	if err != nil {
		t.Fatal(err)
	}
	probed := cluster.MustRotari(shellFields(strings.TrimPrefix(probe, "    probe: rotari "))...).Stdout
	if !strings.Contains(probed, "Probing 1 host: gpu12") {
		t.Errorf("the printed probe does not probe gpu12 alone:\n%s", probed)
	}
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		args, err := os.ReadFile(filepath.Join(submissions, fmt.Sprintf("sbatch-%d", len(before)+1)))
		ok := err == nil
		for _, want := range []string{"--nodelist=gpu12", "--partition=big", "--gres=gpu:1"} {
			ok = ok && strings.Contains(string(args), want+"\n")
		}
		return ok, fmt.Sprintf("probe submission arguments = %q (%v)", args, err)
	})
	// The agent tools return no directory of a probe's checks.
	session := startMCP(t, e)
	for tool, input := range map[string]map[string]any{"rotari_run_summary": {"run_id": runID}, "rotari_host_report": {}} {
		var answer json.RawMessage
		if message := session.call(tool, input, &answer); message != "" || !strings.Contains(string(answer), `"gpu12"`) || strings.Contains(string(answer), "probe_target") {
			t.Errorf("%s = %q %s, want gpu12 without its probe_target", tool, message, answer)
		}
	}
	var report struct {
		Hosts []struct {
			Host   string `json:"host"`
			Target *struct {
				BaseDir         string   `json:"base_dir"`
				Executor        string   `json:"executor"`
				Host            string   `json:"host"`
				HostUnconfirmed bool     `json:"host_unconfirmed"`
				RequireGPUs     string   `json:"require_gpus"`
				RequireWritable []string `json:"require_writable"`
				NotChecked      []string `json:"not_checked"`
				Command         string   `json:"command"`
			} `json:"probe_target"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("host-report", "--json").Stdout), &report); err != nil {
		t.Fatal(err)
	}
	// The flagged node's target is its flagging run's, not the probe's own,
	// and a node nothing flagged has one too; that of the local job's host,
	// which has no Slurm name, is unconfirmed and gives no command.
	targets := 0
	for _, host := range report.Hosts {
		target := host.Target
		if !strings.HasPrefix(host.Host, "gpu") {
			if target == nil || target.Executor != "local" || target.Host != host.Host || !target.HostUnconfirmed || target.Command != "" {
				t.Errorf("host-report probe_target of the local host = %+v, want an unconfirmed one for local without a command", target)
			}
			continue
		}
		targets++
		if target == nil || target.Host != host.Host || target.BaseDir != e.Base || target.RequireGPUs != "1" || !slices.Equal(target.RequireWritable, []string{e.Root}) || !slices.Equal(target.NotChecked, []string{"error"}) ||
			target.Command != "rotari probe-hosts --basedir '"+e.Base+"' --executor 'slurm' --hosts '"+host.Host+"' --require-gpus '1' --require-writable '"+e.Root+"'" {
			t.Errorf("host-report probe_target of %s = %+v", host.Host, target)
		}
	}
	if targets != 2 {
		t.Errorf("host-report lists %d nodes, want gpu12 and gpu07", targets)
	}
	if text := e.MustRotari("host-report").Stdout; strings.Count(text, "\n  probe: rotari probe-hosts ") != 1 || !strings.Contains(text, "\n"+strings.TrimPrefix(probe, "  ")+"\n  not checked: error\n") {
		t.Errorf("host-report does not print the probe for the flagged node alone:\n%s", text)
	}

	var lineage struct {
		Nodes nodeFailuresView `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", project, "--json", runID).Stdout), &lineage); err != nil {
		t.Fatal(err)
	}
	if len(lineage.Nodes) != 2 || lineage.Nodes[0].Host != "gpu12" || lineage.Nodes[0].QuickFailed != 3 || lineage.Nodes[0].ExcludeOption != "--exclude=gpu12" ||
		!strings.HasPrefix(lineage.Nodes[0].Suggestion, "Possible node issue: 3 jobs failed within 60s on gpu12") ||
		lineage.Nodes[1].Host != "gpu07" || lineage.Nodes[1].Failed != 1 || lineage.Nodes[1].Succeeded != 1 || lineage.Nodes[1].Suggestion != "" {
		t.Errorf("lineage --json nodes = %+v, want a suggestion only for gpu12", lineage.Nodes)
	}
	var web struct {
		LineageSummary struct {
			Nodes nodeFailuresView `json:"nodes"`
		} `json:"lineage_summary"`
	}
	body := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(runID)).Body
	if err := json.Unmarshal([]byte(body), &web); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(web.LineageSummary.Nodes, lineage.Nodes) {
		t.Errorf("Web API nodes differ from lineage --json:\nweb     %+v\nlineage %+v", web.LineageSummary.Nodes, lineage.Nodes)
	}
}

// TestFailuresByNodeLeaveOutTheJobsOwnFailures runs arrays whose tasks fake
// Slurm commands report on different nodes: a cause that also failed on a node
// where jobs work is the job's own, while two nodes where nothing works do not
// clear each other. host-report flags the same nodes.
func TestFailuresByNodeLeaveOutTheJobsOwnFailures(t *testing.T) {
	covers(t, "CLI-48", "CLI-62")
	for _, test := range []struct {
		name string
		// tasks are sacct's answers for the array's tasks: state, exit
		// code, node, and elapsed seconds.
		tasks     []string
		suggested []string
	}{
		{"same cause on a working node", []string{"FAILED|3:0|gpu12|30", "FAILED|3:0|gpu12|31", "FAILED|3:0|gpu07|32", "COMPLETED|0:0|gpu07|300"}, nil},
		{"another cause on a working node", []string{"FAILED|3:0|gpu12|30", "FAILED|3:0|gpu12|31", "FAILED|1:0|gpu07|32", "COMPLETED|0:0|gpu07|300"}, []string{"gpu12"}},
		{"same cause on two nodes where nothing works", []string{"FAILED|3:0|gpu12|30", "FAILED|3:0|gpu12|31", "FAILED|3:0|gpu13|30", "FAILED|3:0|gpu13|31", "COMPLETED|0:0|gpu07|300"}, []string{"gpu12", "gpu13"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bin := t.TempDir()
			var sacct strings.Builder
			sacct.WriteString("case \"$*\" in\n")
			for index, answer := range test.tasks {
				fields := strings.SplitN(answer, "|", 3)
				fmt.Fprintf(&sacct, "*12345_%d*) state='%s|%s'; node='%s' ;;\n", index+1, fields[0], fields[1], fields[2])
			}
			sacct.WriteString("esac\ncase \"$*\" in\n*NodeList,ElapsedRaw*) echo \"$state|$node\" ;;\n*) echo \"$state\" ;;\nesac")
			for name, script := range map[string]string{"sbatch": "echo 12345", "squeue": "exit 0", "sacct": sacct.String()} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			const project = "own"
			e.MustRotari("add", "-p", project, "-e", "slurm", "--array", fmt.Sprintf("1-%d", len(test.tasks)), "--", "train")
			if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code != 1 {
				t.Fatalf("expected failed array: %s", result)
			}
			var lineage struct {
				Nodes nodeFailuresView `json:"nodes"`
			}
			if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", project, "--json", e.LastRunID(project)).Stdout), &lineage); err != nil {
				t.Fatal(err)
			}
			var suggested []string
			for _, node := range lineage.Nodes {
				if node.Suggestion != "" {
					suggested = append(suggested, node.Host)
				}
				if node.Host == "gpu12" && node.QuickFailed != 2 {
					t.Errorf("gpu12 counts %d quick failures, want both", node.QuickFailed)
				}
			}
			slices.Sort(suggested)
			if !slices.Equal(suggested, test.suggested) {
				t.Errorf("lineage suggests %v, want %v: %+v", suggested, test.suggested, lineage.Nodes)
			}
			var report struct {
				Hosts []struct {
					Host  string            `json:"host"`
					Flags []json.RawMessage `json:"flags"`
				} `json:"hosts"`
			}
			if err := json.Unmarshal([]byte(e.MustRotari("host-report", "--json").Stdout), &report); err != nil {
				t.Fatal(err)
			}
			var flagged []string
			for _, host := range report.Hosts {
				if len(host.Flags) > 0 {
					flagged = append(flagged, host.Host)
				}
			}
			slices.Sort(flagged)
			if !slices.Equal(flagged, test.suggested) {
				t.Errorf("host-report flags %v, want %v", flagged, test.suggested)
			}
		})
	}
}

// TestSchedulerTimeLimitIsNotRotarisTimeout runs a job that fake Slurm commands
// report as TIMEOUT, as sacct does for a job stopped at its --time. It has the
// failure kind timeout, but rotari did not stop it, so its group does not advise
// raising rotari's timeout, and only rotari's own timeout is the cause timeout.
func TestSchedulerTimeLimitIsNotRotarisTimeout(t *testing.T) {
	covers(t, "CLI-4")
	bin := t.TempDir()
	for name, output := range map[string]string{"sbatch": "12345", "squeue": "", "sacct": "TIMEOUT|0:0"} {
		script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' %q\n", output)
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	project := "limits"
	e.MustRotari("add", "-p", project, "--job-name", "job-at-slurm-limit", "-e", "slurm", "--", "true")
	e.MustRotari("add", "-p", project, "--job-name", "job-at-own-timeout", "--timeout", "1s", "--", "sleep", "5")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("run with failing jobs should exit 1: %s", result)
	}
	var shown struct {
		Failures failureGroupsView `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	causes := map[string]int{}
	for _, group := range shown.Failures {
		causes[group.Cause] = group.ExitCodes[0]
	}
	if want := map[string]int{"timeout": 124, "error": 1}; !reflect.DeepEqual(causes, want) {
		t.Errorf("failure causes = %v, want %v", causes, want)
	}
	text := e.MustRotari("show", "-p", project).Stdout
	if count := strings.Count(text, "change --timeout"); count != 1 {
		t.Errorf("show advises change --timeout %d times, want once, for rotari's timeout:\n%s", count, text)
	}
	for _, test := range []struct {
		args []string
		want []string
	}{
		{args: []string{"--filter-failure-kind", "timeout"}, want: []string{"job-at-slurm-limit", "job-at-own-timeout"}},
		{args: []string{"--filter-failure-cause", "timeout"}, want: []string{"job-at-own-timeout"}},
		{args: []string{"--filter-failure-cause", "error"}, want: []string{"job-at-slurm-limit"}},
	} {
		table := e.MustRotari(append([]string{"show", "-p", project}, test.args...)...).Stdout
		for _, name := range []string{"job-at-slurm-limit", "job-at-own-timeout"} {
			if listed := strings.Contains(table, name); listed != slices.Contains(test.want, name) {
				t.Errorf("show %v lists %s = %v, want jobs %v:\n%s", test.args, name, listed, test.want, table)
			}
		}
	}
}

// TestJobsOwnExit124IsNotRotarisTimeout runs a job that exits 124 by itself, as
// GNU timeout does, beside one rotari stops. Both have the failure kind timeout,
// but only rotari's own is the cause timeout, with the change --timeout advice.
func TestJobsOwnExit124IsNotRotarisTimeout(t *testing.T) {
	covers(t, "CLI-4")
	e := support.NewEnv(t)
	project := "own-exit"
	e.MustRotari("add", "-p", project, "--job-name", "job-own-exit", "--", "sh", "-c", "echo last-line; exit 124")
	e.MustRotari("add", "-p", project, "--job-name", "job-own-timeout", "--timeout", "1s", "--", "sleep", "5")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("run with failing jobs should exit 1: %s", result)
	}
	var shown struct {
		Failures failureGroupsView `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	causes := map[string]string{}
	for _, group := range shown.Failures {
		causes[group.Cause] = group.Example.Evidence
	}
	if want := map[string]string{"timeout": "timed out after 1s", "error": "last-line"}; !reflect.DeepEqual(causes, want) {
		t.Errorf("failure causes and examples = %v, want %v", causes, want)
	}
	if count := strings.Count(e.MustRotari("show", "-p", project).Stdout, "change --timeout"); count != 1 {
		t.Errorf("show advises change --timeout %d times, want once, for rotari's timeout", count)
	}
	for _, test := range []struct {
		args []string
		want []string
	}{
		{args: []string{"--filter-failure-kind", "timeout"}, want: []string{"job-own-exit", "job-own-timeout"}},
		{args: []string{"--filter-failure-cause", "timeout"}, want: []string{"job-own-timeout"}},
		{args: []string{"--filter-failure-cause", "error"}, want: []string{"job-own-exit"}},
	} {
		table := e.MustRotari(append([]string{"show", "-p", project}, test.args...)...).Stdout
		for _, name := range []string{"job-own-exit", "job-own-timeout"} {
			if listed := strings.Contains(table, name); listed != slices.Contains(test.want, name) {
				t.Errorf("show %v lists %s = %v, want jobs %v:\n%s", test.args, name, listed, test.want, table)
			}
		}
	}
}

// TestFailureGroupRetryHintsWork runs a project whose jobs fail for four
// causes and runs each failure group's retry hint that lineage prints, as
// printed: each previews a rerun of only that group's job. The causes
// overlap the way a job's facts do: the out-of-memory job's failure kind is
// error, like the plain error exit's, and the job that runs out of memory
// and then of disk space is grouped by its later diagnosis, so a hint that
// selected by failure kind or by any diagnosis would take another group's
// job too.
func TestFailureGroupRetryHintsWork(t *testing.T) {
	covers(t, "CLI-4")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "hints", "--job-name", "slow", "--timeout", "1s", "--", "sleep", "10")
	e.MustRotari("add", "-p", "hints", "--job-name", "broken", "--", "sh", "-c", "exit 3")
	e.MustRotari("add", "-p", "hints", "--job-name", "oom", "--", "sh", "-c", `echo "torch.OutOfMemoryError: CUDA out of memory" >&2; exit 1`)
	e.MustRotari("add", "-p", "hints", "--job-name", "full", "--", "sh", "-c", `echo "torch.OutOfMemoryError: CUDA out of memory" >&2; echo "OSError: [Errno 28] No space left on device" >&2; exit 4`)
	e.MustRotari("add", "-p", "hints", "--job-name", "fine", "--", "true")
	e.RotariRun("run", "-p", "hints", "--quiet")
	var shown struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "hints", "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	out := e.MustRotari("lineage", "-p", "hints", shown.RunID).Stdout
	var hints [][]string
	for _, line := range strings.Split(out, "\n") {
		if hint, ok := strings.CutPrefix(strings.TrimSpace(line), "retry: rotari "); ok {
			hints = append(hints, shellFields(hint))
		}
	}
	if len(hints) != 4 {
		t.Fatalf("lineage prints %d retry hints, want one per failure group:\n%s", len(hints), out)
	}
	for _, hint := range hints {
		preview := e.MustRotari(hint...).Stdout
		if !strings.Contains(preview, "would execute 1 of 5 job(s)") {
			t.Errorf("hint %v previews more or less than its group's job:\n%s", hint, preview)
		}
	}
	// show lists each group's job alone when it selects by that cause; it
	// groups only the jobs its table lists.
	var lineage struct {
		Failures failureGroupsView `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", "hints", "--json", shown.RunID).Stdout), &lineage); err != nil {
		t.Fatal(err)
	}
	for _, group := range lineage.Failures {
		text := e.MustRotari("show", "-p", "hints", "--filter-failure-cause", group.Cause).Stdout
		_, section, _ := strings.Cut(text, "Failures by cause:\n")
		section, _, _ = strings.Cut(section, "\n\n")
		var entries []string
		for _, line := range strings.Split(section, "\n") {
			if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
				entries = append(entries, strings.TrimSpace(line))
			}
		}
		if len(entries) != 1 || !strings.HasPrefix(entries[0], "1 "+group.Cause+" (") {
			t.Errorf("show --filter-failure-cause %q lists causes %q, want only its own:\n%s", group.Cause, entries, text)
		}
	}
}

// A job that exits 0 without its required output fails as missing_written,
// and its group's fix says how to drop or soften the declaration before a
// retry, which alone would check the same declaration again. Following it
// lets the retry succeed with only a warning.
func TestMissingRequiredOutputSuggestsChangingTheDeclaration(t *testing.T) {
	covers(t, "CLI-4")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", "evalonly", "--job-name", "eval", "--require-written", "model.pt", "--", "true")
	if run := in.RotariRun("run", "-p", "evalonly", "--quiet"); run.Code != 1 {
		t.Fatalf("run: %s", run)
	}
	runID := e.LastRunID("evalonly")
	text := e.MustRotari("lineage", "-p", "evalonly", runID).Stdout
	_, group, _ := strings.Cut(text, "1 missing_written (exit 1): eval\n")
	fix := ""
	for _, line := range strings.Split(group, "\n") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(line), "fix: "); ok {
			fix = after
			break
		}
	}
	for _, want := range []string{"rotari change -r RUN_ID --job-name NAME", "--require-written PATTERN", "--clear-require-written", "--expect-written PATTERN", "rotari retry"} {
		if !strings.Contains(fix, want) {
			t.Errorf("missing_written fix omits %q:\n%s", want, text)
		}
	}
	var lineage struct {
		Failures []struct {
			Kind       string `json:"kind"`
			Suggestion string `json:"suggestion"`
		} `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", "evalonly", "--json", runID).Stdout), &lineage); err != nil {
		t.Fatal(err)
	}
	if len(lineage.Failures) != 1 || lineage.Failures[0].Kind != "missing_written" || lineage.Failures[0].Suggestion != fix {
		t.Fatalf("lineage --json failures = %+v, want the text's fix %q", lineage.Failures, fix)
	}
	if again := in.RotariRun("retry", "-p", "evalonly", "--quiet"); again.Code != 1 {
		t.Fatalf("a retry alone checks the same declaration: %s", again)
	}
	e.MustRotari("change", "-p", "evalonly", "-r", runID, "--job-name", "eval", "--clear-require-written", "--expect-written", "model.pt")
	if retried := in.RotariRun("retry", "-p", "evalonly", "--quiet"); retried.Code != 0 {
		t.Fatalf("retry after following the fix: %s", retried)
	}
	if shown := e.MustRotari("show", "-p", "evalonly").Stdout; !strings.Contains(shown, "job eval wrote nothing matching: model.pt") {
		t.Fatalf("the retried job does not warn about its expected output:\n%s", shown)
	}
}

// TestPrintedHintsNameOnlyANonImplicitBaseDir runs a failing project in the
// implicit state directory (ROTARI_BASEDIR) and one in another directory.
// The retry hints of lineage and the failure-summary hint of show name
// --basedir only for the other directory, and each works as printed.
func TestPrintedHintsNameOnlyANonImplicitBaseDir(t *testing.T) {
	covers(t, "CLI-22")
	e := support.NewEnv(t)
	other := filepath.Join(e.Root, "other")
	for _, test := range []struct {
		name     string
		location []string
		wantBase bool
	}{
		{name: "implicit", location: nil},
		{name: "other", location: []string{"--basedir", other}, wantBase: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := []string{"-p", "hints-" + test.name}
			args := func(command string, rest ...string) []string {
				return append(append(append([]string{command}, test.location...), project...), rest...)
			}
			e.MustRotari(args("add", "--job-name", "broken", "--", "sh", "-c", "exit 3")...)
			e.MustRotari(args("add", "--job-name", "fine", "--", "true")...)
			e.RotariRun(args("run", "--quiet")...)
			var shown struct {
				RunID string `json:"run_id"`
			}
			if err := json.Unmarshal([]byte(e.MustRotari(args("show", "--json")...).Stdout), &shown); err != nil {
				t.Fatal(err)
			}

			var hints [][]string
			for _, line := range strings.Split(e.MustRotari(args("lineage", shown.RunID)...).Stdout, "\n") {
				if hint, ok := strings.CutPrefix(strings.TrimSpace(line), "retry: rotari "); ok {
					hints = append(hints, shellFields(hint))
				}
			}
			for _, line := range strings.Split(e.MustRotari(args("show", "--run-id", shown.RunID)...).Stdout, "\n") {
				if hint, ok := strings.CutPrefix(line, "Failure summary: rotari "); ok {
					hints = append(hints, shellFields(hint))
				}
			}
			if len(hints) != 2 {
				t.Fatalf("got hints %q, want a lineage retry hint and a show failure summary", hints)
			}
			for _, hint := range hints {
				if got := strings.Contains(strings.Join(hint, " "), "--basedir"); got != test.wantBase {
					t.Errorf("hint %q names --basedir = %v, want %v", hint, got, test.wantBase)
				}
				if out := e.MustRotari(hint...).Stdout; !strings.Contains(out, "broken") {
					t.Errorf("hint %q does not reach the failed job:\n%s", hint, out)
				}
			}
		})
	}
}

// shellFields splits a command line as a shell does for the quoting rotari
// prints: words separated by spaces, with single quotes around a word.
func shellFields(line string) []string {
	var fields []string
	var current strings.Builder
	quoted, started := false, false
	for _, r := range line {
		switch {
		case r == '\'':
			quoted, started = !quoted, true
		case r == ' ' && !quoted:
			if started {
				fields = append(fields, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}
	if started {
		fields = append(fields, current.String())
	}
	return fields
}
