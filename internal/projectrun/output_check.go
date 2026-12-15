package projectrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

func hasOutputDeclarations(jobs []model.JobSpec) bool {
	for _, job := range jobs {
		if len(job.ExpectWritten) > 0 || len(job.RequireWritten) > 0 {
			return true
		}
	}
	return false
}

// prepareOutputWatches expands job's output declarations, as PlanRun
// checked them, and adds the directories they need to the job's watched
// directories after the run's. $ROTARI_JOB_DIR names each attempt's own
// directory, which is not known yet, so it is expanded here to the job's
// directory in runDir, which holds every attempt's; classifyOutputCheck
// expands it again for the attempt it judges.
func prepareOutputWatches(runDir string, job *model.JobSpec, runWatchDirs []string) error {
	if len(job.ExpectWritten)+len(job.RequireWritten) == 0 {
		return nil
	}
	jobDir, err := state.SafeJoin(runDir, job.ID)
	if err != nil {
		return err
	}
	declared, err := written.ExpandDeclarations(*job, jobDir)
	if err != nil {
		return err
	}
	if err := checkCoveredDeclarations(job.ID, declared, runWatchDirs, job.WorkingDirectory); err != nil {
		return err
	}
	directories, _ := declared.WatchDirectories()
	watchDirs := append([]string(nil), runWatchDirs...)
	seen := make(map[string]bool, len(watchDirs))
	for _, dir := range watchDirs {
		seen[filepath.Clean(dir)] = true
	}
	for _, directory := range directories {
		if !seen[directory] {
			watchDirs = append(watchDirs, directory)
			seen[directory] = true
		}
	}
	job.WatchedDirs = watchDirs
	return nil
}

// classifyOutputCheck judges an attempt's declared outputs, expanded as
// PlanRun checked them with $ROTARI_JOB_DIR as the attempt's directory,
// records the verdict beside the attempt, and applies it to the result: a
// missing required output fails the attempt.
func (runner Runner) classifyOutputCheck(runDir string, job model.JobSpec, result model.JobResult) model.JobResult {
	if len(job.ExpectWritten)+len(job.RequireWritten) == 0 || result.ExitCode != 0 || result.OutcomeUnknown {
		return result
	}
	attemptDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return failRequiredOutputCheck(result, job, nil, fmt.Errorf("resolve attempt directory: %w", err))
	}
	declared, err := written.ExpandDeclarations(job, attemptDir)
	if err != nil {
		return failRequiredOutputCheck(result, job, nil, err)
	}
	check := written.Judge(attemptDir, job.WorkingDirectory, job.ExpectWritten, job.RequireWritten, declared)
	if len(check.MissingRequired) > 0 {
		result.ExitCode = 1
		result.RequiredWrittenMissing = append([]string(nil), check.MissingRequired...)
		result.Error = "required output missing: " + strings.Join(check.MissingRequired, ", ")
		if check.Error != "" {
			result.Error += " (" + check.Error + ")"
		}
	}
	result.MissingWritten = append([]string(nil), check.MissingExpected...)
	if check.Error != "" {
		result.WrittenError = check.Error
	}
	if err := os.MkdirAll(attemptDir, state.DirectoryMode()); err != nil {
		return failRequiredOutputCheck(result, job, check.MissingRequired, fmt.Errorf("create output verdict directory: %w", err))
	}
	if err := state.WriteJSON(filepath.Join(attemptDir, model.OutputCheckFileName), check); err != nil {
		runner.logf("WARNING: failed to record output check for job %s: %v", job.ID, err)
		return failRequiredOutputCheck(result, job, check.MissingRequired, fmt.Errorf("record output check: %w", err))
	}
	return result
}

func failRequiredOutputCheck(result model.JobResult, job model.JobSpec, missing []string, err error) model.JobResult {
	result.WrittenError = err.Error()
	if len(job.RequireWritten) == 0 {
		return result
	}
	if len(missing) == 0 {
		missing = append([]string(nil), job.RequireWritten...)
	}
	result.ExitCode = 1
	result.RequiredWrittenMissing = append([]string(nil), missing...)
	result.Error = "required output could not be verified: " + err.Error()
	return result
}
