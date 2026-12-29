package probehosts

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
)

func request(edit func(*Request)) Request {
	value := Request{BaseDir: "/state", Executor: "slurm", Partition: "gpu", Concurrency: DefaultConcurrency, PendingLimit: DefaultPendingLimit}
	if edit != nil {
		edit(&value)
	}
	return value
}

func listing(nodes ...executor.NodeState) NodeLister {
	return func(string, string, []string) ([]executor.NodeState, error) { return nodes, nil }
}

// A round probes the usable nodes, skips the others with their state, and
// pins each job to its host with a small request and the pending limit.
func TestPreparePlansOneJobPerUsableHost(t *testing.T) {
	plan, err := Prepare(request(func(r *Request) {
		r.Checks = Checks{RequireGPUs: "2", Paths: []string{"/scratch"}}
		r.ExecutorOptions = []string{"--account=lab", "--mem=4G"}
		r.PendingLimit = 15 * time.Minute
	}), "/opt/rotari", listing(
		executor.NodeState{Name: "gpu01", State: "idle", Usable: true},
		executor.NodeState{Name: "gpu02", State: "drain"},
		executor.NodeState{Name: "bad;name", State: "idle", Usable: true},
	))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/opt/rotari", "probe", "--require-gpus", "2", "--allocated-gpus", "2", "--path", "/scratch"}; !reflect.DeepEqual(plan.Command, want) {
		t.Errorf("command = %q, want %q", plan.Command, want)
	}
	want := []Job{{Host: "gpu01", Partition: "gpu", ExecutorOptions: []string{
		"--nodelist=gpu01", "--nodes=1", "--time=5", "--deadline=now+1200", "--partition=gpu",
		"--ntasks=1", "--cpus-per-task=1", "--gres=gpu:2", "--account=lab", "--mem=4G",
	}}}
	if !reflect.DeepEqual(plan.Jobs, want) {
		t.Errorf("jobs = %+v, want %+v", plan.Jobs, want)
	}
	if skipped := []Skipped{{"gpu02", "drain"}, {"bad;name", "invalid name"}}; !reflect.DeepEqual(plan.Skipped, skipped) {
		t.Errorf("skipped = %+v, want %+v", plan.Skipped, skipped)
	}
	if note := plan.note(); note != "rotari probe-hosts: 1 host of partition gpu; skipped gpu02 (drain), bad;name (invalid name)" {
		t.Errorf("note = %q", note)
	}
}

// A CUDA check alone asks for one GPU; a --gres of the request replaces it.
func TestPrepareAsksForAGPUOnlyForGPUChecks(t *testing.T) {
	node := listing(executor.NodeState{Name: "n1", State: "mix", Usable: true})
	for _, test := range []struct {
		checks  Checks
		options []string
		gres    string
	}{
		{Checks{}, nil, ""},
		{Checks{RequireCUDA: "12.1"}, nil, "--gres=gpu:1"},
		{Checks{RequireCUDAInit: true}, nil, "--gres=gpu:1"},
		{Checks{RequireCUDAInit: true, RequireGPUs: "2"}, nil, "--gres=gpu:2"},
		{Checks{RequireCUDA: "12.1"}, []string{"--gres=gpu:a100:1"}, ""},
	} {
		plan, err := Prepare(request(func(r *Request) { r.Checks, r.ExecutorOptions = test.checks, test.options }), "rotari", node)
		if err != nil {
			t.Fatal(err)
		}
		var gres []string
		for _, option := range plan.Jobs[0].ExecutorOptions {
			if strings.HasPrefix(option, "--gres=gpu:") && !strings.Contains(option, "a100") {
				gres = append(gres, option)
			}
		}
		if got := strings.Join(gres, ","); got != test.gres {
			t.Errorf("checks %+v options %q: gres %q, want %q", test.checks, test.options, got, test.gres)
		}
	}
}

// What a probe-hosts round cannot honor is refused before anything is read.
func TestPrepareRefusesInvalidRequests(t *testing.T) {
	listed := false
	list := func(string, string, []string) ([]executor.NodeState, error) { listed = true; return nil, nil }
	for want, edit := range map[string]func(*Request){
		"not both":                   func(r *Request) { r.Hosts = []string{"a"} },
		"give --hosts":               func(r *Request) { r.Partition = "" },
		"invalid host":               func(r *Request) { r.Partition, r.Hosts = "", []string{"a,b"} },
		"invalid --partition":        func(r *Request) { r.Partition = "-x" },
		"gpu,,cpu":                   func(r *Request) { r.Partition = "gpu,,cpu" },
		"gpu is given twice":         func(r *Request) { r.Partition = "gpu,cpu,gpu" },
		"invalid excluded host":      func(r *Request) { r.ExcludeHosts = []string{"a b"} },
		"set by probe-hosts":         func(r *Request) { r.ExecutorOptions = []string{"--nodelist=x"} },
		"-t is set by probe-hosts":   func(r *Request) { r.ExecutorOptions = []string{"-t10"} },
		"want an option":             func(r *Request) { r.ExecutorOptions = []string{"account"} },
		"--probe-concurrency 0":      func(r *Request) { r.Concurrency = 0 },
		"--pending-limit 30s":        func(r *Request) { r.PendingLimit = 30 * time.Second },
		"invalid --require-gpus":     func(r *Request) { r.Checks.RequireGPUs = "0" },
		"invalid --require-cuda":     func(r *Request) { r.Checks.RequireCUDA = "twelve" },
		"invalid --require-readable": func(r *Request) { r.Checks.RequireReadable = []string{""} },
		"invalid --require-free":     func(r *Request) { r.Checks.RequireFree = []string{"/tmp"} },
	} {
		if _, err := Prepare(request(edit), "rotari", list); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error naming %q, got %v", want, err)
		}
	}
	if listed {
		t.Error("an invalid request listed nodes")
	}
}

// Each partition is listed in turn; a node also in a later partition is
// probed once, submitted to the first, and excluded hosts are skipped.
func TestPrepareProbesEachNodeOfSeveralPartitionsOnce(t *testing.T) {
	partitions := map[string][]executor.NodeState{
		"gpu": {{Name: "n2", State: "idle", Usable: true}, {Name: "n3", State: "mix", Usable: true}},
		"cpu": {{Name: "n1", State: "idle", Usable: true}, {Name: "n2", State: "idle", Usable: true}, {Name: "n4", State: "idle", Usable: true}},
	}
	var asked []string
	list := func(_, partition string, hosts []string) ([]executor.NodeState, error) {
		if hosts != nil {
			t.Errorf("listed hosts %q with partition %q", hosts, partition)
		}
		asked = append(asked, partition)
		return partitions[partition], nil
	}
	plan, err := Prepare(request(func(r *Request) { r.Partition, r.ExcludeHosts = "gpu,cpu", []string{"n4"} }), "rotari", list)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asked, []string{"gpu", "cpu"}) {
		t.Errorf("listed partitions %q, want gpu then cpu", asked)
	}
	var got []string
	for _, job := range plan.Jobs {
		var partition string
		for _, option := range job.ExecutorOptions {
			if value, ok := strings.CutPrefix(option, "--partition="); ok {
				partition += value
			}
		}
		got = append(got, job.Host+"@"+job.Partition+"/"+partition)
	}
	if want := []string{"n2@gpu/gpu", "n3@gpu/gpu", "n1@cpu/cpu"}; !reflect.DeepEqual(got, want) {
		t.Errorf("jobs %q, want %q", got, want)
	}
	if want := []Skipped{{"n4", "excluded"}}; !reflect.DeepEqual(plan.Skipped, want) {
		t.Errorf("skipped %+v, want %+v", plan.Skipped, want)
	}
	if note := plan.note(); note != "rotari probe-hosts: 3 hosts of partitions gpu,cpu; skipped n4 (excluded)" {
		t.Errorf("note = %q", note)
	}

	// An excluded host that is not listed is an error, not ignored, and so is
	// a partition sinfo lists no node of.
	if _, err := Prepare(request(func(r *Request) { r.Partition, r.ExcludeHosts = "gpu", []string{"n1", "n9"} }), "rotari", list); err == nil || err.Error() != "excluded hosts are not among the hosts listed: n1, n9" {
		t.Errorf("err = %v", err)
	}
	failed := errors.New("sinfo lists no node in partition \"gpux\"")
	_, err = Prepare(request(func(r *Request) { r.Partition = "gpu,gpux" }), "rotari", func(_, partition string, _ []string) ([]executor.NodeState, error) {
		if partition == "gpux" {
			return nil, failed
		}
		return partitions[partition], nil
	})
	if !errors.Is(err, failed) {
		t.Errorf("err = %v, want the second partition's listing error", err)
	}

	// Hosts named with no partition are submitted without one.
	plan, err = Prepare(request(func(r *Request) { r.Partition, r.Hosts, r.ExcludeHosts = "", []string{"n1", "n2"}, []string{"n2"} }), "rotari",
		listing(executor.NodeState{Name: "n1", State: "idle", Usable: true}, executor.NodeState{Name: "n2", State: "idle", Usable: true}))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Jobs) != 1 || plan.Jobs[0].Partition != "" || slices.ContainsFunc(plan.Jobs[0].ExecutorOptions, func(o string) bool { return strings.HasPrefix(o, "--partition") }) {
		t.Errorf("jobs %+v, want n1 alone with no partition", plan.Jobs)
	}
}

// With no usable host there is nothing to submit; a listing error is
// returned as it is.
func TestPrepareNeedsAUsableHost(t *testing.T) {
	_, err := Prepare(request(nil), "rotari", listing(executor.NodeState{Name: "n1", State: "down*"}))
	if err == nil || !strings.Contains(err.Error(), "no host to probe: n1 (down*)") {
		t.Errorf("err = %v", err)
	}
	failed := errors.New("sinfo failed")
	if _, err := Prepare(request(nil), "rotari", func(string, string, []string) ([]executor.NodeState, error) { return nil, failed }); !errors.Is(err, failed) {
		t.Errorf("err = %v, want the listing error", err)
	}
}

// The project's limit file is written and rewritten by probe-hosts; a
// config file it did not write is refused, not overwritten.
func TestEnsureLimitWritesOnlyItsOwnFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	for _, n := range []int{2, 2, 5} {
		if err := EnsureLimit(dir, n); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), limitHeader) || !strings.Contains(string(data), "[concurrency.project]\ntotal = "+string(rune('0'+n))+"\n") {
			t.Errorf("after %d:\n%s", n, data)
		}
	}
	if err := os.WriteFile(path, []byte("[concurrency.project]\ntotal = 5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureLimit(dir, 5); err == nil || !strings.Contains(err.Error(), "does not write") {
		t.Errorf("err = %v, want a refusal", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "[concurrency.project]\ntotal = 5\n" {
		t.Errorf("the file was changed: %s", data)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "config.yaml"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureLimit(other, 2); err == nil || !strings.Contains(err.Error(), "config.yaml") {
		t.Errorf("err = %v, want config.yaml named", err)
	}
}

// Each scheduler pins a job to its host in its own options, with its time
// limit, GPUs where it allocates them, and a queue's job to that queue.
func TestPreparePinsJobsOnEveryScheduler(t *testing.T) {
	node := listing(executor.NodeState{Name: "n1", State: "free", Usable: true})
	for _, test := range []struct {
		executor, queue string
		options         []string
		want            []string
		allocated       bool
	}{
		{"pbs", "gpu", []string{"-A lab"}, []string{"-l", "select=1:host=n1:ncpus=1:mem=1gb:ngpus=2", "-l", "walltime=00:05:00", "-q", "gpu", "-A lab"}, true},
		{"lsf", "", nil, []string{"-m", "n1", "-n", "1", "-W", "5", "-gpu", "num=2"}, true},
		{"sge", "all.q", []string{"-l gpu=2"}, []string{"-l", "h_rt=0:5:0", "-q", "all.q@n1", "-l gpu=2"}, false},
		{"sge", "", nil, []string{"-l", "h_rt=0:5:0", "-l", "hostname=n1"}, false},
		{"condor", "", []string{"Request_Memory=4GB"}, []string{`requirements='Machine == "n1"'`, "allowed_execute_duration=300", "request_cpus=1", "request_gpus=2", "Request_Memory=4GB"}, true},
	} {
		hosts := []string(nil)
		if test.queue == "" {
			hosts = []string{"n1"}
		}
		plan, err := Prepare(request(func(r *Request) {
			r.Executor, r.Partition, r.Queue, r.Hosts, r.ExecutorOptions = test.executor, "", test.queue, hosts, test.options
			r.Checks = Checks{RequireGPUs: "2"}
		}), "rotari", node)
		if err != nil {
			t.Fatalf("%s: %v", test.executor, err)
		}
		if len(plan.Jobs) != 1 || !reflect.DeepEqual(plan.Jobs[0].ExecutorOptions, test.want) || plan.Jobs[0].Queue != test.queue {
			t.Errorf("%s jobs = %+v, want options %q in queue %q", test.executor, plan.Jobs, test.want, test.queue)
		}
		if allocated := slices.Contains(plan.Command, "--allocated-gpus"); allocated != test.allocated || plan.PendingLimit == "" || plan.Timeout != "" {
			t.Errorf("%s plan = %+v, want allocated GPUs %v, a pending limit, and no rotari timeout", test.executor, plan, test.allocated)
		}
	}
	for _, test := range []struct {
		executor string
		options  []string
		want     string
	}{
		{"pbs", []string{"-l walltime=1:00:00"}, "sets walltime"},
		{"pbs", []string{"-q", "other"}, "--executor-option -q is set by probe-hosts"},
		{"lsf", []string{"-m other"}, "--executor-option -m is set by probe-hosts"},
		{"sge", []string{"-l hostname=other"}, "sets hostname"},
	} {
		_, err := Prepare(request(func(r *Request) {
			r.Executor, r.Partition, r.Queue, r.ExecutorOptions = test.executor, "", "q", test.options
		}), "rotari", node)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s %q = %v, want an error naming %q", test.executor, test.options, err, test.want)
		}
	}
	for option, want := range map[string]string{
		"allowed_execute_duration=9000": "is set by probe-hosts", "output=x": "rotari sets it", "-name other": "want a submit command",
	} {
		_, err := Prepare(request(func(r *Request) {
			r.Executor, r.Partition, r.Hosts, r.ExecutorOptions = "condor", "", []string{"n1"}, []string{option}
		}), "rotari", node)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("condor %q = %v, want an error naming %q", option, err, want)
		}
	}
	if _, err := Prepare(request(func(r *Request) { r.Executor = "pbs" }), "rotari", node); err == nil || !strings.Contains(err.Error(), "--partition is for slurm") {
		t.Errorf("pbs with a partition = %v", err)
	}
}
