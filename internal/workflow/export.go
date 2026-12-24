package workflow

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/rotari-dev/rotari/internal/model"
	"gopkg.in/yaml.v3"
)

func EquivalentCommand(left, right model.QueuedCommand) bool {
	return reflect.DeepEqual(left.Command, right.Command) &&
		left.WorkingDirectory == right.WorkingDirectory &&
		left.Executor == right.Executor &&
		reflect.DeepEqual(left.ExecutorOptions, right.ExecutorOptions) &&
		reflect.DeepEqual(left.Output, right.Output) && reflect.DeepEqual(left.Error, right.Error) &&
		reflect.DeepEqual(left.Artifacts, right.Artifacts) &&
		reflect.DeepEqual(left.ExpectWritten, right.ExpectWritten) &&
		reflect.DeepEqual(left.RequireWritten, right.RequireWritten) &&
		reflect.DeepEqual(left.RequireReadable, right.RequireReadable) &&
		model.EqualGPUs(left.RequireGPUs, right.RequireGPUs) && reflect.DeepEqual(left.RequireFree, right.RequireFree) &&
		left.LogMode == right.LogMode && left.OpenMode == right.OpenMode &&
		reflect.DeepEqual(left.Environment, right.Environment) &&
		left.Name == right.Name && left.Stage == right.Stage && maps.Equal(left.Tags, right.Tags) && model.EqualGPUs(left.GPUs, right.GPUs) &&
		model.EqualCPUs(left.CPUs, right.CPUs) &&
		reflect.DeepEqual(left.DependsOn, right.DependsOn) &&
		sameNames(left.DependsOnFinished, right.DependsOnFinished) &&
		sameNames(left.DependsOnTask, right.DependsOnTask) && sameNames(left.DependsOnTaskFinished, right.DependsOnTaskFinished) && left.Timeout == right.Timeout && left.PendingLimit == right.PendingLimit && reflect.DeepEqual(left.Retry, right.Retry) &&
		left.RetryDelay == right.RetryDelay && left.RetryBackoff == right.RetryBackoff && left.RetryMaxDelay == right.RetryMaxDelay &&
		sameNames(left.RetryOn, right.RetryOn) && sameNames(left.NoRetryOn, right.NoRetryOn) &&
		reflect.DeepEqual(left.Array, right.Array) && left.ArrayConcurrency == right.ArrayConcurrency && equivalentMatrix(left.Matrix, right.Matrix)
}

// sameNames compares name lists, treating nil and empty as equal.
func sameNames(left, right []string) bool {
	return len(left) == len(right) && (len(left) == 0 || reflect.DeepEqual(left, right))
}

func equivalentMatrix(left, right *model.MatrixSpec) bool {
	if left == nil || right == nil {
		return left == right
	}
	return reflect.DeepEqual(left.Dimensions, right.Dimensions) &&
		reflect.DeepEqual(left.Values, right.Values) && reflect.DeepEqual(left.Exclusions, right.Exclusions) && left.BaseName == right.BaseName &&
		reflect.DeepEqual(left.BaseEnvironment, right.BaseEnvironment)
}

func FromQueue(queue model.Queue) (Manifest, error) {
	return fromQueue(queue, nil)
}

func FromRun(queue model.Queue, summary model.RunSummary, source Source) (Manifest, error) {
	manifest, err := fromQueue(queue, model.ResultsByID(summary.Results))
	if err != nil {
		return Manifest{}, err
	}
	manifest.Source = &source
	return manifest, nil
}

func fromQueue(queue model.Queue, results map[string]model.JobResult) (Manifest, error) {
	if len(queue.Commands) == 0 {
		return Manifest{}, fmt.Errorf("queue has no jobs")
	}
	if err := model.ValidateMatrixGroups(queue.Commands); err != nil {
		return Manifest{}, err
	}
	commands, err := namedDependencies(queue.Commands)
	if err != nil {
		return Manifest{}, err
	}
	queue.Commands = commands
	manifest := Manifest{Version: Version}
	seenGroups := make(map[string]bool)
	for _, command := range queue.Commands {
		if command.Matrix == nil {
			job := exportJob(command, false)
			annotateCommand(&job, command, nil, results)
			manifest.Jobs = append(manifest.Jobs, job)
			continue
		}
		groupID := command.Matrix.GroupID
		if seenGroups[groupID] {
			continue
		}
		seenGroups[groupID] = true
		job := exportJob(command, true)
		for _, dimension := range command.Matrix.Dimensions {
			job.Matrix = append(job.Matrix, dimension.Name+"="+strings.Join(dimension.Values, ","))
		}
		job.MatrixExclude = matrixExclusionsToManifest(command.Matrix.Exclusions)
		job.MatrixGPUs = matrixGPUs(queue.Commands, groupID)
		if job.MatrixGPUs != nil {
			job.GPUs = nil
		}
		job.MatrixCPUs = matrixCPUs(queue.Commands, groupID)
		if job.MatrixCPUs != nil {
			job.CPUs = nil
		}
		for _, member := range queue.Commands {
			if member.Matrix == nil || member.Matrix.GroupID != groupID {
				continue
			}
			if !maps.Equal(member.Tags, job.Tags) {
				if job.MatrixTags == nil {
					job.MatrixTags = make(map[string]map[string]string)
				}
				tags := make(map[string]string, len(member.Tags))
				maps.Copy(tags, member.Tags)
				job.MatrixTags[matrixTagKey(member.Matrix.Values)] = tags
			}
			annotateCommand(&job, member, member.Matrix.Values, results)
		}
		manifest.Jobs = append(manifest.Jobs, job)
	}
	return manifest, nil
}

// matrixGPUs returns the GPU count of each member of a matrix group that
// has one, or nil when all members share one count or none: a manifest
// cannot write "no count" for a member, so a group whose members differ
// leaves out the base count and lists every count by member.
func matrixGPUs(commands []model.QueuedCommand, groupID string) map[string]int {
	var first *model.QueuedCommand
	differ := false
	for index := range commands {
		member := &commands[index]
		if member.Matrix == nil || member.Matrix.GroupID != groupID {
			continue
		}
		if first == nil {
			first = member
		} else if !model.EqualGPUs(first.GPUs, member.GPUs) {
			differ = true
		}
	}
	if !differ {
		return nil
	}
	counts := make(map[string]int)
	for _, member := range commands {
		if member.Matrix != nil && member.Matrix.GroupID == groupID && member.GPUs != nil {
			counts[matrixTagKey(member.Matrix.Values)] = *member.GPUs
		}
	}
	return counts
}

func matrixCPUs(commands []model.QueuedCommand, groupID string) map[string]int {
	var first *model.QueuedCommand
	differ := false
	for index := range commands {
		member := &commands[index]
		if member.Matrix == nil || member.Matrix.GroupID != groupID {
			continue
		}
		if first == nil {
			first = member
		} else if !model.EqualCPUs(first.CPUs, member.CPUs) {
			differ = true
		}
	}
	if !differ {
		return nil
	}
	counts := make(map[string]int)
	for _, member := range commands {
		if member.Matrix != nil && member.Matrix.GroupID == groupID && member.CPUs != nil {
			counts[matrixTagKey(member.Matrix.Values)] = *member.CPUs
		}
	}
	return counts
}

func matrixExclusionsToManifest(exclusions []model.MatrixExclusion) []map[string]string {
	if len(exclusions) == 0 {
		return nil
	}
	converted := make([]map[string]string, len(exclusions))
	for index, exclusion := range exclusions {
		converted[index] = make(map[string]string, len(exclusion.Values))
		for _, value := range exclusion.Values {
			converted[index][value.Name] = value.Value
		}
	}
	return converted
}

// namedDependencies returns commands with each dependency that names a job
// by its ID naming it by its name instead: an imported job gets a new ID.
// It refuses a dependency on a job without a name, which a manifest cannot
// refer to.
func namedDependencies(commands []model.QueuedCommand) ([]model.QueuedCommand, error) {
	byID := make(map[string]model.QueuedCommand, len(commands))
	for _, command := range commands {
		byID[command.ID] = command
	}
	rename := func(command model.QueuedCommand, references []string) ([]string, error) {
		if references == nil {
			return nil, nil
		}
		named := make([]string, len(references))
		for index, reference := range references {
			named[index] = reference
			target, isID := byID[reference]
			if !isID {
				continue
			}
			if target.Name == "" {
				return nil, fmt.Errorf("job %q depends on job %s, which has no name for the manifest to refer to; give it one with change --job-name", exportLabel(command), reference)
			}
			named[index] = target.Name
		}
		return named, nil
	}
	renamed := make([]model.QueuedCommand, len(commands))
	for index, command := range commands {
		var err error
		if command.DependsOn, err = rename(command, command.DependsOn); err != nil {
			return nil, err
		}
		if command.DependsOnFinished, err = rename(command, command.DependsOnFinished); err != nil {
			return nil, err
		}
		renamed[index] = command
	}
	return renamed, nil
}

func exportLabel(command model.QueuedCommand) string {
	if command.Name != "" {
		return command.Name
	}
	return command.ID
}

func exportJob(command model.QueuedCommand, matrixBase bool) Job {
	name := command.Name
	environment := command.Environment
	if matrixBase {
		name = command.Matrix.BaseName
		environment = command.Matrix.BaseEnvironment
	}
	return Job{
		Name: name, Command: append([]string(nil), command.Command...), Stage: command.Stage, Tags: model.CloneTags(command.Tags), GPUs: model.CloneGPUs(command.GPUs), CPUs: model.CloneCPUs(command.CPUs),
		DependsOn: append([]string(nil), command.DependsOn...), DependsOnFinished: append([]string(nil), command.DependsOnFinished...),
		DependsOnTask: append([]string(nil), command.DependsOnTask...), DependsOnTaskFinished: append([]string(nil), command.DependsOnTaskFinished...),
		Timeout: command.Timeout, PendingLimit: command.PendingLimit, Retry: cloneRetry(command.Retry),
		RetryDelay: command.RetryDelay, RetryBackoff: command.RetryBackoff, RetryMaxDelay: command.RetryMaxDelay,
		RetryOn: append([]string(nil), command.RetryOn...), NoRetryOn: append([]string(nil), command.NoRetryOn...),
		Executor:        command.Executor,
		ExecutorOptions: append([]string(nil), command.ExecutorOptions...),
		Output:          append([]string(nil), command.Output...), Error: append([]string(nil), command.Error...),
		Artifacts:     append([]string(nil), command.Artifacts...),
		ExpectWritten: append([]string(nil), command.ExpectWritten...), RequireWritten: append([]string(nil), command.RequireWritten...),
		LogMode: command.LogMode, OpenMode: command.OpenMode, WorkingDirectory: command.WorkingDirectory,
		Environment: append([]string(nil), environment...), Array: formatArray(command.Array),
		ArrayConcurrency: command.ArrayConcurrency,
		RequireReadable:  append([]string(nil), command.RequireReadable...),
		RequireGPUs:      model.CloneGPUs(command.RequireGPUs),
		RequireFree:      append([]string(nil), command.RequireFree...),
	}
}

func annotateCommand(job *Job, command model.QueuedCommand, values []model.MatrixValue, results map[string]model.JobResult) {
	if results == nil {
		return
	}
	if command.Array == nil && len(values) == 0 {
		result, ok := results[command.ID]
		job.Status = resultStatus(result, ok)
		if ok {
			job.AttemptID = result.AttemptID
		}
		return
	}
	// A matrix or array job has no status of its own; each non-success leaf
	// carries its status under instances.
	leafIDs := commandLeafIDs(command)
	for _, leafID := range leafIDs {
		annotateLeaf(job, command, values, leafID, results)
	}
}

func commandLeafIDs(command model.QueuedCommand) []string {
	if command.Array == nil {
		return []string{command.ID}
	}
	leafIDs := make([]string, 0, len(model.ArrayTaskIDs(command.Array)))
	for _, task := range model.ArrayTaskIDs(command.Array) {
		leafIDs = append(leafIDs, fmt.Sprintf("%s-%d", command.ID, task))
	}
	return leafIDs
}

func annotateLeaf(job *Job, command model.QueuedCommand, values []model.MatrixValue, leafID string, results map[string]model.JobResult) {
	result, ok := results[leafID]
	status := resultStatus(result, ok)
	if ok && job.AttemptID == "" {
		job.AttemptID = result.AttemptID
	}
	if status == "success" {
		return
	}
	instance := Instance{Matrix: matrixValuesMap(values), Status: status}
	if command.Array != nil {
		task, _ := strconv.Atoi(strings.TrimPrefix(leafID, command.ID+"-"))
		instance.Task = &task
	}
	if ok {
		instance.AttemptID = result.AttemptID
	}
	job.Instances = append(job.Instances, instance)
}

func resultStatus(result model.JobResult, ok bool) string {
	return model.ResultStatus(result, ok)
}

func matrixValuesMap(values []model.MatrixValue) map[string]string {
	if len(values) == 0 {
		return nil
	}
	result := make(map[string]string, len(values))
	for _, value := range values {
		result[value.Name] = value.Value
	}
	return result
}

func formatArray(array *model.ArraySpec) string {
	if array == nil {
		return ""
	}
	if len(array.Tasks) == 0 {
		if array.First == array.Last {
			return strconv.Itoa(array.First)
		}
		return fmt.Sprintf("%d-%d", array.First, array.Last)
	}
	values := make([]string, len(array.Tasks))
	for index, task := range array.Tasks {
		values[index] = strconv.Itoa(task)
	}
	return strings.Join(values, ",")
}

func Encode(manifest Manifest, format string) ([]byte, error) {
	switch strings.ToLower(format) {
	case "yaml", "yml":
		data, err := yaml.Marshal(manifest)
		if err != nil {
			return nil, err
		}
		var root yaml.Node
		if err := yaml.Unmarshal(data, &root); err != nil {
			return nil, err
		}
		formatYAMLEnvironmentMappings(&root)
		var buffer bytes.Buffer
		encoder := yaml.NewEncoder(&buffer)
		encoder.SetIndent(2)
		if err := encoder.Encode(&root); err != nil {
			return nil, err
		}
		if err := encoder.Close(); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	case "json":
		data, err := json.MarshalIndent(manifest, "", "  ")
		return append(data, '\n'), err
	case "toml":
		var buffer bytes.Buffer
		if err := toml.NewEncoder(&buffer).Encode(manifest); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	default:
		return nil, fmt.Errorf("unsupported manifest format %q", format)
	}
}

func formatYAMLEnvironmentMappings(root *yaml.Node) {
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 {
		return
	}
	jobs := yamlMappingValue(root.Content[0], "jobs")
	if jobs == nil || jobs.Kind != yaml.SequenceNode {
		return
	}
	for _, job := range jobs.Content {
		formatYAMLEnvironmentMappingInJob(job)
	}
}

func formatYAMLEnvironmentMappingInJob(job *yaml.Node) {
	if job.Kind != yaml.MappingNode {
		return
	}
	for index := 0; index+1 < len(job.Content); index += 2 {
		if job.Content[index].Value != "env" || job.Content[index+1].Kind != yaml.SequenceNode {
			continue
		}
		mapping, ok := yamlEnvironmentMapping(job.Content[index+1])
		if ok {
			job.Content[index+1] = mapping
		}
	}
}

func yamlEnvironmentMapping(entries *yaml.Node) (*yaml.Node, bool) {
	mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	seen := make(map[string]bool, len(entries.Content))
	for _, entry := range entries.Content {
		if entry.Kind != yaml.ScalarNode || entry.Tag == yamlNullTag {
			return nil, false
		}
		name, value, ok := strings.Cut(entry.Value, "=")
		if !ok || name == "" || seen[name] {
			return nil, false
		}
		seen[name] = true
		mapping.Content = append(mapping.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
		)
	}
	return mapping, true
}
