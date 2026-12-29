package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// StateVersion is the format version of queue.json, commands.json, and
// summary.json. Files written before versioning have no version (0) and are
// read as version 1. Bump it only for a change that older readers would
// misread, such as a renamed, removed, or reinterpreted field, and keep
// decoding every older version; adding an optional field does not need a new
// version. Version 3 was briefly used by an in-run retry protocol that has
// been removed; it is kept so state written then remains readable.
const StateVersion = 3

type Queue struct {
	// StateVersion is set by the state package when the queue is written.
	StateVersion           int             `json:"state_version,omitempty"`
	DefaultExecutor        string          `json:"default_executor,omitempty"`
	DefaultExecutorOptions []string        `json:"default_executor_options,omitempty"`
	Commands               []QueuedCommand `json:"commands"`
}

// OriginOf returns where jobID's carried or marked result came from: the
// whole command's Origin for a command ID, or for a task of an array its
// TaskOrigin. It returns nil for a job that executes in this run.
func (queue Queue) OriginOf(jobID string) *JobOrigin {
	for _, command := range queue.Commands {
		if command.ID == jobID {
			return command.Origin
		}
		if origin := command.TaskOrigins[jobID]; origin != nil {
			return origin
		}
	}
	for _, command := range queue.Commands {
		if task, ok := arrayTaskOf(command, jobID); ok {
			return TaskOrigin(command, task)
		}
	}
	return nil
}

// arrayTaskOf reports which task of the array command jobID names.
func arrayTaskOf(command QueuedCommand, jobID string) (int, bool) {
	prefix := command.ID + "-"
	if command.Array == nil || !strings.HasPrefix(jobID, prefix) {
		return 0, false
	}
	task, err := strconv.Atoi(jobID[len(prefix):])
	if err != nil || fmt.Sprintf("%s%d", prefix, task) != jobID {
		return 0, false
	}
	for _, candidate := range ArrayTaskIDs(command.Array) {
		if candidate == task {
			return task, true
		}
	}
	return 0, false
}

// TaskOrigin resolves a task's own origin or the corresponding task of its
// array's origin. It never changes the command's stored origin.
func TaskOrigin(command QueuedCommand, task int) *JobOrigin {
	id := fmt.Sprintf("%s-%d", command.ID, task)
	if origin := command.TaskOrigins[id]; origin != nil {
		return origin
	}
	if command.Origin == nil {
		return nil
	}
	origin := *command.Origin
	origin.JobID = fmt.Sprintf("%s-%d", origin.JobID, task)
	return &origin
}

type QueuedCommand struct {
	ID               string   `json:"id"`
	Command          []string `json:"command"`
	WorkingDirectory string   `json:"working_directory,omitempty"`
	Executor         string   `json:"executor,omitempty"`
	ExecutorOptions  []string `json:"executor_options,omitempty"`
	Environment      []string `json:"environment,omitempty"`
	Output           []string `json:"output,omitempty"`
	Error            []string `json:"error,omitempty"`
	// Artifacts are files or directories the user declared with add
	// --artifact, recorded as artifact candidates of each attempt. They are
	// not part of the job's fingerprint.
	Artifacts      []string          `json:"artifacts,omitempty"`
	ExpectWritten  []string          `json:"expect_written,omitempty"`
	RequireWritten []string          `json:"require_written,omitempty"`
	LogMode        string            `json:"log_mode,omitempty"`
	OpenMode       string            `json:"open_mode,omitempty"`
	Name           string            `json:"name,omitempty"`
	Stage          string            `json:"stage,omitempty"`
	Tags           map[string]string `json:"tags,omitempty"`
	// RequireReadable are the paths, from add --require-readable, that the
	// job's wrapper checks are readable on the node before the command
	// starts; see ValidateRequireReadable. They are not part of the job's
	// fingerprint.
	RequireReadable []string `json:"require_readable,omitempty"`
	// RequireGPUs and RequireFree are add --require-gpus and --require-free
	// (DIR=SIZE entries, as given): the job's wrapper runs rotari probe with
	// them on the node before the command starts; see
	// ValidateProbeRequirements. They are not part of the job's fingerprint.
	RequireGPUs *int     `json:"require_gpus,omitempty"`
	RequireFree []string `json:"require_free,omitempty"`
	// GPUs is the fallback GPU count from add --assume-gpus, nil when not
	// given. The wrapper uses it only when it cannot detect a count; it is
	// not part of the job's fingerprint.
	GPUs *int `json:"gpus,omitempty"`
	// CPUs is the fallback CPU count from add --assume-cpus, nil when not
	// given. It is not part of the job's fingerprint.
	CPUs      *int     `json:"cpus,omitempty"`
	DependsOn []string `json:"depends_on,omitempty"`
	// DependsOnFinished names prerequisites that must finish, whatever their
	// result, before the job starts (Slurm's afterany).
	DependsOnFinished []string `json:"depends_on_finished,omitempty"`
	// DependsOnTask names arrays or matrices whose counterpart tasks must
	// succeed before each task of this job starts, and
	// DependsOnTaskFinished those whose counterparts must only finish; see
	// task_dependencies.go for the matching rules.
	DependsOnTask         []string `json:"depends_on_task,omitempty"`
	DependsOnTaskFinished []string `json:"depends_on_task_finished,omitempty"`
	// Timeout limits how long the job may run once it starts, as a Go
	// duration such as "2h"; empty means no limit.
	Timeout string `json:"timeout,omitempty"`
	// PendingLimit limits how long the job may wait in a scheduler's queue
	// after rotari submits it, as a Go duration such as "30m"; rotari
	// cancels it then. Empty means no limit.
	PendingLimit string `json:"pending_limit,omitempty"`
	// Retry overrides the run's --retry limit for this job when set; 0
	// disables retries.
	Retry *int `json:"retry,omitempty"`
	// RetryDelay, RetryBackoff, and RetryMaxDelay space out the job's retries;
	// see JobSpec.RetryDelayFor.
	RetryDelay    string  `json:"retry_delay,omitempty"`
	RetryBackoff  float64 `json:"retry_backoff,omitempty"`
	RetryMaxDelay string  `json:"retry_max_delay,omitempty"`
	// RetryOn and NoRetryOn gate the job's retries by the failure's exit
	// code, kind, or cause (exit:N[,N...], kind:KIND, cause:NAME); see
	// jobfilter.RetryRule. Either list replaces the run's lists.
	RetryOn   []string   `json:"retry_on,omitempty"`
	NoRetryOn []string   `json:"no_retry_on,omitempty"`
	Origin    *JobOrigin `json:"origin,omitempty"`
	Array     *ArraySpec `json:"array,omitempty"`
	// ArrayConcurrency limits how many tasks of the array run at once; 0
	// means no limit of its own. It requires Array.
	ArrayConcurrency int                   `json:"array_concurrency,omitempty"`
	TaskOrigins      map[string]*JobOrigin `json:"task_origins,omitempty"`
	Matrix           *MatrixSpec           `json:"matrix,omitempty"`
	// MarkedStatus and TaskMarkedStatus hold a status the user gave the
	// command, or tasks of it, with change --status or a workflow manifest.
	// A filtered run reads it in place of the recorded result's status; see
	// MarkResult.
	MarkedStatus     string            `json:"marked_status,omitempty"`
	TaskMarkedStatus map[string]string `json:"task_marked_status,omitempty"`
}

type ArraySpec struct {
	First int   `json:"first"`
	Last  int   `json:"last"`
	Tasks []int `json:"tasks,omitempty"`
}

type MatrixDimension struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type MatrixValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type MatrixExclusion struct {
	Values []MatrixValue `json:"values"`
}

type MatrixSpec struct {
	GroupID         string            `json:"group_id"`
	Dimensions      []MatrixDimension `json:"dimensions"`
	Values          []MatrixValue     `json:"values"`
	Exclusions      []MatrixExclusion `json:"exclusions,omitempty"`
	BaseName        string            `json:"base_name,omitempty"`
	BaseEnvironment []string          `json:"base_environment,omitempty"`
}

func CloneMatrixExclusions(exclusions []MatrixExclusion) []MatrixExclusion {
	if len(exclusions) == 0 {
		return nil
	}
	cloned := make([]MatrixExclusion, len(exclusions))
	for index, exclusion := range exclusions {
		cloned[index].Values = append([]MatrixValue(nil), exclusion.Values...)
	}
	return cloned
}

func ParseMatrixDimension(value string) (MatrixDimension, error) {
	name, valuesText, ok := strings.Cut(value, "=")
	if !ok || !ValidEnvironmentName(name) {
		return MatrixDimension{}, fmt.Errorf("want KEY=VALUE[,VALUE...]")
	}
	parts := strings.Split(valuesText, ",")
	values := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		if part == "" {
			return MatrixDimension{}, fmt.Errorf("matrix %q has an empty value", name)
		}
		if seen[part] {
			return MatrixDimension{}, fmt.Errorf("matrix %q has duplicate value %q", name, part)
		}
		seen[part] = true
		values = append(values, part)
	}
	return MatrixDimension{Name: name, Values: values}, nil
}

// ParseMatrixExclusion parses one partial matrix exclusion in KEY=VALUE form,
// with comma-separated assignments for a multi-dimension rule.
func ParseMatrixExclusion(value string) (MatrixExclusion, error) {
	parts := strings.Split(value, ",")
	assignments := make([]MatrixValue, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		name, assignedValue, ok := strings.Cut(part, "=")
		if !ok || !ValidEnvironmentName(name) {
			return MatrixExclusion{}, fmt.Errorf("want KEY=VALUE[,KEY=VALUE...]")
		}
		if assignedValue == "" {
			return MatrixExclusion{}, fmt.Errorf("matrix exclusion %q has an empty value", name)
		}
		if seen[name] {
			return MatrixExclusion{}, fmt.Errorf("matrix exclusion repeats dimension %q", name)
		}
		seen[name] = true
		assignments = append(assignments, MatrixValue{Name: name, Value: assignedValue})
	}
	return MatrixExclusion{Values: assignments}, nil
}

func ExpandMatrix(dimensions []MatrixDimension) [][]MatrixValue {
	if len(dimensions) == 0 {
		return nil
	}
	combinations := [][]MatrixValue{{}}
	for _, dimension := range dimensions {
		next := make([][]MatrixValue, 0, len(combinations)*len(dimension.Values))
		for _, combination := range combinations {
			for _, value := range dimension.Values {
				values := append([]MatrixValue(nil), combination...)
				values = append(values, MatrixValue{Name: dimension.Name, Value: value})
				next = append(next, values)
			}
		}
		combinations = next
	}
	return combinations
}

// ExpandMatrixWithExclusions expands dimensions in their declared order and
// removes combinations matching any partial exclusion. Exclusion assignments
// are normalized to dimension order for stable provenance and export.
func ExpandMatrixWithExclusions(dimensions []MatrixDimension, exclusions []MatrixExclusion) ([][]MatrixValue, []MatrixExclusion, error) {
	if len(dimensions) == 0 {
		if len(exclusions) > 0 {
			return nil, nil, fmt.Errorf("matrix_exclude requires matrix dimensions")
		}
		return nil, nil, nil
	}
	dimensionValues, err := matrixDimensionValueLookup(dimensions)
	if err != nil {
		return nil, nil, err
	}
	normalized, err := normalizeMatrixExclusions(dimensions, dimensionValues, exclusions)
	if err != nil {
		return nil, nil, err
	}
	remaining := filterMatrixCombinations(ExpandMatrix(dimensions), normalized)
	if len(remaining) == 0 {
		return nil, nil, fmt.Errorf("matrix_exclude removes every matrix combination")
	}
	return remaining, normalized, nil
}

func matrixDimensionValueLookup(dimensions []MatrixDimension) (map[string]map[string]bool, error) {
	dimensionValues := make(map[string]map[string]bool, len(dimensions))
	for _, dimension := range dimensions {
		if !ValidEnvironmentName(dimension.Name) || len(dimension.Values) == 0 || dimensionValues[dimension.Name] != nil {
			return nil, fmt.Errorf("invalid matrix dimension %q", dimension.Name)
		}
		values := make(map[string]bool, len(dimension.Values))
		for _, value := range dimension.Values {
			if value == "" || values[value] {
				return nil, fmt.Errorf("invalid value in matrix dimension %q", dimension.Name)
			}
			values[value] = true
		}
		dimensionValues[dimension.Name] = values
	}
	return dimensionValues, nil
}

func normalizeMatrixExclusions(dimensions []MatrixDimension, dimensionValues map[string]map[string]bool, exclusions []MatrixExclusion) ([]MatrixExclusion, error) {
	normalized := make([]MatrixExclusion, 0, len(exclusions))
	seenRules := make(map[string]bool, len(exclusions))
	for _, exclusion := range exclusions {
		ordered, err := normalizeMatrixExclusion(dimensions, dimensionValues, exclusion)
		if err != nil {
			return nil, err
		}
		key := matrixValuesKey(ordered.Values)
		if seenRules[key] {
			return nil, fmt.Errorf("matrix_exclude repeats an exclusion rule")
		}
		seenRules[key] = true
		normalized = append(normalized, ordered)
	}
	if len(normalized) == 0 {
		normalized = nil
	}
	return normalized, nil
}

func normalizeMatrixExclusion(dimensions []MatrixDimension, dimensionValues map[string]map[string]bool, exclusion MatrixExclusion) (MatrixExclusion, error) {
	if len(exclusion.Values) == 0 {
		return MatrixExclusion{}, fmt.Errorf("matrix_exclude entries must not be empty")
	}
	assignments, err := matrixExclusionAssignments(dimensionValues, exclusion.Values)
	if err != nil {
		return MatrixExclusion{}, err
	}
	ordered := make([]MatrixValue, 0, len(assignments))
	for _, dimension := range dimensions {
		if value, exists := assignments[dimension.Name]; exists {
			ordered = append(ordered, MatrixValue{Name: dimension.Name, Value: value})
		}
	}
	return MatrixExclusion{Values: ordered}, nil
}

func matrixExclusionAssignments(dimensionValues map[string]map[string]bool, values []MatrixValue) (map[string]string, error) {
	assignments := make(map[string]string, len(values))
	for _, assignment := range values {
		declaredValues, exists := dimensionValues[assignment.Name]
		if !exists {
			return nil, fmt.Errorf("matrix_exclude names unknown dimension %q", assignment.Name)
		}
		if !declaredValues[assignment.Value] {
			return nil, fmt.Errorf("matrix_exclude has undeclared value %q for dimension %q", assignment.Value, assignment.Name)
		}
		if _, exists := assignments[assignment.Name]; exists {
			return nil, fmt.Errorf("matrix_exclude repeats dimension %q", assignment.Name)
		}
		assignments[assignment.Name] = assignment.Value
	}
	return assignments, nil
}

func filterMatrixCombinations(combinations [][]MatrixValue, exclusions []MatrixExclusion) [][]MatrixValue {
	remaining := make([][]MatrixValue, 0, len(combinations))
	for _, combination := range combinations {
		if !matrixCombinationExcluded(combination, exclusions) {
			remaining = append(remaining, combination)
		}
	}
	return remaining
}

func matrixCombinationExcluded(combination []MatrixValue, exclusions []MatrixExclusion) bool {
	for _, exclusion := range exclusions {
		if matrixCombinationMatches(combination, exclusion.Values) {
			return true
		}
	}
	return false
}

func matrixCombinationMatches(combination, assignments []MatrixValue) bool {
	values := make(map[string]string, len(combination))
	for _, value := range combination {
		values[value.Name] = value.Value
	}
	for _, assignment := range assignments {
		if values[assignment.Name] != assignment.Value {
			return false
		}
	}
	return true
}

func MatrixJobName(baseName string, values []MatrixValue) string {
	name := baseName
	for _, value := range values {
		if name != "" {
			name += "-" + value.Name + SanitizeMatrixName(value.Value)
		}
	}
	return name
}

func MatrixEnvironment(base []string, values []MatrixValue) []string {
	environment := append([]string(nil), base...)
	for _, value := range values {
		environment = append(environment, value.Name+"="+value.Value)
	}
	return environment
}

func SanitizeMatrixName(value string) string {
	var builder strings.Builder
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '_' || character == '.' {
			builder.WriteRune(character)
		} else {
			builder.WriteByte('_')
		}
	}
	return builder.String()
}

func ParseArrayRange(value string) (ArraySpec, error) {
	values := strings.Split(value, ",")
	if len(values) == 1 && strings.TrimSpace(values[0]) == "" {
		return ArraySpec{}, fmt.Errorf("want FIRST-LAST or TASK[,TASK...]")
	}
	tasks := make([]int, 0, len(values))
	seen := make(map[int]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return ArraySpec{}, fmt.Errorf("empty task index")
		}
		parts := strings.Split(value, "-")
		if len(parts) > 2 {
			return ArraySpec{}, fmt.Errorf("invalid task range %q", value)
		}
		first, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil {
			return ArraySpec{}, fmt.Errorf("invalid task index: %w", err)
		}
		last := first
		if len(parts) == 2 {
			last, err = strconv.Atoi(strings.TrimSpace(parts[1]))
			if err != nil {
				return ArraySpec{}, fmt.Errorf("invalid last index: %w", err)
			}
			if first > last {
				return ArraySpec{}, errors.New("first index must not be greater than last index")
			}
		}
		for task := first; task <= last; task++ {
			if seen[task] {
				return ArraySpec{}, fmt.Errorf("duplicate task index: %d", task)
			}
			seen[task] = true
			tasks = append(tasks, task)
		}
	}
	sort.Ints(tasks)
	array := ArraySpec{First: tasks[0], Last: tasks[len(tasks)-1]}
	if len(tasks) != array.Last-array.First+1 {
		array.Tasks = tasks
	}
	return array, nil
}

// ValidateArrayConcurrency checks a job's limit on tasks running at once:
// it must not be negative, and a positive limit needs an array.
func ValidateArrayConcurrency(array *ArraySpec, concurrency int) error {
	if concurrency < 0 {
		return errors.New("array concurrency must be a positive number")
	}
	if concurrency > 0 && array == nil {
		return errors.New("array concurrency requires an array job (--array)")
	}
	return nil
}

func ValidateArraySpec(array *ArraySpec) error {
	if array.First < 0 || array.Last < 0 {
		return errors.New("task indexes must not be negative")
	}
	if array.First > array.Last {
		return errors.New("first index must not be greater than last index")
	}
	if len(array.Tasks) == 0 {
		return nil
	}
	if array.Tasks[0] != array.First || array.Tasks[len(array.Tasks)-1] != array.Last {
		return errors.New("first and last indexes must match the selected tasks")
	}
	previous := array.First - 1
	for _, task := range array.Tasks {
		if task < array.First || task > array.Last {
			return fmt.Errorf("task index %d is outside %d-%d", task, array.First, array.Last)
		}
		if task <= previous {
			return fmt.Errorf("task indexes must be strictly increasing: %d", task)
		}
		previous = task
	}
	return nil
}

type JobOrigin struct {
	RunID       string `json:"run_id"`
	JobID       string `json:"job_id"`
	AttemptID   string `json:"attempt_id,omitempty"`
	Status      string `json:"status,omitempty"`
	CWD         string `json:"cwd,omitempty"`
	SubmittedAt string `json:"submitted_at,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
}

// ConcurrentProjectPhase distinguishes run-scoped lifecycle metadata from
// the legacy project lifecycle. Older writers reject this unknown phase
// instead of treating a project with several runs as idle.
const ConcurrentProjectPhase = "concurrent"

// RunLifecycle records an unsettled run independently of its removable lock.
// Finished entries remain until their coordinator releases its lock.
type RunLifecycle struct {
	Phase     string `json:"phase"`
	RunName   string `json:"run_name,omitempty"`
	StartedAt string `json:"started_at"`
}

// AcceptedStart binds a guarded asynchronous start to the run it created.
type AcceptedStart struct {
	RunID              string `json:"run_id"`
	RequestFingerprint string `json:"request_fingerprint"`
}

type Meta struct {
	Phase           string                  `json:"phase"`
	LastRunID       string                  `json:"last_run_id,omitempty"`
	LastRunExitCode int                     `json:"last_run_exit_code,omitempty"`
	UpdatedAt       string                  `json:"updated_at"`
	Runs            map[string]RunLifecycle `json:"runs,omitempty"`
	// AcceptedStarts remains after run lifecycle cleanup so a lost async
	// acceptance response can still be replayed.
	AcceptedStarts map[string]AcceptedStart `json:"accepted_starts,omitempty"`
}

// RunPhase returns only the named run's recorded phase, never a sibling's.
func (meta Meta) RunPhase(runID string) string {
	if runID == "" {
		return ""
	}
	if meta.Phase == ConcurrentProjectPhase {
		return meta.Runs[runID].Phase
	}
	if meta.LastRunID == runID {
		return meta.Phase
	}
	return ""
}

type LockInfo struct {
	PID            int    `json:"pid"`
	RunID          string `json:"run_id"`
	RunName        string `json:"run_name,omitempty"`
	StartedAt      string `json:"started_at"`
	Generation     int    `json:"generation"`
	Host           string `json:"host,omitempty"`
	PIDNamespace   string `json:"pid_namespace,omitempty"`
	ClientAttached bool   `json:"client_attached,omitempty"`
}

// StaleLockRemoval records which reader removed a run's stale lock, since the
// lock itself is gone afterwards.
type StaleLockRemoval struct {
	RemovedAt          string   `json:"removed_at"`
	Lock               LockInfo `json:"lock"`
	ReaderPID          int      `json:"reader_pid"`
	ReaderHost         string   `json:"reader_host"`
	ReaderPIDNamespace string   `json:"reader_pid_namespace,omitempty"`
	ReaderCommand      string   `json:"reader_command,omitempty"`
}

const (
	RunClientModeSync  = "sync"
	RunClientModeAsync = "async"

	RunClientAttached     = "attached"
	RunClientDetached     = "detached"
	RunClientCancelling   = "cancelling"
	RunClientCompleted    = "completed"
	RunClientReasonAsync  = "async"
	RunClientReasonCtrlD  = "ctrl-d"
	RunClientReasonCtrlC  = "ctrl-c"
	RunClientReasonEOF    = "disconnect"
	RunClientReasonCancel = "disconnect-cancel"
)

// RunClientStatus records the initiating CLI client's mode and its last
// connection transition. It describes the progress stream, not observers
// such as wait, Web, or MCP clients.
type RunClientStatus struct {
	Mode      string `json:"mode"`
	State     string `json:"state"`
	Reason    string `json:"reason,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

// EnvJobDir is the environment variable name used to carry a job's working
// state directory into scheduler array wrapper scripts. It is a wire-format
// contract shared between cmd/rotari (which sets it) and internal/executor
// (which reads it back out of JobSpec.Environment) and must stay in sync
// with cmd/rotari's envJobDir constant.
const EnvJobDir = "ROTARI_JOB_DIR"

// EnvArrayTaskID is the environment variable that carries an array task's
// ID; job output declarations may name it. It must stay in sync with
// cmd/rotari's envArrayTaskID constant.
const EnvArrayTaskID = "ROTARI_ARRAY_TASK_ID"

// These describe an array task's array to it.
const (
	EnvArrayFirst = "ROTARI_ARRAY_FIRST"
	EnvArrayLast  = "ROTARI_ARRAY_LAST"
	EnvArraySize  = "ROTARI_ARRAY_SIZE"
)

// IsArrayTaskVariable reports a variable that only an array task has. A run
// started from within a task does not pass that task's on to its own jobs.
func IsArrayTaskVariable(name string) bool {
	switch name {
	case EnvArrayTaskID, EnvArrayFirst, EnvArrayLast, EnvArraySize:
		return true
	}
	return false
}

// EnvLabelFile names the file, in each attempt's directory, that the job
// may write one line to; rotari shows it as the attempt's label.
const EnvLabelFile = "ROTARI_LABEL_FILE"

// AttemptLabelFileName is the label file's name in an attempt directory.
const AttemptLabelFileName = "label"

type JobSpec struct {
	ID string `json:"id"`
	// ProjectName is the project of the run that executes the job, set when
	// the run prepares it; scheduler array names show it. It is not saved.
	ProjectName      string            `json:"-"`
	AttemptID        string            `json:"attempt_id,omitempty"`
	AttemptOrigin    AttemptOrigin     `json:"-"`
	EnvMode          string            `json:"env_mode,omitempty"`
	Command          []string          `json:"command"`
	WorkingDirectory string            `json:"working_directory,omitempty"`
	Executor         string            `json:"executor,omitempty"`
	ExecutorOptions  []string          `json:"executor_options,omitempty"`
	Name             string            `json:"name,omitempty"`
	Stage            string            `json:"stage,omitempty"`
	Tags             map[string]string `json:"tags,omitempty"`
	// GPUs is the command's fallback GPU count from --assume-gpus, nil when
	// not given.
	GPUs *int `json:"gpus,omitempty"`
	// CPUs is the command's fallback CPU count from --assume-cpus, nil when
	// not given.
	CPUs      *int     `json:"cpus,omitempty"`
	DependsOn []string `json:"depends_on,omitempty"`
	// DependsOnFinished names prerequisites that must finish, whatever their
	// result, before the job starts.
	DependsOnFinished []string `json:"depends_on_finished,omitempty"`
	// DependsOnTask and DependsOnTaskFinished are the command's task
	// dependencies as written; the counterparts they resolve to are in
	// DependsOn and DependsOnFinished.
	DependsOnTask         []string `json:"depends_on_task,omitempty"`
	DependsOnTaskFinished []string `json:"depends_on_task_finished,omitempty"`
	// Prerequisites and FinishedPrerequisites are the IDs of the jobs that
	// DependsOn and DependsOnFinished stand for, resolved by QueueToJobs
	// (see dependencyIndex). Everything that follows the dependency graph
	// uses them; DependsOn stays as written, for display. They are not saved.
	Prerequisites         []string `json:"-"`
	FinishedPrerequisites []string `json:"-"`
	// Timeout limits how long the job may run once it starts.
	Timeout string `json:"timeout,omitempty"`
	// PendingLimit limits how long the job may wait in a scheduler's queue
	// after rotari submits it.
	PendingLimit string `json:"pending_limit,omitempty"`
	// Retry overrides the run's --retry limit for this job when set.
	Retry *int `json:"retry,omitempty"`
	// RetryDelay, RetryBackoff, and RetryMaxDelay space out the job's retries.
	RetryDelay    string  `json:"retry_delay,omitempty"`
	RetryBackoff  float64 `json:"retry_backoff,omitempty"`
	RetryMaxDelay string  `json:"retry_max_delay,omitempty"`
	// RetryOn and NoRetryOn are the job's own retry conditions.
	RetryOn     []string `json:"retry_on,omitempty"`
	NoRetryOn   []string `json:"no_retry_on,omitempty"`
	ArrayGroup  string   `json:"array_group,omitempty"`
	ArrayTaskID *int     `json:"array_task_id,omitempty"`
	ArrayFirst  int      `json:"array_first,omitempty"`
	ArrayLast   int      `json:"array_last,omitempty"`
	ArraySize   int      `json:"array_size,omitempty"`
	// ArrayConcurrency is the array's limit on tasks running at once; see
	// QueuedCommand.ArrayConcurrency.
	ArrayConcurrency int      `json:"array_concurrency,omitempty"`
	Environment      []string `json:"environment,omitempty"`
	// InheritedEnvironment carries run-scoped caller values to executor adapters
	// without persisting them in per-attempt command snapshots.
	InheritedEnvironment []string `json:"-"`
	Output               []string `json:"output,omitempty"`
	Error                []string `json:"error,omitempty"`
	Artifacts            []string `json:"artifacts,omitempty"`
	ExpectWritten        []string `json:"expect_written,omitempty"`
	RequireWritten       []string `json:"require_written,omitempty"`
	RequireReadable      []string `json:"require_readable,omitempty"`
	RequireGPUs          *int     `json:"require_gpus,omitempty"`
	RequireFree          []string `json:"require_free,omitempty"`
	// WatchedDirs are execution-only directories derived from this job's
	// output declarations and merged with run-level watch directories.
	WatchedDirs []string `json:"-"`
	// OutputSearches are execution-only searches, from
	// written.OutputSearches, with which the job's wrapper finds the files
	// its output declarations can match.
	OutputSearches string `json:"-"`
	LogMode        string `json:"log_mode,omitempty"`
	OpenMode       string `json:"open_mode,omitempty"`
}

type AttemptOrigin string

const (
	AttemptOriginFirst    AttemptOrigin = "first"
	AttemptOriginRetry    AttemptOrigin = "retry"
	AttemptOriginResubmit AttemptOrigin = "resubmit"
	AttemptOriginRerun    AttemptOrigin = "rerun"
)

type SubmissionIntent struct {
	Version    int           `json:"version"`
	AttemptID  string        `json:"attempt_id"`
	Origin     AttemptOrigin `json:"origin"`
	IntendedAt string        `json:"intended_at"`
}

const SubmissionIntentVersion = 1

const (
	EnvModeAll       = "ALL"
	EnvModeNone      = "NONE"
	LogModeMerge     = "merge"
	LogModeSeparate  = "separate"
	OpenModeAppend   = "append"
	OpenModeTruncate = "truncate"
)

func (job JobSpec) EffectiveLogMode() string {
	if job.LogMode == LogModeSeparate {
		return LogModeSeparate
	}
	return LogModeMerge
}

type RuleDiagnosis struct {
	Name       string `json:"name"`
	Evidence   string `json:"evidence"`
	Suggestion string `json:"suggestion"`
	// Kinds are the failure kinds the diagnosing rule implies, such as
	// FailureKindOOM for a memory rule; FailureKinds adds them. A diagnosis
	// saved before rules declared kinds has none.
	Kinds []string `json:"kinds,omitempty"`
}

// JobResult is one job's outcome in a run summary. A failed result carries
// its saved rule-based analysis: DiagnosisStatus is DiagnosisMatched,
// DiagnosisNoMatch, or DiagnosisUnavailable (empty when never analyzed);
// Diagnoses lists only recognized diagnoses; DiagnosisNote says why an
// unavailable analysis could not run; DiagnosisRules identifies the rule
// set that produced the analysis; and LastOutputLine is the last nonblank line
// of the output the analysis read, which shows the cause when no rule matched.
type JobResult struct {
	ID string `json:"id"`
	// Name is the job's name, such as train[3], in a run summary; results
	// written before it was recorded have none.
	Name      string `json:"name,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`
	ExitCode  int    `json:"exit_code"`
	// OutcomeUnknown means the executor could not establish the job's
	// outcome. ExitCode stays nonzero for it and for a submission failure so
	// callers do not treat either as success; KnownExitCode distinguishes
	// them from a job exit.
	OutcomeUnknown    bool           `json:"outcome_unknown,omitempty"`
	SubmissionFailure string         `json:"submission_failure,omitempty"`
	Slurm             *SlurmEvidence `json:"slurm,omitempty"`
	Accepted          bool           `json:"accepted,omitempty"`
	Error             string         `json:"error,omitempty"`
	Command           []string       `json:"command,omitempty"`
	Hosts             []string       `json:"hosts,omitempty"`
	// SlurmNode is Slurm's name for the node the job's wrapper ran on
	// (SLURMD_NODENAME), which --exclude takes and which can differ from
	// the hostname in Hosts, such as a short name for a fully qualified
	// hostname; empty outside Slurm and in results recorded before it was.
	SlurmNode       string          `json:"slurm_node,omitempty"`
	Diagnoses       []RuleDiagnosis `json:"diagnoses,omitempty"`
	DiagnosisStatus string          `json:"diagnosis_status,omitempty"`
	DiagnosisNote   string          `json:"diagnosis_note,omitempty"`
	DiagnosisRules  string          `json:"diagnosis_rules,omitempty"`
	LastOutputLine  string          `json:"last_output_line,omitempty"`
	// NoLog records empty or absent logs at diagnosis of a Slurm accounting
	// result. A read error is not evidence of empty logs.
	NoLog bool `json:"no_log,omitempty"`
	// RetrySkipped says which retry condition stopped a failed job from
	// being retried while its retry limit allowed another attempt, such as
	// "no-retry-on exit:3".
	RetrySkipped string `json:"retry_skipped,omitempty"`
	// WrittenOverlaps lists the other jobs' attempts that wrote files this
	// attempt wrote in the run's watched directories (run --watch-dir).
	// WrittenError says why the files it wrote could not be recorded or
	// compared. Neither changes the job's outcome. At most
	// WrittenOverlapLimit overlaps are listed, the newest first;
	// WrittenOverlapsOmitted counts the rest, so a result, and the run
	// summary that repeats it, stays small however many jobs share a file.
	WrittenOverlaps        []WrittenOverlap `json:"written_overlaps,omitempty"`
	WrittenOverlapsOmitted int              `json:"written_overlaps_omitted,omitempty"`
	WrittenError           string           `json:"written_error,omitempty"`
	// MissingWritten contains run --expect-written patterns unmatched by
	// this successful attempt's listing. It does not change the outcome.
	MissingWritten         []string `json:"missing_written,omitempty"`
	RequiredWrittenMissing []string `json:"required_written_missing,omitempty"`
	// NotStarted marks the result a run records for a job it was to execute
	// but never started, because the run failed first (RunSummary.Error);
	// Error then says why. The job stays unfinished: see
	// jobstatus.ResolveJob. Readers before this field read the result as a
	// failure with that error.
	NotStarted bool `json:"not_started,omitempty"`
}

// NotStartedPrefix starts the error of a NotStarted result.
const NotStartedPrefix = "not started: "

const OutputCheckFileName = "output_check.json"

// OutputCheck is the durable verdict for one attempt's declared outputs.
type OutputCheck struct {
	MissingExpected []string `json:"missing_expected,omitempty"`
	MissingRequired []string `json:"missing_required,omitempty"`
	Error           string   `json:"error,omitempty"`
}

// Rule-based analysis outcomes saved in JobResult.DiagnosisStatus.
const (
	DiagnosisMatched     = "matched"
	DiagnosisNoMatch     = "no_match"
	DiagnosisUnavailable = "unavailable"
)

// Names of the entries that recorded a no-match or unavailable analysis in
// Diagnoses before DiagnosisStatus existed.
const (
	legacyNoMatchDiagnosisName     = "No known rule-based diagnosis matched"
	legacyUnavailableDiagnosisName = "Rule-based diagnosis unavailable"
)

// ClearDiagnosis removes the saved rule-based analysis.
func (result *JobResult) ClearDiagnosis() {
	result.Diagnoses = nil
	result.DiagnosisStatus = ""
	result.DiagnosisNote = ""
	result.DiagnosisRules = ""
	result.LastOutputLine = ""
	result.NoLog = false
}

// UnmarshalJSON decodes a job result and converts an analysis saved before
// DiagnosisStatus existed, whose outcome was stored as a Diagnoses entry.
func (result *JobResult) UnmarshalJSON(data []byte) error {
	type plainJobResult JobResult
	if err := json.Unmarshal(data, (*plainJobResult)(result)); err != nil {
		return err
	}
	if result.DiagnosisStatus != "" || len(result.Diagnoses) == 0 {
		return nil
	}
	if len(result.Diagnoses) == 1 {
		switch entry := result.Diagnoses[0]; entry.Name {
		case legacyNoMatchDiagnosisName:
			result.DiagnosisStatus, result.Diagnoses = DiagnosisNoMatch, nil
			return nil
		case legacyUnavailableDiagnosisName:
			result.DiagnosisStatus, result.DiagnosisNote, result.Diagnoses = DiagnosisUnavailable, entry.Evidence, nil
			return nil
		}
	}
	result.DiagnosisStatus = DiagnosisMatched
	return nil
}

type RunSummary struct {
	// StateVersion is set by the state package when the summary is written.
	StateVersion int    `json:"state_version,omitempty"`
	RunID        string `json:"run_id"`
	RunName      string `json:"run_name,omitempty"`
	Status       string `json:"status"`
	StartedAt    string `json:"started_at"`
	FinishedAt   string `json:"finished_at"`
	ExitCode     int    `json:"exit_code"`
	// Error is why the run failed after it was accepted, before it could
	// run its jobs or record their results, such as a source run that
	// disappeared. Results then holds only the results the run had: those
	// it carries, and after dispatch every job's. It is an optional field,
	// added within state version 3: an older reader ignores it and still
	// reads the run as failed with exit code 1.
	Error   string      `json:"error,omitempty"`
	Results []JobResult `json:"results"`
}

// ConfigSource records the provenance of a file-config snapshot.
type ConfigSource struct {
	Scope string `json:"scope"`
	Path  string `json:"path"`
}

// FileConfigSnapshot is loaded by the client before starting a supervisor.
// Content contains canonical merged file values, never runtime overrides.
type FileConfigSnapshot struct {
	Content string         `json:"content"`
	Sources []ConfigSource `json:"sources,omitempty"`
}

type ConcurrencyLimit struct {
	Limit  int    `json:"limit"`
	Option string `json:"option"`
	Source string `json:"source"`
}

type RunConcurrency struct {
	DefaultExecutor string                      `json:"default_executor"`
	Executors       map[string]ConcurrencyLimit `json:"executors"`
	Arrays          map[string]int              `json:"arrays,omitempty"`
	// Total bounds all the run's running jobs; nil when the run has no
	// such limit.
	Total *ConcurrencyLimit `json:"total,omitempty"`
	// Tags bounds, for each tag key, the run's running jobs of each value
	// of that tag. Jobs without the tag are not bound by it.
	Tags map[string]ConcurrencyLimit `json:"tags,omitempty"`
	// Shared are the limits of the levels above the run, which it shares
	// with other runs, as they were when it started, from the widest level
	// to the narrowest.
	Shared []SharedLimits `json:"shared,omitempty"`
}

// Levels of concurrency limits (internal/limits), from the widest.
const (
	// LimitLevelGlobal counts every basedir that uses one masterdir.
	LimitLevelGlobal = "global"
	// LimitLevelBaseDir counts the runs of one basedir.
	LimitLevelBaseDir = "basedir"
	// LimitLevelProject counts the runs of one project.
	LimitLevelProject = "project"
	// LimitLevelRun counts the jobs of one run.
	LimitLevelRun = "run"
)

// SharedLimits are the concurrency limits one level above the run sets for
// every run that counts at it, as they were when a run started. Each such
// run counts its unended attempts in the level's record, so each sees the
// others' jobs.
type SharedLimits struct {
	Level string `json:"level"`
	// ScopeDir is the state directory the level belongs to: the masterdir
	// of the global level, the basedir of the basedir level, or the
	// project's directory of the project level. The level's record is kept
	// in it.
	ScopeDir string `json:"scope_dir"`
	// Sources are the config files that set the limits.
	Sources []string `json:"sources,omitempty"`
	// Total bounds all counted attempts; 0 sets no bound.
	Total int `json:"total,omitempty"`
	// Executors bounds the counted attempts of each executor kind, by its
	// key: an executor name, or batch for each non-local executor without
	// a key of its own.
	Executors map[string]int `json:"executors,omitempty"`
	// Tags bounds, for each tag key, the counted attempts of each value of
	// that tag. Jobs without the tag are not bound by it.
	Tags map[string]int `json:"tags,omitempty"`
}

type RunContext struct {
	Environment         *RunEnvironment `json:"environment,omitempty"`
	Concurrency         *RunConcurrency `json:"concurrency,omitempty"`
	CWD                 string          `json:"cwd"`
	ConfigSources       []ConfigSource  `json:"config_sources,omitempty"`
	ConfigPaths         []string        `json:"config_paths,omitempty"`
	ConfigSnapshotFiles []string        `json:"config_snapshot_files,omitempty"`
	ConfigSnapshotPaths []string        `json:"config_snapshot_paths,omitempty"`
	Hostname            string          `json:"hostname,omitempty"`
	Coordinator         *RunCoordinator `json:"coordinator,omitempty"`
	Recovery            *RunRecovery    `json:"recovery,omitempty"`
	// LaunchOrigin is the process that ran the rotari command starting the
	// run, such as a shell or script; wait without a selector follows the
	// runs its own parent started. Runs started by the Web UI or MCP have
	// none.
	LaunchOrigin *LaunchOrigin `json:"launch_origin,omitempty"`
	// StartedBy is how the run was started; runs from before it was
	// recorded have none.
	StartedBy    *StartedBy   `json:"started_by,omitempty"`
	StartedLoad  *LoadAverage `json:"started_load,omitempty"`
	FinishedLoad *LoadAverage `json:"finished_load,omitempty"`
	LoadSamples  []LoadSample `json:"load_samples,omitempty"`
	// Notify overrides which of the run's events the notification settings
	// select: NotifyAlways, NotifyNever, or "" for as they say.
	Notify string `json:"notify,omitempty"`
}

const (
	// NotifyAlways reports how the run itself went, whatever it was; its
	// jobs stay as the settings say.
	NotifyAlways = "always"
	// NotifyNever reports nothing of the run.
	NotifyNever = "never"
)

// RunCoordinator identifies the supervisor independently of the removable run
// lock. ManagementFinishedAt is informational, not evidence of process death.
// RunBinary is the rotari binary a process runs: its version, and its executable's
// path, size, and modification time. Two binaries differ when the path, size, or time
// differs, which a stat tells without reading the file; a copy with the same size and
// time passes for the same.
type RunBinary struct {
	Version    string `json:"version,omitempty"`
	Executable string `json:"executable"`
	Size       int64  `json:"size"`
	Modified   string `json:"modified"`
}

// Differs says whether other is another binary than binary.
func (binary RunBinary) Differs(other RunBinary) bool {
	return binary.Executable != other.Executable || binary.Size != other.Size || binary.Modified != other.Modified
}

type RunCoordinator struct {
	Host                 string `json:"host"`
	PID                  int    `json:"pid"`
	Generation           int    `json:"generation"`
	PIDNamespace         string `json:"pid_namespace,omitempty"`
	ProcessStart         string `json:"process_start,omitempty"`
	RecordedAt           string `json:"recorded_at"`
	ManagementFinishedAt string `json:"management_finished_at,omitempty"`
	// Binary is the rotari the coordinator runs; nil in runs an older rotari started,
	// or when it could not be looked at.
	Binary    *RunBinary       `json:"binary,omitempty"`
	Scheduler *SchedulerJob    `json:"scheduler,omitempty"`
	Stop      *CoordinatorStop `json:"stop,omitempty"`
	// Listed is true when the coordinator lists itself in its master
	// directory's coordinator list, whose checkers notice when it stops;
	// readers leave such a run's interruption notice to them. Runs started by
	// an older rotari are not listed.
	Listed bool `json:"listed,omitempty"`
}

const RunCoordinatorOwnershipVersion = 1

type RunCoordinatorOwnership struct {
	Version      int    `json:"version"`
	RunID        string `json:"run_id"`
	Generation   int    `json:"generation"`
	Host         string `json:"host"`
	PID          int    `json:"pid"`
	PIDNamespace string `json:"pid_namespace,omitempty"`
	ProcessStart string `json:"process_start,omitempty"`
	UpdatedAt    string `json:"updated_at"`
}

// RunRecoveryActionContinue marks a recovery record written when a new
// coordinator took over the run; unlock's "finalize" and "release" end it.
const RunRecoveryActionContinue = "continue"

type RunRecovery struct {
	At                 string              `json:"at"`
	AssumeStopped      bool                `json:"assume_stopped"`
	CoordinatorState   string              `json:"coordinator_state"`
	CoordinatorReason  string              `json:"coordinator_reason"`
	Coordinator        *RunCoordinator     `json:"coordinator,omitempty"`
	Action             string              `json:"action,omitempty"`
	Executions         []RecoveryExecution `json:"executions,omitempty"`
	EnvironmentChanged []string            `json:"environment_changed,omitempty"`
	// ContinuedAt are when the run was last continued, oldest first, this
	// time included; at most RunRecoveryTimesKept of them.
	ContinuedAt []string `json:"continued_at,omitempty"`
}

// RunRecoveryTimesKept bounds RunRecovery.ContinuedAt.
const RunRecoveryTimesKept = 10

type RecoveryExecution struct {
	RunID            string `json:"run_id"`
	JobID            string `json:"job_id"`
	AttemptID        string `json:"attempt_id,omitempty"`
	Backend          string `json:"backend"`
	State            string `json:"state"`
	Reason           string `json:"reason"`
	Source           string `json:"source,omitempty"`
	ObservedAt       string `json:"observed_at,omitempty"`
	NativeID         string `json:"native_id,omitempty"`
	Scope            string `json:"scope,omitempty"`
	PossiblyActive   bool   `json:"possibly_active,omitempty"`
	Conflict         bool   `json:"conflict,omitempty"`
	RecordedTerminal bool   `json:"recorded_terminal,omitempty"`
}

// LaunchOrigin identifies a process on a host. ProcessStart, when known,
// tells it from a later process reusing its PID.
type LaunchOrigin struct {
	Host         string `json:"host"`
	PIDNamespace string `json:"pid_namespace,omitempty"`
	PID          int    `json:"pid"`
	ProcessStart string `json:"process_start,omitempty"`
}

type LoadAverage struct {
	One     float64 `json:"one"`
	Five    float64 `json:"five"`
	Fifteen float64 `json:"fifteen"`
}

type LoadSample struct {
	At string `json:"at"`
	LoadAverage
}

// QueueJobCount counts the jobs QueueToJobs would produce without building
// the job specs and dependency graph of a queue a run will not use.
func QueueJobCount(commands []QueuedCommand) int {
	count := 0
	for _, command := range commands {
		switch {
		case len(command.Command) == 0:
			continue
		case command.Array == nil:
			count++
		case len(command.Array.Tasks) > 0:
			count += len(command.Array.Tasks)
		default:
			count += command.Array.Last - command.Array.First + 1
		}
	}
	return count
}

func QueueToJobs(commands []QueuedCommand) []JobSpec {
	jobs := make([]JobSpec, 0, len(commands))
	stageJobs := make(map[string][]string)
	matrixJobs := make(map[string][]string)
	// A named array's name stands for its tasks, as a stage or matrix name
	// stands for its members.
	arrayJobs := make(map[string][]string)
	for _, queued := range commands {
		commandJobs := queueCommandToJobs(queued)
		jobs = append(jobs, commandJobs...)
		if queued.Array != nil && queued.Name != "" {
			for _, job := range commandJobs {
				arrayJobs[queued.Name] = append(arrayJobs[queued.Name], job.Name)
			}
		}
		if queued.Stage != "" {
			for _, job := range commandJobs {
				stageJobs[queued.Stage] = append(stageJobs[queued.Stage], job.Name)
			}
		}
		if queued.Matrix != nil && queued.Matrix.BaseName != "" {
			for _, job := range commandJobs {
				matrixJobs[queued.Matrix.BaseName] = append(matrixJobs[queued.Matrix.BaseName], job.Name)
			}
		}
	}
	expandStageDependencies(jobs, stageJobs)
	expandStageDependencies(jobs, matrixJobs)
	expandStageDependencies(jobs, arrayJobs)
	applyTaskDependencies(commands, jobs)
	ResolvePrerequisites(jobs)
	return jobs
}

func queueCommandToJobs(queued QueuedCommand) []JobSpec {
	if len(queued.Command) == 0 {
		return nil
	}
	if queued.Array == nil {
		return []JobSpec{queueCommandJob(queued, queued.ID, queued.Name, nil)}
	}
	tasks := ArrayTaskIDs(queued.Array)
	jobs := make([]JobSpec, 0, len(tasks))
	for _, task := range tasks {
		id := fmt.Sprintf("%s-%d", queued.ID, task)
		name := queued.Name
		if name != "" {
			name = fmt.Sprintf("%s[%d]", name, task)
		}
		taskID := task
		jobs = append(jobs, queueCommandJob(queued, id, name, &taskID))
	}
	return jobs
}

func queueCommandJob(queued QueuedCommand, id, name string, taskID *int) JobSpec {
	if name == "" && queued.Stage != "" {
		name = id
	}
	job := JobSpec{
		ID: id, Command: queued.Command, WorkingDirectory: queued.WorkingDirectory, Name: name,
		Executor: queued.Executor, ExecutorOptions: queued.ExecutorOptions, Environment: queued.Environment, Stage: queued.Stage, DependsOn: queued.DependsOn,
		Tags: queued.Tags, GPUs: queued.GPUs, CPUs: queued.CPUs,
		DependsOnFinished: queued.DependsOnFinished, DependsOnTask: queued.DependsOnTask, DependsOnTaskFinished: queued.DependsOnTaskFinished,
		Timeout: queued.Timeout, PendingLimit: queued.PendingLimit, Retry: queued.Retry,
		RetryDelay: queued.RetryDelay, RetryBackoff: queued.RetryBackoff, RetryMaxDelay: queued.RetryMaxDelay,
		RetryOn: queued.RetryOn, NoRetryOn: queued.NoRetryOn,
		Output: queued.Output, Error: queued.Error, Artifacts: queued.Artifacts,
		ExpectWritten: queued.ExpectWritten, RequireWritten: queued.RequireWritten, RequireReadable: queued.RequireReadable,
		RequireGPUs: queued.RequireGPUs, RequireFree: queued.RequireFree, LogMode: queued.LogMode,
		OpenMode: queued.OpenMode,
	}
	if taskID != nil {
		job.ArrayGroup = queued.ID
		job.ArrayTaskID = taskID
		job.ArrayFirst = queued.Array.First
		job.ArrayLast = queued.Array.Last
		job.ArraySize = len(ArrayTaskIDs(queued.Array))
		job.ArrayConcurrency = queued.ArrayConcurrency
	}
	return job
}

func expandStageDependencies(jobs []JobSpec, stageJobs map[string][]string) {
	for index := range jobs {
		jobs[index].DependsOn = expandGroupNames(jobs[index].DependsOn, stageJobs)
		if jobs[index].DependsOnFinished != nil {
			jobs[index].DependsOnFinished = expandGroupNames(jobs[index].DependsOnFinished, stageJobs)
		}
	}
}

func expandGroupNames(names []string, groups map[string][]string) []string {
	expanded := make([]string, 0, len(names))
	for _, name := range names {
		if members, ok := groups[name]; ok {
			expanded = append(expanded, members...)
		} else {
			expanded = append(expanded, name)
		}
	}
	return expanded
}

// ParseTimeout parses a job timeout, a Go duration such as "90m" or "2h".
// It must be at least one second; the wrapper enforces whole seconds.
func ParseTimeout(value string) (time.Duration, error) {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid timeout %q: want a duration such as 90m or 2h", value)
	}
	if duration < time.Second {
		return 0, fmt.Errorf("invalid timeout %q: must be at least 1s", value)
	}
	return duration, nil
}

// MinPendingLimit and MaxPendingLimit bound a job's pending limit.
const (
	MinPendingLimit = time.Minute
	MaxPendingLimit = 30 * 24 * time.Hour
)

// ParsePendingLimit parses a job's pending limit, a Go duration such as
// "30m", from 1m to 30 days.
func ParsePendingLimit(value string) (time.Duration, error) {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid pending limit %q: want a duration such as 30m or 2h", value)
	}
	if duration < MinPendingLimit || duration > MaxPendingLimit {
		return 0, fmt.Errorf("invalid pending limit %q: want at least 1m and at most 720h (30 days)", value)
	}
	return duration, nil
}

// PendingLimitExecutor reports whether executor queues a job before it
// starts, so a pending limit applies; local and ssh start it at once.
func PendingLimitExecutor(executor string) bool {
	switch executor {
	case "slurm", "pbs", "lsf", "sge", "condor":
		return true
	}
	return false
}

// PendingLimitExecutorError says why a job whose own executor is executor
// cannot have a pending limit.
func PendingLimitExecutorError(executor string) string {
	if executor == "" {
		return "a pending limit needs the job's own scheduler executor (slurm, pbs, lsf, sge, or condor), such as add -e slurm; a job that takes the run's executor could run where there is no queue"
	}
	return fmt.Sprintf("a pending limit needs a scheduler executor (slurm, pbs, lsf, sge, or condor): the %s executor starts a job at once, with no queue to wait in", executor)
}

// TimeoutSeconds returns a job's timeout rounded up to whole seconds, or 0
// when it has none or it is invalid.
func TimeoutSeconds(value string) int {
	if value == "" {
		return 0
	}
	duration, err := ParseTimeout(value)
	if err != nil {
		return 0
	}
	return int((duration + time.Second - 1) / time.Second)
}

// RetryLimit returns how many times a failed job may be retried: its own
// Retry when set, otherwise the run's limit, where -1 means no limit.
func (job JobSpec) RetryLimit(runRetry int) int {
	if job.Retry != nil {
		return *job.Retry
	}
	return runRetry
}

// ValidateRetryBackoff checks a job's retry spacing: delays are Go durations
// of zero or more, and the backoff factor is at least 1 when set.
func ValidateRetryBackoff(delay string, backoff float64, maxDelay string) error {
	for _, field := range []struct{ name, value string }{{"retry delay", delay}, {"retry max delay", maxDelay}} {
		if field.value == "" {
			continue
		}
		if duration, err := time.ParseDuration(field.value); err != nil || duration < 0 {
			return fmt.Errorf("invalid %s %q: want a duration such as 30s or 5m", field.name, field.value)
		}
	}
	if backoff != 0 && backoff < 1 {
		return fmt.Errorf("invalid retry backoff %v: must be 1 or more", backoff)
	}
	return nil
}

// RetryDelayFor returns how long to wait before the job's retryNumber-th
// retry (1 for the first): RetryDelay multiplied by RetryBackoff for each
// earlier retry, capped at RetryMaxDelay. Without RetryDelay the job is
// retried at once.
func (job JobSpec) RetryDelayFor(retryNumber int) time.Duration {
	delay, err := time.ParseDuration(job.RetryDelay)
	if err != nil || delay <= 0 {
		return 0
	}
	maxDelay, maxErr := time.ParseDuration(job.RetryMaxDelay)
	capped := maxErr == nil && maxDelay > 0
	factor := job.RetryBackoff
	if factor < 1 {
		factor = 1
	}
	for retry := 1; retry < retryNumber; retry++ {
		delay = time.Duration(float64(delay) * factor)
		if capped && delay >= maxDelay {
			break
		}
	}
	if capped && delay > maxDelay {
		delay = maxDelay
	}
	return delay
}

// FormatRetryPolicy describes a job's own retry settings, such as
// "3 (delay 30s, backoff x2, max 10m, no-retry-on exit:3)", or "" when it
// has none.
func FormatRetryPolicy(job JobSpec) string {
	parts := make([]string, 0, 5)
	if job.RetryDelay != "" {
		parts = append(parts, "delay "+job.RetryDelay)
	}
	if job.RetryBackoff != 0 {
		parts = append(parts, "backoff x"+strconv.FormatFloat(job.RetryBackoff, 'g', -1, 64))
	}
	if job.RetryMaxDelay != "" {
		parts = append(parts, "max "+job.RetryMaxDelay)
	}
	parts = append(parts, FormatRetryConditions(job.RetryOn, job.NoRetryOn)...)
	limit := FormatRetry(job.Retry)
	if len(parts) == 0 {
		return limit
	}
	if limit == "" {
		limit = "run limit"
	}
	return limit + " (" + strings.Join(parts, ", ") + ")"
}

// FormatRetryConditions lists retry conditions as "retry-on C" and
// "no-retry-on C", the stopping ones first, as they are checked first.
func FormatRetryConditions(retryOn, noRetryOn []string) []string {
	parts := make([]string, 0, len(retryOn)+len(noRetryOn))
	for _, condition := range noRetryOn {
		parts = append(parts, "no-retry-on "+condition)
	}
	for _, condition := range retryOn {
		parts = append(parts, "retry-on "+condition)
	}
	return parts
}

// FormatRetry formats an optional per-job retry limit, or "" when unset.
func FormatRetry(retry *int) string {
	if retry == nil {
		return ""
	}
	return strconv.Itoa(*retry)
}

// FormatDependencies joins dependsOn and dependsOnFinished for display,
// marking each name that only needs to finish with a "finished:" prefix.
func FormatDependencies(dependsOn, dependsOnFinished []string, separator string) string {
	names := joinArrayTasks(dependsOn)
	for _, name := range joinArrayTasks(dependsOnFinished) {
		names = append(names, "finished:"+name)
	}
	return strings.Join(names, separator)
}

// FormatDeclaredDependencies prints a command's dependencies as written,
// task dependencies as "task:NAME" and "finished:task:NAME".
func FormatDeclaredDependencies(queued QueuedCommand, separator string) string {
	names := []string{}
	if text := FormatDependencies(queued.DependsOn, queued.DependsOnFinished, separator); text != "" {
		names = append(names, text)
	}
	for _, name := range queued.DependsOnTask {
		names = append(names, TaskDependencyPrefix+name)
	}
	for _, name := range queued.DependsOnTaskFinished {
		names = append(names, "finished:"+TaskDependencyPrefix+name)
	}
	return strings.Join(names, separator)
}

// DeclaredDependencies maps each job of commands to its command's
// dependencies as FormatDependencies prints them, as written: a stage,
// matrix, or array name is not expanded to its members.
func DeclaredDependencies(commands []QueuedCommand, separator string) map[string]string {
	declared := make(map[string]string)
	for _, queued := range commands {
		text := FormatDeclaredDependencies(queued, separator)
		for _, job := range queueCommandToJobs(queued) {
			declared[job.ID] = text
		}
	}
	return declared
}

var arrayTaskDependency = regexp.MustCompile(`^(.*)\[(\d+)\]$`)

// joinArrayTasks joins the tasks of one array among names, which a stage or
// array name expands to, into one name with task ranges, such as
// train[1-12] or train[1-2,4], placed where the first of them was.
func joinArrayTasks(names []string) []string {
	joined := make([]string, 0, len(names))
	tasks := make(map[string][]int)
	position := make(map[string]int)
	for _, name := range names {
		match := arrayTaskDependency.FindStringSubmatch(name)
		if match == nil {
			joined = append(joined, name)
			continue
		}
		task, _ := strconv.Atoi(match[2])
		if _, seen := position[match[1]]; !seen {
			position[match[1]] = len(joined)
			joined = append(joined, "")
		}
		tasks[match[1]] = append(tasks[match[1]], task)
	}
	for base, index := range position {
		ids := tasks[base]
		sort.Ints(ids)
		var ranges []string
		for start := 0; start < len(ids); {
			end := start
			for end+1 < len(ids) && ids[end+1] == ids[end]+1 {
				end++
			}
			if end == start {
				ranges = append(ranges, strconv.Itoa(ids[start]))
			} else {
				ranges = append(ranges, strconv.Itoa(ids[start])+"-"+strconv.Itoa(ids[end]))
			}
			start = end + 1
		}
		joined[index] = base + "[" + strings.Join(ranges, ",") + "]"
	}
	return joined
}

// AllDependencies returns the names in DependsOn followed by those in
// DependsOnFinished.
func (command QueuedCommand) AllDependencies() []string {
	return concatNames(command.DependsOn, command.DependsOnFinished)
}

// AllDependencies returns the names in DependsOn followed by those in
// DependsOnFinished.
func (job JobSpec) AllDependencies() []string {
	return concatNames(job.DependsOn, job.DependsOnFinished)
}

func concatNames(left, right []string) []string {
	if len(right) == 0 {
		return left
	}
	return append(append(make([]string, 0, len(left)+len(right)), left...), right...)
}

func ArrayTaskIDs(array *ArraySpec) []int {
	if array == nil {
		return nil
	}
	if len(array.Tasks) > 0 {
		return array.Tasks
	}
	tasks := make([]int, 0, array.Last-array.First+1)
	for task := array.First; task <= array.Last; task++ {
		tasks = append(tasks, task)
	}
	return tasks
}

// RunLabel names a run for display: its name with the ID in parentheses, or
// the ID alone when the run has no name.
func RunLabel(runID, runName string) string {
	if runName == "" {
		return runID
	}
	return fmt.Sprintf("%s (%s)", runName, runID)
}

// ValidateRequireReadable checks the paths of add --require-readable. The
// wrapper tests each literally, without expanding ~ or variables, so each
// must be non-empty and have no NUL byte or newline.
func ValidateRequireReadable(paths []string) error {
	for _, required := range paths {
		if required == "" || strings.ContainsAny(required, "\x00\n") {
			return fmt.Errorf("invalid required readable path %q: it must be non-empty and contain no NUL byte or newline", required)
		}
	}
	return nil
}

// ValidateArtifacts checks declared artifact paths (add --artifact): each is
// non-empty, has no NUL byte or newline, and appears once after cleaning.
func ValidateArtifacts(artifacts []string) error {
	seen := make(map[string]bool, len(artifacts))
	for _, artifact := range artifacts {
		if strings.TrimSpace(artifact) == "" || strings.ContainsAny(artifact, "\x00\n") {
			return fmt.Errorf("invalid artifact path %q", artifact)
		}

		cleaned := path.Clean(artifact)
		if seen[cleaned] {
			return fmt.Errorf("artifact path %q is declared twice", artifact)
		}
		seen[cleaned] = true
	}
	return nil
}
