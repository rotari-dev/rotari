package projectrun

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// writtenRecorder adds the files each job's final attempt wrote in the run's
// watched directories to the basedir's index, and sets the result's
// overlaps with other jobs' attempts. It never changes the job's outcome.
type writtenRecorder struct {
	indexDir, project, runID string
	// fingerprints maps each job ID to its definition's fingerprint.
	fingerprints map[string]string
	expected     []string
	store        state.Store
	now          func() time.Time
}

// newWrittenRecorder records into indexDir, relative to the basedir, or
// state.WrittenIndexDirName when it is empty.
func newWrittenRecorder(paths state.ProjectPaths, runID string, queue model.Queue, store state.Store, indexDir string, expected []string) (*writtenRecorder, error) {
	if indexDir == "" {
		indexDir = state.WrittenIndexDirName
	}
	if filepath.IsAbs(indexDir) || state.ValidateStatePath(indexDir) != nil {
		return nil, fmt.Errorf("invalid written-files index directory %q", indexDir)
	}
	jobs, err := model.QueueFingerprintJobs(queue)
	if err != nil {
		return nil, err
	}
	fingerprints := make(map[string]string, len(jobs))
	for _, job := range jobs {
		fingerprints[job.ID] = job.Fingerprint
	}
	baseDir, err := filepath.Abs(paths.BaseDir)
	if err != nil {
		return nil, err
	}
	return &writtenRecorder{indexDir: filepath.Join(baseDir, indexDir), project: paths.ProjectName, runID: runID, fingerprints: fingerprints, expected: expected, store: store, now: time.Now}, nil
}

// finished records the listing of job's latest attempt, in runDir, into
// result. An attempt without a listing, which never started, is skipped.
func (recorder *writtenRecorder) finished(runDir string, job model.JobSpec, result *model.JobResult) {
	if recorder == nil {
		return
	}
	overlaps, omitted, err := recorder.record(runDir, job, *result)
	result.WrittenOverlaps, result.WrittenOverlapsOmitted = overlaps, omitted
	if len(recorder.expected) > 0 && model.ResultStatus(*result, true) == model.StatusSuccess {
		attemptDir, checkErr := state.LatestAttemptJobDir(runDir, job.ID)
		if checkErr == nil {
			check := written.JudgeWatched(attemptDir, job.WorkingDirectory, recorder.expected)
			result.MissingWritten = append(result.MissingWritten, check.MissingExpected...)
			if check.Error != "" {
				checkErr = errors.New(check.Error)
			}
		}
		err = errors.Join(err, checkErr)
	}
	if err != nil {
		result.WrittenError = err.Error()
	}
}

func (recorder *writtenRecorder) record(runDir string, job model.JobSpec, result model.JobResult) ([]model.WrittenOverlap, int, error) {
	attemptDir, err := state.LatestAttemptJobDir(runDir, job.ID)
	if err != nil {
		return nil, 0, err
	}
	paths, limitReached, ok, err := written.ReadListing(filepath.Join(attemptDir, state.WrittenFileName))
	if err != nil {
		return nil, 0, fmt.Errorf("read the files the attempt wrote: %w", err)
	}
	if !ok {
		return nil, 0, nil
	}
	status, _ := executor.LoadWrapperStatus(recorder.store, filepath.Join(attemptDir, "status.json"))
	startedAt, startErr := time.Parse(time.RFC3339, status.StartedAt)
	finishedAt, finishErr := time.Parse(time.RFC3339, status.FinishedAt)
	if startErr != nil || finishErr != nil {
		return nil, 0, fmt.Errorf("files written not compared: the attempt's start and end times are not recorded")
	}
	attemptID := result.AttemptID
	if attemptID == "" {
		attemptID = job.AttemptID
	}
	overlaps, omitted, err := written.Record(recorder.indexDir, written.Attempt{
		Project: recorder.project, RunID: recorder.runID, JobID: job.ID, JobName: job.Name, AttemptID: attemptID,
		Fingerprint: recorder.fingerprints[job.ID], StartedAt: startedAt, FinishedAt: finishedAt, Paths: paths,
	}, recorder.now())
	if err != nil {
		return nil, 0, err
	}
	if limitReached {
		return overlaps, omitted, fmt.Errorf("only the first %d files the attempt wrote were recorded and compared", state.WrittenLimit)
	}
	return overlaps, omitted, nil
}
