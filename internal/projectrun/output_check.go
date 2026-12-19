package projectrun

import (
	"errors"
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
// checked them, gives the job the searches its wrapper makes for them, and
// adds their literal directories to the job's watched directories after the
// run's, so overwrite warnings cover them. $ROTARI_JOB_DIR names each
// attempt's own directory, which is not known yet: the searches leave it to
// the wrapper, and the watched directories use the job's directory in
// runDir, which holds every attempt's; classifyOutputCheck expands it again
// for the attempt it judges.
func prepareOutputWatches(runDir string, job *model.JobSpec, runWatchDirs []string) error {
	if len(job.ExpectWritten)+len(job.RequireWritten) == 0 {
		return nil
	}
	searched, err := written.ExpandDeclarations(*job, "")
	if err != nil {
		return err
	}
	searches, err := written.OutputSearches(searched)
	if err != nil {
		return fmt.Errorf("job %s: %w", job.ID, err)
	}
	job.OutputSearches = searches
	jobDir, err := state.SafeJoin(runDir, job.ID)
	if err != nil {
		return err
	}
	declared, err := written.ExpandDeclarations(*job, jobDir)
	if err != nil {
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
func (runner Runner) classifyOutputCheck(paths state.ProjectPaths, runID, runDir string, job model.JobSpec, result model.JobResult) model.JobResult {
	if len(job.ExpectWritten)+len(job.RequireWritten) == 0 || result.ExitCode != 0 || result.OutcomeUnknown {
		return result
	}
	attemptDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return failRequiredOutputCheck(result, job, nil, fmt.Errorf("resolve attempt directory: %w", err))
	}
	outputCheckPath := filepath.Join(attemptDir, model.OutputCheckFileName)
	var check model.OutputCheck
	if err := runner.Store.ReadJSON(outputCheckPath, &check); err == nil {
		return applyOutputCheckResult(result, job, check)
	} else if !errors.Is(err, os.ErrNotExist) {
		return failRequiredOutputCheck(result, job, nil, fmt.Errorf("read output check: %w", err))
	}
	declared, err := written.ExpandDeclarations(job, attemptDir)
	if err != nil {
		return failRequiredOutputCheck(result, job, nil, err)
	}
	check = written.Judge(attemptDir, job.WorkingDirectory, job.ExpectWritten, job.RequireWritten, declared)
	result = applyOutputCheckResult(result, job, check)
	err = runner.withOwnership(paths, runID, func() error {
		if err := os.MkdirAll(attemptDir, state.DirectoryMode()); err != nil {
			return fmt.Errorf("create output verdict directory: %w", err)
		}
		if err := state.WriteJSON(outputCheckPath, check); err != nil {
			return fmt.Errorf("record output check: %w", err)
		}
		return nil
	})
	if errors.Is(err, ErrCoordinatorStopped) {
		return result
	}
	if err != nil {
		runner.warnf("failed to record output check for job %s: %v", job.ID, err)
		return failRequiredOutputCheck(result, job, check.MissingRequired, err)
	}
	return result
}

func applyOutputCheckResult(result model.JobResult, job model.JobSpec, check model.OutputCheck) model.JobResult {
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
