package interfaces

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// hostReportHost is one host of `host-report --json`.
type hostReportHost struct {
	Host        string `json:"host"`
	Attempts    int    `json:"attempts"`
	Failed      int    `json:"failed"`
	QuickFailed int    `json:"quick_failed"`
	Succeeded   int    `json:"succeeded"`
	Causes      []struct {
		Cause string            `json:"cause"`
		Count int               `json:"count"`
		Last  hostReportFailure `json:"last"`
	} `json:"causes"`
	LastFailed     string              `json:"last_failed"`
	RecentFailures []hostReportFailure `json:"recent_failures"`
	FailureMarks   []struct {
		At        string `json:"at"`
		NodeIssue bool   `json:"node_issue"`
	} `json:"failure_marks"`
	SuccessMarks []string `json:"success_marks"`
	Flags        []struct {
		Project string `json:"project_name"`
		RunID   string `json:"run_id"`
	} `json:"flags"`
	ExcludeOption      string `json:"exclude_option"`
	SucceededAfterFlag bool   `json:"succeeded_after_flag"`
	Probe              *struct {
		Attempts int `json:"attempts"`
		Latest   *struct {
			DriverVersion     string          `json:"driver_version"`
			DriverCUDAVersion string          `json:"driver_cuda_version"`
			MemoryTotalBytes  *uint64         `json:"memory_total_bytes"`
			LocalDisks        json.RawMessage `json:"local_disks"`
		} `json:"latest"`
	} `json:"probe"`
}

// hostReportFailure is one failed attempt that host-report lists.
type hostReportFailure struct {
	At        string `json:"at"`
	BaseDir   string `json:"base_dir"`
	Project   string `json:"project_name"`
	RunID     string `json:"run_id"`
	JobID     string `json:"job_id"`
	Cause     string `json:"cause"`
	NodeIssue bool   `json:"node_issue"`
}

func hostReport(t *testing.T, e *support.Env, args ...string) (report struct {
	Runs     int              `json:"runs"`
	Hosts    []hostReportHost `json:"hosts"`
	Problems []string         `json:"problems"`
}) {
	t.Helper()
	out := e.MustRotari(append([]string{"host-report", "--json"}, args...)...).Stdout
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("host-report --json: %v\n%s", err, out)
	}
	return report
}

// host-report counts every executed attempt on its host across projects,
// flags a host only where a run's Failures by node suggested it, and lists
// flagged hosts first.
func TestHostReportGathersAttemptsPerHostAcrossRuns(t *testing.T) {
	covers(t, "CLI-62", "MCP-24")
	bin := t.TempDir()
	// In every array, tasks 1-3 fail within seconds on gpu12, task 4
	// succeeds on gpu07, and task 5 fails there after 400 seconds. Once the
	// recovered file exists, a job that is not an array task succeeds on
	// gpu12.
	recovered := filepath.Join(bin, "recovered")
	for name, script := range map[string]string{
		"sbatch": `echo $$`,
		"squeue": "exit 0",
		"sacct": `case "$*" in
*_4*) state='COMPLETED|0:0'; node='gpu07|300' ;;
*_5*) state='FAILED|1:0'; node='gpu07|400' ;;
*_*) state='FAILED|1:0'; node='gpu12|2' ;;
*) if [ -f '` + recovered + `' ]; then state='COMPLETED|0:0'; node='gpu12|300'; else state='FAILED|1:0'; node='gpu12|2'; fi ;;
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
	runs := map[string]string{}
	for _, project := range []string{"first", "second"} {
		cluster.MustRotari("add", "-p", project, "-e", "slurm", "--array", "1-5", "--", "train")
		if run := cluster.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
			t.Fatalf("run of %s: %s", project, run)
		}
		runs[project] = e.LastRunID(project)
	}

	report := hostReport(t, e)
	if report.Runs != 2 || len(report.Hosts) != 2 || len(report.Problems) != 0 {
		t.Fatalf("host-report = %+v, want two runs on two hosts and no problems", report)
	}
	gpu12, gpu07 := report.Hosts[0], report.Hosts[1]
	if gpu12.Host != "gpu12" || gpu12.Attempts != 6 || gpu12.Failed != 6 || gpu12.QuickFailed != 6 || gpu12.Succeeded != 0 {
		t.Errorf("gpu12 = %+v, want six quick failures", gpu12)
	}
	if len(gpu12.Flags) != 2 || gpu12.ExcludeOption != "--exclude=gpu12" {
		t.Errorf("gpu12 flags = %+v, exclude %q, want both runs and --exclude=gpu12", gpu12.Flags, gpu12.ExcludeOption)
	}
	for _, flag := range gpu12.Flags {
		if runs[flag.Project] != flag.RunID {
			t.Errorf("gpu12 flag %+v does not name its project's run %s", flag, runs[flag.Project])
		}
	}
	// Each failure says when and where it happened: the newest first, each
	// cause with its newest failure.
	if len(gpu12.RecentFailures) != 6 || gpu12.RecentFailures[0].At != gpu12.LastFailed {
		t.Errorf("gpu12 recent failures = %+v, want all six, the newest at last_failed %s", gpu12.RecentFailures, gpu12.LastFailed)
	}
	for index, failure := range gpu12.RecentFailures {
		if failure.BaseDir != e.Base || runs[failure.Project] != failure.RunID || failure.JobID == "" || failure.Cause == "" {
			t.Errorf("gpu12 failure %+v does not name its state directory, run, job, and cause", failure)
		}
		if index > 0 && failure.At > gpu12.RecentFailures[index-1].At {
			t.Errorf("gpu12 failures are not newest first: %+v", gpu12.RecentFailures)
		}
	}
	// Both runs flagged gpu12, so each failure there is a possible node
	// issue, in the list and on the timeline; neither flagged gpu07.
	for index, failure := range gpu12.RecentFailures {
		if !failure.NodeIssue || len(gpu12.FailureMarks) != 6 || !gpu12.FailureMarks[index].NodeIssue || gpu12.FailureMarks[index].At != failure.At {
			t.Errorf("gpu12 failure %+v, marks %+v: want each a possible node issue", failure, gpu12.FailureMarks)
		}
	}
	if len(gpu07.FailureMarks) != 2 || gpu07.FailureMarks[0].NodeIssue || gpu07.RecentFailures[0].NodeIssue {
		t.Errorf("gpu07 marks %+v, failures %+v: want two, not node issues", gpu07.FailureMarks, gpu07.RecentFailures)
	}
	if len(gpu12.Causes) == 0 || gpu12.Causes[0].Last != gpu12.RecentFailures[0] {
		t.Errorf("gpu12 causes = %+v, want the cause's newest failure %+v", gpu12.Causes, gpu12.RecentFailures[0])
	}
	if gpu07.Host != "gpu07" || gpu07.Failed != 2 || gpu07.QuickFailed != 0 || gpu07.Succeeded != 2 || len(gpu07.Flags) != 0 {
		t.Errorf("gpu07 = %+v, want two slow failures, two successes, no flag", gpu07)
	}

	// The agent MCP's rotari_host_report returns the same counts and flags,
	// naming each flag's state directory by basedir_ref, never by its path.
	var agent struct {
		Runs  int `json:"runs"`
		Hosts []struct {
			Host           string `json:"host"`
			QuickFailed    int    `json:"quick_failed"`
			RecentFailures []struct {
				BaseDirRef string `json:"basedir_ref"`
				RunID      string `json:"run_id"`
			} `json:"recent_failures"`
			Causes []struct {
				Last struct {
					BaseDirRef string `json:"basedir_ref"`
				} `json:"last"`
			} `json:"causes"`
			Flags []struct {
				BaseDirRef string `json:"basedir_ref"`
				Project    string `json:"project"`
				RunID      string `json:"run_id"`
			} `json:"flags"`
		} `json:"hosts"`
	}
	session := startMCP(t, e)
	if message := session.call("rotari_host_report", map[string]any{}, &agent); message != "" {
		t.Fatalf("rotari_host_report: %s", message)
	}
	if agent.Runs != 2 || len(agent.Hosts) != 2 || agent.Hosts[0].Host != "gpu12" || agent.Hosts[0].QuickFailed != 6 || len(agent.Hosts[0].Flags) != 2 {
		t.Errorf("rotari_host_report = %+v, want what host-report --json gives", agent)
	}
	for _, flag := range agent.Hosts[0].Flags {
		if flag.BaseDirRef == "" || runs[flag.Project] != flag.RunID {
			t.Errorf("rotari_host_report flag %+v lacks its basedir_ref or run", flag)
		}
	}
	if failures := agent.Hosts[0].RecentFailures; len(failures) != 6 || failures[0].BaseDirRef == "" || failures[0].RunID == "" || len(agent.Hosts[0].Causes) == 0 || agent.Hosts[0].Causes[0].Last.BaseDirRef == "" {
		t.Errorf("rotari_host_report gpu12 = %+v, want its failures and causes by basedir_ref", agent.Hosts[0])
	}
	raw := string(session.request("tools/call", map[string]any{"name": "rotari_host_report", "arguments": map[string]any{}}))
	if strings.Contains(raw, e.Base) {
		t.Errorf("rotari_host_report names the state directory %s:\n%s", e.Base, raw)
	}
	// The timeline's marks are for the Web UI; agents get recent_failures.
	if strings.Contains(raw, "failure_marks") || strings.Contains(raw, "success_marks") || !strings.Contains(raw, "node_issue") {
		t.Errorf("rotari_host_report gives failure_marks, success_marks, or no node_issue:\n%s", raw)
	}

	// One project alone, and its text.
	if one := hostReport(t, e, "first"); one.Runs != 1 || one.Hosts[0].Failed != 3 || len(one.Hosts[0].Flags) != 1 {
		t.Errorf("host-report first = %+v, want that project's run only", one)
	}
	text := e.MustRotari("host-report").Stdout
	for _, want := range []string{
		"Hosts where jobs ran within 7d (2 runs in ",
		"not the host's current state",
		"\ngpu12: 6 failed (6 within 60s), 0 succeeded; last seen ",
		", last failed ",
		" ×6 (last ",
		"  newest failures:\n    ",
		fmt.Sprintf(" second run %s job ", runs["second"]),
		fmt.Sprintf("  possible node issue in 2 runs, newest second run %s; no job succeeded here since\n  exclude on Slurm: --exclude=gpu12\n", runs["second"]),
		"\ngpu07: 2 failed (0 within 60s), 2 succeeded; last seen ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("host-report text lacks %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "\ngpu12:") > strings.Index(text, "\ngpu07:") {
		t.Errorf("host-report lists gpu07 before the flagged gpu12:\n%s", text)
	}

	// A job that succeeds on gpu12 after the flagged failures marks it as
	// possibly recovered: it suggests no exclusion and is ordered by its
	// failures, still first here.
	if err := os.WriteFile(recovered, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Attempt times are recorded to the second; a success in the same second
	// as the flagged failures is not after them.
	time.Sleep(1100 * time.Millisecond)
	cluster.MustRotari("add", "-p", "third", "-e", "slurm", "--", "train")
	cluster.MustRotari("run", "-p", "third", "--quiet")
	after := hostReport(t, e)
	if gpu12 := after.Hosts[0]; gpu12.Host != "gpu12" || gpu12.Succeeded != 1 || !gpu12.SucceededAfterFlag || len(gpu12.Flags) != 2 {
		t.Errorf("gpu12 after a success = %+v, want it marked as succeeded after its flags", gpu12)
	} else if len(gpu12.SuccessMarks) != 1 || gpu12.SuccessMarks[0] <= gpu12.FailureMarks[0].At {
		// The timeline shows the success after the flagged failures.
		t.Errorf("gpu12 success marks %v, failure marks %+v: want one success after them", gpu12.SuccessMarks, gpu12.FailureMarks)
	}
	text = e.MustRotari("host-report").Stdout
	if !strings.Contains(text, fmt.Sprintf("newest second run %s; a job succeeded here since, last ", runs["second"])) || strings.Contains(text, "exclude on Slurm") {
		t.Errorf("host-report after a success on gpu12 still suggests excluding it:\n%s", text)
	}

	// A project no state directory has is an error, not an empty report.
	if r := e.Rotari("host-report", "missing"); r.Code != 1 || !strings.Contains(r.Stderr, `project "missing" does not exist`) {
		t.Errorf("host-report of a missing project: %s", r)
	}
}

// host-report shows the node facts of the newest rotari probe report on a
// host, and not facts of the job's allocation.
func TestHostReportShowsTheNodeFactsOfProbeReports(t *testing.T) {
	covers(t, "CLI-62")
	e := support.NewEnv(t)
	gpus := fakeNVIDIASMI(t, e, "gpus", twoGPUs)
	in := e.WithVar("PATH", gpus+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "probed"
	in.MustRotari("add", "-p", project, "--", "sh", "-c", `"$0" probe`, e.Binary())
	in.MustRotari("run", "-p", project, "--quiet")

	report := hostReport(t, e, project)
	if len(report.Hosts) != 1 {
		t.Fatalf("host-report = %+v, want the one host the job ran on", report)
	}
	host := report.Hosts[0]
	if host.Succeeded != 1 || host.Probe == nil || host.Probe.Attempts != 1 || host.Probe.Latest == nil {
		t.Fatalf("host = %+v, want one succeeded attempt with a probe report", host)
	}
	latest := host.Probe.Latest
	if latest.DriverVersion != "550.1" || latest.DriverCUDAVersion != "12.4" || latest.MemoryTotalBytes == nil {
		t.Errorf("probe facts = %+v, want driver 550.1, CUDA 12.4, and the host's memory", latest)
	}
	out := e.MustRotari("host-report", "--json", project).Stdout
	for _, allocation := range []string{`"usable"`, `"cgroup_limit_bytes"`, `"cuda_visible_devices"`} {
		if strings.Contains(out, allocation) {
			t.Errorf("host-report --json carries the allocation fact %s:\n%s", allocation, out)
		}
	}
	if text := e.MustRotari("host-report", project).Stdout; !strings.Contains(text, "  probe in 1 attempt, newest ") || !strings.Contains(text, ": driver 550.1, CUDA 12.4, memory ") {
		t.Errorf("host-report text lacks the probe facts:\n%s", text)
	}
}

// A probe's requirement that was not met is on its host's row, with what the
// probe found, and stays there after a later probe that checked nothing.
func TestHostReportShowsWhatAProbeChecked(t *testing.T) {
	covers(t, "CLI-62", "WEB-95")
	e := support.NewEnv(t)
	const project = "checked"
	missing := filepath.Join(e.Root, "missing")
	e.MustRotari("add", "-p", project, "--job-name", "checks", "--", e.Binary(), "probe", "--require-writable", missing, "--require-writable", e.Root)
	if run := e.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("a probe with an unmet requirement: %s", run)
	}
	e.MustRotari("add", "-p", project, "--job-name", "plain", "--", e.Binary(), "probe")
	e.MustRotari("run", "-p", project, "--quiet")

	type checkedReport struct {
		Hosts []struct {
			Probe struct {
				Attempts int `json:"attempts"`
				Checked  struct {
					Met          bool `json:"met"`
					Requirements []struct {
						Kind string `json:"kind"`
						Path string `json:"path"`
						Met  bool   `json:"met"`
						Have string `json:"have"`
					} `json:"requirements"`
				} `json:"checked"`
			} `json:"probe"`
		} `json:"hosts"`
	}
	for source, out := range map[string]string{
		"host-report --json": e.MustRotari("host-report", "--json", project).Stdout,
		"/api/hosts":         e.HTTPGet(e.StartWeb() + "/api/hosts?project=" + project).Body,
	} {
		var report checkedReport
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("%s: %v\n%s", source, err, out)
		}
		if len(report.Hosts) != 1 || report.Hosts[0].Probe.Attempts != 2 {
			t.Fatalf("%s = %s, want one host with two probes", source, out)
		}
		checked := report.Hosts[0].Probe.Checked
		if checked.Met || len(checked.Requirements) != 2 || checked.Requirements[0].Path != missing || checked.Requirements[0].Met || checked.Requirements[0].Have == "" || !checked.Requirements[1].Met {
			t.Errorf("%s checked = %+v, want %s not met and %s met", source, checked, missing, e.Root)
		}
	}
	text := e.MustRotari("host-report", project).Stdout
	if !strings.Contains(text, ": NOT MET writable "+missing+": ") || !strings.Contains(text, "; met writable "+e.Root+"\n") {
		t.Errorf("host-report text lacks the probe's checks:\n%s", text)
	}
}

// Each listed failure has its host's load and memory as the attempt
// finished, the same as show gives for it, in the text, JSON, the Web API,
// and the agent MCP. It flags nothing.
func TestHostReportShowsTheNodesLoadAtAFailure(t *testing.T) {
	covers(t, "CLI-62", "WEB-95", "MCP-24", "RES-42")
	if _, err := os.Stat("/proc/loadavg"); err != nil {
		t.Skip("the node's load is read from /proc")
	}
	e := support.NewEnv(t)
	const project = "load"
	e.MustRotari("add", "-p", project, "--", "sh", "-c", "exit 3")
	if run := e.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run with a failing job: %s", run)
	}
	var shown struct {
		Jobs []struct {
			Attempts []struct {
				Node map[string]any `json:"node_at_finish"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	out := e.MustRotari("show", "-p", project, "--json", e.LastRunID(project)).Stdout
	if err := json.Unmarshal([]byte(out), &shown); err != nil || len(shown.Jobs) != 1 || len(shown.Jobs[0].Attempts) != 1 || shown.Jobs[0].Attempts[0].Node["load"] == nil {
		t.Fatalf("show --json lacks the attempt's node_at_finish: %v\n%s", err, out)
	}
	want := shown.Jobs[0].Attempts[0].Node

	type loadReport struct {
		Hosts []struct {
			Flags          []any `json:"flags"`
			RecentFailures []struct {
				Node map[string]any `json:"node_at_finish"`
			} `json:"recent_failures"`
		} `json:"hosts"`
	}
	reports := map[string]loadReport{}
	for source, body := range map[string]string{
		"host-report --json": e.MustRotari("host-report", "--json", project).Stdout,
		"/api/hosts":         e.HTTPGet(e.StartWeb() + "/api/hosts?project=" + project).Body,
	} {
		var report loadReport
		if err := json.Unmarshal([]byte(body), &report); err != nil {
			t.Fatalf("%s: %v\n%s", source, err, body)
		}
		reports[source] = report
	}
	var agent loadReport
	if message := startMCP(t, e).call("rotari_host_report", map[string]any{"project": project}, &agent); message != "" {
		t.Fatalf("rotari_host_report: %s", message)
	}
	reports["rotari_host_report"] = agent
	for source, report := range reports {
		if len(report.Hosts) != 1 || len(report.Hosts[0].RecentFailures) != 1 || len(report.Hosts[0].Flags) != 0 {
			t.Errorf("%s = %+v, want one host with one failure and no flag", source, report)
		} else if got := report.Hosts[0].RecentFailures[0].Node; !reflect.DeepEqual(got, want) {
			t.Errorf("%s node_at_finish = %v, want show's %v", source, got, want)
		}
	}
	line := regexp.MustCompile(`(?m)^    .* run .* job .*; at failure: load [0-9.]+ \([0-9]+ CPUs\), memory [0-9.]+ of [0-9.]+ GiB available$`)
	if text := e.MustRotari("host-report", project).Stdout; !line.MatchString(text) {
		t.Errorf("host-report text lacks the load at the failure:\n%s", text)
	}
}
