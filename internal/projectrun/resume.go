package projectrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

type resumePlan struct {
	Attempts        []run.ResumeAttempt
	AttemptCounts   map[string]run.ResumeAttempt
	CompletedResult map[string]model.JobResult
}

func buildResumePlan(store state.Store, runDir string, jobs []model.JobSpec, executions []model.RecoveryExecution, neverSubmitted []string) (resumePlan, error) {
	plan := resumePlan{
		Attempts:        make([]run.ResumeAttempt, 0),
		AttemptCounts:   make(map[string]run.ResumeAttempt, len(jobs)),
		CompletedResult: make(map[string]model.JobResult),
	}
	executionByAttempt := make(map[string]model.RecoveryExecution, len(executions))
	for _, execution := range executions {
		if execution.AttemptID != "" {
			executionByAttempt[execution.JobID+"/"+execution.AttemptID] = execution
		}
	}
	undispatched := make(map[string]bool, len(neverSubmitted))
	for _, jobID := range neverSubmitted {
		undispatched[jobID] = true
	}

	for _, job := range jobs {
		attemptIDs, err := state.ListAttemptIDsChecked(runDir, job.ID)
		if err != nil {
			return resumePlan{}, fmt.Errorf("list attempts for job %s: %w", job.ID, err)
		}
		counts := run.ResumeAttempt{Job: job}
		latestNumber := -1
		for _, attemptID := range attemptIDs {
			payload, err := state.DecodeAttemptIDForRun(attemptID, filepath.Base(runDir))
			if err != nil || payload.JobID != job.ID {
				return resumePlan{}, fmt.Errorf("invalid attempt directory %q for job %s", attemptID, job.ID)
			}
			if payload.Number > latestNumber {
				latestNumber = payload.Number
			}
			counts.AttemptsStarted++
			attemptDir, err := state.SpecificAttemptJobDir(runDir, job.ID, attemptID)
			if err != nil {
				return resumePlan{}, err
			}
			var intent model.SubmissionIntent
			err = store.ReadJSON(filepath.Join(attemptDir, "submission_intent.json"), &intent)
			switch {
			case err == nil:
				if intent.Version != model.SubmissionIntentVersion || intent.AttemptID != attemptID {
					return resumePlan{}, fmt.Errorf("invalid submission intent for job %s attempt %s", job.ID, attemptID)
				}
				switch intent.Origin {
				case model.AttemptOriginFirst, model.AttemptOriginRetry:
				case model.AttemptOriginResubmit, model.AttemptOriginRerun:
					counts.ResubmittedAttempts++
				default:
					return resumePlan{}, fmt.Errorf("invalid attempt origin %q for job %s attempt %s", intent.Origin, job.ID, attemptID)
				}
			case errors.Is(err, os.ErrNotExist):
			default:
				return resumePlan{}, fmt.Errorf("read submission intent for job %s attempt %s: %w", job.ID, attemptID, err)
			}
		}
		counts.NextAttemptNumber = latestNumber + 1
		if counts.NextAttemptNumber < 0 {
			counts.NextAttemptNumber = 0
		}
		plan.AttemptCounts[job.ID] = counts

		if len(attemptIDs) == 0 {
			attemptDir, err := state.SafeJoin(runDir, job.ID)
			if err != nil {
				return resumePlan{}, err
			}
			resolved := jobstatus.ReadJob(store, attemptDir, model.JobResult{}, false)
			result, finished := resolved.Result(job)
			final, finalErr := resolved.Final()
			if finalErr != nil {
				return resumePlan{}, fmt.Errorf("check final result for job %s: %w", job.ID, finalErr)
			}
			if finished && final && !result.NotStarted {
				normalizeResumeResult(&result, job, "")
				plan.CompletedResult[job.ID] = result
			}
			continue
		}
		attemptID := attemptIDs[len(attemptIDs)-1]
		attemptDir, err := state.SpecificAttemptJobDir(runDir, job.ID, attemptID)
		if err != nil {
			return resumePlan{}, err
		}
		job.AttemptID = attemptID
		resolved := jobstatus.ReadJob(store, attemptDir, model.JobResult{}, false)
		result, finished := resolved.Result(job)
		final, finalErr := resolved.Final()
		if finalErr != nil {
			return resumePlan{}, fmt.Errorf("check final result for job %s attempt %s: %w", job.ID, attemptID, finalErr)
		}
		if resolved.Attempt.Reopened {
			// The run was to run the job again and had not started its next
			// attempt, which does not use a retry.
			counts.ResubmittedAttempts++
			plan.AttemptCounts[job.ID] = counts
			continue
		}
		if finished {
			normalizeResumeResult(&result, job, attemptID)
			if final && !result.NotStarted {
				plan.CompletedResult[job.ID] = result
				continue
			}
			plan.Attempts = append(plan.Attempts, run.ResumeAttempt{
				Job: job, AttemptsStarted: counts.AttemptsStarted,
				ResubmittedAttempts: counts.ResubmittedAttempts, NextAttemptNumber: counts.NextAttemptNumber,
				Result: &result,
			})
			continue
		}
		if undispatched[job.ID] {
			continue
		}
		execution, observed := executionByAttempt[job.ID+"/"+attemptID]
		if observed && execution.State == "active" {
			plan.Attempts = append(plan.Attempts, run.ResumeAttempt{
				Job: job, AttemptsStarted: counts.AttemptsStarted,
				ResubmittedAttempts: counts.ResubmittedAttempts, NextAttemptNumber: counts.NextAttemptNumber,
			})
			continue
		}
		reason := "the attempt ended without a recorded terminal result"
		if observed && execution.Reason != "" {
			reason = execution.Reason
		}
		result = model.JobResult{
			ID: job.ID, Name: job.Name, AttemptID: attemptID, Command: job.Command,
			ExitCode: 1, OutcomeUnknown: true, Error: reason,
		}
		plan.Attempts = append(plan.Attempts, run.ResumeAttempt{
			Job: job, AttemptsStarted: counts.AttemptsStarted,
			ResubmittedAttempts: counts.ResubmittedAttempts, NextAttemptNumber: counts.NextAttemptNumber,
			Result: &result,
		})
	}
	return plan, nil
}

func normalizeResumeResult(result *model.JobResult, job model.JobSpec, attemptID string) {
	result.ID = job.ID
	result.Name = job.Name
	result.AttemptID = attemptID
	if len(result.Command) == 0 {
		result.Command = append([]string(nil), job.Command...)
	}
}
