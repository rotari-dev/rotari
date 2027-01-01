package web

import (
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
)

type EnvironmentDefinition struct {
	Name        string `json:"name"`
	Value       string `json:"value,omitempty"`
	Set         bool   `json:"set,omitempty"`
	CLIDefault  bool   `json:"cli_default"`
	MCPServer   bool   `json:"-"`
	Job         bool   `json:"job"`
	Array       bool   `json:"array"`
	Description string `json:"description"`
}

type Run struct {
	model.RunSummary
	LineageSummary runlineage.RunSummary `json:"lineage_summary,omitempty"`
	Jobs           []Job                 `json:"jobs"`
	Lifecycle      string                `json:"lifecycle,omitempty"`
	// HeartbeatWarning is runview.HeartbeatWarning for a running run.
	HeartbeatWarning string                 `json:"heartbeat_warning,omitempty"`
	Usage            UsageTotals            `json:"usage"`
	Interruption     *model.RunInterruption `json:"interruption,omitempty"`
	// Released is what an incomplete run left behind, and ReleasedLabel the
	// text `rotari runs` shows for it.
	Released      *runview.ReleasedRun  `json:"released,omitempty"`
	ReleasedLabel string                `json:"released_label,omitempty"`
	ClientStatus  model.RunClientStatus `json:"client_status"`
	ClientLabel   string                `json:"client_label,omitempty"`
	CWD           string                `json:"cwd,omitempty"`
	Context       model.RunContext      `json:"context,omitempty"`
	// Sources is the code the run's executed jobs ran from, and SourceLabels
	// each as model.SourceLabel describes it for `show`.
	Sources      []model.SourceRevision `json:"sources,omitempty"`
	SourceLabels []string               `json:"source_labels,omitempty"`
	// SourceKey is the same for runs known to have run the same code, and
	// empty when the records cannot tell (model.RunSources.CodeKey).
	SourceKey string `json:"source_key,omitempty"`
	// SourceError is why the run's sources could not be read, so that they
	// are not taken for unrecorded.
	SourceError string `json:"source_error,omitempty"`
	// Notes are the run's notes, oldest first, including those on its jobs.
	// The run page shows the run's own notes in its report, and a job's
	// behind the job's Notes button, from Job.NoteLabels.
	Notes    []model.Note    `json:"notes,omitempty"`
	Timeline []TimelinePoint `json:"timeline,omitempty"`
	// Lanes are the jobs' spans for the run page's job timeline.
	Lanes []JobLane `json:"lanes,omitempty"`
	// Graph is the jobs' dependencies, nil when they have none.
	Graph   *Graph `json:"graph,omitempty"`
	Running bool   `json:"running"`
	// Waits counts an active run's waits by kind and its executors'
	// occupied slots, as status --json does.
	Waits *runview.WaitSummary `json:"waits,omitempty"`
	// Unreadable, when set, is why the run's files cannot be read: they come
	// from a newer rotari. The run then has status "unreadable" and no jobs.
	Unreadable string `json:"unreadable,omitempty"`
	// Smoke is set for a smoke run (rotari run --smoke): the run page
	// labels it and shows each job's verdict.
	Smoke *SmokeRun `json:"smoke,omitempty"`
	// Warnings are the warnings the run journaled in its progress
	// (runview.RunWarnings); the run detail sets them.
	Warnings *state.RunWarnings `json:"warnings,omitempty"`
}

// SmokeRun is a smoke run's record (smoke.Record) as the run page shows it.
type SmokeRun struct {
	// SourceProject is the project whose run was tried.
	SourceProject string `json:"source_project"`
	ThenRun       bool   `json:"then_run,omitempty"`
	// Finished reports that the jobs ended and Jobs holds their verdicts,
	// and Passed that every job passed.
	Finished bool       `json:"finished"`
	Passed   bool       `json:"passed"`
	Jobs     []SmokeJob `json:"jobs,omitempty"`
	// Error is why the jobs could not be judged, and ReadError why the
	// record cannot be read.
	Error     string `json:"error,omitempty"`
	ReadError string `json:"read_error,omitempty"`
	// ThenRunID is the real run --then-run started, and ThenRunError why
	// it could not start.
	ThenRunID    string `json:"then_run_id,omitempty"`
	ThenRunError string `json:"then_run_error,omitempty"`
}

// SmokeJob is one trial job's verdict.
type SmokeJob struct {
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	Passed     bool   `json:"passed"`
	Status     string `json:"status"`
	Cause      string `json:"cause,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
	// MissingWritten are the expect_written patterns no written file
	// matched, and WrittenNote why the written files are incomplete.
	MissingWritten []string `json:"missing_written,omitempty"`
	WrittenNote    string   `json:"written_note,omitempty"`
}

type Job struct {
	ID          string    `json:"id"`
	AttemptID   string    `json:"attempt_id,omitempty"`
	Attempts    []Attempt `json:"attempts,omitempty"`
	ArrayTaskID *int      `json:"array_task_id,omitempty"`
	ArrayFirst  int       `json:"array_first,omitempty"`
	ArrayLast   int       `json:"array_last,omitempty"`
	// ArrayConcurrency is the array's limit on tasks running at once.
	ArrayConcurrency int      `json:"array_concurrency,omitempty"`
	Name             string   `json:"name,omitempty"`
	Stage            string   `json:"stage,omitempty"`
	Command          []string `json:"command"`
	WorkingDirectory string   `json:"working_directory,omitempty"`
	Executor         string   `json:"executor,omitempty"`
	ExecutorOptions  []string `json:"executor_options,omitempty"`
	// ResubmitExecutorOptions are the executor options resubmit requests
	// added to the job's later attempts in this run.
	ResubmitExecutorOptions []string `json:"resubmit_executor_options,omitempty"`
	// Tags are the job's add --tag values.
	Tags map[string]string `json:"tags,omitempty"`
	// GPUs is the job's assumed fallback count.
	GPUs *int `json:"gpus,omitempty"`
	CPUs *int `json:"cpus,omitempty"`
	// Label is the label of the attempt the job shows (the one that
	// produced a carried result), and LabelError why its file cannot be
	// read.
	Label             string   `json:"label,omitempty"`
	LabelError        string   `json:"label_error,omitempty"`
	LogMode           string   `json:"log_mode,omitempty"`
	DependsOn         []string `json:"depends_on,omitempty"`
	DependsOnFinished []string `json:"depends_on_finished,omitempty"`
	// DependsOnTask and DependsOnTaskFinished are the job's task
	// dependencies as written; DependsOn and DependsOnFinished hold the
	// counterparts they resolved to.
	DependsOnTask         []string `json:"depends_on_task,omitempty"`
	DependsOnTaskFinished []string `json:"depends_on_task_finished,omitempty"`
	// Matrix places a matrix member in its group's grid.
	Matrix          *Matrix          `json:"matrix,omitempty"`
	Result          *model.JobResult `json:"result,omitempty"`
	Origin          *model.JobOrigin `json:"origin,omitempty"`
	Carried         bool             `json:"carried,omitempty"`
	ExecutionStatus string           `json:"execution_status"`
	AttemptDir      string           `json:"-"`
	// Environment is the job's own NAME=VALUE environment, matrix values
	// included, for the run report. The Web API leaves it out: values given
	// with --env may be secrets.
	Environment []string `json:"-"`
	SubmittedAt string   `json:"submitted_at,omitempty"`
	FinishedAt  string   `json:"finished_at,omitempty"`
	// Elapsed is how long the job ran, as `rotari jobs` shows it ("3m 05s");
	// set with the display times.
	Elapsed        string `json:"elapsed,omitempty"`
	SchedulerState string `json:"scheduler_state,omitempty"`
	Final          bool   `json:"final,omitempty"`
	// WaitReason and Wait explain why the job of an active run has not
	// started, as status and show do (runview.WaitSnapshot).
	WaitReason string        `json:"wait_reason,omitempty"`
	Wait       *runview.Wait `json:"wait,omitempty"`
	// waitSource is what the run's wait snapshot needs from this job; see
	// setWaits.
	waitSource *jobWaitSource
	// DiagnosisOutdated reports that Result's saved rule-based analysis was
	// produced by earlier diagnosis rules.
	DiagnosisOutdated bool `json:"diagnosis_outdated,omitempty"`
	// NoteLabels are the run's notes on this job, oldest first, each as
	// model.FormatRunNote describes it without the job, naming the attempt
	// when it is not the job's latest.
	NoteLabels []string `json:"note_labels,omitempty"`
	// prerequisites and finishedPrerequisites are the job IDs DependsOn and
	// DependsOnFinished resolved to, and arrayGroup the ID of the task's
	// array; BuildGraph reads them.
	prerequisites, finishedPrerequisites []string
	arrayGroup                           string
	// lineageStatus is the job's runview.LineageStatus for the run summary.
	lineageStatus string
	// startedAt is when the attempt SubmittedAt names started running
	// (jobstatus.StartedAt), which Elapsed is measured from.
	startedAt string
	// ran is where and for how long the shown attempt ran
	// (runview.Execution), nil for a carried result; the run summary counts
	// it per host.
	ran   *runlineage.Execution
	Usage UsageTotals `json:"usage"`
	// CarriedUsage measures the attempt a carried result came from, and
	// UsageError says why that attempt cannot be measured or found.
	CarriedUsage *jobstatus.Measurement `json:"carried_usage,omitempty"`
	UsageError   string                 `json:"usage_error,omitempty"`
}

type Attempt struct {
	ID string `json:"id"`
	// Number counts the job's attempts in the run from 1.
	Number          int              `json:"attempt_number"`
	Result          *model.JobResult `json:"result,omitempty"`
	ExecutionStatus string           `json:"execution_status"`
	// Hosts are the hosts this attempt ran on, from its own status file.
	Hosts []string `json:"hosts,omitempty"`
	// GPUs is the GPU count this attempt recorded, and GPUsSource where it
	// came from (jobstatus.AttemptFacts).
	GPUs       *int   `json:"gpus,omitempty"`
	GPUsSource string `json:"gpus_source,omitempty"`
	CPUs       *int   `json:"cpus,omitempty"`
	CPUsSource string `json:"cpus_source,omitempty"`
	// NodeAtStart and NodeAtFinish are how busy the attempt's node was as it
	// started and finished, absent when not recorded.
	NodeAtStart    *model.NodeLoad `json:"node_at_start,omitempty"`
	NodeAtFinish   *model.NodeLoad `json:"node_at_finish,omitempty"`
	StartedAt      string          `json:"started_at,omitempty"`
	SubmittedAt    string          `json:"submitted_at,omitempty"`
	FinishedAt     string          `json:"finished_at,omitempty"`
	Elapsed        string          `json:"elapsed,omitempty"`
	SchedulerState string          `json:"scheduler_state,omitempty"`
	// Label is the attempt's own label, and LabelError why its file
	// cannot be read.
	Label      string `json:"label,omitempty"`
	LabelError string `json:"label_error,omitempty"`
	// Source is the revision the attempt recorded as it was submitted, and
	// SourceError why its record cannot be read (jobstatus.AttemptFacts);
	// SourceLabel describes it as show -j does (model.AttemptSource.Label).
	Source      *model.AttemptSource `json:"source,omitempty"`
	SourceLabel string               `json:"source_label,omitempty"`
	SourceError string               `json:"source_error,omitempty"`
	// Usage measures the attempt (jobstatus.RunUsage), and UsageError says
	// why a started attempt cannot be measured.
	Usage      *jobstatus.Measurement `json:"usage,omitempty"`
	UsageError string                 `json:"usage_error,omitempty"`
	// Probes are the reports rotari probe saved in the attempt
	// (jobstatus.ReadProbes), ProbeVerdict sums them up
	// (jobstatus.ProbeVerdict), and ProbesError says why they cannot be read.
	Probes       []jobstatus.AttemptProbe `json:"probes,omitempty"`
	ProbeVerdict string                   `json:"probe_verdict,omitempty"`
	ProbesError  string                   `json:"probes_error,omitempty"`
}

type UsageTotals = jobstatus.UsageTotals

type QueueState struct {
	QueueName     string               `json:"project_name"`
	ConfigPath    string               `json:"config_path,omitempty"`
	ConfigSources []model.ConfigSource `json:"config_sources,omitempty"`
	Queue         model.Queue          `json:"queue"`
	Runs          []Run                `json:"runs"`
	RunCount      int                  `json:"run_count"`
	// RunOrder is every run of the project, newest first, in the shared run
	// order (state.RunsNewestFirst). Runs may hold only some of them; the
	// page orders and picks the latest run by this list.
	RunOrder        []string   `json:"run_order,omitempty"`
	Revision        string     `json:"revision,omitempty"`
	ActiveRuns      []RunOwner `json:"active_runs"`
	InterruptedRuns []RunOwner `json:"interrupted_runs"`
	// Singular ownership fields are populated only for one active run.
	RunnerPID       int    `json:"runner_pid,omitempty"`
	RunningRunID    string `json:"running_run_id,omitempty"`
	RunnerHost      string `json:"runner_host,omitempty"`
	RunnerStartedAt string `json:"runner_started_at,omitempty"`
	// Server is the persisted record of the project's supervisor, which
	// exists only while a run is starting or active.
	Server  ServerState   `json:"server"`
	Servers []ServerState `json:"servers"`
	// SourceGraph is set only in a static export; a live page asks for it.
	SourceGraph *SourceGraph `json:"source_graph,omitempty"`
}

type RunOwner struct {
	RunID     string `json:"run_id"`
	RunName   string `json:"run_name,omitempty"`
	PID       int    `json:"pid,omitempty"`
	Host      string `json:"host,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
}

type ServerState struct {
	PID           int    `json:"pid,omitempty"`
	PIDFileExists bool   `json:"pid_file_exists"`
	InstanceID    string `json:"instance_id,omitempty"`
}

type ConfigFile struct {
	Scope   string `json:"scope,omitempty"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

type State struct {
	BaseDir       string                  `json:"base_dir"`
	ConfigPath    string                  `json:"config_path,omitempty"`
	ConfigSources []model.ConfigSource    `json:"config_sources,omitempty"`
	Queues        []QueueState            `json:"projects"`
	Environments  []EnvironmentDefinition `json:"environments"`
	UpdatedAt     string                  `json:"updated_at"`
}

// Matrix is the part of a job's matrix provenance the Web UI needs to draw a
// grid. It omits the base environment, which may hold secrets.
type Matrix struct {
	GroupID    string                  `json:"group_id"`
	BaseName   string                  `json:"base_name,omitempty"`
	Dimensions []model.MatrixDimension `json:"dimensions"`
	Values     []model.MatrixValue     `json:"values"`
}
