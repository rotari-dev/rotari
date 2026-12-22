package runlineage

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
)

func intPointer(value int) *int {
	return &value
}

// failedTask is a task of the array "train" with a finished result.
func failedTask(task int, status string, result model.JobResult) Job {
	id := fmt.Sprintf("train-%02d", task)
	result.ID, result.AttemptID = id, "att-"+id
	return Job{Spec: model.JobSpec{ID: id, Name: fmt.Sprintf("train[%d]", task), ArrayTaskID: intPointer(task)}, Status: status, Result: result}
}

func diagnosed(exitCode int, name, evidence, suggestion string) model.JobResult {
	return model.JobResult{ExitCode: exitCode, Error: "exit status", DiagnosisStatus: model.DiagnosisMatched,
		Diagnoses: []model.RuleDiagnosis{{Name: name, Evidence: evidence, Suggestion: suggestion}}}
}

func TestStartupNodeHintCountsOnlyNewLoglessFailures(t *testing.T) {
	seconds := int64(1)
	failure := func(task int) Job {
		return failedTask(task, StatusFailed, model.JobResult{ExitCode: 1, NoLog: true, Slurm: &model.SlurmEvidence{
			Source: "sacct", Sacct: &model.SchedulerObservation{State: "failed"},
			SlurmAllocation: model.SlurmAllocation{NodeList: "ks602", ElapsedSeconds: &seconds},
		}})
	}
	carried, withLogs, cancelled, timeout := failure(2), failure(3), failure(4), failure(5)
	carried.Carried = true
	withLogs.Result.NoLog = false
	cancelled.Result.Error = "cancelled"
	timeout.Result.Slurm.Sacct.State = "timeout"
	run := Run{Jobs: []Job{failure(1), carried, withLogs, cancelled, timeout}}
	for _, group := range FailureGroups(run) {
		if strings.Contains(group.Suggestion, "Possible node issue") {
			t.Fatalf("only one eligible failure: %+v", group)
		}
	}
}

func TestFailureGroupsClassifiesEachJobByCause(t *testing.T) {
	oom := func(evidence string) model.JobResult {
		return diagnosed(1, "CUDA/GPU memory exhausted", evidence, "Reduce batch size.")
	}
	carriedOOM := failedTask(7, StatusFailed, oom("OOM in task 7"))
	carriedOOM.Carried = true
	// A timed-out job whose log also matched a rule is grouped as a timeout.
	timedOut := failedTask(12, StatusFailed, diagnosed(model.TimeoutExitCode, "Python exception", "KeyboardInterrupt", "Inspect."))
	timedOut.Result.Error = "timed out after 5s"
	signalled := failedTask(13, StatusFailed, model.JobResult{ExitCode: 137, Error: "exit status 137", DiagnosisStatus: model.DiagnosisNoMatch})
	run := Run{Jobs: []Job{
		failedTask(1, StatusSuccess, model.JobResult{}),
		failedTask(3, StatusFailed, oom("OOM in task 3")),
		failedTask(5, StatusFailed, diagnosed(2, "Python type or value error", "ValueError: shard 5", "Fix the value.")),
		carriedOOM,
		failedTask(9, StatusFailed, diagnosed(2, "Python type or value error", "ValueError: shard 9", "Fix the value.")),
		failedTask(10, StatusUnfinished, model.JobResult{}),
		failedTask(11, StatusFailed, diagnosed(3, "CUDA/GPU memory exhausted", "OOM in task 11", "Reduce batch size.")),
		timedOut,
		signalled,
		failedTask(14, StatusFailed, model.JobResult{ExitCode: 1, Error: "cancelled by user"}),
		failedTask(15, StatusFailed, model.JobResult{ExitCode: 3, Error: "exit status 3", DiagnosisStatus: model.DiagnosisNoMatch}),
		{Spec: model.JobSpec{ID: "eval-test", Name: "eval-splittest"}, Status: StatusBlocked,
			Result: model.JobResult{ID: "eval-test", ExitCode: 1, Error: "blocked by failed dependency"}},
	}}

	got := FailureGroups(run)
	want := []FailureGroup{
		{Kind: FailureKindDiagnosis, Cause: "CUDA/GPU memory exhausted", Suggestion: "Reduce batch size.", Count: 3, Carried: 1, ExitCodes: []int{1, 3},
			Example: FailureExample{JobID: "train-03", AttemptID: "att-train-03", Evidence: "OOM in task 3"},
			Jobs: []FailureMember{
				{ID: "train-03", Name: "train[3]", ArrayTaskID: intPointer(3)},
				{ID: "train-07", Name: "train[7]", ArrayTaskID: intPointer(7), Carried: true},
				{ID: "train-11", Name: "train[11]", ArrayTaskID: intPointer(11)},
			}},
		{Kind: FailureKindDiagnosis, Cause: "Python type or value error", Suggestion: "Fix the value.", Count: 2, ExitCodes: []int{2},
			Example: FailureExample{JobID: "train-05", AttemptID: "att-train-05", Evidence: "ValueError: shard 5"},
			Jobs: []FailureMember{
				{ID: "train-05", Name: "train[5]", ArrayTaskID: intPointer(5)},
				{ID: "train-09", Name: "train[9]", ArrayTaskID: intPointer(9)},
			}},
		{Kind: model.FailureKindTimeout, Cause: model.FailureKindTimeout, Suggestion: recordedCauseSuggestions[model.FailureKindTimeout], Count: 1, ExitCodes: []int{model.TimeoutExitCode},
			Example: FailureExample{JobID: "train-12", AttemptID: "att-train-12", Evidence: "timed out after 5s"},
			Jobs:    []FailureMember{{ID: "train-12", Name: "train[12]", ArrayTaskID: intPointer(12)}}},
		{Kind: model.FailureKindSignal, Cause: model.FailureKindSignal, Count: 1, ExitCodes: []int{137},
			Example: FailureExample{JobID: "train-13", AttemptID: "att-train-13", Evidence: "exit status 137"},
			Jobs:    []FailureMember{{ID: "train-13", Name: "train[13]", ArrayTaskID: intPointer(13)}}},
		{Kind: model.FailureKindCancelled, Cause: model.FailureKindCancelled, Suggestion: recordedCauseSuggestions[model.FailureKindCancelled], Count: 1, ExitCodes: []int{1},
			Example: FailureExample{JobID: "train-14", AttemptID: "att-train-14", Evidence: "cancelled by user"},
			Jobs:    []FailureMember{{ID: "train-14", Name: "train[14]", ArrayTaskID: intPointer(14)}}},
		{Kind: model.FailureKindError, Cause: model.FailureKindError, Count: 1, ExitCodes: []int{3},
			Example: FailureExample{JobID: "train-15", AttemptID: "att-train-15", Evidence: "exit status 3"},
			Jobs:    []FailureMember{{ID: "train-15", Name: "train[15]", ArrayTaskID: intPointer(15)}}},
		{Kind: model.FailureKindBlocked, Cause: model.FailureKindBlocked, Suggestion: recordedCauseSuggestions[model.FailureKindBlocked], Count: 1, ExitCodes: []int{1},
			Example: FailureExample{JobID: "eval-test", Evidence: "blocked by failed dependency"},
			Jobs:    []FailureMember{{ID: "eval-test", Name: "eval-splittest"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FailureGroups() =\n%+v\nwant\n%+v", got, want)
	}
}

// TestFailureGroupsShowTheLastOutputLineWhenNothingElseDoes checks that a
// group whose example has neither a matched diagnosis nor a recorded error
// shows the job's last output line, and that a recorded error still comes
// first.
func TestFailureGroupsShowTheLastOutputLineWhenNothingElseDoes(t *testing.T) {
	run := Run{Jobs: []Job{
		failedTask(1, StatusFailed, model.JobResult{ExitCode: 1, DiagnosisStatus: model.DiagnosisNoMatch, LastOutputLine: "loss became NaN"}),
		failedTask(2, StatusFailed, model.JobResult{ExitCode: model.TimeoutExitCode, Error: "timed out after 5s", LastOutputLine: "epoch 3"}),
	}}
	evidence := map[string]string{}
	for _, group := range FailureGroups(run) {
		evidence[group.Kind] = group.Example.Evidence
	}
	if evidence[model.FailureKindError] != "loss became NaN" || evidence[model.FailureKindTimeout] != "timed out after 5s" {
		t.Fatalf("FailureGroups() examples = %q, want the last output line for the error and the recorded error for the timeout", evidence)
	}
}

func TestFailureGroupsIsEmptyWithoutFailures(t *testing.T) {
	got := FailureGroups(Run{Jobs: []Job{failedTask(1, StatusSuccess, model.JobResult{}), failedTask(2, StatusUnfinished, model.JobResult{})}})
	if len(got) != 0 {
		t.Fatalf("FailureGroups() = %+v, want none", got)
	}
}

func TestCompareReportsFailureCauses(t *testing.T) {
	oom := diagnosed(1, "CUDA/GPU memory exhausted", "OOM", "Reduce batch size.")
	withResult := func(name, status string, result model.JobResult) Job {
		return Job{Spec: model.JobSpec{ID: name + "-id", Name: name}, Status: status, Result: result}
	}
	timedOut := model.JobResult{ExitCode: model.TimeoutExitCode, Error: "timed out after 5s"}
	valueError := diagnosed(2, "Python type or value error", "ValueError", "Fix the value.")
	from := Run{ID: "run-1", Jobs: []Job{
		withResult("changed", StatusFailed, oom),
		withResult("same", StatusFailed, oom),
		withResult("fixed", StatusFailed, oom),
		withResult("newly", StatusSuccess, model.JobResult{}),
	}}
	to := Run{ID: "run-2", Jobs: []Job{
		withResult("changed", StatusFailed, timedOut),
		withResult("same", StatusFailed, diagnosed(3, "CUDA/GPU memory exhausted", "OOM again", "Reduce batch size.")),
		withResult("fixed", StatusSuccess, model.JobResult{}),
		withResult("newly", StatusFailed, valueError),
	}}
	result := Compare(from, to)
	got := map[string][3]string{}
	for _, job := range result.Jobs {
		got[job.Name] = [3]string{job.FromCause, job.ToCause, fmt.Sprint(job.CauseChanged)}
	}
	want := map[string][3]string{
		"changed": {"CUDA/GPU memory exhausted", model.FailureKindTimeout, "true"},
		"same":    {"CUDA/GPU memory exhausted", "CUDA/GPU memory exhausted", "false"},
		"fixed":   {"CUDA/GPU memory exhausted", "", "false"},
		"newly":   {"", "Python type or value error", "false"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("causes = %v\nwant %v", got, want)
	}
	if result.Summary.CauseChanged != 1 || result.Summary.StillFailing != 2 {
		t.Fatalf("summary = %+v, want 2 still failing with 1 changed cause", result.Summary)
	}
}

func TestLimitMembersKeepsTheFirstJobsAndCountsTheRest(t *testing.T) {
	members := func(n int) []FailureMember {
		jobs := make([]FailureMember, n)
		for index := range jobs {
			jobs[index] = FailureMember{ID: fmt.Sprintf("job-%d", index)}
		}
		return jobs
	}
	groups := []FailureGroup{{Count: 12, Jobs: members(12)}, {Count: 3, Jobs: members(3)}}
	LimitMembers(groups, 10)
	if len(groups[0].Jobs) != 10 || groups[0].JobsOmitted != 2 || groups[0].Jobs[9].ID != "job-9" || groups[0].Count != 12 {
		t.Errorf("large group = %d jobs, %d omitted, count %d", len(groups[0].Jobs), groups[0].JobsOmitted, groups[0].Count)
	}
	if len(groups[1].Jobs) != 3 || groups[1].JobsOmitted != 0 {
		t.Errorf("small group = %d jobs, %d omitted", len(groups[1].Jobs), groups[1].JobsOmitted)
	}
}

// TestFailureGroupsTellASchedulerTimeLimitFromRotarisTimeout groups jobs that
// a scheduler stopped, or whose scheduler command timed out. Only rotari's own
// timeout gets the advice to raise it with change --timeout, and the others
// are analyzed by rules, so they still count in the diagnosis summary.
func TestFailureGroupsTellASchedulerTimeLimitFromRotarisTimeout(t *testing.T) {
	limit := "Slurm time limit exceeded"
	diagnosedLimit := diagnosed(1, limit, "CANCELLED AT 2026-11-04 DUE TO TIME LIMIT", "Increase the Slurm time limit.")
	diagnosedLimit.Error = "timeout"
	run := Run{Jobs: []Job{
		failedTask(1, StatusFailed, diagnosedLimit),
		failedTask(2, StatusFailed, model.JobResult{ExitCode: 1, Error: "timeout", DiagnosisStatus: model.DiagnosisNoMatch}),
		failedTask(3, StatusFailed, model.JobResult{ExitCode: 143, Error: "timeout", DiagnosisStatus: model.DiagnosisNoMatch}),
		failedTask(4, StatusFailed, model.JobResult{ExitCode: model.TimeoutExitCode, Error: "timed out after 5s", DiagnosisStatus: model.DiagnosisNoMatch}),
	}}
	for index := range run.Jobs {
		job := &run.Jobs[index]
		job.DiagnosisStatus = job.Result.DiagnosisStatus
		for _, diagnosis := range job.Result.Diagnoses {
			job.Diagnoses = append(job.Diagnoses, diagnosis.Name)
		}
	}
	groups := FailureGroups(run)
	got := map[string]FailureGroup{}
	for _, group := range groups {
		got[group.Cause] = group
	}
	if group := got[limit]; group.Kind != FailureKindDiagnosis || group.Suggestion != "Increase the Slurm time limit." {
		t.Errorf("scheduler time limit with a diagnosis = %+v, want its rule", group)
	}
	if group := got[model.FailureKindError]; group.Kind != model.FailureKindError || group.Suggestion != "" || group.Example.Evidence != "timeout" {
		t.Errorf("scheduler time limit without a diagnosis = %+v, want an error group citing the state", group)
	}
	if group := got[model.FailureKindSignal]; group.Kind != model.FailureKindSignal || group.Suggestion != "" {
		t.Errorf("scheduler time limit with a signal = %+v, want a signal group", group)
	}
	if group := got[model.FailureKindTimeout]; group.Count != 1 || group.Jobs[0].ID != "train-04" || !strings.Contains(group.Suggestion, "change --timeout") {
		t.Errorf("rotari timeout = %+v, want only task 4, with the change --timeout advice", group)
	}
	counts := map[string]int{}
	for _, count := range SummarizeDiagnoses(run) {
		counts[count.Name] = count.Count
	}
	if counts[limit] != 1 || counts[model.DiagnosisNoMatch] != 2 || len(counts) != 2 {
		t.Errorf("SummarizeDiagnoses() = %v, want the scheduler limits counted and rotari's timeout left out", counts)
	}
}

// TestFailureGroupsTellAJobsOwnExit124FromRotarisTimeout groups a job that ran
// GNU timeout itself. It exited 124, but rotari did not stop it, so it does not
// get the advice to raise rotari's timeout. A rule that matches names it.
func TestFailureGroupsTellAJobsOwnExit124FromRotarisTimeout(t *testing.T) {
	groups := FailureGroups(Run{Jobs: []Job{
		failedTask(1, StatusFailed, model.JobResult{ExitCode: model.TimeoutExitCode, LastOutputLine: "epoch 3", DiagnosisStatus: model.DiagnosisNoMatch}),
		failedTask(2, StatusFailed, diagnosed(model.TimeoutExitCode, "DNS lookup failed", "could not resolve host", "Check DNS.")),
		failedTask(3, StatusFailed, model.JobResult{ExitCode: model.TimeoutExitCode, Error: "timed out after 5s"}),
	}})
	got := map[string]FailureGroup{}
	for _, group := range groups {
		got[group.Cause] = group
	}
	if group := got[model.FailureKindError]; group.Count != 1 || group.Jobs[0].ID != "train-01" || group.Suggestion != "" || group.Example.Evidence != "epoch 3" {
		t.Errorf("own exit 124 = %+v, want an error group citing its last output line", group)
	}
	if group := got["DNS lookup failed"]; group.Count != 1 || group.Jobs[0].ID != "train-02" || group.Suggestion != "Check DNS." {
		t.Errorf("own exit 124 with a diagnosis = %+v, want its rule", group)
	}
	if group := got[model.FailureKindTimeout]; group.Count != 1 || group.Jobs[0].ID != "train-03" {
		t.Errorf("rotari timeout = %+v, want only task 3", group)
	}
	for _, result := range []model.JobResult{{ExitCode: model.TimeoutExitCode}, {ExitCode: model.TimeoutExitCode, Error: "timed out after 5s"}} {
		if kinds := model.FailureKinds(result); !strings.Contains(strings.Join(kinds, ","), model.FailureKindTimeout) {
			t.Errorf("FailureKinds(%+v) = %v, want timeout: the kind reads the exit code", result, kinds)
		}
	}
}

// TestFailureGroupsSuggestAFixForCausesRotariRecords groups a timeout, a
// cancellation, a blocked job, and a missing required output, whose causes rotari records itself rather
// than a diagnosis rule, and checks that each group still suggests a fix.
func TestFailureGroupsSuggestAFixForCausesRotariRecords(t *testing.T) {
	timedOut := failedTask(1, StatusFailed, model.JobResult{ExitCode: model.TimeoutExitCode, Error: "timed out after 5s"})
	cancelled := failedTask(2, StatusFailed, model.JobResult{ExitCode: 143, Error: model.CancelledError("")})
	blocked := failedTask(3, StatusBlocked, model.JobResult{ExitCode: 1, Error: "blocked by failed dependency"})
	missing := failedTask(4, StatusFailed, model.JobResult{ExitCode: 1, Error: "required output missing: model.pt", RequiredWrittenMissing: []string{"model.pt"}})
	want := map[string]string{
		model.FailureKindTimeout:        "change --timeout",
		model.FailureKindCancelled:      "retry",
		model.FailureKindBlocked:        "dependency",
		model.FailureKindMissingWritten: "--clear-require-written",
	}
	groups := FailureGroups(Run{Jobs: []Job{timedOut, cancelled, blocked, missing}})
	if len(groups) != 4 {
		t.Fatalf("groups = %+v, want four", groups)
	}
	for _, group := range groups {
		if !strings.Contains(group.Suggestion, want[group.Kind]) {
			t.Errorf("%s group suggestion = %q, want one mentioning %q", group.Kind, group.Suggestion, want[group.Kind])
		}
	}
}

// Each failure group's cause, given to --filter-failure-cause by its name or
// its ID, selects exactly the group's jobs, however a job's facts overlap
// another cause's: an OOM diagnosis whose failure kind is error, like a plain
// exit; two diagnoses, grouped by the later one; a timeout that also matched
// a rule; an OOM error that also died by a signal.
func TestFailureCauseFilterSelectsEachGroupExactly(t *testing.T) {
	twoDiagnoses := diagnosed(4, "Disk space or quota exhausted", "No space left on device", "Free space.")
	twoDiagnoses.Diagnoses = append(twoDiagnoses.Diagnoses, model.RuleDiagnosis{Name: "CUDA/GPU memory exhausted", Evidence: "CUDA out of memory"})
	timedOut := diagnosed(model.TimeoutExitCode, "CUDA/GPU memory exhausted", "CUDA out of memory", "Reduce batch size.")
	timedOut.Error = "timed out after 5s"
	run := Run{Jobs: []Job{
		failedTask(1, StatusSuccess, model.JobResult{}),
		failedTask(2, StatusFailed, diagnosed(1, "CUDA/GPU memory exhausted", "CUDA out of memory", "Reduce batch size.")),
		failedTask(3, StatusFailed, twoDiagnoses),
		failedTask(4, StatusFailed, model.JobResult{ExitCode: 3, Error: "exit status 3", DiagnosisStatus: model.DiagnosisNoMatch}),
		failedTask(5, StatusFailed, timedOut),
		failedTask(6, StatusFailed, model.JobResult{ExitCode: 137, Error: "out of memory"}),
		failedTask(7, StatusFailed, model.JobResult{ExitCode: 139, Error: "exit status 139"}),
		failedTask(8, StatusFailed, model.JobResult{ExitCode: 1, Error: "cancelled"}),
		failedTask(9, StatusBlocked, model.JobResult{ExitCode: 1, Error: "blocked by failed dependency"}),
		failedTask(10, StatusFailed, diagnosed(1, "Python exception", "KeyError: 'lr'", "Inspect.")),
		failedTask(11, StatusFailed, model.JobResult{ExitCode: 1, Error: model.UnreadablePathErrorPrefix + "node07: /shared/in"}),
	}}
	groups := FailureGroups(run)
	if len(groups) != 10 {
		t.Fatalf("FailureGroups = %d groups, want one per failed job:\n%+v", len(groups), groups)
	}
	for _, group := range groups {
		var want []string
		for _, member := range group.Jobs {
			want = append(want, member.ID)
		}
		for _, value := range []string{group.Cause, strings.ToUpper(group.Cause), model.FailureCauseID(group.Cause)} {
			filter := jobfilter.Filter{FailureCauses: []string{value}}
			var got []string
			for _, job := range run.Jobs {
				selected, err := filter.Selects("", jobfilter.Job{ID: job.Spec.ID, Result: job.Result, Finished: true})
				if err != nil {
					t.Fatal(err)
				}
				if selected {
					got = append(got, job.Spec.ID)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("--filter-failure-cause %q selects %v, want the %s group %v", value, got, group.Cause, want)
			}
		}
	}
}

// TestFailureGroupsCountHostsOfEachCause checks that a group counts its
// failures by host, most first, each job once per distinct host, so a cause
// that one faulty node produces stands out.
func TestFailureGroupsCountHostsOfEachCause(t *testing.T) {
	oom := func(hosts ...string) model.JobResult {
		result := diagnosed(1, "CUDA/GPU memory exhausted", "OOM", "Reduce batch size.")
		result.Hosts = hosts
		return result
	}
	run := Run{Jobs: []Job{
		failedTask(1, StatusFailed, oom("gpu12")),
		failedTask(2, StatusFailed, oom("gpu07")),
		failedTask(3, StatusFailed, oom("gpu12", "gpu12")),
		failedTask(4, StatusFailed, oom("gpu12", "gpu03")),
		failedTask(5, StatusFailed, oom()),
	}}
	got := FailureGroups(run)
	if len(got) != 1 {
		t.Fatalf("FailureGroups() = %+v, want one group", got)
	}
	want := []HostCount{{Host: "gpu12", Count: 3}, {Host: "gpu03", Count: 1}, {Host: "gpu07", Count: 1}}
	if !reflect.DeepEqual(got[0].Hosts, want) {
		t.Fatalf("group hosts = %+v, want %+v", got[0].Hosts, want)
	}
}

// Jobs that failed because a required path or their working directory was
// not accessible on their node form one group, whatever else their logs
// matched, and its suggestion names the nodes to exclude.
func TestFailureGroupsNameTheNodesOfUnreadablePathFailures(t *testing.T) {
	unreadable := func(prefix, host, path string) model.JobResult {
		return model.JobResult{ExitCode: 1, Error: prefix + host + ": " + path, Hosts: []string{host}}
	}
	diagnosedToo := diagnosed(1, "Python exception", "KeyError", "Inspect.")
	diagnosedToo.Error, diagnosedToo.Hosts = model.UnreadablePathErrorPrefix+"node07: /shared/b", []string{"node07"}
	run := Run{Jobs: []Job{
		failedTask(1, StatusFailed, unreadable(model.UnreadablePathErrorPrefix, "node07", "/shared/a")),
		failedTask(2, StatusFailed, unreadable(model.InaccessibleWorkdirErrorPrefix, "gpu12", "/shared/work")),
		failedTask(3, StatusFailed, diagnosedToo),
		failedTask(4, StatusFailed, model.JobResult{ExitCode: 2, Error: "exit status 2", Hosts: []string{"node07"}}),
	}}
	groups := FailureGroups(run)
	if len(groups) != 2 || groups[0].Kind != model.FailureKindUnreadablePath || groups[0].Count != 3 {
		t.Fatalf("FailureGroups = %+v, want an unreadable_path group of three first", groups)
	}
	if want := []HostCount{{Host: "node07", Count: 2}, {Host: "gpu12", Count: 1}}; !reflect.DeepEqual(groups[0].Hosts, want) {
		t.Fatalf("hosts = %+v, want %+v", groups[0].Hosts, want)
	}
	if !strings.Contains(groups[0].Suggestion, "gpu12, node07") || !strings.Contains(groups[0].Suggestion, "--executor-option=--exclude=gpu12,node07, or by adding --exclude=gpu12,node07 to the executor options of jobs that have their own") {
		t.Fatalf("suggestion = %q, want the nodes to exclude", groups[0].Suggestion)
	}
	if groups[0].Example.Evidence != run.Jobs[0].Result.Error {
		t.Fatalf("evidence = %q, want the recorded error", groups[0].Example.Evidence)
	}
	if groups[1].Suggestion != "" {
		t.Fatalf("the other group's suggestion = %q, want none", groups[1].Suggestion)
	}
	failure, ok := Failure(run.Jobs[1])
	if !ok || failure.Kind != model.FailureKindUnreadablePath || !strings.Contains(failure.Suggestion, "--executor-option=--exclude=gpu12, or by adding --exclude=gpu12 to the executor options of jobs that have their own") {
		t.Fatalf("Failure = %+v, want the job's own node to exclude", failure)
	}
}

// A wrapper under Slurm records the node's Slurm name beside its hostname,
// which can be a fully qualified name that sbatch --exclude rejects: the
// suggestions name the hosts as recorded and exclude them by Slurm's names,
// and a result without one, as recorded before, keeps its hostname.
func TestHostSuggestionsExcludeNodesBySlurmName(t *testing.T) {
	unmet := func(host, node string) model.JobResult {
		return model.JobResult{ExitCode: 1, Error: model.UnmetRequirementErrorPrefix + host + ": gpus >= 1: 0 usable", Hosts: []string{host}, SlurmNode: node}
	}
	run := Run{Jobs: []Job{
		failedTask(1, StatusFailed, unmet("ks000.cluster.example", "ks000")),
		failedTask(2, StatusFailed, unmet("ks001.cluster.example", "ks001")),
		failedTask(3, StatusFailed, unmet("gpu12", "")),
	}}
	groups := FailureGroups(run)
	if len(groups) != 1 || groups[0].Kind != model.FailureKindUnmetRequirement {
		t.Fatalf("FailureGroups = %+v, want one unmet_requirement group", groups)
	}
	suggestion := groups[0].Suggestion
	if !strings.Contains(suggestion, "on gpu12, ks000.cluster.example, ks001.cluster.example,") || !strings.Contains(suggestion, "--executor-option=--exclude=gpu12,ks000,ks001, or by adding --exclude=gpu12,ks000,ks001 to") {
		t.Fatalf("suggestion = %q, want the recorded hosts excluded by their Slurm names", suggestion)
	}
	failure, ok := Failure(run.Jobs[0])
	if !ok || !strings.Contains(failure.Suggestion, "on ks000.cluster.example,") || !strings.Contains(failure.Suggestion, "--executor-option=--exclude=ks000,") {
		t.Fatalf("Failure = %+v, want ks000.cluster.example excluded as ks000", failure)
	}
	// The terminal accounting row's node serves a result the wrapper did
	// not name, and a host list there is no single node.
	accounted := model.JobResult{Hosts: []string{"ks002.cluster.example"}, Slurm: &model.SlurmEvidence{SlurmAllocation: model.SlurmAllocation{NodeList: "ks002"}}}
	listed := model.JobResult{Hosts: []string{"ks003.cluster.example"}, Slurm: &model.SlurmEvidence{SlurmAllocation: model.SlurmAllocation{NodeList: "ks[003-004]"}}}
	if got := excludeNames(accounted); !reflect.DeepEqual(got, []string{"ks002"}) {
		t.Fatalf("excludeNames(accounted) = %q, want ks002", got)
	}
	if got := excludeNames(listed); !reflect.DeepEqual(got, []string{"ks003.cluster.example"}) {
		t.Fatalf("excludeNames(listed) = %q, want the hostname", got)
	}
}

// An unmet requirement every node shares, noted by the probe, names no host
// to exclude and says what helps instead; in a group with failures that may
// be the node's, only those failures' hosts are excluded.
func TestUnmetRequirementsSharedByEveryNodeAreNotExcluded(t *testing.T) {
	unmet := func(host, node, detail string) model.JobResult {
		return model.JobResult{ExitCode: 1, Error: model.UnmetRequirementErrorPrefix + host + ": " + detail, Hosts: []string{host}, SlurmNode: node}
	}
	allocation := "gpus >= 2: 1 usable" + model.UnmetAllocationNote(1)
	shared := "free /data >= 1 PiB: 9 TiB free" + model.UnmetSharedNote("nfs")
	run := Run{Jobs: []Job{
		failedTask(1, StatusFailed, unmet("ks000.example", "ks000", allocation)),
		failedTask(2, StatusFailed, unmet("ks001.example", "ks001", shared)),
	}}
	groups := FailureGroups(run)
	if len(groups) != 1 || len(groups[0].Hosts) != 2 {
		t.Fatalf("FailureGroups = %+v, want one group listing both hosts", groups)
	}
	suggestion := groups[0].Suggestion
	if strings.Contains(suggestion, "--exclude") || !strings.Contains(suggestion, "request more GPUs") || !strings.Contains(suggestion, "free space there") {
		t.Fatalf("suggestion = %q, want both shared fixes and no --exclude", suggestion)
	}
	run.Jobs = append(run.Jobs, failedTask(3, StatusFailed, unmet("ks002.example", "ks002", "gpus >= 2: 1 usable")))
	suggestion = FailureGroups(run)[0].Suggestion
	if !strings.Contains(suggestion, "on ks002.example,") || !strings.Contains(suggestion, "--executor-option=--exclude=ks002,") || strings.Contains(suggestion, "ks000") || !strings.Contains(suggestion, "request more GPUs") {
		t.Fatalf("mixed suggestion = %q, want only ks002 excluded and the allocation fix", suggestion)
	}
	failure, ok := Failure(run.Jobs[0])
	if !ok || strings.Contains(failure.Suggestion, "--exclude") || !strings.Contains(failure.Suggestion, "request more GPUs") {
		t.Fatalf("Failure = %+v, want the allocation fix alone", failure)
	}
	// The note counts only for unmet_requirement: a path cannot fake it.
	path := model.JobResult{ExitCode: 1, Error: model.UnreadablePathErrorPrefix + "ks003: /p" + model.UnmetSharedNote("nfs"), Hosts: []string{"ks003"}}
	if failure, _ := Failure(failedTask(4, StatusFailed, path)); !strings.Contains(failure.Suggestion, "--exclude=ks003") {
		t.Fatalf("unreadable_path Failure = %+v, want its host excluded", failure)
	}
}
