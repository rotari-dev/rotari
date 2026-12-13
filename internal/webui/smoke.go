package webui

import (
	"github.com/rotari-dev/rotari/internal/smoke"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// loadWebSmokeRun reads the smoke record in runDir for the run page, nil
// when the run is no smoke run.
func loadWebSmokeRun(runDir string) (*webprojection.SmokeRun, error) {
	record, err := smoke.ReadRecord(runDir)
	if err != nil || record == nil {
		return nil, err
	}
	run := &webprojection.SmokeRun{
		SourceProject: record.SourceProject, ThenRun: record.ThenRun,
		Finished: record.Finished, Passed: record.Passed, Error: record.Error,
		ThenRunID: record.ThenRunID, ThenRunError: record.ThenRunError,
	}
	for _, verdict := range record.Jobs {
		run.Jobs = append(run.Jobs, webprojection.SmokeJob{
			ID: verdict.ID, Name: verdict.Name, Passed: verdict.Passed, Status: verdict.Status,
			Cause: verdict.Cause, Suggestion: verdict.Suggestion,
			MissingWritten: verdict.MissingWritten, WrittenNote: verdict.WrittenNote,
		})
	}
	return run, nil
}
