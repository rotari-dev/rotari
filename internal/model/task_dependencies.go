package model

import (
	"fmt"
	"slices"
	"strings"
)

// Task dependencies (--depends-on-task NAME) make each array task or matrix
// member wait only for its counterparts in NAME, instead of for all of NAME.
// The rules live here, and QueueToJobs turns them into each job's
// DependsOn / DependsOnFinished names, so the engine, reruns, and removals
// treat a counterpart as any other prerequisite:
//
//  1. array -> array: the same task IDs; task i waits for task i.
//  2. matrix -> matrix: at least one shared matrix key; a member waits for
//     every member of NAME with its values on the shared keys.
//  3. matrix of arrays -> matrix of arrays: both.
//  4. anything else is an error.

// TaskDependencyPrefix marks a task dependency where dependencies are
// printed as declared: "task:gss", "finished:task:gss".
const TaskDependencyPrefix = "task:"

// taskPrerequisites are the counterpart job names of one job.
type taskPrerequisites struct {
	succeed []string
	finish  []string
}

// AllTaskDependencies returns the names in DependsOnTask followed by those
// in DependsOnTaskFinished.
func (command QueuedCommand) AllTaskDependencies() []string {
	return concatNames(command.DependsOnTask, command.DependsOnTaskFinished)
}

// ValidateTaskDependencies checks every task dependency of commands against
// the matching rules. With allowUnknown, a name no command has yet is
// accepted, as add accepts dependencies on jobs added later; the run checks
// it again when it starts.
func ValidateTaskDependencies(commands []QueuedCommand, allowUnknown bool) error {
	_, err := resolveTaskDependencies(commands, allowUnknown)
	return err
}

// resolveTaskDependencies maps the ID of each job that has task
// dependencies to the names of its counterparts.
func resolveTaskDependencies(commands []QueuedCommand, allowUnknown bool) (map[string]taskPrerequisites, error) {
	resolved := make(map[string]taskPrerequisites)
	index := newTaskTargetIndex(commands)
	for _, command := range commands {
		for _, name := range command.DependsOnTask {
			if err := index.resolve(command, name, false, allowUnknown, resolved); err != nil {
				return nil, err
			}
		}
		for _, name := range command.DependsOnTaskFinished {
			if err := index.resolve(command, name, true, allowUnknown, resolved); err != nil {
				return nil, err
			}
		}
	}
	return resolved, nil
}

// taskTargetIndex finds what a dependency name refers to.
type taskTargetIndex struct {
	arrays   map[string]QueuedCommand
	matrices map[string][]QueuedCommand
	plain    map[string]bool
	stages   map[string]bool
}

func newTaskTargetIndex(commands []QueuedCommand) taskTargetIndex {
	index := taskTargetIndex{arrays: map[string]QueuedCommand{}, matrices: map[string][]QueuedCommand{}, plain: map[string]bool{}, stages: map[string]bool{}}
	for _, command := range commands {
		if command.Stage != "" {
			index.stages[command.Stage] = true
		}
		if command.Matrix != nil && command.Matrix.BaseName != "" {
			index.matrices[command.Matrix.BaseName] = append(index.matrices[command.Matrix.BaseName], command)
			continue
		}
		if command.Name == "" {
			continue
		}
		if command.Array != nil {
			index.arrays[command.Name] = command
		} else {
			index.plain[command.Name] = true
		}
	}
	return index
}

func (index taskTargetIndex) resolve(command QueuedCommand, name string, finished, allowUnknown bool, resolved map[string]taskPrerequisites) error {
	label := commandLabel(command)
	if command.Matrix != nil && command.Matrix.BaseName != "" {
		label = command.Matrix.BaseName
	}
	option, whole := "--depends-on-task", "--depends-on"
	if finished {
		option, whole = "--depends-on-task-finished", "--depends-on-finished"
	}
	fail := func(format string, args ...any) error {
		return fmt.Errorf("job %q: %s %s: %s; use %s %s to wait for all of it", label, option, name, fmt.Sprintf(format, args...), whole, name)
	}
	if name == command.Name || (command.Matrix != nil && name == command.Matrix.BaseName) {
		return fmt.Errorf("job %q depends on its own tasks", label)
	}
	members, isMatrix := index.matrices[name]
	array, isArray := index.arrays[name]
	switch {
	case isMatrix:
	case isArray:
		members = []QueuedCommand{array}
	case index.plain[name]:
		return fail("%q is a single job, not an array or a matrix", name)
	case index.stages[name]:
		return fail("%q is a stage, not an array or a matrix", name)
	case allowUnknown:
		return nil
	default:
		return fmt.Errorf("job %q depends on unknown job %q", label, name)
	}
	dependentMatrix := command.Matrix != nil
	if dependentMatrix != isMatrix {
		if dependentMatrix {
			return fail("job %q is a matrix and %q is not", label, name)
		}
		return fail("%q is a matrix and job %q is not", name, label)
	}
	if !isMatrix && command.Array == nil {
		return fail("job %q is not an array", label)
	}
	if (command.Array == nil) != (members[0].Array == nil) {
		return fail("only one of job %q and %q has array tasks", label, name)
	}
	counterparts := members
	if isMatrix {
		shared := sharedMatrixKeys(command.Matrix, members[0].Matrix)
		if len(shared) == 0 {
			return fail("job %q and %q share no matrix key", label, name)
		}
		counterparts = nil
		for _, member := range members {
			if sameMatrixValues(command.Matrix.Values, member.Matrix.Values, shared) {
				counterparts = append(counterparts, member)
			}
		}
		if len(counterparts) == 0 {
			return fail("member %q has no member of %q with the same %s", commandLabel(command), name, strings.Join(shared, ", "))
		}
	}
	tasks := ArrayTaskIDs(command.Array)
	for _, counterpart := range counterparts {
		if command.Array != nil && !slices.Equal(tasks, ArrayTaskIDs(counterpart.Array)) {
			return fail("job %q and %q have different array task IDs", commandLabel(command), commandLabel(counterpart))
		}
	}
	add := func(jobID string, names []string) {
		prerequisites := resolved[jobID]
		if finished {
			prerequisites.finish = append(prerequisites.finish, names...)
		} else {
			prerequisites.succeed = append(prerequisites.succeed, names...)
		}
		resolved[jobID] = prerequisites
	}
	if command.Array == nil {
		names := make([]string, 0, len(counterparts))
		for _, counterpart := range counterparts {
			names = append(names, counterpart.Name)
		}
		add(command.ID, names)
		return nil
	}
	for _, task := range tasks {
		names := make([]string, 0, len(counterparts))
		for _, counterpart := range counterparts {
			names = append(names, fmt.Sprintf("%s[%d]", counterpart.Name, task))
		}
		add(fmt.Sprintf("%s-%d", command.ID, task), names)
	}
	return nil
}

// sharedMatrixKeys lists the keys both matrices have, in left's order.
func sharedMatrixKeys(left, right *MatrixSpec) []string {
	shared := make([]string, 0, len(left.Dimensions))
	for _, dimension := range left.Dimensions {
		for _, other := range right.Dimensions {
			if dimension.Name == other.Name {
				shared = append(shared, dimension.Name)
				break
			}
		}
	}
	return shared
}

// sameMatrixValues reports whether left and right have the same value for
// each of keys.
func sameMatrixValues(left, right []MatrixValue, keys []string) bool {
	value := func(values []MatrixValue, key string) (string, bool) {
		for _, candidate := range values {
			if candidate.Name == key {
				return candidate.Value, true
			}
		}
		return "", false
	}
	for _, key := range keys {
		leftValue, leftOK := value(left, key)
		rightValue, rightOK := value(right, key)
		if !leftOK || !rightOK || leftValue != rightValue {
			return false
		}
	}
	return true
}

// unmatchedTaskDependency is the dependency name QueueToJobs gives a job
// whose task dependency does not match: no job has it, so the run's
// dependency validation refuses it instead of the job running unordered.
func unmatchedTaskDependency(name string) string {
	return "(unmatched --depends-on-task " + name + ")"
}

// applyTaskDependencies adds each job's counterparts to its DependsOn and
// DependsOnFinished. When the rules do not hold, every job with a task
// dependency gets a name no job has, so nothing runs without its
// prerequisites; ValidateQueueDependencies reports the reason.
func applyTaskDependencies(commands []QueuedCommand, jobs []JobSpec) {
	resolved, err := resolveTaskDependencies(commands, false)
	if err != nil {
		resolved = nil
	}
	taskCommands := make(map[string]QueuedCommand)
	for _, command := range commands {
		if len(command.AllTaskDependencies()) > 0 {
			taskCommands[command.ID] = command
		}
	}
	if len(taskCommands) == 0 {
		return
	}
	for index := range jobs {
		job := &jobs[index]
		commandID := job.ID
		if job.ArrayGroup != "" {
			commandID = job.ArrayGroup
		}
		command, ok := taskCommands[commandID]
		if !ok {
			continue
		}
		if resolved == nil {
			dependsOn := append([]string(nil), job.DependsOn...)
			for _, name := range command.AllTaskDependencies() {
				dependsOn = append(dependsOn, unmatchedTaskDependency(name))
			}
			job.DependsOn = dependsOn
			continue
		}
		prerequisites := resolved[job.ID]
		if len(prerequisites.succeed) > 0 {
			job.DependsOn = append(append([]string(nil), job.DependsOn...), prerequisites.succeed...)
		}
		if len(prerequisites.finish) > 0 {
			job.DependsOnFinished = append(append([]string(nil), job.DependsOnFinished...), prerequisites.finish...)
		}
	}
}

// TaskDependencyCounterparts returns, for each job of the command with ID
// commandID, the names of the counterparts its task dependency on name
// resolves to among commands.
func TaskDependencyCounterparts(commands []QueuedCommand, commandID, name string) (map[string][]string, error) {
	index := newTaskTargetIndex(commands)
	for _, command := range commands {
		if command.ID != commandID {
			continue
		}
		resolved := make(map[string]taskPrerequisites)
		if err := index.resolve(command, name, false, false, resolved); err != nil {
			return nil, err
		}
		counterparts := make(map[string][]string, len(resolved))
		for jobID, prerequisites := range resolved {
			counterparts[jobID] = prerequisites.succeed
		}
		return counterparts, nil
	}
	return nil, fmt.Errorf("no job %q", commandID)
}
