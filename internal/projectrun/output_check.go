package projectrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/artifact"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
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

func prepareOutputWatches(runDir string, job *model.JobSpec, runWatchDirs []string, names run.EnvironmentNames) error {
	patterns := append(append([]string(nil), job.ExpectWritten...), job.RequireWritten...)
	if len(patterns) == 0 {
		return nil
	}
	variables := make(map[string]string)
	for _, entry := range job.Environment {
		name, value, ok := strings.Cut(entry, "=")
		if ok {
			variables[name] = value
		}
	}
	if job.ArrayTaskID != nil && names.ArrayTaskID != "" {
		variables[names.ArrayTaskID] = fmt.Sprint(*job.ArrayTaskID)
	}
	jobDir, err := state.SafeJoin(runDir, job.ID)
	if err != nil {
		return err
	}
	if names.JobDir != "" {
		variables[names.JobDir] = jobDir
	}
	patterns = artifact.ExpandDeclaredPaths(patterns, variables)
	watchDirs := append([]string(nil), runWatchDirs...)
	seen := make(map[string]bool, len(watchDirs))
	for _, dir := range watchDirs {
		seen[filepath.Clean(dir)] = true
	}
	for _, pattern := range patterns {
		directory := written.DeclaredDirectory(pattern)
		if directory == "." {
			if !hasCoveringWatchDir(runWatchDirs, directory, job.WorkingDirectory) {
				return fmt.Errorf("job %s output pattern %q has no directory prefix; add a covering --watch-dir (such as --watch-dir .)", job.ID, pattern)
			}
			continue
		}
		cleaned := filepath.Clean(directory)
		if !seen[cleaned] {
			watchDirs = append(watchDirs, cleaned)
			seen[cleaned] = true
		}
	}
	job.WatchedDirs = watchDirs
	return nil
}

func (runner Runner) classifyOutputCheck(runDir string, job model.JobSpec, result model.JobResult) model.JobResult {
	if len(job.ExpectWritten)+len(job.RequireWritten) == 0 || result.ExitCode != 0 || result.OutcomeUnknown {
		return result
	}
	attemptDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return failRequiredOutputCheck(result, job, nil, fmt.Errorf("resolve attempt directory: %w", err))
	}
	variables := make(map[string]string)
	for _, entry := range job.Environment {
		name, value, ok := strings.Cut(entry, "=")
		if ok {
			variables[name] = value
		}
	}
	expandedExpected := artifact.ExpandDeclaredPaths(job.ExpectWritten, variables)
	expandedRequired := artifact.ExpandDeclaredPaths(job.RequireWritten, variables)
	patterns := append(append([]string(nil), expandedExpected...), expandedRequired...)
	missing, checkErr := written.CheckExpected(attemptDir, job.WorkingDirectory, patterns)
	missingCounts := make(map[string]int, len(missing))
	for _, pattern := range missing {
		missingCounts[pattern]++
	}
	check := model.OutputCheck{}
	for index, pattern := range expandedExpected {
		if missingCounts[pattern] > 0 {
			check.MissingExpected = append(check.MissingExpected, job.ExpectWritten[index])
			missingCounts[pattern]--
		}
	}
	for index, pattern := range expandedRequired {
		if missingCounts[pattern] > 0 {
			check.MissingRequired = append(check.MissingRequired, job.RequireWritten[index])
			missingCounts[pattern]--
		}
	}
	if checkErr != nil {
		check.Error = checkErr.Error()
		if len(job.RequireWritten) > 0 {
			check.MissingRequired = append([]string(nil), job.RequireWritten...)
		}
	}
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
