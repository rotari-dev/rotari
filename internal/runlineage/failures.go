package runlineage

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// FailureKindDiagnosis marks a failure group whose cause is a saved rule
// diagnosis. Other groups use the model.FailureKind* values.
const FailureKindDiagnosis = model.FailureCauseDiagnosis

// FailureGroup is the failed and blocked jobs of a run that share one cause.
type FailureGroup struct {
	// Kind is FailureKindDiagnosis or a model.FailureKind* value.
	Kind string `json:"kind"`
	// Cause names the diagnosis rule for FailureKindDiagnosis, and repeats
	// Kind otherwise.
	Cause      string         `json:"cause"`
	Suggestion string         `json:"suggestion,omitempty"`
	Count      int            `json:"count"`
	Carried    int            `json:"carried,omitempty"`
	ExitCodes  []int          `json:"exit_codes"`
	Example    FailureExample `json:"example"`
	// Hosts counts the group's failures by the hosts of the attempts that
	// produced them, most first, so a cause concentrated on some nodes
	// shows. Jobs that never ran, such as blocked ones, have no host.
	Hosts []HostCount     `json:"hosts,omitempty"`
	Jobs  []FailureMember `json:"jobs"`
	// JobsOmitted counts the members a presentation left out of Jobs; see
	// LimitMembers.
	JobsOmitted int `json:"jobs_omitted,omitempty"`
}

// HostCount is how many of a failure group's jobs ran on one host.
type HostCount struct {
	Host  string `json:"host"`
	Count int    `json:"count"`
}

// addHosts counts each distinct host of hosts once.
func addHosts(counts []HostCount, hosts []string) []HostCount {
	seen := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		index := slices.IndexFunc(counts, func(count HostCount) bool { return count.Host == host })
		if index < 0 {
			counts = append(counts, HostCount{Host: host})
			index = len(counts) - 1
		}
		counts[index].Count++
	}
	return counts
}

// LimitMembers keeps the first limit members of each group in Jobs and
// counts the rest in JobsOmitted. Count, ExitCodes, and Example still
// describe the whole group.
func LimitMembers(groups []FailureGroup, limit int) {
	for index := range groups {
		if rest := len(groups[index].Jobs) - limit; rest > 0 {
			groups[index].Jobs = groups[index].Jobs[:limit]
			groups[index].JobsOmitted = rest
		}
	}
}

// FailureExample is the group's first job, with the line that shows its
// cause.
type FailureExample struct {
	JobID     string `json:"job_id"`
	AttemptID string `json:"attempt_id,omitempty"`
	Evidence  string `json:"evidence,omitempty"`
}

// FailureMember is one job of a failure group.
type FailureMember struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	ArrayTaskID *int   `json:"array_task_id,omitempty"`
	Carried     bool   `json:"carried,omitempty"`
	// Label is the label of the attempt that produced the failure.
	Label      string `json:"label,omitempty"`
	LabelError string `json:"label_error,omitempty"`
}

// StartupNodeHint describes a pattern across jobs, not a proven failure
// cause: count Slurm jobs failed at startup without logs on node.
// ownOptions reports that one of them has its own executor options, which
// a retry's --executor-option does not reach.
func StartupNodeHint(node string, count int, ownOptions bool) string {
	if count < 2 {
		return ""
	}
	return fmt.Sprintf("Possible node issue: %d jobs failed at startup without logs on %s. Consider excluding it", count, node) + slurmExcludeAdvice(node, ownOptions)
}

// FailureGroups groups a run's failed and blocked jobs by cause, largest
// group first and otherwise in job order. Each job is classified on its own
// result, so the tasks of an array and the members of a matrix fall into
// their own causes.
func FailureGroups(run Run) []FailureGroup {
	groups := make([]FailureGroup, 0)
	index := make(map[failureCause]int)
	startups := make(map[string]int)
	startupOwnOptions := make(map[string]bool)
	firstGroup := make(map[string]int)
	// placements holds, per group, where its jobs failed for a host
	// suggestion; see placement.
	placements := make(map[int]*hostPlacement)
	for _, job := range run.Jobs {
		if !failed(job) {
			continue
		}
		cause, suggestion, evidence := classifyFailure(job)
		position, ok := index[cause]
		if !ok {
			position = len(groups)
			index[cause] = position
			groups = append(groups, FailureGroup{
				Kind: cause.kind, Cause: cause.name, Suggestion: suggestion, ExitCodes: []int{},
				Example: FailureExample{JobID: job.Spec.ID, AttemptID: job.Result.AttemptID, Evidence: evidence},
			})
		}
		group := &groups[position]
		if node := job.Result.StartupFailureNode(); node != "" && !job.Carried && job.Status == StatusFailed {
			if startups[node] == 0 {
				firstGroup[node] = position
			}
			startups[node]++
			startupOwnOptions[node] = startupOwnOptions[node] || len(job.Spec.ExecutorOptions) > 0
		}
		group.Count++
		if job.Carried {
			group.Carried++
		}
		if !slices.Contains(group.ExitCodes, job.Result.ExitCode) {
			group.ExitCodes = append(group.ExitCodes, job.Result.ExitCode)
		}
		group.Jobs = append(group.Jobs, FailureMember{ID: job.Spec.ID, Name: job.Spec.Name, ArrayTaskID: job.Spec.ArrayTaskID, Carried: job.Carried, Label: job.Label, LabelError: job.LabelError})
		group.Hosts = addHosts(group.Hosts, job.Result.Hosts)
		if placements[position] == nil {
			placements[position] = &hostPlacement{scopes: map[string]bool{}}
		}
		placements[position].add(cause.kind, job.Result)
	}
	for index := range groups {
		if group := &groups[index]; prestartHostSuggestion[group.Kind] != "" && len(group.Hosts) > 0 {
			group.Suggestion = placements[index].suggestion(group.Kind)
		}
	}
	// Count across causes without changing a job's cause or retry selection.
	for _, node := range slices.Sorted(maps.Keys(startups)) {
		if hint := StartupNodeHint(node, startups[node], startupOwnOptions[node]); hint != "" {
			group := &groups[firstGroup[node]]
			group.Suggestion = strings.TrimSpace(group.Suggestion + " " + hint)
		}
	}
	for index := range groups {
		slices.Sort(groups[index].ExitCodes)
		sort.SliceStable(groups[index].Hosts, func(i, j int) bool {
			left, right := groups[index].Hosts[i], groups[index].Hosts[j]
			return left.Count > right.Count || left.Count == right.Count && left.Host < right.Host
		})
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Count > groups[j].Count })
	return groups
}

// FailureCause names the cause FailureGroups groups a failed or blocked job
// under, and is empty for any other job.
func FailureCause(job Job) string {
	failure, _ := Failure(job)
	return failure.Cause
}

// JobFailure is why one job failed, as FailureGroups describes its group.
type JobFailure struct {
	// Kind is FailureKindDiagnosis or a model.FailureKind* value.
	Kind       string
	Cause      string
	Suggestion string
	Evidence   string
}

// Failure returns why a failed or blocked job failed, and false for any
// other job.
func Failure(job Job) (JobFailure, bool) {
	if !failed(job) {
		return JobFailure{}, false
	}
	cause, suggestion, evidence := classifyFailure(job)
	if prestartHostSuggestion[cause.kind] != "" && len(job.Result.Hosts) > 0 {
		placement := hostPlacement{scopes: map[string]bool{}}
		placement.add(cause.kind, job.Result)
		suggestion = placement.suggestion(cause.kind)
	}
	return JobFailure{Kind: cause.kind, Cause: cause.name, Suggestion: suggestion, Evidence: evidence}, true
}

// prestartHostSuggestion says, for the failures a wrapper's check before the
// command records on a node, what went wrong on the hosts it names.
var prestartHostSuggestion = map[string]string{
	model.FailureKindUnreadablePath:   "A required path or the working directory was not accessible on %s, as on a node that does not mount a file system. Fix the node or the path",
	model.FailureKindUnmetRequirement: "rotari probe found a --require-gpus or --require-free requirement not met, or could not check it, on %s, as on a node whose GPU the job cannot see or whose scratch directory is full or missing. Fix the node or the requirement",
}

// hostPlacement is where the failures of a kind of prestartHostSuggestion
// happened: the hosts that may be at fault, with their names for Slurm, and
// the scopes of unmet requirements that every node shares
// (model.UnmetRequirementScope), whose hosts excluding would not help.
type hostPlacement struct {
	hosts, excludes []string
	scopes          map[string]bool
}

// sharedScope is the scope of a failure of kind that every node shares, or ""
// for one that may be the node's own.
func sharedScope(kind string, result model.JobResult) string {
	if kind != model.FailureKindUnmetRequirement {
		return ""
	}
	return model.UnmetRequirementScope(result.Error)
}

// add counts a failed result of kind.
func (p *hostPlacement) add(kind string, result model.JobResult) {
	if scope := sharedScope(kind, result); scope != "" {
		p.scopes[scope] = true
		return
	}
	p.hosts = append(p.hosts, result.Hosts...)
	p.excludes = append(p.excludes, excludeNames(result)...)
}

// sharedScopeSuggestions say, per scope of an unmet requirement, why no
// node helps and what does.
var sharedScopeSuggestions = map[string]string{
	model.UnmetScopeAllocation: "The job was allocated fewer GPUs than --require-gpus asks, which its request decides on every node, so excluding nodes does not help: request more GPUs in its executor options, such as --gres=gpu:N on Slurm, or lower --require-gpus with rotari change.",
	model.UnmetScopeShared:     "A --require-free directory is on a shared file system with less free space than asked, the same from every node, so excluding nodes does not help: free space there, or lower --require-free with rotari change.",
}

// suggestion is the fix for the failures of kind: excluding the hosts that
// may be at fault, then what to do about each shared scope.
func (p *hostPlacement) suggestion(kind string) string {
	var parts []string
	if len(p.hosts) > 0 {
		parts = append(parts, hostFailureSuggestion(kind, p.hosts, p.excludes))
	}
	for _, scope := range slices.Sorted(maps.Keys(p.scopes)) {
		parts = append(parts, sharedScopeSuggestions[scope])
	}
	return strings.Join(parts, " ")
}

// hostFailureSuggestion is the fix for a kind of prestartHostSuggestion on
// hosts, which names the nodes to exclude by their names for Slurm, excludes
// (excludeNames). A run's --executor-option reaches only jobs without their
// own executor options, as nodeExcludeHint says.
func hostFailureSuggestion(kind string, hosts, excludes []string) string {
	hosts = slices.Compact(slices.Sorted(slices.Values(hosts)))
	excludes = slices.Compact(slices.Sorted(slices.Values(excludes)))
	exclude := "--exclude=" + strings.Join(excludes, ",")
	return fmt.Sprintf(prestartHostSuggestion[kind]+"; on Slurm, consider excluding it on retry with --executor-option=%s, or by adding %s to the executor options of jobs that have their own, which a retry's --executor-option does not reach.", strings.Join(hosts, ", "), exclude, exclude)
}

// excludeNames is the names Slurm's --exclude takes for the hosts a result
// ran on: its Slurm node, else each recorded host, as excludeName decides
// for one host.
func excludeNames(result model.JobResult) []string {
	if node := result.SlurmNodeName(); node != "" && len(result.Hosts) <= 1 {
		return []string{node}
	}
	names := make([]string, 0, len(result.Hosts))
	for _, host := range result.Hosts {
		if host != "" {
			names = append(names, host)
		}
	}
	return names
}

// failed reports whether job counts as a failure for grouping.
func failed(job Job) bool {
	return job.Status == StatusFailed || job.Status == StatusBlocked
}

type failureCause struct {
	kind string
	name string
}

// recordedCauseSuggestions are the fixes for causes rotari records itself,
// which no diagnosis rule describes.
var recordedCauseSuggestions = map[string]string{
	model.FailureKindTimeout:   "rotari stopped the job when its timeout expired. Raise it with rotari change --timeout if the job needs longer, or find why it was slower than expected.",
	model.FailureKindCancelled: "A cancel stopped the job. Run it again with rotari retry if it should still run.",
	model.FailureKindBlocked:   "The job never ran because a dependency failed. Fix that dependency; a retry then runs this job with it.",
	// FailureGroups and Failure name the hosts when the failures have them.
	model.FailureKindUnreadablePath:   "A required path or the working directory was not accessible on the node the job started on, as on a node that does not mount a file system. Fix the node or the path; on a scheduler, consider excluding the node on retry.",
	model.FailureKindUnmetRequirement: "rotari probe found a --require-gpus or --require-free requirement not met, or could not check it, on the node the job started on. Fix the node or the requirement; on a scheduler, consider excluding the node on retry.",
	model.FailureKindBudget:           "The job never ran: a usage budget is used up or cannot be checked, as the error says. Retrying before that is resolved fails the same way; rotari status shows each budget. Ask whoever set the budget before raising it, then rotari retry.",
	model.FailureKindMissingWritten:   "The command exited but a required output (--require-written) was missing or could not be checked; the evidence names it. If the command should write it, fix the command or the pattern. If this job does not need it, change the declaration with rotari change -r RUN_ID --job-name NAME and --require-written PATTERN (which replaces the list) or --clear-require-written, adding --expect-written PATTERN to keep a warning, then rotari retry: a retry alone checks the same declaration.",
}

// classifyFailure returns a failed job's cause, as model.FailureCause
// decides it, the suggestion for it, and the line that shows it: the matched
// diagnosis's line, else a logless startup summary, recorded error or last output line.
func classifyFailure(job Job) (failureCause, string, string) {
	result := job.Result
	kind, name := model.FailureCause(result)
	// A job counted as failed has a nonzero exit code; error covers any
	// other.
	if kind == "" {
		kind, name = model.FailureKindError, model.FailureKindError
	}
	if kind == FailureKindDiagnosis {
		diagnosis := result.Diagnoses[0]
		return failureCause{kind: kind, name: name}, diagnosis.Suggestion, diagnosis.Evidence
	}
	evidence := result.Error
	if result.StartupFailureNode() != "" {
		evidence = result.Slurm.LoglessFailure()
	}
	if evidence == "" {
		evidence = result.LastOutputLine
	}
	return failureCause{kind: kind, name: name}, recordedCauseSuggestions[kind], evidence
}
