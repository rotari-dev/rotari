package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
)

const logOnlyJobError = "--log-only requires --job-id, a job selector, or an attempt ID selecting one job or task, not a project, run, or whole array"

// logOnlyRun returns the run whose log of jobID --log-only prints. A job that
// was found in the queue has its log, if any, in the project's latest run.
func logOnlyRun(paths state.ProjectPaths, runID, jobID string, queued bool) (string, error) {
	if !queued {
		return resolve.RunID(paths, runID)
	}
	if latest, err := resolve.RunID(paths, model.Latest); err == nil {
		if _, found, err := resolve.JobInRun(paths, latest, jobID, false); err != nil {
			return "", err
		} else if found {
			return latest, nil
		}
	}
	return "", fmt.Errorf("job %q is queued and has no log yet", jobID)
}

// writeJobLog writes the log of a job's attempt and nothing else: its merged
// output, or the selected streams, stdout first. With a positive tail it
// writes the last tail lines of each. A job without a log is an error.
func writeJobLog(writer io.Writer, paths state.ProjectPaths, runID, jobID, attemptID, stream string, tail int) error {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return fmt.Errorf(runNotFoundMessage, runID)
	}
	if !state.IsValidPathElement(jobID) {
		return fmt.Errorf(jobNotFoundMessage, jobID, runID)
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return fmt.Errorf("failed to read run: %w", err)
	}
	queue, queueErr := files.Queue()
	if _, isArray := arrayCommandScope(queue.Commands, jobID); queueErr == nil && isArray {
		return errors.New(logOnlyJobError)
	}
	_, latestDir, err := state.LatestAttempt(runDir, jobID)
	if err != nil {
		return err
	}
	spec, inRun := runJobSpec(queue, queueErr, jobID, latestDir)
	if !inRun {
		return fmt.Errorf(jobNotFoundMessage, jobID, runID)
	}
	var dir string
	if attemptID != "" {
		dir, err = state.SpecificAttemptJobDir(runDir, jobID, attemptID)
	} else {
		dir, err = jobstatus.LogAttemptDir(paths.RunsDir, runID, jobID)
	}
	if err != nil {
		return err
	}
	logs, err := openLogs(dir, stream)
	if err != nil {
		return err
	}
	if len(logs) == 0 {
		return missingLogError(files, spec, dir, stream, attemptID)
	}
	defer func() {
		for _, log := range logs {
			_ = log.Close()
		}
	}()
	return copyLogs(writer, logs, tail)
}

// openLogs opens an attempt's merged output, or those of the selected
// streams that exist.
func openLogs(dir, stream string) ([]*os.File, error) {
	merged, err := os.Open(filepath.Join(dir, "output"))
	if err == nil {
		if stream != "both" {
			_ = merged.Close()
			return nil, fmt.Errorf("this job's log holds stdout and stderr together, so --stream %s cannot select one; add the job with --log-mode separate to keep them apart", stream)
		}
		return []*os.File{merged}, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var logs []*os.File
	for _, name := range selectedStreamNames(stream) {
		log, err := os.Open(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			for _, opened := range logs {
				_ = opened.Close()
			}
			return nil, err
		}
		logs = append(logs, log)
	}
	return logs, nil
}

// copyLogs writes the logs one after another. Only between two of them it adds
// a newline if the first has none at its end, so that their lines stay apart.
func copyLogs(writer io.Writer, logs []*os.File, tail int) error {
	last := &lastByteWriter{writer: writer, last: '\n'}
	for _, log := range logs {
		var source io.Reader = log
		if tail > 0 {
			data, err := io.ReadAll(log)
			if err != nil {
				return err
			}
			source = bytes.NewReader(lastLines(data, tail))
		}
		if last.last != '\n' {
			source = io.MultiReader(bytes.NewReader([]byte("\n")), source)
		}
		if _, err := io.Copy(last, source); err != nil {
			return err
		}
	}
	return nil
}

type lastByteWriter struct {
	writer io.Writer
	last   byte
}

func (writer *lastByteWriter) Write(data []byte) (int, error) {
	if len(data) > 0 {
		writer.last = data[len(data)-1]
	}
	return writer.writer.Write(data)
}

// missingLogError says why a job of the run has no log.
func missingLogError(files state.RunSnapshot, spec model.JobSpec, dir, stream, attemptID string) error {
	kind := "log"
	if stream != "both" {
		kind = stream + " log"
	}
	name := spec.ID
	if attemptID != "" {
		name = attemptID
	}
	why := "it has not started, or has written none yet"
	if attemptID == "" {
		result, recorded := jobstatus.RecordedResults(files)[spec.ID]
		resolved := jobstatus.ResolveAttempt(jobstatus.ReadAttempt(jsonStore(), dir), true, result, recorded)
		if reason := resolved.Outcome(spec).RecordedOnlyByRun(); reason != "" {
			why = reason
		} else if resolved.Finished() {
			why = "it ended as " + resolved.DisplayStatus(spec)
		}
	}
	return fmt.Errorf("job %q has no %s: %s", name, kind, why)
}
