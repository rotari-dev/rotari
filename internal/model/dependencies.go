package model

import (
	"fmt"
	"strings"
)

// ValidateQueueDependencies checks queue-level names before validating the
// expanded job dependency graph used by the runner.
func ValidateQueueDependencies(commands []QueuedCommand) error {
	if err := ValidateMatrixGroups(commands); err != nil {
		return err
	}
	if err := ValidateStageNames(commands); err != nil {
		return err
	}
	if err := ValidateTaskDependencies(commands, false); err != nil {
		return err
	}
	return ValidateDependencies(QueueToJobs(commands))
}

func ValidateStageNames(commands []QueuedCommand) error {
	stages, matrixGroups := queueNamespaces(commands)
	for _, command := range commands {
		if err := validateCommandNamespace(command, stages, matrixGroups); err != nil {
			return err
		}
	}
	return validateIDReferences(commands)
}

// validateIDReferences keeps job IDs, which a dependency may name, apart
// from names: a job, stage, or matrix name may not be the ID of another job
// or of an array task, so each dependency has one reading. (A job named as
// its own ID is read the same either way.) A dependency may name an array
// but not one of its tasks; --depends-on-task is for waiting on matching
// tasks.
func validateIDReferences(commands []QueuedCommand) error {
	ids := make(map[string]bool, len(commands))
	arrays := make(map[string]QueuedCommand)
	for _, command := range commands {
		ids[command.ID] = true
		if command.Array != nil {
			arrays[command.ID] = command
		}
	}
	// arrayOfTask returns the array one of whose tasks has the ID value.
	arrayOfTask := func(value string) (QueuedCommand, bool) {
		separator := strings.LastIndex(value, "-")
		if separator < 0 {
			return QueuedCommand{}, false
		}
		array, ok := arrays[value[:separator]]
		if !ok {
			return QueuedCommand{}, false
		}
		_, ok = arrayTaskOf(array, value)
		return array, ok
	}
	otherJobID := func(value string, command QueuedCommand) bool {
		_, isTask := arrayOfTask(value)
		return (ids[value] && value != command.ID) || isTask
	}
	for _, command := range commands {
		for _, name := range []struct{ kind, value string }{{"job", command.Name}, {"stage", command.Stage}} {
			if name.value != "" && otherJobID(name.value, command) {
				return fmt.Errorf("%s name %q is also the ID of another job in the queue; choose another name", name.kind, name.value)
			}
		}
		if command.Matrix != nil && command.Matrix.BaseName != "" && otherJobID(command.Matrix.BaseName, command) {
			return fmt.Errorf("matrix name %q is also the ID of another job in the queue; choose another name", command.Matrix.BaseName)
		}
		for _, dependency := range command.AllDependencies() {
			if array, isTask := arrayOfTask(dependency); isTask {
				return fmt.Errorf("job %q depends on %q, a task of array %q: depend on the whole array, or use --depends-on-task", commandLabel(command), dependency, commandLabel(array))
			}
		}
	}
	return nil
}

func queueNamespaces(commands []QueuedCommand) (map[string]bool, map[string]bool) {
	stages := make(map[string]bool)
	matrixGroups := make(map[string]bool)
	for _, command := range commands {
		if command.Stage != "" {
			stages[command.Stage] = true
		}
		if command.Matrix != nil && command.Matrix.BaseName != "" {
			matrixGroups[command.Matrix.BaseName] = true
		}
	}
	return stages, matrixGroups
}

func validateCommandNamespace(command QueuedCommand, stages, matrixGroups map[string]bool) error {
	if command.Name != "" && stages[command.Name] {
		return fmt.Errorf("job name conflicts with stage name: %s", command.Name)
	}
	if command.Name != "" && matrixGroups[command.Name] && (command.Matrix == nil || command.Name != command.Matrix.BaseName) {
		return fmt.Errorf("job name conflicts with matrix name: %s", command.Name)
	}
	if command.Stage != "" && matrixGroups[command.Stage] {
		return fmt.Errorf("stage name conflicts with matrix name: %s", command.Stage)
	}
	for _, name := range command.DependsOnFinished {
		if containsString(command.DependsOn, name) {
			return fmt.Errorf("job %q lists %q in both depends_on and depends_on_finished", commandLabel(command), name)
		}
	}
	for _, name := range command.DependsOnTaskFinished {
		if containsString(command.DependsOnTask, name) {
			return fmt.Errorf("job %q lists %q in both depends_on_task and depends_on_task_finished", commandLabel(command), name)
		}
	}
	for _, name := range command.AllTaskDependencies() {
		if containsString(command.AllDependencies(), name) {
			return fmt.Errorf("job %q lists %q both as a task dependency and as a whole-job dependency", commandLabel(command), name)
		}
	}
	return nil
}

func commandLabel(command QueuedCommand) string {
	if command.Name != "" {
		return command.Name
	}
	return command.ID
}

func ValidateMatrixGroups(commands []QueuedCommand) error {
	groups := make(map[string][]QueuedCommand)
	baseNames := make(map[string]string)
	for _, command := range commands {
		if command.Matrix == nil {
			continue
		}
		if command.Matrix.GroupID == "" || len(command.Matrix.Dimensions) == 0 {
			return fmt.Errorf("job %q has invalid matrix provenance", command.ID)
		}
		if command.Matrix.BaseName != "" {
			if otherGroup, exists := baseNames[command.Matrix.BaseName]; exists && otherGroup != command.Matrix.GroupID {
				return fmt.Errorf("duplicate matrix name: %s", command.Matrix.BaseName)
			}
			baseNames[command.Matrix.BaseName] = command.Matrix.GroupID
		}
		groups[command.Matrix.GroupID] = append(groups[command.Matrix.GroupID], command)
	}
	for groupID, members := range groups {
		if err := validateMatrixGroup(groupID, members); err != nil {
			return err
		}
	}
	return nil
}

func validateMatrixGroup(groupID string, members []QueuedCommand) error {
	first := members[0].Matrix
	expected, normalizedExclusions, err := ExpandMatrixWithExclusions(first.Dimensions, first.Exclusions)
	if err != nil {
		return fmt.Errorf("matrix group %q has invalid exclusions: %w", groupID, err)
	}
	if !equalMatrixExclusions(first.Exclusions, normalizedExclusions) {
		return fmt.Errorf("matrix group %q has non-normalized exclusions", groupID)
	}
	if len(members) != len(expected) {
		return fmt.Errorf("matrix group %q is incomplete: got %d combinations, want %d", groupID, len(members), len(expected))
	}
	seen := make(map[string]bool, len(members))
	for _, member := range members {
		if err := validateMatrixMember(groupID, member, members[0]); err != nil {
			return err
		}
		key := matrixValuesKey(member.Matrix.Values)
		if seen[key] {
			return fmt.Errorf("matrix group %q has duplicate combination", groupID)
		}
		seen[key] = true
	}
	for _, combination := range expected {
		if !seen[matrixValuesKey(combination)] {
			return fmt.Errorf("matrix group %q is missing a combination", groupID)
		}
	}
	return nil
}

func validateMatrixMember(groupID string, member, base QueuedCommand) error {
	matrix := member.Matrix
	first := base.Matrix
	if !equalMatrixDimensions(matrix.Dimensions, first.Dimensions) || !equalMatrixExclusions(matrix.Exclusions, first.Exclusions) || matrix.BaseName != first.BaseName || !equalStrings(matrix.BaseEnvironment, first.BaseEnvironment) || !equalMatrixCommandBase(member, base) {
		return fmt.Errorf("matrix group %q has inconsistent provenance", groupID)
	}
	if member.Name != MatrixJobName(matrix.BaseName, matrix.Values) || !equalStrings(member.Environment, MatrixEnvironment(matrix.BaseEnvironment, matrix.Values)) {
		return fmt.Errorf("matrix group %q has an inconsistent expanded job %q", groupID, member.ID)
	}
	return nil
}

func equalMatrixExclusions(left, right []MatrixExclusion) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !equalMatrixValues(left[index].Values, right[index].Values) {
			return false
		}
	}
	return true
}

func equalMatrixValues(left, right []MatrixValue) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// equalMatrixCommandBase reports whether two matrix members share what the
// group defines. Tags and GPU counts may differ between members.
func equalMatrixCommandBase(left, right QueuedCommand) bool {
	return equalStrings(left.Command, right.Command) && left.WorkingDirectory == right.WorkingDirectory &&
		left.Executor == right.Executor && equalStrings(left.ExecutorOptions, right.ExecutorOptions) &&
		equalStrings(left.Output, right.Output) && equalStrings(left.Error, right.Error) && equalStrings(left.Artifacts, right.Artifacts) &&
		equalStrings(left.ExpectWritten, right.ExpectWritten) && equalStrings(left.RequireWritten, right.RequireWritten) &&
		equalStrings(left.RequireReadable, right.RequireReadable) &&
		EqualGPUs(left.RequireGPUs, right.RequireGPUs) && equalStrings(left.RequireFree, right.RequireFree) &&
		left.LogMode == right.LogMode && left.OpenMode == right.OpenMode &&
		left.Stage == right.Stage && equalStrings(left.DependsOn, right.DependsOn) &&
		equalStrings(left.DependsOnFinished, right.DependsOnFinished) &&
		equalStrings(left.DependsOnTask, right.DependsOnTask) && equalStrings(left.DependsOnTaskFinished, right.DependsOnTaskFinished) && left.Timeout == right.Timeout && left.PendingLimit == right.PendingLimit && equalRetry(left.Retry, right.Retry) &&
		left.RetryDelay == right.RetryDelay && left.RetryBackoff == right.RetryBackoff && left.RetryMaxDelay == right.RetryMaxDelay &&
		equalStrings(left.RetryOn, right.RetryOn) && equalStrings(left.NoRetryOn, right.NoRetryOn) && equalArraySpec(left.Array, right.Array) && left.ArrayConcurrency == right.ArrayConcurrency
}

func equalArraySpec(left, right *ArraySpec) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.First == right.First && left.Last == right.Last && equalInts(left.Tasks, right.Tasks)
}

func equalInts(left, right []int) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// ClearMatrixGroup drops matrix provenance from every member of a group. If no
// other group retains the same base name, dependencies on that name are
// rewritten to the remaining members' own names.
func ClearMatrixGroup(commands []QueuedCommand, groupID string) {
	if groupID == "" {
		return
	}
	baseName, memberNames := clearMatrixGroupProvenance(commands, groupID)
	if baseName == "" || hasMatrixGroup(commands, baseName) {
		return
	}
	replaceDependency(commands, baseName, memberNames)
}

func clearMatrixGroupProvenance(commands []QueuedCommand, groupID string) (string, []string) {
	baseName := ""
	var memberNames []string
	for index := range commands {
		if commands[index].Matrix != nil && commands[index].Matrix.GroupID == groupID {
			baseName = commands[index].Matrix.BaseName
			if commands[index].Name != "" {
				memberNames = append(memberNames, commands[index].Name)
			}
			commands[index].Matrix = nil
		}
	}
	return baseName, memberNames
}

func hasMatrixGroup(commands []QueuedCommand, baseName string) bool {
	for _, command := range commands {
		if command.Matrix != nil && command.Matrix.BaseName == baseName {
			return true
		}
	}
	return false
}

func replaceDependency(commands []QueuedCommand, target string, replacements []string) {
	for index := range commands {
		commands[index].DependsOn = replaceName(commands[index].DependsOn, target, replacements)
		commands[index].DependsOnFinished = replaceName(commands[index].DependsOnFinished, target, replacements)
	}
}

func replaceName(names []string, target string, replacements []string) []string {
	if !containsString(names, target) {
		return names
	}
	rewritten := make([]string, 0, len(names)+len(replacements))
	for _, name := range names {
		if name != target {
			rewritten = appendUnique(rewritten, name)
			continue
		}
		for _, replacement := range replacements {
			rewritten = appendUnique(rewritten, replacement)
		}
	}
	return rewritten
}

func appendUnique(values []string, value string) []string {
	if containsString(values, value) {
		return values
	}
	return append(values, value)
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// ClearInconsistentMatrixGroups drops provenance from each listed group whose
// members no longer match it, for example after an edit changed only some of
// them. A group edited the same way throughout keeps its provenance.
func ClearInconsistentMatrixGroups(commands []QueuedCommand, groupIDs []string) {
	for _, groupID := range groupIDs {
		var members []QueuedCommand
		for _, command := range commands {
			if command.Matrix != nil && command.Matrix.GroupID == groupID {
				members = append(members, command)
			}
		}
		if len(members) > 0 && validateMatrixGroup(groupID, members) != nil {
			ClearMatrixGroup(commands, groupID)
		}
	}
}

func ClearIncompleteMatrixGroups(commands []QueuedCommand) {
	groups := make(map[string][]QueuedCommand)
	for _, command := range commands {
		if command.Matrix == nil || command.Matrix.GroupID == "" {
			continue
		}
		groups[command.Matrix.GroupID] = append(groups[command.Matrix.GroupID], command)
	}
	for groupID, members := range groups {
		if validateMatrixGroup(groupID, members) != nil {
			ClearMatrixGroup(commands, groupID)
		}
	}
}

func matrixValuesKey(values []MatrixValue) string {
	var builder strings.Builder
	for _, value := range values {
		builder.WriteString(value.Name)
		builder.WriteByte('=')
		builder.WriteString(value.Value)
		builder.WriteByte(0)
	}
	return builder.String()
}

func equalMatrixDimensions(left, right []MatrixDimension) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].Name != right[index].Name || !equalStrings(left[index].Values, right[index].Values) {
			return false
		}
	}
	return true
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func ValidateDependencies(jobs []JobSpec) error {
	names := make(map[string]bool, len(jobs))
	for _, job := range jobs {
		if job.Name == "" {
			continue
		}
		if names[job.Name] {
			return fmt.Errorf("duplicate job name: %s", job.Name)
		}
		names[job.Name] = true
	}
	index := newDependencyIndex(jobs)
	byID := make(map[string]JobSpec, len(jobs))
	prerequisites := make(map[string][]string, len(jobs))
	for _, job := range jobs {
		byID[job.ID] = job
		ids, unknown := index.resolve(job.AllDependencies())
		if len(unknown) > 0 {
			return fmt.Errorf("job %q depends on unknown job %q", job.Label(), unknown[0])
		}
		for _, id := range ids {
			if id == job.ID {
				return fmt.Errorf("job %q depends on itself", job.Label())
			}
		}
		prerequisites[job.ID] = ids
	}
	visiting := make(map[string]bool)
	visited := make(map[string]bool)
	var visit func(string) error
	visit = func(id string) error {
		if visiting[id] {
			return fmt.Errorf("dependency cycle detected at job %q", byID[id].Label())
		}
		if visited[id] {
			return nil
		}
		visiting[id] = true
		for _, prerequisite := range prerequisites[id] {
			if err := visit(prerequisite); err != nil {
				return err
			}
		}
		delete(visiting, id)
		visited[id] = true
		return nil
	}
	for _, job := range jobs {
		if err := visit(job.ID); err != nil {
			return err
		}
	}
	return nil
}

func equalRetry(left, right *int) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
