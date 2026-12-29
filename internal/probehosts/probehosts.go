// Package probehosts submits rounds of `rotari probe` jobs, one pinned to
// each host of partitions or a list, as runs of the probe-hosts project of a
// state directory, so their reports are saved in attempts as any probe's
// are and `rotari host-report` reads them with no special case.
package probehosts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/lease"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/queueops"
	"github.com/rotari-dev/rotari/internal/state"
)

// Project is the project of each state directory that records the rounds.
const Project = model.ProbeHostsProject

// JobNamePrefix begins each probe job's name, before its host, so the job
// reads as a probe wherever its name is shown, such as in squeue.
const JobNamePrefix = "probe-"

const (
	// DefaultConcurrency is how many probe jobs of the project are
	// submitted or running at once, across its rounds.
	DefaultConcurrency = 2
	// DefaultPendingLimit is how long a probe job may wait in the
	// scheduler's queue before the scheduler removes it.
	DefaultPendingLimit = 10 * time.Minute
	// TimeLimit is a probe job's time limit in the scheduler.
	TimeLimit = 5 * time.Minute
	// MaxPendingLimit bounds the pending limit.
	MaxPendingLimit = 24 * time.Hour
)

// Checks are the requirements and paths each probe checks, as `rotari
// probe` takes them.
type Checks struct {
	RequireGPUs     string   `json:"require_gpus,omitempty"`
	RequireCUDA     string   `json:"require_cuda,omitempty"`
	RequireCUDAInit bool     `json:"require_cuda_init,omitempty"`
	RequireFree     []string `json:"require_free,omitempty"`
	RequireWritable []string `json:"require_writable,omitempty"`
	RequireReadable []string `json:"require_readable,omitempty"`
	Paths           []string `json:"paths,omitempty"`
}

// Request is one round: where to record it, which hosts, what to check,
// and how the jobs are submitted.
type Request struct {
	BaseDir string
	// Executor submits the jobs: one of Executors.
	Executor string
	Hosts    []string
	// Queue is one PBS, LSF, or Grid Engine queue or several, as Partition.
	Queue string
	// Partition is one Slurm partition or several, comma-separated; a node
	// in several is probed once, in the first of them.
	Partition string
	// ExcludeHosts are hosts left out of those listed.
	ExcludeHosts    []string
	ExecutorOptions []string
	Checks          Checks
	Concurrency     int
	// PendingLimit is how long a job may wait in the scheduler's queue;
	// zero for an executor with no queue.
	PendingLimit time.Duration
}

// Skipped is a host that is not probed and why.
type Skipped struct {
	Host  string `json:"host"`
	State string `json:"state"`
}

// Job is the probe job of one host.
type Job struct {
	Host string `json:"host"`
	// Partition is the partition the job is submitted to, "" for hosts
	// named without one.
	Partition string `json:"partition,omitempty"`
	// Queue is the queue the job is submitted to, as Partition.
	Queue           string   `json:"queue,omitempty"`
	ExecutorOptions []string `json:"executor_options"`
}

// Plan is a round before it is submitted.
type Plan struct {
	BaseDir      string    `json:"basedir"`
	Project      string    `json:"project"`
	Executor     string    `json:"executor"`
	Partition    string    `json:"partition,omitempty"`
	Queue        string    `json:"queue,omitempty"`
	Command      []string  `json:"command"`
	Jobs         []Job     `json:"jobs"`
	Skipped      []Skipped `json:"skipped"`
	Concurrency  int       `json:"concurrency"`
	PendingLimit string    `json:"pending_limit,omitempty"`
	// Timeout is the time limit rotari gives each job (add --timeout),
	// for an executor whose jobs have none from a scheduler.
	Timeout string `json:"timeout,omitempty"`
	Checks  Checks `json:"checks"`
	// Schedule names the schedule that submits the round, "" for a round
	// started by hand.
	Schedule string `json:"schedule,omitempty"`
}

// Round is a submitted round: its plan and the run that executes it.
type Round struct {
	Plan
	RunID    string   `json:"run_id"`
	Warnings []string `json:"warnings,omitempty"`
}

// NodeLister lists the nodes of a scheduler's partition or queue (group),
// or the named hosts, with their state, for the executor that submits the
// jobs; executor.ListNodes in production.
type NodeLister func(executorName, group string, hosts []string) ([]executor.NodeState, error)

// localHostname names the host local jobs run on.
var localHostname = os.Hostname

// hostName is what a host name may hold: it is passed to the scheduler as a
// node name, so nothing that a scheduler option could read as more.
var hostName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// optionName is an option's name: "--mem" of "--mem=4G", "-c" of "-c2".
func optionName(option string) string {
	if strings.HasPrefix(option, "--") {
		name, _, _ := strings.Cut(option, "=")
		return name
	}
	if len(option) > 2 && strings.HasPrefix(option, "-") {
		return option[:2]
	}
	return option
}

// Validate checks a request before anything is read or submitted.
func (request Request) Validate() error {
	if request.BaseDir == "" {
		return errors.New("no state directory")
	}
	spec, err := targetOf(request.Executor)
	if err != nil {
		return err
	}
	switch {
	case request.Partition != "" && spec.group != "partition":
		return fmt.Errorf("--partition is for slurm, not the %s executor: %s", request.Executor, spec.need())
	case request.Queue != "" && spec.group != "queue":
		return fmt.Errorf("--queue is for pbs, lsf, and sge, not the %s executor: %s", request.Executor, spec.need())
	case len(request.Hosts) > 0 && !spec.hosts:
		return fmt.Errorf("--hosts is not for the %s executor, which probes the host rotari runs on", request.Executor)
	case len(request.ExcludeHosts) > 0 && !spec.hosts:
		return fmt.Errorf("--exclude-hosts is not for the %s executor, which probes the host rotari runs on", request.Executor)
	case len(request.ExecutorOptions) > 0 && spec.options == "":
		return fmt.Errorf("--executor-option is not for the %s executor, which takes no options", request.Executor)
	case request.group() != "" && len(request.Hosts) > 0:
		return fmt.Errorf("give --hosts or --%s, not both", spec.group)
	case spec.hosts && request.group() == "" && len(request.Hosts) == 0:
		return fmt.Errorf("%s for the %s executor", spec.need(), request.Executor)
	}
	seen := map[string]bool{}
	for _, group := range splitPartitions(request.group()) {
		if !hostName.MatchString(group) {
			return fmt.Errorf("invalid --%s %q: want %ss of letters, digits, '.', '_', or '-', separated by commas", spec.group, request.group(), spec.group)
		}
		if seen[group] {
			return fmt.Errorf("invalid --%s %q: %s is given twice", spec.group, request.group(), group)
		}
		seen[group] = true
	}
	for _, host := range request.Hosts {
		if !hostName.MatchString(host) {
			return fmt.Errorf("invalid host %q: want letters, digits, '.', '_', or '-'", host)
		}
	}
	for _, host := range request.ExcludeHosts {
		if !hostName.MatchString(host) {
			return fmt.Errorf("invalid excluded host %q: want letters, digits, '.', '_', or '-'", host)
		}
	}
	for _, option := range request.ExecutorOptions {
		if spec.assignments {
			if _, err := executor.CondorOptions([]string{option}); err != nil {
				return fmt.Errorf("invalid --executor-option: %w", err)
			}
			for _, name := range assignmentNames(option) {
				if slices.Contains(spec.owned, name) {
					return fmt.Errorf("--executor-option %s is set by probe-hosts itself: each probe job is pinned to its host, with a %s time limit and the --pending-limit", name, TimeLimit)
				}
			}
			continue
		}
		// Each option begins with an option name, so none can take the
		// place of another's value, such as an ssh target.
		words, err := executor.ExpandShellOptions([]string{option})
		if err != nil || len(words) == 0 || !strings.HasPrefix(words[0], "-") || strings.ContainsAny(option, "\n\r") {
			return fmt.Errorf("invalid --executor-option %q: want an option such as %s (a %s)", option, spec.example(), spec.options)
		}
		for _, word := range words {
			if strings.HasPrefix(word, "-") && slices.Contains(spec.owned, optionName(word)) {
				return fmt.Errorf("--executor-option %s is set by probe-hosts itself: each probe job is pinned to its host, with a %s time limit and the --pending-limit", optionName(word), TimeLimit)
			}
			for _, text := range spec.ownedText {
				if strings.Contains(word, text) {
					return fmt.Errorf("--executor-option %q sets %s, which probe-hosts sets itself: each probe job is pinned to its host, with a %s time limit", option, strings.TrimSuffix(text, "="), TimeLimit)
				}
			}
		}
	}
	if request.Concurrency < 1 || request.Concurrency > model.MaxRequireCount {
		return fmt.Errorf("invalid --probe-concurrency %d: want a whole number from 1 to %d", request.Concurrency, model.MaxRequireCount)
	}
	switch {
	case !spec.pendingLimit && request.PendingLimit != 0:
		return fmt.Errorf("--pending-limit is not for the %s executor, which starts a job at once, with no queue to wait in", request.Executor)
	case spec.pendingLimit && (request.PendingLimit < time.Minute || request.PendingLimit > MaxPendingLimit):
		return fmt.Errorf("invalid --pending-limit %s: want at least 1m and at most %s", request.PendingLimit, MaxPendingLimit)
	}
	_, err = request.Checks.args(spec.allocates)
	return err
}

// gpus is how many GPUs each probe job asks for: as many as --require-gpus
// requires, or one for --require-cuda, which reads the driver through a
// device, and for --require-cuda-init, which starts CUDA with one; none
// otherwise.
func (checks Checks) gpus() int {
	if checks.RequireGPUs != "" {
		count, _ := strconv.Atoi(checks.RequireGPUs)
		return count
	}
	if checks.RequireCUDA != "" || checks.RequireCUDAInit {
		return 1
	}
	return 0
}

// args are the checks as `rotari probe` options, validated as it would;
// allocated says that each job is given the GPUs it asks for, so the probe
// checks those rather than every GPU the host has.
func (checks Checks) args(allocated bool) ([]string, error) {
	var args []string
	if checks.RequireGPUs != "" {
		count, err := strconv.Atoi(checks.RequireGPUs)
		if err != nil || count < 1 || count > model.MaxRequireCount {
			return nil, fmt.Errorf("invalid --require-gpus %q: want a whole number from 1 to %d", checks.RequireGPUs, model.MaxRequireCount)
		}
		args = append(args, "--require-gpus", checks.RequireGPUs)
		if allocated {
			// The job asks for exactly these GPUs, so a shortfall is the node's.
			args = append(args, "--allocated-gpus", checks.RequireGPUs)
		}
	}
	if checks.RequireCUDA != "" {
		if _, err := hostprobe.ParseCUDAVersion(checks.RequireCUDA); err != nil {
			return nil, fmt.Errorf("invalid --require-cuda: %w", err)
		}
		args = append(args, "--require-cuda", checks.RequireCUDA)
	}
	if checks.RequireCUDAInit {
		args = append(args, "--require-cuda-init")
	}
	for _, value := range checks.RequireFree {
		if _, err := model.ParseFreeRequirement(value); err != nil {
			return nil, fmt.Errorf("invalid --require-free: %w", err)
		}
		args = append(args, "--require-free", value)
	}
	for _, dir := range checks.RequireWritable {
		if err := model.CheckRequirementDir(dir); err != nil {
			return nil, fmt.Errorf("invalid --require-writable: %w", err)
		}
		args = append(args, "--require-writable", dir)
	}
	if err := model.ValidateRequireReadable(checks.RequireReadable); err != nil {
		return nil, fmt.Errorf("invalid --require-readable: %w", err)
	}
	for _, path := range checks.RequireReadable {
		args = append(args, "--require-readable", path)
	}
	for _, dir := range checks.Paths {
		if err := model.CheckRequirementDir(dir); err != nil {
			return nil, fmt.Errorf("invalid --path: %w", err)
		}
		args = append(args, "--path", dir)
	}
	return args, nil
}

// Prepare resolves the request's targets through list and plans one probe
// job per usable host, running rotariPath's `rotari probe`. Each partition
// is listed in turn and a node listed by an earlier one is submitted to
// that one only. Excluded hosts and hosts the scheduler reports unusable
// are skipped; an excluded host that is not listed, or none left to probe,
// is an error.
func Prepare(request Request, rotariPath string, list NodeLister) (Plan, error) {
	if err := request.Validate(); err != nil {
		return Plan{}, err
	}
	spec, err := targetOf(request.Executor)
	if err != nil {
		return Plan{}, err
	}
	args, err := request.Checks.args(spec.allocates)
	if err != nil {
		return Plan{}, err
	}
	nodes, err := listNodes(request, spec, list)
	if err != nil {
		return Plan{}, err
	}
	excluded := map[string]bool{}
	for _, host := range request.ExcludeHosts {
		excluded[host] = true
	}
	for _, node := range nodes {
		delete(excluded, node.Name)
	}
	if len(excluded) > 0 {
		missing := slices.Sorted(maps.Keys(excluded))
		return Plan{}, fmt.Errorf("excluded %s not among the hosts listed: %s", pluralHosts(len(missing)), strings.Join(missing, ", "))
	}
	plan := Plan{
		BaseDir: request.BaseDir, Project: Project, Executor: request.Executor, Partition: request.Partition, Queue: request.Queue,
		Command: append([]string{rotariPath, "probe"}, args...), Jobs: []Job{}, Skipped: []Skipped{},
		Concurrency: request.Concurrency, Checks: request.Checks,
	}
	if spec.pendingLimit {
		plan.PendingLimit = request.PendingLimit.String()
	}
	if !spec.listed {
		// No scheduler limits how long the job runs.
		plan.Timeout = TimeLimit.String()
	}
	for _, node := range nodes {
		switch {
		case slices.Contains(request.ExcludeHosts, node.Name):
			plan.Skipped = append(plan.Skipped, Skipped{Host: node.Name, State: "excluded"})
		case !hostName.MatchString(node.Name):
			plan.Skipped = append(plan.Skipped, Skipped{Host: node.Name, State: "invalid name"})
		case !node.Usable:
			plan.Skipped = append(plan.Skipped, Skipped{Host: node.Name, State: node.State})
		default:
			job := Job{Host: node.Name, ExecutorOptions: spec.jobOptions(request, node.Name, node.partition)}
			if spec.group == "queue" {
				job.Queue = node.partition
			} else {
				job.Partition = node.partition
			}
			plan.Jobs = append(plan.Jobs, job)
		}
	}
	if len(plan.Jobs) == 0 {
		return plan, fmt.Errorf("no host to probe: %s", skippedText(plan.Skipped))
	}
	return plan, nil
}

// listedNode is a node and the partition its job is submitted to.
type listedNode struct {
	executor.NodeState
	partition string
}

// listNodes lists the request's hosts, or each of its partitions in turn,
// a node of several partitions once, in the first, in the order listed. An
// executor whose hosts no scheduler reports takes every host given as
// usable, and local the host rotari runs on.
func listNodes(request Request, spec target, list NodeLister) ([]listedNode, error) {
	if !spec.hosts {
		host, err := localHostname()
		if err != nil {
			return nil, fmt.Errorf("cannot name the host the local probe runs on: %w", err)
		}
		return []listedNode{{NodeState: executor.NodeState{Name: host, State: "local", Usable: true}}}, nil
	}
	if !spec.listed {
		listed := make([]listedNode, 0, len(request.Hosts))
		seen := map[string]bool{}
		for _, host := range request.Hosts {
			if !seen[host] {
				seen[host] = true
				listed = append(listed, listedNode{NodeState: executor.NodeState{Name: host, State: "not checked", Usable: true}})
			}
		}
		return listed, nil
	}
	if request.group() == "" {
		nodes, err := list(request.Executor, "", request.Hosts)
		listed := make([]listedNode, 0, len(nodes))
		for _, node := range nodes {
			listed = append(listed, listedNode{NodeState: node, partition: node.Partition})
		}
		return listed, err
	}
	var listed []listedNode
	seen := map[string]bool{}
	for _, partition := range splitPartitions(request.group()) {
		nodes, err := list(request.Executor, partition, nil)
		if err != nil {
			return nil, err
		}
		for _, node := range nodes {
			if !seen[node.Name] {
				seen[node.Name] = true
				listed = append(listed, listedNode{NodeState: node, partition: partition})
			}
		}
	}
	return listed, nil
}

// group is the request's partitions or queues, whichever it names.
func (request Request) group() string {
	if request.Partition != "" {
		return request.Partition
	}
	return request.Queue
}

// splitPartitions is the partitions of a comma-separated list, none for "".
func splitPartitions(partition string) []string {
	if partition == "" {
		return nil
	}
	return strings.Split(partition, ",")
}

// pluralHosts is "host is" or "hosts are" for count hosts.
func pluralHosts(count int) string {
	if count == 1 {
		return "host is"
	}
	return "hosts are"
}

// skippedText lists skipped hosts with their states.
func skippedText(skipped []Skipped) string {
	parts := make([]string, 0, len(skipped))
	for _, host := range skipped {
		parts = append(parts, host.Host+" ("+host.State+")")
	}
	if len(parts) == 0 {
		return "none listed"
	}
	return strings.Join(parts, ", ")
}

// note is the run's note: what the round probes and what it skipped.
func (plan Plan) note() string {
	noun := "hosts"
	if len(plan.Jobs) == 1 {
		noun = "host"
	}
	text := fmt.Sprintf("rotari probe-hosts: %d %s", len(plan.Jobs), noun)
	if plan.Schedule != "" {
		text = fmt.Sprintf("rotari probe-hosts schedule %s: %d %s", plan.Schedule, len(plan.Jobs), noun)
	}
	for _, group := range []struct{ noun, value string }{{"partition", plan.Partition}, {"queue", plan.Queue}} {
		if group.value != "" {
			noun := group.noun
			if strings.Contains(group.value, ",") {
				noun += "s"
			}
			text += " of " + noun + " " + group.value
		}
	}
	if len(plan.Skipped) > 0 {
		text += "; skipped " + skippedText(plan.Skipped)
	}
	return text
}

// Start submits a prepared round: under the project's submit lock it adds
// one job per host to the probe-hosts project's queue, sets the project's
// shared concurrency limit, and starts the run with rotariPath's `rotari
// add` and `rotari run --async`, so every rule of those commands applies.
// It refuses when the project's queue already holds jobs, which a run of
// the round would also execute, and leaves none of its own queued when the
// round cannot start.
func Start(plan Plan, rotariPath string) (Round, error) {
	paths, err := state.ResolveProjectPaths(plan.BaseDir, Project)
	if err != nil {
		return Round{}, err
	}
	if err := os.MkdirAll(paths.ProjectDir, state.DirectoryMode()); err != nil {
		return Round{}, err
	}
	lock, err := holdSubmitLock(paths, time.Minute)
	if err != nil {
		return Round{}, fmt.Errorf("another probe-hosts round is being submitted in %s: %w", plan.BaseDir, err)
	}
	defer lock.Close()
	return submit(plan, rotariPath, paths)
}

// holdSubmitLock takes the project's submit lock, which every round's
// submission and the scheduler's decisions hold.
func holdSubmitLock(paths state.ProjectPaths, wait time.Duration) (*os.File, error) {
	return lease.Hold(filepath.Join(paths.ProjectDir, "probe-hosts.lock"), state.FileMode(), wait)
}

// submit is Start with the submit lock held.
func submit(plan Plan, rotariPath string, paths state.ProjectPaths) (Round, error) {
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		return Round{}, err
	}
	if len(queue.Commands) > 0 {
		return Round{}, fmt.Errorf("the %s project's queue in %s already holds %d jobs, which a round's run would also execute; run or reset them first (rotari reset -b %s -p %s)", Project, plan.BaseDir, len(queue.Commands), plan.BaseDir, Project)
	}
	// The limit applies from the run's start; set it before any job is
	// added, so a refusal leaves nothing queued.
	if err := EnsureLimit(paths.ProjectDir, plan.Concurrency); err != nil {
		return Round{}, err
	}
	round := Round{Plan: plan}
	run := func(args ...string) ([]byte, error) {
		command := exec.Command(rotariPath, args...)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		for _, line := range strings.Split(strings.TrimSpace(stderr.String()), "\n") {
			// Every probe job has the same command and differs only in the
			// host its options pin it to, which add does not compare.
			if line != "" && err == nil && !strings.HasPrefix(line, queueops.DuplicateCommandWarning) {
				round.Warnings = append(round.Warnings, line)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("rotari %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
		}
		return stdout.Bytes(), nil
	}
	var added []string
	// withdraw takes the round's jobs back out of the queue after err, so
	// that they do not keep every later round from being submitted.
	withdraw := func(err error) error {
		queued, loadErr := state.LoadQueue(paths.QueueFile)
		args := []string{"remove", "--basedir", plan.BaseDir, "--project-name", Project, "--quiet"}
		none := len(args)
		for _, command := range queued.Commands {
			if slices.Contains(added, command.ID) {
				args = append(args, "--job-id", command.ID)
			}
		}
		removeErr := loadErr
		if loadErr == nil && len(args) > none {
			_, removeErr = run(args...)
		}
		if removeErr != nil {
			return fmt.Errorf("%w; the round's jobs may still be queued (%w): rotari reset -b %s -p %s removes them", err, removeErr, plan.BaseDir, Project)
		}
		return err
	}
	for _, job := range plan.Jobs {
		args := []string{"add", "--basedir", plan.BaseDir, "--project-name", Project, "--executor", plan.Executor, "--job-name", JobNamePrefix + job.Host, "--tag", "host=" + job.Host, "--working-directory", plan.BaseDir, "--json"}
		// Where no scheduler gives the counts, these are what the probe
		// takes; without them a usage budget could not be checked after it.
		args = append(args, "--assume-gpus", strconv.Itoa(plan.Checks.gpus()), "--assume-cpus", "1")
		if plan.Timeout != "" {
			args = append(args, "--timeout", plan.Timeout)
		}
		if targets[plan.Executor].addsPendingLimit {
			// No scheduler option removes a job still queued; rotari cancels it.
			args = append(args, "--pending-limit", plan.PendingLimit)
		}
		if plan.Schedule != "" {
			args = append(args, "--tag", "schedule="+plan.Schedule)
		}
		for _, option := range job.ExecutorOptions {
			args = append(args, "--executor-option", option)
		}
		args = append(append(args, "--"), plan.Command...)
		output, err := run(args...)
		if err != nil {
			return round, withdraw(err)
		}
		var reply struct {
			JobID string `json:"job_id"`
		}
		if err := json.Unmarshal(output, &reply); err != nil || reply.JobID == "" {
			return round, withdraw(fmt.Errorf("rotari add did not report its job ID: %s", strings.TrimSpace(string(output))))
		}
		added = append(added, reply.JobID)
	}
	output, err := run("run", "--basedir", plan.BaseDir, "--project-name", Project, "--async", "--json", "--quiet", "--run-name", Project, "--note", plan.note())
	if err != nil {
		return round, withdraw(err)
	}
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal(output, &started); err != nil || started.RunID == "" {
		return round, fmt.Errorf("rotari run did not report its run ID: %s", strings.TrimSpace(string(output)))
	}
	round.RunID = started.RunID
	return round, nil
}

// limitHeader marks a project config file that probe-hosts writes.
const limitHeader = "# Written by rotari probe-hosts."

// EnsureLimit sets the probe-hosts project's shared limit (RUN-38) on jobs
// submitted or running at once to n, in the project's config.toml. It
// rewrites a file it wrote; a config file someone else wrote is left alone,
// and is an error, since --probe-concurrency would not apply.
func EnsureLimit(projectDir string, n int) error {
	path := filepath.Join(projectDir, "config.toml")
	content := fmt.Sprintf("%s The probe-hosts project's shared limit on its\n# probe jobs submitted or running at once (--probe-concurrency); each round\n# rewrites this file.\n[concurrency.project]\ntotal = %d\n", limitHeader, n)
	for _, ext := range []string{".yaml", ".yml", ".json"} {
		other := filepath.Join(projectDir, "config"+ext)
		if _, err := os.Stat(other); err == nil {
			return fmt.Errorf("%s is a config file probe-hosts does not write; set [concurrency.project] total = %d there, or remove it, so that --probe-concurrency applies", other, n)
		}
	}
	existing, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	case string(existing) == content:
		return nil
	case !strings.HasPrefix(string(existing), limitHeader):
		return fmt.Errorf("%s is a config file probe-hosts does not write; set [concurrency.project] total = %d there, or remove it, so that --probe-concurrency applies", path, n)
	}
	_, err = fileops.Replace(projectDir, "config.toml", strings.NewReader(content))
	return err
}
