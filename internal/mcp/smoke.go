package mcp

import (
	"errors"
	"fmt"

	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

// SmokePreviewOutput is the trial a smoke run would run first. It leaves
// out the trial's settings, whose environment values and executor options
// MCP does not show.
type SmokePreviewOutput struct {
	Project string   `json:"project" jsonschema:"project the smoke run runs in: the project's name with .smoke appended"`
	Try     []string `json:"try" jsonschema:"IDs of the jobs the trial would run: copies of the jobs the run would execute"`
	ThenRun bool     `json:"then_run,omitempty" jsonschema:"the real run starts in the project once every trial job passed"`
}

// SmokeOutput is a smoke run's verdicts as MCP shows them: with the log
// paths' basedir hidden, no trial settings, and redacted evidence.
type SmokeOutput struct {
	SourceProject string           `json:"source_project" jsonschema:"project whose run the smoke run tries"`
	ThenRun       bool             `json:"then_run,omitempty" jsonschema:"the real run starts once every trial job passed"`
	Finished      bool             `json:"finished" jsonschema:"the trial's jobs were judged; false while the smoke run runs or when it ended before judging"`
	Passed        bool             `json:"passed" jsonschema:"every trial job passed"`
	Error         string           `json:"error,omitempty" jsonschema:"why the trial could not be judged"`
	Jobs          []SmokeJobOutput `json:"jobs,omitempty"`
	ThenRunID     string           `json:"then_run_id,omitempty" jsonschema:"the real run then_run started; follow it with rotari_wait_run"`
	ThenRunError  string           `json:"then_run_error,omitempty" jsonschema:"why the real run did not start although every job passed"`
}

type SmokeJobOutput struct {
	ID             string   `json:"id"`
	Name           string   `json:"name,omitempty"`
	Passed         bool     `json:"passed" jsonschema:"the job exited 0 within the smoke timeout and wrote a file matching each expect_written pattern"`
	Status         string   `json:"status"`
	ExitCode       *int     `json:"exit_code,omitempty"`
	AttemptID      string   `json:"attempt_id,omitempty" jsonschema:"attempt to inspect with rotari_get_job_info"`
	Logs           []string `json:"logs,omitempty" jsonschema:"attempt log paths with the registered state directory replaced by BASEDIR"`
	Cause          string   `json:"cause,omitempty"`
	Suggestion     string   `json:"suggestion,omitempty"`
	Evidence       string   `json:"evidence,omitempty"`
	MissingWritten []string `json:"missing_written,omitempty" jsonschema:"expect_written patterns no file the job wrote matched"`
	WrittenNote    string   `json:"written_note,omitempty" jsonschema:"why the files the job wrote could not be checked"`
}

func smokeOutput(record *smoke.Record, baseDir string) *SmokeOutput {
	if record == nil {
		return nil
	}
	output := &SmokeOutput{
		SourceProject: record.SourceProject, ThenRun: record.ThenRun, Finished: record.Finished, Passed: record.Passed,
		Error: report.RedactPatterns(record.Error), ThenRunID: record.ThenRunID, ThenRunError: report.RedactPatterns(record.ThenRunError),
	}
	for _, job := range record.Jobs {
		var logs []string
		for _, path := range job.Logs {
			logs = append(logs, hideBaseDir(path, baseDir))
		}
		missing := make([]string, len(job.MissingWritten))
		for index, pattern := range job.MissingWritten {
			missing[index] = report.RedactPatterns(pattern)
		}
		if len(missing) == 0 {
			missing = nil
		}
		output.Jobs = append(output.Jobs, SmokeJobOutput{
			ID: job.ID, Name: job.Name, Passed: job.Passed, Status: job.Status, ExitCode: job.ExitCode, AttemptID: job.AttemptID,
			Logs:  logs,
			Cause: job.Cause, Suggestion: job.Suggestion, Evidence: report.RedactPatterns(job.Evidence),
			MissingWritten: missing, WrittenNote: report.RedactPatterns(job.WrittenNote),
		})
	}
	return output
}

// runSmokeOutput returns the verdicts of paths' run runID, nil for a run
// that is no smoke run.
func runSmokeOutput(paths state.ProjectPaths, runID string) (*SmokeOutput, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return nil, err
	}
	record, err := smoke.ReadRecord(runDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read the smoke record of run %s: %s", runID, report.RedactPatterns(err.Error()))
	}
	return smokeOutput(record, paths.BaseDir), nil
}

// smokeSettings returns the [smoke] settings of paths' project for a smoke
// run started over MCP in cwd, which watches watchDirs.
func (tools writeTools) smokeSettings(paths state.ProjectPaths, cwd string, watchDirs []string) (smoke.Settings, error) {
	if tools.options.SmokeSettings == nil {
		return smoke.Settings{}, errors.New("this MCP server cannot start smoke runs")
	}
	settings, err := tools.options.SmokeSettings(paths, cwd)
	if err != nil {
		return smoke.Settings{}, err
	}
	if len(settings.ExpectWritten) > 0 && len(watchDirs) == 0 {
		return smoke.Settings{}, errors.New("the [smoke] expect_written patterns check the files jobs wrote in watched directories; pass watch_dirs, as rotari run --smoke --watch-dir DIR does")
	}
	return settings, settings.Validate(len(watchDirs) > 0)
}

// planSmoke plans input's trial of request in paths' project.
func (tools writeTools) planSmoke(paths state.ProjectPaths, request projectrun.PlanRequest, ifRevision, cwd string) (smoke.Trial, smoke.Settings, error) {
	settings, err := tools.smokeSettings(paths, cwd, request.WatchDirs)
	if err != nil {
		return smoke.Trial{}, smoke.Settings{}, err
	}
	trial, err := smoke.Plan(tools.runner(), paths, request, ifRevision, settings)
	return trial, settings, err
}
