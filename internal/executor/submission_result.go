package executor

import (
	"errors"
	"fmt"
	"os/exec"

	"github.com/rotari-dev/rotari/internal/model"
)

type slurmSubmissionError struct {
	cause error
	kind  string
	jobID string
	array bool
}

func (e *slurmSubmissionError) Error() string { return e.cause.Error() }
func (e *slurmSubmissionError) Unwrap() error { return e.cause }

func sbatchFailure(command string, err error, output []byte) error {
	kind := model.SubmissionRejected
	switch classifySchedulerSubmissionFailure(err, output) {
	case schedulerSubmissionTransient:
		kind = model.SubmissionUnavailable
	case schedulerSubmissionAmbiguous:
		kind = model.SubmissionAmbiguous
	}
	// Installing the client on the submitting host permits a later retry.
	// There is no reason to repeat exec during this sbatch call.
	if errors.Is(err, exec.ErrNotFound) {
		kind = model.SubmissionUnavailable
	}
	return &slurmSubmissionError{cause: fmt.Errorf("%s: %w", command, SchedulerCommandHint("sbatch", output, err)), kind: kind}
}

// SubmissionResult preserves the executor's typed reason when a submit,
// including a native array submit, could not return a handle.
func SubmissionResult(job model.JobSpec, err error) model.JobResult {
	result := model.JobResult{ID: job.ID, AttemptID: job.AttemptID, Command: job.Command, ExitCode: 1, Error: err.Error()}
	var submit *slurmSubmissionError
	if errors.As(err, &submit) {
		result.SubmissionFailure = submit.kind
		result.OutcomeUnknown = submit.kind == model.SubmissionAmbiguous
		if submit.jobID != "" {
			id := submit.jobID
			if submit.array && job.ArrayTaskID != nil {
				id = fmt.Sprintf("%s_%d", id, *job.ArrayTaskID)
			}
			result.Slurm = &model.SlurmEvidence{JobID: id}
		}
	}
	return result
}
