package runlineage

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// ranOn is task of the Slurm array "train" that ran on host for elapsed and
// ended with status.
func ranOn(task int, host string, elapsed time.Duration, status string) Job {
	job := failedTask(task, status, model.JobResult{})
	if status == StatusFailed {
		job.Result.ExitCode = 1
	}
	job.Spec.Executor = "slurm"
	job.Ran = &Execution{Hosts: []string{host}, Elapsed: elapsed}
	return job
}

func TestNodeFailuresSuggestExcludingAHostWhereJobsOnlyFailQuickly(t *testing.T) {
	quick, slow := 5*time.Second, 2*time.Minute
	exits := func(job Job, code int) Job {
		job.Result.ExitCode = code
		return job
	}
	startup := func(job Job) Job {
		elapsed := int64(1)
		job.Result.NoLog = true
		job.Result.Slurm = &model.SlurmEvidence{
			Source: "sacct", Sacct: &model.SchedulerObservation{State: "failed"},
			SlurmAllocation: model.SlurmAllocation{NodeList: job.Ran.Hosts[0], ElapsedSeconds: &elapsed},
		}
		return job
	}
	unmet := func(job Job, note string) Job {
		job.Result.Error = model.UnmetRequirementErrorPrefix + " free space in /data at least 50G: 1.0 GiB free" + note
		return job
	}
	sharedNote, allocationNote := model.UnmetSharedNote("nfs4"), model.UnmetAllocationNote(1)
	tests := []struct {
		name string
		jobs []Job
		// suggested are the hosts with a suggestion, separated by spaces.
		suggested string
	}{
		{"quick failures on one host, successes on another", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu07", slow, StatusSuccess),
		}, "gpu12"},
		{"a slow failure elsewhere also ran", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), exits(ranOn(3, "gpu07", slow, StatusFailed), 3),
		}, "gpu12"},
		{"the same cause on a host that ran longer", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu07", slow, StatusFailed),
		}, ""},
		{"the same cause on a host where another job succeeded", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu07", quick, StatusFailed), ranOn(4, "gpu07", slow, StatusSuccess),
		}, ""},
		{"the same cause on two hosts where nothing worked", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed),
			ranOn(3, "gpu13", quick, StatusFailed), ranOn(4, "gpu13", quick, StatusFailed), ranOn(5, "gpu07", slow, StatusSuccess),
		}, "gpu12 gpu13"},
		{"one of the host's two failures is the job's own", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), exits(ranOn(2, "gpu12", quick, StatusFailed), 3), ranOn(3, "gpu07", slow, StatusFailed),
		}, ""},
		{"two failures remain beside the job's own", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), exits(ranOn(2, "gpu12", quick, StatusFailed), 3), exits(ranOn(3, "gpu12", quick, StatusFailed), 3), ranOn(4, "gpu07", slow, StatusFailed),
		}, "gpu12"},
		{"startup failures without logs are not the job's own", []Job{
			startup(ranOn(1, "gpu12", quick, StatusFailed)), startup(ranOn(2, "gpu12", quick, StatusFailed)), ranOn(3, "gpu07", slow, StatusFailed),
		}, "gpu12"},
		{"a job still running past the threshold elsewhere ran", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu07", slow, StatusUnfinished),
		}, "gpu12"},
		{"requirements unmet on the node", []Job{
			unmet(ranOn(1, "gpu12", quick, StatusFailed), ""), unmet(ranOn(2, "gpu12", quick, StatusFailed), ""), ranOn(3, "gpu07", slow, StatusSuccess),
		}, "gpu12"},
		{"requirements unmet on every node", []Job{
			unmet(ranOn(1, "gpu12", quick, StatusFailed), sharedNote), unmet(ranOn(2, "gpu12", quick, StatusFailed), allocationNote), ranOn(3, "gpu07", slow, StatusSuccess),
		}, ""},
		{"one of the two requirements is unmet on every node", []Job{
			unmet(ranOn(1, "gpu12", quick, StatusFailed), ""), unmet(ranOn(2, "gpu12", quick, StatusFailed), sharedNote), ranOn(3, "gpu07", slow, StatusSuccess),
		}, ""},
		{"a requirement unmet on every node does not excuse the node's own", []Job{
			unmet(ranOn(1, "gpu12", quick, StatusFailed), ""), unmet(ranOn(2, "gpu12", quick, StatusFailed), ""),
			unmet(ranOn(3, "gpu07", quick, StatusFailed), sharedNote), ranOn(4, "gpu07", slow, StatusSuccess),
		}, "gpu12"},
		{"exactly the threshold is quick", []Job{
			ranOn(1, "gpu12", QuickFailure, StatusFailed), ranOn(2, "gpu12", QuickFailure, StatusFailed), ranOn(3, "gpu07", slow, StatusSuccess),
		}, "gpu12"},
		{"one quick failure is not enough", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(3, "gpu07", slow, StatusSuccess),
		}, ""},
		{"a success on the host", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu12", slow, StatusSuccess), ranOn(4, "gpu07", slow, StatusSuccess),
		}, ""},
		{"a slow failure on the host", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu12", slow, StatusFailed), ranOn(4, "gpu07", slow, StatusSuccess),
		}, ""},
		{"a job running long on the host", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu12", slow, StatusUnfinished), ranOn(4, "gpu07", slow, StatusSuccess),
		}, ""},
		{"every host fails quickly", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu07", quick, StatusFailed),
		}, ""},
		{"the other host only has a job that just started", []Job{
			ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed), ranOn(3, "gpu07", quick, StatusUnfinished),
		}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var suggested []string
			for _, node := range NodeFailures(Run{Jobs: test.jobs}) {
				if node.Suggestion != "" {
					suggested = append(suggested, node.Host)
				}
			}
			if got := strings.Join(suggested, " "); got != test.suggested {
				t.Fatalf("suggested hosts = %q, want %q", got, test.suggested)
			}
		})
	}
}

func TestNodeFailuresCountOnlyTheRunsOwnExecutedJobs(t *testing.T) {
	quick, slow := 5*time.Second, 2*time.Minute
	carried := ranOn(3, "gpu12", quick, StatusFailed)
	carried.Carried = true
	cancelled := ranOn(4, "gpu12", quick, StatusFailed)
	cancelled.Result.Error = "cancelled"
	blocked := ranOn(5, "gpu12", quick, StatusBlocked)
	unrecorded := ranOn(6, "gpu12", quick, StatusFailed)
	unrecorded.Ran = nil
	multiNode := ranOn(7, "gpu12", quick, StatusFailed)
	multiNode.Ran.Hosts = []string{"gpu12", "gpu13"}
	run := Run{Jobs: []Job{
		ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu07", slow, StatusFailed), ranOn(8, "gpu07", slow, StatusSuccess),
		carried, cancelled, blocked, unrecorded, multiNode,
	}}
	got := NodeFailures(run)
	want := []NodeFailure{
		{Host: "gpu12", Failed: 1, QuickFailed: 1},
		{Host: "gpu07", Failed: 1, Succeeded: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NodeFailures() = %+v, want %+v", got, want)
	}
	single := Run{Jobs: []Job{ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed)}}
	if got := NodeFailures(single); len(got) != 0 {
		t.Fatalf("one host has nothing to compare: %+v", got)
	}
}

func TestNodeFailuresNameTheExcludeOptionOnlyForSlurmJobs(t *testing.T) {
	quick, slow := 5*time.Second, 2*time.Minute
	jobs := func(change func(*Job)) Run {
		first, second := ranOn(1, "gpu12", quick, StatusFailed), ranOn(2, "gpu12", quick, StatusFailed)
		change(&second)
		return Run{Jobs: []Job{first, second, ranOn(3, "gpu07", slow, StatusSuccess)}}
	}
	tests := []struct {
		name   string
		change func(*Job)
		want   NodeFailure
		// says is what the suggestion ends with.
		says string
	}{
		{"slurm", func(*Job) {}, NodeFailure{ExcludeOption: "--exclude=gpu12"},
			"Consider excluding it on retry with --executor-option=--exclude=gpu12."},
		{"slurm known only from its result", func(job *Job) {
			job.Spec.Executor = ""
			job.Result.Slurm = &model.SlurmEvidence{}
		}, NodeFailure{ExcludeOption: "--exclude=gpu12"},
			"Consider excluding it on retry with --executor-option=--exclude=gpu12."},
		{"own executor options", func(job *Job) {
			job.Spec.ExecutorOptions = []string{"--partition=gpu"}
		}, NodeFailure{ExcludeOption: "--exclude=gpu12", OwnExecutorOptions: true},
			"Consider excluding it by adding --exclude=gpu12 to the jobs' executor options; a retry's --executor-option does not reach jobs with their own."},
		{"another executor", func(job *Job) { job.Spec.Executor = "ssh" }, NodeFailure{},
			"Check the host before running jobs there again."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			nodes := NodeFailures(jobs(test.change))
			if len(nodes) != 1 {
				t.Fatalf("NodeFailures() = %+v, want gpu12 only", nodes)
			}
			got := nodes[0]
			if !strings.HasPrefix(got.Suggestion, "Possible node issue: 2 jobs failed within 60s on gpu12, ") || !strings.HasSuffix(got.Suggestion, test.says) {
				t.Fatalf("suggestion = %q, want it to end with %q", got.Suggestion, test.says)
			}
			if got.ExcludeOption != test.want.ExcludeOption || got.OwnExecutorOptions != test.want.OwnExecutorOptions {
				t.Fatalf("exclude option = %q, own options = %v, want %+v", got.ExcludeOption, got.OwnExecutorOptions, test.want)
			}
		})
	}
}

func TestNodeFailuresListTheMostQuickFailuresFirst(t *testing.T) {
	quick, slow := 5*time.Second, 2*time.Minute
	run := Run{Jobs: []Job{
		ranOn(1, "c", slow, StatusFailed), ranOn(2, "c", slow, StatusFailed),
		ranOn(3, "b", quick, StatusFailed), ranOn(4, "a", quick, StatusFailed),
		ranOn(5, "d", quick, StatusFailed), ranOn(6, "d", quick, StatusFailed),
		ranOn(7, "e", slow, StatusSuccess),
	}}
	var hosts []string
	for _, node := range NodeFailures(run) {
		hosts = append(hosts, node.Host)
	}
	if want := []string{"d", "a", "b", "c"}; !reflect.DeepEqual(hosts, want) {
		t.Fatalf("hosts = %v, want %v", hosts, want)
	}
}

// A host whose jobs recorded the node's Slurm name is excluded by that name,
// since sbatch --exclude rejects a fully qualified hostname; the suggestion
// still names the host as recorded.
func TestNodeFailuresExcludeAHostBySlurmName(t *testing.T) {
	quick, slow := 5*time.Second, 2*time.Minute
	jobs := []Job{
		ranOn(1, "ks000.cluster.example", quick, StatusFailed), ranOn(2, "ks000.cluster.example", quick, StatusFailed),
		ranOn(3, "ks001.cluster.example", slow, StatusSuccess),
	}
	for index := range jobs[:2] {
		jobs[index].Result.SlurmNode = "ks000"
	}
	nodes := NodeFailures(Run{Jobs: jobs})
	if len(nodes) != 1 || nodes[0].Host != "ks000.cluster.example" || nodes[0].ExcludeOption != "--exclude=ks000" {
		t.Fatalf("NodeFailures = %+v, want ks000.cluster.example excluded as ks000", nodes)
	}
	if !strings.Contains(nodes[0].Suggestion, "on ks000.cluster.example,") || !strings.Contains(nodes[0].Suggestion, "--executor-option=--exclude=ks000.") {
		t.Fatalf("suggestion = %q, want the host named and excluded by its Slurm name", nodes[0].Suggestion)
	}
}

// A suggested host has a probe of what its failed jobs needed: with slurm
// when Slurm's name for it is known, else unconfirmed, with the executor of
// its jobs or their run's. A host without a suggestion has none.
func TestNodeFailuresTargetAProbeAtASuggestedHost(t *testing.T) {
	jobs := func(slurmNode string) []Job {
		jobs := []Job{
			ranOn(1, "gpu12", time.Second, StatusFailed), ranOn(2, "gpu12", time.Second, StatusFailed),
			ranOn(3, "gpu07", 2*time.Minute, StatusSuccess), ranOn(4, "gpu07", time.Second, StatusFailed),
		}
		jobs[3].Result.ExitCode = 9
		for index := range jobs {
			jobs[index].Spec.WorkingDirectory = "/work"
		}
		jobs[0].Ran.GPUs = true
		jobs[0].Result.SlurmNode = slurmNode
		return jobs
	}
	nodes := NodeFailures(Run{Jobs: jobs("gpu12")})
	want := &ProbeTarget{Executor: "slurm", Host: "gpu12", RequireGPUs: "1", RequireWritable: []string{"/work"}, NotChecked: []string{"error"}}
	if len(nodes) != 2 || !reflect.DeepEqual(nodes[0].ProbeTarget, want) || nodes[1].ProbeTarget != nil {
		t.Errorf("nodes = %+v, want the probe %+v for gpu12 alone", nodes, want)
	}
	for _, test := range []struct{ job, run, want string }{{"", "", ""}, {"", "pbs", "pbs"}, {"ssh", "pbs", "ssh"}} {
		unnamed := jobs("")
		for index := range unnamed {
			unnamed[index].Spec.Executor = test.job
		}
		want := *want
		want.Executor, want.HostUnconfirmed = test.want, true
		if nodes := NodeFailures(Run{Jobs: unnamed, DefaultExecutor: test.run}); nodes[0].Suggestion == "" || !reflect.DeepEqual(nodes[0].ProbeTarget, &want) {
			t.Errorf("without a Slurm name: %+v, want a suggestion and the probe %+v", nodes[0], want)
		}
	}
}

// A suggested host carries its load at the busiest of its quick failures,
// which changes no suggestion.
func TestNodeFailuresGiveTheHighestLoadOfASuggestedHost(t *testing.T) {
	loaded := func(job Job, one float64) Job {
		job.Ran.NodeAtFinish = &model.NodeLoad{Load: &model.LoadAverage{One: one}, CPUs: 32}
		return job
	}
	nodes := NodeFailures(Run{Jobs: []Job{
		loaded(ranOn(1, "gpu12", time.Second, StatusFailed), 5), loaded(ranOn(2, "gpu12", time.Second, StatusFailed), 180), ranOn(3, "gpu12", time.Second, StatusFailed),
		loaded(ranOn(4, "gpu07", 2*time.Minute, StatusSuccess), 900), loaded(func() Job { job := ranOn(5, "gpu07", time.Second, StatusFailed); job.Result.ExitCode = 9; return job }(), 950),
	}})
	if len(nodes) != 2 || nodes[0].Host != "gpu12" || nodes[0].Suggestion == "" || nodes[0].HighestLoad == nil || nodes[0].HighestLoad.Load.One != 180 {
		t.Fatalf("nodes = %+v, want gpu12 with the load 180", nodes)
	}
	if nodes[1].Suggestion != "" || nodes[1].HighestLoad != nil {
		t.Errorf("gpu07 = %+v, want neither a suggestion nor a load", nodes[1])
	}
}
