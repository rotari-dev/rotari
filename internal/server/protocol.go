package server

import (
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/smoke"
)

// OpRun is the only request: the run a supervisor was started for.
const OpRun = "run"

func IsKnownOperation(op string) bool {
	return op == OpRun
}

type Request struct {
	Op                       string `json:"op"`
	QueueName                string `json:"project_name,omitempty"`
	ContinueRunID            string `json:"continue_run_id,omitempty"`
	ExpectedRecoveryRevision string `json:"expected_recovery_revision,omitempty"`
	AssumeStopped            bool   `json:"assume_stopped,omitempty"`
	AcceptEnvironmentChange  bool   `json:"accept_environment_change,omitempty"`
	LocalConcurrency         int    `json:"local_concurrency,omitempty"`
	BatchMaxActive           int    `json:"batch_max_active,omitempty"`
	// TotalConcurrency bounds all the run's running jobs; 0 is none.
	TotalConcurrency int `json:"total_concurrency,omitempty"`
	// TagConcurrency bounds, for each tag key, the run's running jobs of
	// each value of that tag.
	TagConcurrency     map[string]int          `json:"tag_concurrency,omitempty"`
	ExecutorSettings   executor.RunSettingsMap `json:"executor_settings,omitempty"`
	ConcurrencySources map[string]string       `json:"concurrency_sources,omitempty"`
	Retry              int                     `json:"retry,omitempty"`
	// RetryOn and NoRetryOn are the run's retry conditions for jobs
	// without their own; see jobfilter.RetryRule.
	RetryOn   []string `json:"retry_on,omitempty"`
	NoRetryOn []string `json:"no_retry_on,omitempty"`
	RunName   string   `json:"run_name,omitempty"`
	// Note is why the run is made, recorded as its first note.
	Note             string                    `json:"note,omitempty"`
	CWD              string                    `json:"cwd,omitempty"`
	ConfigPath       string                    `json:"config_path,omitempty"`
	FileConfig       *model.FileConfigSnapshot `json:"file_config,omitempty"`
	Async            bool                      `json:"async,omitempty"`
	DisconnectAction string                    `json:"disconnect_action,omitempty"`
	ClientSessionID  string                    `json:"client_session_id,omitempty"`
	// HintLocation is how the requesting CLI renders the location options of
	// commands it prints for this project (CLI-22); empty names --basedir.
	HintLocation string `json:"hint_location,omitempty"`
	// LaunchOrigin is the process that ran the requesting rotari command.
	LaunchOrigin *model.LaunchOrigin `json:"launch_origin,omitempty"`
	// StartedBy is the interface and actor label of the requester.
	StartedBy       *model.StartedBy     `json:"started_by,omitempty"`
	Quiet           bool                 `json:"quiet,omitempty"`
	Executor        string               `json:"executor,omitempty"`
	ExecutorOptions []string             `json:"executor_options,omitempty"`
	Environment     model.RunEnvironment `json:"environment"`
	EnvironmentSet  []string             `json:"environment_set,omitempty"`
	// Notify is the run's model.RunContext.Notify.
	Notify string `json:"notify,omitempty"`
	// SaveEnvironment keeps the inherited environment's values until the run
	// is finished, for continuing it.
	SaveEnvironment bool `json:"save_environment,omitempty"`
	// WatchDirs are the directories whose files each job's attempt changed
	// are recorded; see model.ValidateWatchDirs.
	WatchDirs     []string `json:"watch_dirs,omitempty"`
	ExpectWritten []string `json:"expect_written,omitempty"`
	JobIDs        []string `json:"job_ids,omitempty"`
	Selection     string   `json:"selection,omitempty"`
	// ScopeStage and ScopeMatrix narrow Selection to one stage or matrix, and
	// Filter narrows it further.
	ScopeStage   string           `json:"scope_stage,omitempty"`
	ScopeMatrix  string           `json:"scope_matrix,omitempty"`
	Filter       jobfilter.Filter `json:"filter"`
	SourceRunID  string           `json:"source_run_id,omitempty"`
	SourcePolicy string           `json:"source_policy,omitempty"`
	// SourceRunExplicit distinguishes a caller-chosen saved run from a source
	// inferred from the project's latest settled run.
	SourceRunExplicit bool `json:"source_run_explicit,omitempty"`
	// SourceProject, when it names another project, holds SourceRunID.
	SourceProject      string   `json:"source_project,omitempty"`
	CopyAttempts       bool     `json:"copy_attempts,omitempty"`
	CopyJobIDs         []string `json:"copy_job_ids,omitempty"`
	UseResubmitOptions bool     `json:"use_resubmit_options,omitempty"`
	PartialArray       bool     `json:"partial_array,omitempty"`
	MatchBy            string   `json:"match_by,omitempty"`
	// IfRevision, when set, starts the run only if the project is still at
	// this revision; see project.Guard.
	IfRevision      string `json:"if_revision,omitempty"`
	OptionsRevision string `json:"options_revision,omitempty"`
	// Smoke, when set, makes the run a trial of Smoke.Project's planned run
	// in QueueName, its smoke project; the other fields select and configure
	// the real run as they would without it.
	Smoke *smoke.Request `json:"smoke,omitempty"`
}

// QueueBypass describes a saved run used instead of a non-empty next queue.
type QueueBypass struct {
	SourceRunID       string `json:"source_run_id,omitempty"`
	BypassedQueueJobs int    `json:"bypassed_queue_jobs,omitempty"`
}

type Response struct {
	QueueBypass
	OK bool `json:"ok"`
	// Level marks a progress response that reports a problem; see
	// model.ProgressEvent.Level.
	Level     string `json:"level,omitempty"`
	Message   string `json:"message,omitempty"`
	PID       int    `json:"pid,omitempty"`
	Protocol  int    `json:"protocol,omitempty"`
	ExitCode  int    `json:"exit_code,omitempty"`
	Accepted  bool   `json:"accepted,omitempty"`
	Notice    string `json:"notice,omitempty"`
	Progress  bool   `json:"progress,omitempty"`
	JobID     string `json:"job_id,omitempty"`
	Completed int    `json:"completed,omitempty"`
	Total     int    `json:"total,omitempty"`
	Succeeded int    `json:"succeeded,omitempty"`
	Failed    int    `json:"failed,omitempty"`
	// RunID is the run accepted by either a synchronous or asynchronous request.
	RunID           string   `json:"run_id,omitempty"`
	InterruptedRuns []string `json:"interrupted_runs,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
}
