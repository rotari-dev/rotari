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
	tests := []struct {
		name string
		jobs []Job
		// suggested is the host with a suggestion, empty for none.
		suggested string
	}{
		{"quick failures on one host, successes on another", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2101", slow, StatusSuccess),
		}, "kg2103"},
		{"a slow failure elsewhere also ran", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2101", slow, StatusFailed),
		}, "kg2103"},
		{"a job still running past the threshold elsewhere ran", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2101", slow, StatusUnfinished),
		}, "kg2103"},
		{"exactly the threshold is quick", []Job{
			ranOn(1, "kg2103", QuickFailure, StatusFailed), ranOn(2, "kg2103", QuickFailure, StatusFailed), ranOn(3, "kg2101", slow, StatusSuccess),
		}, "kg2103"},
		{"one quick failure is not enough", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(3, "kg2101", slow, StatusSuccess),
		}, ""},
		{"a success on the host", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2103", slow, StatusSuccess), ranOn(4, "kg2101", slow, StatusSuccess),
		}, ""},
		{"a slow failure on the host", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2103", slow, StatusFailed), ranOn(4, "kg2101", slow, StatusSuccess),
		}, ""},
		{"a job running long on the host", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2103", slow, StatusUnfinished), ranOn(4, "kg2101", slow, StatusSuccess),
		}, ""},
		{"every host fails quickly", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2101", quick, StatusFailed),
		}, ""},
		{"the other host only has a job that just started", []Job{
			ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed), ranOn(3, "kg2101", quick, StatusUnfinished),
		}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			suggested := ""
			for _, node := range NodeFailures(Run{Jobs: test.jobs}) {
				if node.Suggestion == "" {
					continue
				}
				if suggested != "" {
					t.Fatalf("second suggestion for %s: %q", node.Host, node.Suggestion)
				}
				suggested = node.Host
			}
			if suggested != test.suggested {
				t.Fatalf("suggested host = %q, want %q", suggested, test.suggested)
			}
		})
	}
}

func TestNodeFailuresCountOnlyTheRunsOwnExecutedJobs(t *testing.T) {
	quick, slow := 5*time.Second, 2*time.Minute
	carried := ranOn(3, "kg2103", quick, StatusFailed)
	carried.Carried = true
	cancelled := ranOn(4, "kg2103", quick, StatusFailed)
	cancelled.Result.Error = "cancelled"
	blocked := ranOn(5, "kg2103", quick, StatusBlocked)
	unrecorded := ranOn(6, "kg2103", quick, StatusFailed)
	unrecorded.Ran = nil
	multiNode := ranOn(7, "kg2103", quick, StatusFailed)
	multiNode.Ran.Hosts = []string{"kg2103", "kg2104"}
	run := Run{Jobs: []Job{
		ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2101", slow, StatusFailed), ranOn(8, "kg2101", slow, StatusSuccess),
		carried, cancelled, blocked, unrecorded, multiNode,
	}}
	got := NodeFailures(run)
	want := []NodeFailure{
		{Host: "kg2103", Failed: 1, QuickFailed: 1},
		{Host: "kg2101", Failed: 1, Succeeded: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NodeFailures() = %+v, want %+v", got, want)
	}
	single := Run{Jobs: []Job{ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed)}}
	if got := NodeFailures(single); len(got) != 0 {
		t.Fatalf("one host has nothing to compare: %+v", got)
	}
}

func TestNodeFailuresNameTheExcludeOptionOnlyForSlurmJobs(t *testing.T) {
	quick, slow := 5*time.Second, 2*time.Minute
	jobs := func(change func(*Job)) Run {
		first, second := ranOn(1, "kg2103", quick, StatusFailed), ranOn(2, "kg2103", quick, StatusFailed)
		change(&second)
		return Run{Jobs: []Job{first, second, ranOn(3, "kg2101", slow, StatusSuccess)}}
	}
	tests := []struct {
		name   string
		change func(*Job)
		want   NodeFailure
		// says is what the suggestion ends with.
		says string
	}{
		{"slurm", func(*Job) {}, NodeFailure{ExcludeOption: "--exclude=kg2103"},
			"Consider excluding it on retry with --executor-option=--exclude=kg2103."},
		{"slurm known only from its result", func(job *Job) {
			job.Spec.Executor = ""
			job.Result.Slurm = &model.SlurmEvidence{}
		}, NodeFailure{ExcludeOption: "--exclude=kg2103"},
			"Consider excluding it on retry with --executor-option=--exclude=kg2103."},
		{"own executor options", func(job *Job) {
			job.Spec.ExecutorOptions = []string{"--partition=gpu"}
		}, NodeFailure{ExcludeOption: "--exclude=kg2103", OwnExecutorOptions: true},
			"Consider excluding it by adding --exclude=kg2103 to the jobs' executor options; a retry's --executor-option does not reach jobs with their own."},
		{"another executor", func(job *Job) { job.Spec.Executor = "ssh" }, NodeFailure{},
			"Check the host before running jobs there again."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			nodes := NodeFailures(jobs(test.change))
			if len(nodes) != 1 {
				t.Fatalf("NodeFailures() = %+v, want kg2103 only", nodes)
			}
			got := nodes[0]
			if !strings.HasPrefix(got.Suggestion, "Possible node issue: 2 jobs failed within 60s on kg2103, ") || !strings.HasSuffix(got.Suggestion, test.says) {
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
