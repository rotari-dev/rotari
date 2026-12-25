package projectrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

// resubmitPollInterval is how often the coordinator looks for resubmit
// requests.
const resubmitPollInterval = 300 * time.Millisecond

// resubmitService answers a run's resubmit requests: it reads each request
// file, lets the engine decide what to do with each job, writes the
// response and the run's resubmit record, and keeps the executor options
// the requests added, which the dispatcher appends to later attempts.
type resubmitService struct {
	runner Runner
	runDir string
	// jobs have the executor and base options the dispatcher uses.
	jobs     map[string]model.JobSpec
	requests chan run.ResubmitRequest
	stop     chan struct{}
	done     chan struct{}

	mu      sync.Mutex
	options map[string][]string
	// stops maps a job a request asked to stop to that request's ID.
	stops map[string]string
}

func (runner Runner) startResubmits(runDir string, jobs map[string]model.JobSpec) (*resubmitService, error) {
	options, err := runner.Store.LoadResubmitOptions(runDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read resubmit options: %w", err)
	}
	service := &resubmitService{
		runner: runner, runDir: runDir, jobs: jobs,
		requests: make(chan run.ResubmitRequest), stop: make(chan struct{}), done: make(chan struct{}),
		options: options, stops: map[string]string{},
	}
	go service.poll()
	return service, nil
}

func (service *resubmitService) poll() {
	defer close(service.done)
	ticker := time.NewTicker(resubmitPollInterval)
	defer ticker.Stop()
	// listError is the last failure to list the requests, logged once
	// until it changes, so a lasting one does not flood the log.
	listError := ""
	for {
		select {
		case <-service.stop:
			return
		case <-ticker.C:
		}
		requests, errs, err := service.runner.Store.PendingResubmitRequests(service.runDir)
		if err != nil && err.Error() != listError {
			service.runner.warnf("failed to read resubmit requests: %v", err)
		}
		listError = ""
		if err != nil {
			listError = err.Error()
		}
		for index, request := range requests {
			if errs[index] != nil {
				service.respond(request, nil, fmt.Errorf("the request cannot be read: %w", errs[index]))
				continue
			}
			if !service.answer(request) {
				return
			}
		}
	}
}

// answer hands one request to the engine and records its answer; it
// reports false when the engine has ended, leaving the request for close.
func (service *resubmitService) answer(request model.ResubmitRequest) bool {
	var targets []model.ResubmitTarget
	var forward []string
	for _, jobID := range request.JobIDs {
		if len(request.ExecutorOptions) > 0 {
			job := service.jobs[jobID]
			if job.Executor == "local" {
				targets = append(targets, model.ResubmitTarget{JobID: jobID, Action: model.ResubmitSkipped, Reason: "the local executor takes no executor options"})
				continue
			}
			options := slices.Concat(job.ExecutorOptions, service.extraOptions(jobID), request.ExecutorOptions)
			if err := validateExecutorOptions(job.Executor, options, job.ArrayGroup != ""); err != nil {
				targets = append(targets, model.ResubmitTarget{JobID: jobID, Action: model.ResubmitSkipped, Reason: fmt.Sprintf("invalid executor options: %v", err)})
				continue
			}
		}
		forward = append(forward, jobID)
	}
	if len(forward) > 0 {
		reply := make(chan []model.ResubmitTarget, 1)
		engineRequest := run.ResubmitRequest{JobIDs: forward, Cancel: request.Cancel, DryRun: request.DryRun, ExecutorOptions: request.ExecutorOptions, Reply: reply}
		select {
		case service.requests <- engineRequest:
		case <-service.stop:
			return false
		}
		// The engine calls resubmitting, which takes the lock, before it
		// replies; take the reply first.
		var answered []model.ResubmitTarget
		select {
		case answered = <-reply:
		case <-service.runner.Interrupt:
			return false
		}
		for index, target := range answered {
			if target.Reason == run.SubmittedSkipReason && service.jobs[target.JobID].Executor == "slurm" {
				answered[index].Reason += service.slurmUpdateHint(target.JobID)
			}
		}
		service.mu.Lock()
		for _, target := range answered {
			if request.DryRun && target.Action != model.ResubmitSkipped {
				job := service.jobs[target.JobID]
				target.Name, target.Command, target.Executor = job.Name, job.Command, job.Executor
				if job.Executor != "local" {
					target.ExecutorOptions = slices.Concat(job.ExecutorOptions, service.options[target.JobID], request.ExecutorOptions)
				}
			} else if target.Action == model.ResubmitStopping {
				service.stops[target.JobID] = request.ID
			}
			targets = append(targets, target)
		}
		service.mu.Unlock()
	}
	service.respond(request, targets, nil)
	return true
}

// slurmUpdateHint names scontrol update, which changes a Slurm job that has
// not started in place, for a job a request skipped because its attempt
// was submitted: the attempt's Slurm job ID when its job.json names one.
func (service *resubmitService) slurmUpdateHint(jobID string) string {
	slurmJobID := ""
	if attemptDir, err := state.LatestAttemptJobDir(service.runDir, jobID); err == nil {
		if path, err := state.ValidatedStateFile(attemptDir, "job.json"); err == nil {
			var metadata struct {
				SlurmJobID string `json:"slurm_job_id"`
			}
			if service.runner.Store.ReadJSON(path, &metadata) == nil && executor.ValidSlurmJobID(metadata.SlurmJobID) {
				slurmJobID = " JobId=" + metadata.SlurmJobID
			}
		}
	}
	return "; while it is pending in Slurm, scontrol update" + slurmJobID + " can change it in place"
}

func (service *resubmitService) respond(request model.ResubmitRequest, targets []model.ResubmitTarget, refused error) {
	now := service.runner.now().UTC().Format(time.RFC3339Nano)
	response := model.ResubmitResponse{ID: request.ID, At: now, Targets: targets}
	record := model.ResubmitRecord{At: now, RequestID: request.ID, Source: request.Source, Requested: request.JobIDs,
		Cancel: request.Cancel, ExecutorOptions: request.ExecutorOptions, Targets: targets}
	if refused != nil {
		response.Error, record.Error = refused.Error(), refused.Error()
	}
	if !request.DryRun {
		if err := state.AppendResubmitRecord(service.runDir, record); err != nil {
			service.runner.warnf("failed to record resubmit request %s: %v", request.ID, err)
		}
	}
	if err := service.runner.Store.WriteResubmitResponse(service.runDir, response); err != nil {
		service.runner.warnf("failed to answer resubmit request %s: %v", request.ID, err)
	}
}

// resubmitting records the extra executor options of a job a request
// accepted, before its next attempt, and lets a job reopened after a
// cancel be submitted again: the cancel marker of a job that never had an
// attempt would otherwise stop the new one.
func (service *resubmitService) resubmitting(jobID, action string, request run.ResubmitRequest) {
	if action == model.ResubmitReopened {
		service.clearCancelMarker(jobID)
	}
	if len(request.ExecutorOptions) == 0 {
		return
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	service.options[jobID] = append(service.options[jobID], request.ExecutorOptions...)
	if err := service.runner.Store.SaveResubmitOptions(service.runDir, service.options); err != nil {
		service.runner.warnf("failed to save resubmit options of job %s: %v", jobID, err)
	}
}

// extraOptions returns the options resubmit requests added to jobID.
func (service *resubmitService) extraOptions(jobID string) []string {
	service.mu.Lock()
	defer service.mu.Unlock()
	return slices.Clone(service.options[jobID])
}

// stopEnded records what a stop a request asked for led to: the stopped
// attempt is marked resubmitted, or the job's success is kept.
func (service *resubmitService) stopEnded(job model.JobSpec, result model.JobResult, resubmitted bool) {
	service.mu.Lock()
	requestID := service.stops[job.ID]
	delete(service.stops, job.ID)
	service.mu.Unlock()
	target := model.ResubmitTarget{JobID: job.ID, Action: model.ResubmitFinishedFirst, Reason: "its attempt succeeded before the stop"}
	if resubmitted {
		target = model.ResubmitTarget{JobID: job.ID, Action: model.ResubmitReopened}
		if attemptDir, err := state.LatestAttemptJobDir(service.runDir, job.ID); err == nil {
			// codeql[go/path-injection]: attemptDir comes from validated job path helpers.
			if err := os.WriteFile(filepath.Join(attemptDir, jobstatus.ResubmittedMarkerName), []byte(service.runner.now().UTC().Format(time.RFC3339)+"\n"), state.FileMode()); err != nil {
				service.runner.warnf("failed to mark attempt of job %s resubmitted: %v", job.ID, err)
			}
		}
		service.clearCancelMarker(job.ID)
	}
	record := model.ResubmitRecord{At: service.runner.now().UTC().Format(time.RFC3339Nano), RequestID: requestID, Stop: true, Targets: []model.ResubmitTarget{target}}
	if err := state.AppendResubmitRecord(service.runDir, record); err != nil {
		service.runner.warnf("failed to record the stop of job %s: %v", job.ID, err)
	}
}

// clearCancelMarker removes the cancel marker a cancel leaves in the job's
// directory when it found no attempt to stop.
func (service *resubmitService) clearCancelMarker(jobID string) {
	jobDir, err := state.SafeJoin(service.runDir, jobID)
	if err != nil {
		return
	}
	// codeql[go/path-injection]: jobDir comes from validated job path helpers.
	if err := os.Remove(filepath.Join(jobDir, "cancelled")); err != nil && !errors.Is(err, os.ErrNotExist) {
		service.runner.warnf("failed to clear the cancel of job %s: %v", jobID, err)
	}
}

// reopened discards the final result of a job that runs again, which would
// otherwise keep reading as the job's while it waits for its dependencies or
// a slot. An attempt keeps its record and is marked. For a job that never had
// an attempt, such as one blocked by the resubmitted job, the result goes,
// with its directory, whose absence marks a job not dispatched yet.
func (service *resubmitService) reopened(jobID string) {
	attemptID, jobDir, err := state.LatestAttempt(service.runDir, jobID)
	if err != nil {
		service.runner.warnf("failed to discard the result of reopened job %s: %v", jobID, err)
		return
	}
	if attemptID != "" {
		// codeql[go/path-injection]: jobDir comes from validated job path helpers.
		if err := os.WriteFile(filepath.Join(jobDir, jobstatus.ReopenedMarkerName), []byte(service.runner.now().UTC().Format(time.RFC3339)+"\n"), state.FileMode()); err != nil {
			service.runner.warnf("failed to discard the result of reopened job %s: %v", jobID, err)
		}
		return
	}
	// codeql[go/path-injection]: jobDir comes from validated job path helpers.
	if err := os.Remove(filepath.Join(jobDir, state.FinalResultFileName)); errors.Is(err, os.ErrNotExist) {
		return
	} else if err != nil {
		service.runner.warnf("failed to discard the result of reopened job %s: %v", jobID, err)
		return
	}
	// A directory that still holds something, such as a cancel marker, stays.
	_ = os.Remove(jobDir)
}

// close stops taking requests once the engine has ended and refuses those
// left: the run has finished, and a resubmit never starts another run.
func (service *resubmitService) close(runID string) {
	close(service.stop)
	<-service.done
	requests, errs, err := service.runner.Store.PendingResubmitRequests(service.runDir)
	if err != nil {
		service.runner.warnf("failed to read resubmit requests left at the end of run %s: %v", runID, err)
	}
	for index, request := range requests {
		refusal := fmt.Errorf("run %s has finished; resubmit acts only on the active run, so use rotari retry", runID)
		if errs[index] != nil {
			refusal = fmt.Errorf("the request cannot be read: %w", errs[index])
		}
		service.respond(request, nil, refusal)
	}
}
