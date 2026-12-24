package lifecycle

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// fakeNamedSlurm is a fake Slurm that runs each job's wrapper at once, as
// fakeRunningSlurm does, on a node whose Slurm name (SLURMD_NODENAME)
// depends on the job's name: node3 for jobs named bad, node1 for the rest.
// The wrapper's hostname is this machine's, as a fully qualified hostname
// differs from a node's Slurm name.
func fakeNamedSlurm(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	scripts := map[string]string{
		"sbatch": `#!/bin/sh
node=node1
for arg; do
  case $arg in --output=*) out=${arg#--output=} ;; --error=*) err=${arg#--error=} ;; --job-name=bad*) node=node3 ;; esac
  last=$arg
done
SLURMD_NODENAME=$node sh "$last" >>"$out" 2>>"$err" </dev/null
echo 4242
`,
		"squeue": "#!/bin/sh\n",
		"sacct":  "#!/bin/sh\n",
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// A Slurm node goes by its Slurm name in a run's Failures by node and in
// host-report, which also give the hostname its jobs recorded, also for an
// attempt whose older wrapper recorded only its hostname; the retry hint's
// --filter-host takes that name, and so does the hostname.
func TestSlurmNodesGoByTheirSlurmNames(t *testing.T) {
	covers(t, "CLI-65")
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", fakeNamedSlurm(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	host := mustHostname(t)
	if host == "node1" || host == "node3" {
		t.Fatalf("hostname %q equals a node name of the test", host)
	}
	const project = "named"
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "bad-a", "--", "false")
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "bad-b", "--", "false")
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "good", "--", "true")
	if run := cluster.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run with two failing jobs: %s", run)
	}
	runID := e.LastRunID(project)

	var lineage struct {
		Nodes []struct {
			Host          string `json:"host"`
			QuickFailed   int    `json:"quick_failed"`
			ExcludeOption string `json:"exclude_option"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", project, "--json", runID).Stdout), &lineage); err != nil {
		t.Fatal(err)
	}
	if len(lineage.Nodes) != 1 || lineage.Nodes[0].Host != "node3" || lineage.Nodes[0].QuickFailed != 2 || lineage.Nodes[0].ExcludeOption != "--exclude=node3" {
		t.Fatalf("lineage nodes = %+v, want node3 with two quick failures and --exclude=node3", lineage.Nodes)
	}
	text := e.MustRotari("lineage", "-p", project, runID).Stdout
	if !strings.Contains(text, "--filter-host 'node3' --executor-option='--exclude=node3'") {
		t.Errorf("lineage lacks the retry hint for node3:\n%s", text)
	}

	var report struct {
		Hosts []struct {
			Host          string   `json:"host"`
			Hostnames     []string `json:"hostnames"`
			Failed        int      `json:"failed"`
			Succeeded     int      `json:"succeeded"`
			ExcludeOption string   `json:"exclude_option"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("host-report", "-b", e.Base, "--json").Stdout), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Hosts) != 2 {
		t.Fatalf("host-report hosts = %+v, want node3 and node1", report.Hosts)
	}
	for index, want := range []string{"node3", "node1"} {
		got := report.Hosts[index]
		if got.Host != want || !slices.Equal(got.Hostnames, []string{host}) {
			t.Errorf("host-report host %d = %+v, want %s with hostname %s", index, got, want, host)
		}
	}
	if report.Hosts[0].Failed != 2 || report.Hosts[0].ExcludeOption != "--exclude=node3" || report.Hosts[1].Succeeded != 1 {
		t.Errorf("host-report = %+v", report.Hosts)
	}
	if shown := e.MustRotari("host-report", "-b", e.Base).Stdout; !strings.Contains(shown, "node3 ("+host+"):") {
		t.Errorf("host-report text does not name node3 with its hostname:\n%s", shown)
	}

	// A wrapper older than its record of SLURMD_NODENAME wrote only its
	// hostname; Slurm's accounting of the attempt names the node, and the
	// attempt counts there, not on a host of its hostname.
	statuses, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", runID, "*", "attempts", "*", "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	older := ""
	for _, path := range statuses {
		var status map[string]any
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &status); err != nil {
			t.Fatal(err)
		}
		if status["slurm_node"] != "node3" {
			continue
		}
		delete(status, "slurm_node")
		if data, err = json.Marshal(status); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		accounting := `{"slurm":{"job_id":"4242","sacct":{"state":"failed"},"source":"sacct","node_list":"node3"}}`
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "scheduler_status.json"), []byte(accounting), 0o644); err != nil {
			t.Fatal(err)
		}
		older = path
		break
	}
	if older == "" {
		t.Fatalf("no attempt recorded node3 among %v", statuses)
	}
	report.Hosts = nil
	if err := json.Unmarshal([]byte(e.MustRotari("host-report", "-b", e.Base, "--json").Stdout), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Hosts) != 2 || report.Hosts[0].Host != "node3" || report.Hosts[0].Failed != 2 || !slices.Equal(report.Hosts[0].Hostnames, []string{host}) {
		t.Errorf("host-report after an older wrapper's record = %+v, want node3 with both failures and hostname %s", report.Hosts, host)
	}

	// --filter-host takes the Slurm name and the hostname alike.
	for _, name := range []string{"node3", host} {
		listed := e.MustRotari("retry", "-p", project, "--filter-host", name, "--dry-run").Stdout
		if !strings.Contains(listed, "bad-a") || !strings.Contains(listed, "bad-b") {
			t.Errorf("retry --filter-host %s --dry-run does not select the failed jobs:\n%s", name, listed)
		}
	}
}

// An attempt that recorded only a hostname, with nothing from Slurm naming
// its node, counts in host-report on the node another attempt recorded with
// that hostname.
func TestHostReportCountsAHostnameOnItsSlurmNode(t *testing.T) {
	covers(t, "CLI-65")
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", fakeNamedSlurm(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "older"
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "bad-a", "--", "false")
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "bad-b", "--", "false")
	if run := cluster.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run with two failing jobs: %s", run)
	}
	statuses, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", "*", "*", "attempts", "*", "status.json"))
	if err != nil || len(statuses) != 2 {
		t.Fatalf("attempt statuses = %v (%v), want two", statuses, err)
	}
	data, err := os.ReadFile(statuses[0])
	if err != nil {
		t.Fatal(err)
	}
	older := strings.Replace(string(data), `,"slurm_node":"node3"`, "", 1)
	if older == string(data) {
		t.Fatalf("status %s records no slurm_node", data)
	}
	if err := os.WriteFile(statuses[0], []byte(older), 0o644); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Hosts []struct {
			Host      string   `json:"host"`
			Hostnames []string `json:"hostnames"`
			Failed    int      `json:"failed"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("host-report", "-b", e.Base, "--json").Stdout), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Hosts) != 1 || report.Hosts[0].Host != "node3" || report.Hosts[0].Failed != 2 || !slices.Equal(report.Hosts[0].Hostnames, []string{mustHostname(t)}) {
		t.Errorf("host-report hosts = %+v, want node3 alone with both failures", report.Hosts)
	}
}

// What a probe found not met on a flagged node is in the probe commands of
// lineage and host-report until a probe meets it, and a probe that passes
// clears the flag only when it met what the flagged jobs failed on: not when
// it checked something else, nor when they failed for another reason.
func TestProbeClearsAFlagOnlyForWhatItChecked(t *testing.T) {
	covers(t, "CLI-48", "CLI-62")
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", fakeNamedSlurm(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	missing := filepath.Join(e.Root, "missing")
	run := func(project, name string, code int, command ...string) {
		t.Helper()
		cluster.MustRotari(append([]string{"add", "-p", project, "-e", "slurm", "--job-name", name, "--"}, command...)...)
		if result := cluster.RotariRun("run", "-p", project, "--quiet"); result.Code != code {
			t.Fatalf("run of %s in %s: %s", name, project, result)
		}
	}
	probe := []string{e.Binary(), "probe", "--require-writable"}
	flagged := func(project string, command ...string) {
		t.Helper()
		for _, name := range []string{"bad-a", "bad-b"} {
			cluster.MustRotari(append([]string{"add", "-p", project, "-e", "slurm", "--job-name", name, "--"}, command...)...)
		}
		run(project, "good", 1, "true")
		// Times are recorded in seconds, and a success in the second of the
		// failure is not after it.
		time.Sleep(1100 * time.Millisecond)
	}
	check := func(project, want string, commandHas bool) {
		t.Helper()
		text := e.MustRotari("host-report", project).Stdout
		if !strings.Contains(text, want) || strings.Contains(text, "  probe: rotari probe-hosts ") != commandHas || strings.Contains(text, "--exclude=node3") != commandHas {
			t.Errorf("host-report %s lacks %q, or its commands are there against %v:\n%s", project, want, commandHas, text)
		}
	}
	const checked = "checked"
	flagged(checked, append(slices.Clone(probe), missing)...)
	again := " --require-writable '" + missing + "'"
	if text := e.MustRotari("lineage", "-p", checked, e.LastRunID(checked)).Stdout; !strings.Contains(text, "    probe: rotari probe-hosts --executor 'slurm' --hosts 'node3'"+again) {
		t.Errorf("lineage's probe does not check %s again:\n%s", missing, text)
	}
	check(checked, again, true)
	check(checked, "; no job succeeded here since\n", true)
	run(checked, "bad-c", 0, append(slices.Clone(probe), e.Root)...)
	check(checked, "; no job succeeded here since, and the probe that passed ", true)
	check(checked, again, true)
	if err := os.Mkdir(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	run(checked, "bad-d", 0, append(slices.Clone(probe), missing)...)
	check(checked, "; a probe has since met what the jobs failed on, last ", false)

	// A path that the wrapper's own check could not read is read by the probe,
	// and one that reads it clears the flag.
	const unread = "unread"
	shared := filepath.Join(e.Root, "shared data")
	for _, name := range []string{"bad-a", "bad-b"} {
		cluster.MustRotari("add", "-p", unread, "-e", "slurm", "--job-name", name, "--require-readable", shared, "--", "true")
	}
	run(unread, "good", 1, "true")
	time.Sleep(1100 * time.Millisecond)
	check(unread, " --require-readable '"+shared+"'", true)
	if text := e.MustRotari("host-report", unread).Stdout; strings.Contains(text, "not checked:") {
		t.Errorf("host-report calls an unreadable path not checked:\n%s", text)
	}
	run(unread, "bad-c", 0, append(slices.Clone(probe), e.Root)...)
	check(unread, "; no job succeeded here since, and the probe that passed ", true)
	if err := os.Mkdir(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Hosts []struct {
			Host   string `json:"host"`
			Target struct {
				RequireReadable []string `json:"require_readable"`
			} `json:"probe_target"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("host-report", "--json", unread).Stdout), &report); err != nil {
		t.Fatal(err)
	}
	reads := []string{e.Binary(), "probe"}
	for _, host := range report.Hosts {
		if host.Host == "node3" {
			for _, path := range host.Target.RequireReadable {
				reads = append(reads, "--require-readable", path)
			}
		}
	}
	run(unread, "bad-d", 0, reads...)
	check(unread, "; a probe has since met what the jobs failed on, last ", false)

	const other = "other"
	flagged(other, "false")
	run(other, "bad-c", 0, append(slices.Clone(probe), e.Root)...)
	check(other, "; no job succeeded here since, and the probe that passed ", true)
	run(other, "bad-d", 0, "true")
	check(other, "; a job succeeded here since, last ", false)
}

// A GPU fault that only the log of a flagged node's job shows is given beside
// the flag, and the node's probe then starts CUDA there; the cause recorded
// for the job is still named as not checked, and a probe that passes does not
// clear the flag.
func TestProbeStartsCUDAForAGPUFaultInALog(t *testing.T) {
	covers(t, "CLI-48", "CLI-62")
	e := support.NewEnv(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "python3"), []byte("#!/bin/sh\necho ok 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cluster := e.WithVar("PATH", strings.Join([]string{bin, fakeNamedSlurm(t), os.Getenv("PATH")}, string(os.PathListSeparator)))
	const project = "gpu"
	const fault = "Unable to determine the device handle for gpu 0000:0C:00.0: Unknown Error"
	add := func(name string, command ...string) {
		cluster.MustRotari(append([]string{"add", "-p", project, "-e", "slurm", "--assume-gpus", "1", "--job-name", name, "--"}, command...)...)
	}
	add("bad-a", "sh", "-c", "no-such-command-here")
	add("bad-b", "sh", "-c", "echo '"+fault+"'; no-such-command-here")
	add("good", "true")
	if result := cluster.RotariRun("run", "-p", project, "--quiet"); result.Code != 1 {
		t.Fatalf("run: %s", result)
	}
	runID := e.LastRunID(project)
	const (
		probe      = "probe: rotari probe-hosts --executor 'slurm' --hosts 'node3' --require-gpus '1' --require-cuda-init --require-writable "
		notChecked = "not checked: Command or executable not found\n"
	)
	inLog := regexp.MustCompile(`\n +GPU fault in the log of job \S+: ` + regexp.QuoteMeta(fault) + `\n`)
	for name, text := range map[string]string{
		"lineage":     e.MustRotari("lineage", "-p", project, runID).Stdout,
		"host-report": e.MustRotari("host-report", project).Stdout,
	} {
		if !strings.Contains(text, probe) || !strings.Contains(text, notChecked) || !inLog.MatchString(text) {
			t.Errorf("%s lacks the GPU fault, a probe that starts CUDA, or what it does not check:\n%s", name, text)
		}
	}
	var web struct {
		Summary struct {
			Nodes []struct {
				Fault *struct {
					JobID    string `json:"job_id"`
					Evidence string `json:"evidence"`
				} `json:"gpu_fault"`
				Target struct {
					RequireCUDAInit bool `json:"require_cuda_init"`
				} `json:"probe_target"`
			} `json:"nodes"`
		} `json:"lineage_summary"`
	}
	body := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(runID)).Body
	if err := json.Unmarshal([]byte(body), &web); err != nil {
		t.Fatal(err)
	}
	if nodes := web.Summary.Nodes; len(nodes) != 1 || nodes[0].Fault == nil || nodes[0].Fault.Evidence != fault || !nodes[0].Target.RequireCUDAInit {
		t.Errorf("Web nodes = %+v, want the GPU fault and a probe that starts CUDA", nodes)
	}
	// Times are recorded in seconds, and a probe in the second of the failure
	// is not after it.
	time.Sleep(1100 * time.Millisecond)
	add("bad-c", e.Binary(), "probe", "--require-cuda-init")
	if result := cluster.RotariRun("run", "-p", project, "--quiet"); result.Code != 0 {
		t.Fatalf("the probe did not pass: %s", result)
	}
	if text := e.MustRotari("host-report", project).Stdout; !strings.Contains(text, "; no job succeeded here since, and the probe that passed ") || !strings.Contains(text, "CUDA starts") {
		t.Errorf("host-report after a passing probe, want the flag kept and the check named:\n%s", text)
	}
}
