package projectrun

import (
	"fmt"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// CarriedJobPreview identifies the result a planned run would reuse and the
// attempt that produced it, when that evidence is recorded.
type CarriedJobPreview struct {
	JobID          string `json:"job_id"`
	JobName        string `json:"job_name,omitempty"`
	RunID          string `json:"run_id,omitempty"`
	AttemptJobID   string `json:"attempt_job_id,omitempty"`
	AttemptID      string `json:"attempt_id,omitempty"`
	SourceRunID    string `json:"source_run_id,omitempty"`
	SourceJobID    string `json:"source_job_id,omitempty"`
	Status         string `json:"status"`
	ExitCode       *int   `json:"exit_code"`
	OutcomeUnknown bool   `json:"outcome_unknown,omitempty"`
	Accepted       bool   `json:"accepted,omitempty"`
}

// CarriedJobPreviews returns carried results in run snapshot order.
func CarriedJobPreviews(planned PlannedRun) ([]CarriedJobPreview, error) {
	jobs := model.QueueToJobs(planned.Queue.Commands)
	previews := make([]CarriedJobPreview, 0, len(planned.Plan.CarriedResults))
	for _, job := range jobs {
		result, carried := planned.Plan.CarriedResults[job.ID]
		if !carried {
			continue
		}
		preview := CarriedJobPreview{
			JobID: job.ID, JobName: job.Name, Status: model.ResultStatus(result, true),
			OutcomeUnknown: result.OutcomeUnknown, Accepted: result.Accepted,
		}
		origin := planned.Plan.CarriedOrigins[job.ID]
		if origin == nil {
			origin = planned.Queue.OriginOf(job.ID)
		}
		if origin != nil {
			preview.SourceRunID, preview.SourceJobID = origin.RunID, origin.JobID
		}
		if result.AttemptID != "" {
			attempt, err := state.DecodeAttemptID(result.AttemptID)
			if err != nil {
				return nil, fmt.Errorf("carried job %s has invalid producing attempt: %w", job.ID, err)
			}
			preview.RunID, preview.AttemptJobID, preview.AttemptID = attempt.RunID, attempt.JobID, result.AttemptID
			exitCode := result.ExitCode
			preview.ExitCode = &exitCode
		}
		previews = append(previews, preview)
	}
	return previews, nil
}
