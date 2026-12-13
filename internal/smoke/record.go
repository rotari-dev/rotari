package smoke

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/pathglob"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// Record is a smoke run's record, kept in its run directory: what it tried,
// and once its jobs ended, each one's verdict.
type Record struct {
	// SourceProject is the project whose run was tried.
	SourceProject string   `json:"source_project"`
	Settings      Settings `json:"settings"`
	ThenRun       bool     `json:"then_run,omitempty"`
	// Finished reports that the jobs ended and Jobs holds their verdicts.
	Finished bool `json:"finished"`
	// Passed reports that every job passed.
	Passed bool         `json:"passed"`
	Jobs   []JobVerdict `json:"jobs,omitempty"`
	// Error is why the jobs could not be judged.
	Error string `json:"error,omitempty"`
	// ThenRunID is the real run ThenRun started, and ThenRunError why it
	// could not start.
	ThenRunID    string `json:"then_run_id,omitempty"`
	ThenRunError string `json:"then_run_error,omitempty"`
}

// JobVerdict is whether one trial job passed: it succeeded within its
// timeout and wrote a file matching each expect_written pattern.
type JobVerdict struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Passed    bool   `json:"passed"`
	Status    string `json:"status"`
	ExitCode  *int   `json:"exit_code,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`
	// Logs are the paths of the attempt's output files.
	Logs []string `json:"logs,omitempty"`
	// FailureKind, Cause, Suggestion, and Evidence say why a failed or
	// blocked job failed, as the run's failure groups do.
	FailureKind string `json:"failure_kind,omitempty"`
	Cause       string `json:"cause,omitempty"`
	Suggestion  string `json:"suggestion,omitempty"`
	Evidence    string `json:"evidence,omitempty"`
	// MissingWritten are the expect_written patterns no written file
	// matched, and WrittenNote why the written files are incomplete.
	MissingWritten []string `json:"missing_written,omitempty"`
	WrittenNote    string   `json:"written_note,omitempty"`
}

// Passed reports whether every verdict passed.
func Passed(verdicts []JobVerdict) bool {
	if len(verdicts) == 0 {
		return false
	}
	for _, verdict := range verdicts {
		if !verdict.Passed {
			return false
		}
	}
	return true
}

// ReadRecord reads the record in runDir, nil when the run is no smoke run.
func ReadRecord(runDir string) (*Record, error) {
	path, err := state.ValidatedStateFile(runDir, state.SmokeFileName)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return &record, nil
}

// WriteRecord replaces the record in runDir.
func WriteRecord(store state.Store, runDir string, record Record) error {
	path, err := state.ValidatedStateFile(runDir, state.SmokeFileName)
	if err != nil {
		return err
	}
	return store.WriteJSON(path, record)
}

// Evaluate judges each job of a finished trial run in runDir, tried with
// settings. workingDirs holds each job's working directory, against which
// relative expect_written patterns match.
func Evaluate(run runlineage.Run, runDir string, workingDirs map[string]string, settings Settings) []JobVerdict {
	patterns := settings.ExpectWritten
	verdicts := make([]JobVerdict, 0, len(run.Jobs))
	for _, job := range run.Jobs {
		verdict := JobVerdict{ID: job.Spec.ID, Name: job.Spec.Name, Status: job.Status, AttemptID: job.Result.AttemptID}
		if job.Status == runlineage.StatusSuccess || job.Status == runlineage.StatusFailed {
			exitCode := job.Result.ExitCode
			verdict.ExitCode = &exitCode
		}
		if failure, ok := runlineage.Failure(job); ok {
			verdict.FailureKind, verdict.Cause, verdict.Suggestion, verdict.Evidence = failure.Kind, failure.Cause, trialSuggestion(failure, settings), failure.Evidence
		}
		attemptDir := ""
		if verdict.AttemptID != "" {
			if dir, err := state.AttemptJobDir(runDir, model.JobSpec{ID: job.Spec.ID, AttemptID: verdict.AttemptID}); err == nil {
				attemptDir = dir
				verdict.Logs = logFiles(dir)
			}
		}
		verdict.Passed = job.Status == runlineage.StatusSuccess
		if verdict.Passed && len(patterns) > 0 {
			verdict.MissingWritten, verdict.WrittenNote = missingWritten(attemptDir, workingDirs[job.Spec.ID], patterns)
			verdict.Passed = len(verdict.MissingWritten) == 0
		}
		verdicts = append(verdicts, verdict)
	}
	return verdicts
}

// trialSuggestion returns the fix for a trial job's failure. The real
// run's fixes for what rotari itself stopped would point at retrying or
// changing the trial, which a smoke run replaces on its next try.
func trialSuggestion(failure runlineage.JobFailure, settings Settings) string {
	switch failure.Kind {
	case model.FailureKindTimeout:
		if settings.Timeout != "" {
			return "The smoke timeout stopped the job. Raise it with --smoke-timeout or the [smoke] timeout if the trial needs longer, or shorten the trial with smoke env."
		}
	case model.FailureKindCancelled:
		return "A cancel stopped the trial. Run rotari run --smoke again to try it."
	case model.FailureKindBlocked:
		return "The job never ran because a dependency failed in the trial. Fix that dependency and run rotari run --smoke again."
	}
	return failure.Suggestion
}

func logFiles(attemptDir string) []string {
	var logs []string
	for _, name := range []string{"output", state.StdoutFileName, state.StderrFileName} {
		path, err := state.ValidatedStateFile(attemptDir, name)
		if err != nil {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			logs = append(logs, path)
			if name == "output" {
				break
			}
		}
	}
	return logs
}

// missingWritten returns the patterns that none of the files the attempt
// in attemptDir wrote matches, with a note when its listing is incomplete.
func missingWritten(attemptDir, workingDir string, patterns []string) ([]string, string) {
	var listed []string
	note := ""
	if attemptDir == "" {
		note = "the job has no attempt whose written files could be read"
	} else {
		paths, limitReached, ok, err := written.ReadListing(filepath.Join(attemptDir, state.WrittenFileName))
		switch {
		case err != nil:
			note = fmt.Sprintf("cannot read the files the job wrote: %v", err)
		case !ok:
			note = "the job left no list of the files it wrote"
		case limitReached:
			note = fmt.Sprintf("the job wrote more than %d files; only the first %d were checked", state.WrittenLimit, state.WrittenLimit)
		}
		listed = paths
	}
	bases := []string{}
	if workingDir != "" {
		bases = append(bases, filepath.Clean(workingDir))
		if resolved, err := filepath.EvalSymlinks(workingDir); err == nil && resolved != bases[0] {
			bases = append(bases, resolved)
		}
	}
	var missing []string
	for _, pattern := range patterns {
		if !matchesAny(pattern, listed, bases) {
			missing = append(missing, pattern)
		}
	}
	return missing, note
}

func matchesAny(pattern string, listed, bases []string) bool {
	absolute := strings.HasPrefix(pattern, "/")
	expanded, err := expandPattern(pattern)
	if err != nil {
		return false
	}
	for _, path := range listed {
		var names []string
		if absolute {
			names = []string{strings.TrimPrefix(filepath.ToSlash(path), "/")}
		} else {
			for _, base := range bases {
				if relative, err := filepath.Rel(base, path); err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
					names = append(names, filepath.ToSlash(relative))
				}
			}
		}
		for _, name := range names {
			for _, candidate := range expanded {
				if pathglob.Match(candidate, name) {
					return true
				}
			}
		}
	}
	return false
}
