package probehosts

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
)

// target is what one executor takes from a round and how it pins a probe
// job to its host.
type target struct {
	// group names the flag that lists hosts by the scheduler's grouping
	// ("partition" or "queue"), "" for an executor with none.
	group string
	// hosts reports that the executor takes --hosts, and listed that the
	// scheduler reports the hosts' states, so unusable hosts are skipped.
	hosts, listed bool
	// pendingLimit reports that a job may wait in the scheduler's queue, so
	// the round's pending limit applies.
	pendingLimit bool
	// allocates reports that a job is given the GPUs it asks for, so the
	// probe checks those (--allocated-gpus) rather than all the host has.
	allocates bool
	// options is the name of the executor options in messages.
	options string
	// owned are executor options a probe job sets itself: where it runs and
	// how long it may wait and run; ownedText are resources it sets, refused
	// in any word of an option, such as walltime= in PBS's -l.
	owned, ownedText []string
	// assignments reports that options are KEY=VALUE rather than flags.
	assignments bool
	// addsPendingLimit reports that rotari enforces the pending limit
	// (add --pending-limit), for a scheduler with no option that does.
	addsPendingLimit bool
	// defaults are the small request, each kept unless the request's
	// executor options set the same option.
	defaults [][]string
	// pin is a host's job options before the defaults and the request's
	// options; group is the partition or queue it is submitted to.
	pin func(request Request, host, group string) []string
	// gpus is the request for count GPUs, nil when the executor has none;
	// given are the option names that already ask for GPUs.
	gpus  func(count int) []string
	given []string
}

// Executors are the executors probe-hosts submits with, in the order help
// lists them.
var Executors = []string{"local", "ssh", "slurm", "pbs", "lsf", "sge", "condor"}

var targets = map[string]target{
	"slurm": {
		group: "partition", hosts: true, listed: true, pendingLimit: true, allocates: true, options: "Slurm option",
		owned: []string{"--nodelist", "-w", "--exclude", "-x", "--partition", "-p", "--deadline", "--begin", "--time", "-t", "--array", "-a", "--nodes", "-N"},
		defaults: [][]string{
			{"--ntasks=1", "--ntasks", "-n"},
			{"--cpus-per-task=1", "--cpus-per-task", "-c"},
			{"--mem=1G", "--mem", "--mem-per-cpu", "--mem-per-gpu"},
		},
		// Slurm removes a job that cannot end before its deadline: the
		// pending limit plus the time limit from submission.
		pin: func(request Request, host, partition string) []string {
			options := []string{"--nodelist=" + host, "--nodes=1", "--time=" + strconv.Itoa(int(TimeLimit.Minutes()))}
			options = append(options, "--deadline=now+"+strconv.Itoa(int((request.PendingLimit+TimeLimit).Seconds())))
			if partition != "" {
				options = append(options, "--partition="+partition)
			}
			return options
		},
		gpus:  func(count int) []string { return []string{"--gres=gpu:" + strconv.Itoa(count)} },
		given: []string{"--gres", "--gpus", "-G"},
	},
	// PBS takes the host and the small request in one select, and the GPUs
	// there too.
	"pbs": {
		group: "queue", hosts: true, listed: true, pendingLimit: true, addsPendingLimit: true, allocates: true, options: "PBS option",
		owned: []string{"-q"}, ownedText: []string{"select=", "host=", "walltime="},
		pin: func(request Request, host, queue string) []string {
			selection := "select=1:host=" + host + ":ncpus=1:mem=1gb"
			if count := request.Checks.gpus(); count > 0 {
				selection += ":ngpus=" + strconv.Itoa(count)
			}
			options := []string{"-l", selection, "-l", "walltime=00:" + twoDigits(int(TimeLimit.Minutes())) + ":00"}
			if queue != "" {
				options = append(options, "-q", queue)
			}
			return options
		},
	},
	"lsf": {
		group: "queue", hosts: true, listed: true, pendingLimit: true, addsPendingLimit: true, allocates: true, options: "LSF option",
		owned: []string{"-m", "-q", "-W", "-n"},
		pin: func(_ Request, host, queue string) []string {
			options := []string{"-m", host, "-n", "1", "-W", strconv.Itoa(int(TimeLimit.Minutes()))}
			if queue != "" {
				options = append(options, "-q", queue)
			}
			return options
		},
		gpus:  func(count int) []string { return []string{"-gpu", "num=" + strconv.Itoa(count)} },
		given: []string{"-gpu"},
	},
	// Grid Engine pins a queue's job to its instance on the host, and
	// another to the host; GPUs are a site's own resource, so a probe job
	// asks for none unless --executor-option does.
	"sge": {
		group: "queue", hosts: true, listed: true, pendingLimit: true, addsPendingLimit: true, options: "Grid Engine option",
		owned: []string{"-q"}, ownedText: []string{"hostname=", "h_rt="},
		pin: func(_ Request, host, queue string) []string {
			options := []string{"-l", "h_rt=0:" + strconv.Itoa(int(TimeLimit.Minutes())) + ":0"}
			if queue != "" {
				return append(options, "-q", queue+"@"+host)
			}
			return append(options, "-l", "hostname="+host)
		},
	},
	// HTCondor has no queue that lists hosts. It holds a job that runs longer
	// than allowed_execute_duration, which then fails.
	"condor": {
		hosts: true, listed: true, pendingLimit: true, addsPendingLimit: true, allocates: true, assignments: true, options: "HTCondor submit command",
		owned: []string{"allowed_execute_duration", "allowed_job_duration", "hold"},
		defaults: [][]string{
			{"request_cpus=1", "request_cpus"},
			{"request_memory=1GB", "request_memory"},
		},
		pin: func(_ Request, host, _ string) []string {
			return []string{`requirements='Machine == "` + host + `"'`, "allowed_execute_duration=" + strconv.Itoa(int(TimeLimit.Seconds()))}
		},
		gpus:  func(count int) []string { return []string{"request_gpus=" + strconv.Itoa(count)} },
		given: []string{"request_gpus"},
	},
	// ssh runs each job on its host, the executor's first option; nothing
	// reports the hosts' states, so an unreachable host fails its probe.
	"ssh": {
		hosts: true, options: "ssh option",
		pin: func(_ Request, host, _ string) []string { return []string{host} },
	},
	// local runs the one job on the host rotari runs on.
	"local": {},
}

// targetOf is executor's target, or an error naming the executors.
func targetOf(executor string) (target, error) {
	if spec, ok := targets[executor]; ok {
		return spec, nil
	}
	return target{}, fmt.Errorf("invalid executor %q: want %s", executor, strings.Join(Executors, ", "))
}

// jobOptions are a host's probe job options: pinned to the host, the small
// request unless the request's options say otherwise, the GPUs the checks
// need, and the request's options.
func (spec target) jobOptions(request Request, host, group string) []string {
	var options []string
	if spec.pin != nil {
		options = spec.pin(request, host, group)
	}
	given := map[string]bool{}
	for _, option := range request.ExecutorOptions {
		if spec.assignments {
			for _, name := range assignmentNames(option) {
				given[name] = true
			}
			continue
		}
		given[optionName(option)] = true
	}
	for _, defaults := range spec.defaults {
		if !slices.ContainsFunc(defaults[1:], func(name string) bool { return given[name] }) {
			options = append(options, defaults[0])
		}
	}
	if count := request.Checks.gpus(); count > 0 && spec.gpus != nil && !slices.ContainsFunc(spec.given, func(name string) bool { return given[name] }) {
		options = append(options, spec.gpus(count)...)
	}
	return append(options, request.ExecutorOptions...)
}

// assignmentNames are the lowercase names an option of KEY=VALUE words sets.
func assignmentNames(option string) []string {
	words, _ := executor.ExpandShellOptions([]string{option})
	names := make([]string, 0, len(words))
	for _, word := range words {
		name, _, _ := strings.Cut(word, "=")
		names = append(names, strings.ToLower(name))
	}
	return names
}

// need says which hosts to give the executor, for messages.
func (spec target) need() string {
	switch {
	case spec.group != "":
		return "give --hosts HOST,... or --" + spec.group + " " + strings.ToUpper(spec.group)
	case spec.hosts:
		return "give --hosts HOST,..."
	}
	return "it probes the host rotari runs on"
}

// example is an executor option, for messages.
func (spec target) example() string {
	switch spec.options {
	case "ssh option":
		return "-oConnectTimeout=10"
	case "PBS option":
		return "-A NAME"
	case "LSF option":
		return "-P NAME"
	case "Grid Engine option":
		return "-l gpu=1"
	case "HTCondor submit command":
		return "request_memory=4GB"
	}
	return "--account=NAME"
}

// TakesPendingLimit reports whether executor's jobs wait in a scheduler's
// queue, so a round's pending limit applies to them.
func TakesPendingLimit(executor string) bool {
	return targets[executor].pendingLimit
}

// twoDigits is n with a leading zero below 10.
func twoDigits(n int) string {
	return fmt.Sprintf("%02d", n)
}
