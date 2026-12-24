package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// probeHostsCluster is a fake Slurm whose partition gpu has gpu01 (idle),
// gpu02 (mixed), gpu03 (drained), and gpu04 (not responding), whose
// partition cpu has cpu01 (idle) and gpu02 again, whose sbatch
// records its arguments, and whose jobs complete on their node; its
// environment configures the slurm executor, which probe-hosts takes.
func probeHostsCluster(t *testing.T) (*support.Env, *support.Env, string) {
	t.Helper()
	bin := t.TempDir()
	submitted := filepath.Join(bin, "sbatch.log")
	for name, script := range map[string]string{
		"sinfo": `case "$*" in
*--partition=gpu) printf 'gpu01|idle\ngpu02|mix\ngpu03|drain\ngpu04|idle*\ngpu02|mix\n' ;;
*--partition=cpu) printf 'cpu01|idle\ngpu02|mix\n' ;;
*--nodes=*) printf 'gpu01|idle\n' ;;
*) echo "sinfo: unexpected $*" >&2; exit 1 ;;
esac`,
		"sbatch": `echo "$*" >> '` + submitted + `'
echo $$`,
		"squeue": "exit 0",
		"sacct": `case "$*" in
*NodeList,ElapsedRaw*) echo 'COMPLETED|0:0|gpu01|3' ;;
*) echo 'COMPLETED|0:0' ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := support.NewEnv(t)
	return e, e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH")).WithVar("ROTARI_EXECUTOR", "slurm"), submitted
}

// probe-hosts submits one rotari probe job pinned to each usable node of a
// partition, as a run of the probe-hosts project, skipping and naming the
// others; each job asks for little, is removed by Slurm if it does not
// start within the pending limit, and counts toward the project's shared
// limit.
func TestProbeHostsSubmitsOneProbePerUsableHost(t *testing.T) {
	covers(t, "CLI-63")
	e, cluster, submitted := probeHostsCluster(t)

	preview := cluster.MustRotari("probe-hosts", "--partition", "gpu", "--require-gpus", "1", "--path", "/scratch", "--dry-run")
	for _, want := range []string{"Would probe 2 hosts: gpu01, gpu02", "Skipped 2: gpu03 (drain), gpu04 (idle*)", "--nodelist=gpu01"} {
		if !strings.Contains(preview.Stdout, want) {
			t.Errorf("dry run lacks %q:\n%s", want, preview.Stdout)
		}
	}
	if _, err := os.Stat(submitted); !os.IsNotExist(err) {
		t.Fatalf("the dry run submitted: %v", err)
	}

	started := cluster.MustRotari("probe-hosts", "--partition", "gpu", "--require-gpus", "1", "--path", "/scratch", "--pending-limit", "15m", "--json")
	if strings.Contains(started.Stderr, "queued more than once") {
		t.Errorf("probe-hosts passed on add's duplicate warning: %s", started.Stderr)
	}
	var round struct {
		RunID   string   `json:"run_id"`
		Project string   `json:"project"`
		Command []string `json:"command"`
		Jobs    []struct {
			Host string `json:"host"`
		} `json:"jobs"`
		Skipped []struct {
			Host  string `json:"host"`
			State string `json:"state"`
		} `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(started.Stdout), &round); err != nil {
		t.Fatalf("probe-hosts --json: %v\n%s", err, started.Stdout)
	}
	if round.RunID == "" || round.Project != "probe-hosts" || len(round.Jobs) != 2 || len(round.Skipped) != 2 {
		t.Fatalf("round = %+v", round)
	}
	if len(round.Command) < 2 || !filepath.IsAbs(round.Command[0]) || round.Command[1] != "probe" ||
		!strings.Contains(strings.Join(round.Command, " "), "probe --require-gpus 1 --allocated-gpus 1 --path /scratch") {
		t.Errorf("command = %q, want this rotari's probe with the checks", round.Command)
	}
	e.MustRotari("wait", "-p", "probe-hosts", round.RunID)
	data, err := os.ReadFile(submitted)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("sbatch ran %d times, want 2:\n%s", len(lines), data)
	}
	for index, host := range []string{"gpu01", "gpu02"} {
		for _, want := range []string{"--job-name=probe-" + host, "--nodelist=" + host, "--nodes=1", "--time=5", "--deadline=now+1200", "--partition=gpu", "--cpus-per-task=1", "--mem=1G", "--gres=gpu:1"} {
			if !strings.Contains(" "+lines[index]+" ", " "+want+" ") {
				t.Errorf("sbatch for %s lacks %s: %s", host, want, lines[index])
			}
		}
	}
	shown := e.MustRotari("show", "-p", "probe-hosts", round.RunID).Stdout
	for _, want := range []string{"Run name: probe-hosts", "probe-gpu01", "probe-gpu02", "rotari probe-hosts: 2 hosts of partition gpu; skipped gpu03 (drain), gpu04 (idle*)", "success: 2"} {
		if !strings.Contains(shown, want) {
			t.Errorf("show lacks %q:\n%s", want, shown)
		}
	}
	limit, err := os.ReadFile(filepath.Join(e.Base, "projects", "probe-hosts", "config.toml"))
	if err != nil || !strings.Contains(string(limit), "[concurrency.project]\ntotal = 2\n") {
		t.Errorf("project limit = %q, %v", limit, err)
	}

	// Named hosts: one sinfo does not know is skipped as unknown.
	named := cluster.MustRotari("probe-hosts", "--hosts", "gpu01,nosuch", "--probe-concurrency", "3")
	if !strings.Contains(named.Stdout, "Probing 1 host: gpu01") || !strings.Contains(named.Stdout, "Skipped 1: nosuch (unknown)") {
		t.Errorf("probe-hosts --hosts:\n%s", named.Stdout)
	}
	if limit, _ := os.ReadFile(filepath.Join(e.Base, "projects", "probe-hosts", "config.toml")); !strings.Contains(string(limit), "total = 3\n") {
		t.Errorf("--probe-concurrency 3 left the limit %q", limit)
	}
}

// Several partitions are listed in the order given: a node in more than one
// is probed once, submitted to the first, and excluded hosts are skipped and
// named with the others.
func TestProbeHostsTakesSeveralPartitionsAndExclusions(t *testing.T) {
	covers(t, "CLI-63")
	e, cluster, submitted := probeHostsCluster(t)
	started := cluster.MustRotari("probe-hosts", "--partition", "cpu,gpu", "--exclude-hosts", "gpu01", "--exclude-hosts", "gpu03", "--json")
	var round struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Host      string `json:"host"`
			Partition string `json:"partition"`
		} `json:"jobs"`
		Skipped []struct {
			Host  string `json:"host"`
			State string `json:"state"`
		} `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(started.Stdout), &round); err != nil {
		t.Fatalf("probe-hosts --json: %v\n%s", err, started.Stdout)
	}
	var jobs, skipped []string
	for _, job := range round.Jobs {
		jobs = append(jobs, job.Host+"@"+job.Partition)
	}
	for _, host := range round.Skipped {
		skipped = append(skipped, host.Host+" "+host.State)
	}
	if got, want := strings.Join(jobs, ","), "cpu01@cpu,gpu02@cpu"; got != want {
		t.Errorf("jobs %s, want %s", got, want)
	}
	if got, want := strings.Join(skipped, ","), "gpu01 excluded,gpu03 excluded,gpu04 idle*"; got != want {
		t.Errorf("skipped %s, want %s", got, want)
	}
	e.MustRotari("wait", "-p", "probe-hosts", round.RunID)
	data, err := os.ReadFile(submitted)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) != 2 ||
		!strings.Contains(lines[0], "--nodelist=cpu01 ") || !strings.Contains(lines[0], " --partition=cpu ") ||
		!strings.Contains(lines[1], "--nodelist=gpu02 ") || !strings.Contains(lines[1], " --partition=cpu ") {
		t.Errorf("sbatch ran with:\n%s\nwant cpu01 and gpu02 each in partition cpu", data)
	}
	if shown := e.MustRotari("show", "-p", "probe-hosts", round.RunID).Stdout; !strings.Contains(shown, "2 hosts of partitions cpu,gpu; skipped gpu01 (excluded), gpu03 (excluded), gpu04 (idle*)") {
		t.Errorf("show lacks the round's note:\n%s", shown)
	}
}

// probe-hosts refuses what it cannot honor, and never overwrites a config
// file or runs queued jobs it did not add.
func TestProbeHostsRefusesWhatItCannotHonor(t *testing.T) {
	covers(t, "CLI-63")
	e, cluster, submitted := probeHostsCluster(t)
	for _, test := range []struct {
		args []string
		want string
	}{
		{nil, "give --hosts HOST,... or --partition PARTITION"},
		{[]string{"--partition", "gpu", "--hosts", "gpu01"}, "not both"},
		{[]string{"--partition", "gpu", "--executor-option", "--nodelist=gpu09"}, "--executor-option --nodelist is set by probe-hosts itself"},
		{[]string{"--partition", "gpu", "--pending-limit", "10s"}, "invalid --pending-limit"},
		{[]string{"--partition", "gpu", "--require-free", "/tmp"}, "invalid --require-free"},
		{[]string{"--hosts", "gpu01;reboot"}, `invalid host "gpu01;reboot"`},
		{[]string{"--partition", "nosuch"}, "sinfo: unexpected"},
		{[]string{"--partition", "gpu,cpu,gpu"}, "gpu is given twice"},
		{[]string{"--partition", "gpu", "--exclude-hosts", "cpu01"}, "excluded host is not among the hosts listed: cpu01"},
		// What another executor takes, and what it does not.
		{[]string{"--executor", "ssh"}, "give --hosts HOST,... for the ssh executor"},
		{[]string{"--executor", "ssh", "--partition", "gpu"}, "--partition is for slurm, not the ssh executor"},
		{[]string{"--executor", "ssh", "--hosts", "gpu01", "--pending-limit", "5m"}, "--pending-limit is not for the ssh executor"},
		{[]string{"--executor", "ssh", "--hosts", "gpu01", "--executor-option", "-p 22"}, `invalid --executor-option "-p 22"`},
		{[]string{"--executor", "local", "--hosts", "gpu01"}, "--hosts is not for the local executor"},
		{[]string{"--executor", "local", "--executor-option", "-x"}, "--executor-option is not for the local executor"},
		{[]string{"--executor", "nosuch"}, "nosuch"},
	} {
		result := cluster.Rotari(append([]string{"probe-hosts"}, test.args...)...)
		if result.Code != 1 || !strings.Contains(result.Stderr, test.want) {
			t.Errorf("probe-hosts %q = %d %q, want exit 1 naming %q", test.args, result.Code, result.Stderr, test.want)
		}
	}
	if _, err := os.Stat(submitted); !os.IsNotExist(err) {
		t.Fatalf("a refused round submitted: %v", err)
	}
	// A job already queued in the project would run with the round.
	e.MustRotari("add", "-p", "probe-hosts", "--", "true")
	if result := cluster.Rotari("probe-hosts", "--hosts", "gpu01"); result.Code != 1 || !strings.Contains(result.Stderr, "already holds 1 jobs") {
		t.Errorf("probe-hosts with a queued job = %d %q", result.Code, result.Stderr)
	}
	e.MustRotari("reset", "-p", "probe-hosts")
	// A config file someone else wrote is left alone, and nothing runs.
	config := filepath.Join(e.Base, "projects", "probe-hosts", "config.toml")
	if err := os.WriteFile(config, []byte("[concurrency.project]\ntotal = 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if result := cluster.Rotari("probe-hosts", "--hosts", "gpu01"); result.Code != 1 || !strings.Contains(result.Stderr, "probe-hosts does not write") {
		t.Errorf("probe-hosts with a foreign config = %d %q", result.Code, result.Stderr)
	}
	if data, _ := os.ReadFile(config); string(data) != "[concurrency.project]\ntotal = 9\n" {
		t.Errorf("the foreign config was changed: %s", data)
	}
	if _, err := os.Stat(submitted); !os.IsNotExist(err) {
		t.Errorf("a refused round submitted: %v", err)
	}
}

// config --probe-hosts writes the commented probe-hosts.toml template into
// the state directory, readable and writable only by the user, never over
// an existing file; --output - prints it, and options that name another
// place or format are refused.
func TestConfigWritesTheProbeHostsTemplate(t *testing.T) {
	covers(t, "CLI-64")
	e := support.NewEnv(t)
	printed := e.MustRotari("config", "--probe-hosts", "--output", "-").Stdout
	for _, want := range []string{"[[schedule]]", "--allow-probe-hosts", "interval"} {
		if !strings.Contains(printed, want) {
			t.Errorf("the template lacks %q:\n%s", want, printed)
		}
	}
	path := filepath.Join(e.Base, "probe-hosts.toml")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("--output - wrote the file: %v", err)
	}
	written := e.MustRotari("config", "--probe-hosts")
	if !strings.Contains(written.Stderr, "Wrote "+path) {
		t.Errorf("config --probe-hosts said %q", written.Stderr)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("probe-hosts.toml = %v, %v; want mode 0600", info, err)
	}
	if data, _ := os.ReadFile(path); string(data) != printed {
		t.Errorf("the written template differs from the printed one:\n%s", data)
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{nil, "refusing to overwrite existing " + path},
		{[]string{"--output", filepath.Join(e.Root, "x.toml")}, "only place rotari reads it"},
		{[]string{"--format", "json", "--output", "-"}, "only supports TOML"},
		{[]string{"--project-name", "p", "--output", "-"}, "cannot be combined with --project-name"},
		{[]string{"--list"}, "cannot be combined with --list"},
	} {
		result := e.Rotari(append([]string{"config", "--probe-hosts"}, test.args...)...)
		if result.Code != 1 || !strings.Contains(result.Stderr, test.want) {
			t.Errorf("config --probe-hosts %q = %d %q, want %q", test.args, result.Code, result.Stderr, test.want)
		}
	}
	// The template has no schedule, and the Web UI can read it.
	base := e.StartWeb()
	response := e.HTTPGet(base + "/api/probe-hosts")
	if response.Status != 200 || !strings.Contains(response.Body, `"exists":true`) || !strings.Contains(response.Body, `"schedules":[]`) || strings.Contains(response.Body, `"problem"`) {
		t.Errorf("GET /api/probe-hosts after config --probe-hosts = %d %s", response.Status, response.Body)
	}
}

// Without a configured executor probe-hosts probes this host with local;
// with ssh it probes each listed host, its ssh target, with no state check
// and no allocated GPUs; local and ssh jobs are stopped after the time limit
// rotari gives them.
func TestProbeHostsRunsLocallyAndOverSSH(t *testing.T) {
	covers(t, "CLI-63")
	e := support.NewEnv(t)
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	local := e.MustRotari("probe-hosts", "--json")
	var round struct {
		RunID    string   `json:"run_id"`
		Executor string   `json:"executor"`
		Timeout  string   `json:"timeout"`
		Pending  string   `json:"pending_limit"`
		Command  []string `json:"command"`
		Jobs     []struct {
			Host            string   `json:"host"`
			ExecutorOptions []string `json:"executor_options"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(local.Stdout), &round); err != nil {
		t.Fatalf("probe-hosts --json: %v\n%s", err, local.Stdout)
	}
	if round.Executor != "local" || round.Timeout != "5m0s" || round.Pending != "" || len(round.Jobs) != 1 || round.Jobs[0].Host != hostname {
		t.Fatalf("local round = %+v, want one job on %s with a 5m timeout", round, hostname)
	}
	e.MustRotari("wait", "-p", "probe-hosts", round.RunID)
	shown := e.MustRotari("show", "-p", "probe-hosts", round.RunID).Stdout
	if !strings.Contains(shown, "probe-"+hostname) || !strings.Contains(shown, "success: 1") {
		t.Errorf("show of the local round:\n%s", shown)
	}
	if report := e.MustRotari("host-report", "-b", e.Base).Stdout; !strings.Contains(report, hostname) {
		t.Errorf("host-report lacks the probed host %s:\n%s", hostname, report)
	}

	// Hosts under .invalid never resolve, so ssh reaches none of them.
	remote := e
	preview := remote.MustRotari("probe-hosts", "--executor", "ssh", "--hosts", "node-a.invalid,node-b.invalid", "--exclude-hosts", "node-b.invalid", "--require-gpus", "1", "--executor-option", "-oConnectTimeout=3", "--dry-run", "--json")
	if err := json.Unmarshal([]byte(preview.Stdout), &round); err != nil {
		t.Fatalf("probe-hosts --dry-run --json: %v\n%s", err, preview.Stdout)
	}
	if strings.Contains(strings.Join(round.Command, " "), "--allocated-gpus") || len(round.Jobs) != 1 ||
		strings.Join(round.Jobs[0].ExecutorOptions, " ") != "node-a.invalid -oConnectTimeout=3" || round.Timeout != "5m0s" {
		t.Fatalf("ssh plan = %+v, want node-a.invalid as the ssh target with its option, and no allocated GPUs", round)
	}
	started := remote.MustRotari("probe-hosts", "--executor", "ssh", "--hosts", "node-a.invalid", "--executor-option", "-oConnectTimeout=3", "--json")
	if err := json.Unmarshal([]byte(started.Stdout), &round); err != nil {
		t.Fatalf("probe-hosts --json: %v\n%s", err, started.Stdout)
	}
	remote.Rotari("wait", "-p", "probe-hosts", round.RunID)
	// The unreachable host fails its probe, on that host.
	if shown := e.MustRotari("show", "-p", "probe-hosts", round.RunID).Stdout; !strings.Contains(shown, "probe-node-a.invalid") ||
		!strings.Contains(shown, "ssh (node-a.invalid -oConnectTimeout=3)") || !strings.Contains(shown, "failed: 1") {
		t.Errorf("show of the ssh round:\n%s", shown)
	}
}
