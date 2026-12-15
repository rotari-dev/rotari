package supervisor

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

// smokeTrial is a smoke run's trial of its source project's planned run.
type smokeTrial struct {
	request smoke.Request
	// queue is the trial: copies of the jobs the real run executes.
	queue model.Queue
	// thenRun starts the real run once every trial job passed. Its
	// IfRevision pins the plan the trial tried, so a changed project or
	// plan refuses it.
	thenRun server.Request
}

// planSmoke plans request's real run in its source project, under that
// project's shared state lock, and returns its trial. It takes no lock on
// the smoke project, so the two projects' locks are never nested.
func (ops Operations) planSmoke(request server.Request) (*smokeTrial, error) {
	trial := request.Smoke
	if request.QueueName != smoke.ProjectName(trial.Project) {
		return nil, fmt.Errorf("a smoke run of project %q runs in project %q, not %q", trial.Project, smoke.ProjectName(trial.Project), request.QueueName)
	}
	if request.SourceProject != "" {
		return nil, errors.New("a smoke run tries its project's own run and takes no source project")
	}
	if err := trial.Settings.Validate(len(request.WatchDirs) > 0); err != nil {
		return nil, err
	}
	sourcePaths, err := state.ResolveProjectPaths(ops.BaseDir, trial.Project)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(sourcePaths.ProjectDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("project %q does not exist", trial.Project)
	}
	planned, err := smoke.Plan(ops.Runner, sourcePaths, planRequest(request), request.IfRevision, trial.Settings)
	if err != nil {
		return nil, err
	}
	thenRun := request
	thenRun.QueueName, thenRun.Smoke = trial.Project, nil
	thenRun.Async, thenRun.ClientSessionID, thenRun.DisconnectAction = true, "", server.DisconnectActionDetach
	thenRun.IfRevision = planned.Revision
	return &smokeTrial{request: *trial, queue: planned.Queue, thenRun: thenRun}, nil
}

// smokeRunRequest returns request as the smoke run runs it: every job of its
// trial queue once, without the real run's source or retries.
func smokeRunRequest(request server.Request) server.Request {
	request.SourceRunID, request.SourcePolicy, request.SourceProject = "", "", ""
	request.CopyAttempts, request.CopyJobIDs, request.PartialArray = false, nil, false
	request.Retry, request.RetryOn, request.NoRetryOn = 0, nil, nil
	return request
}

// smokeRunner returns runner, for one smoke run, with an ExecutionEnded that
// first judges the trial and starts the real run if it passed.
func (ops Operations) smokeRunner(runner projectrun.Runner, options projectrun.Options, trial *smokeTrial) projectrun.Runner {
	previous := runner.ExecutionEnded
	runner.ExecutionEnded = func(paths state.ProjectPaths, executeErr error) {
		ops.judgeSmoke(paths, options, trial, executeErr)
		if previous != nil {
			previous(paths, executeErr)
		}
	}
	return runner
}

// judgeSmoke records each trial job's verdict in the run's smoke record and,
// when every job passed and the trial asked for it, starts the real run. A
// run whose execution failed (executeErr) is not judged: its jobs did not
// all run, so the trial fails and no real run starts.
func (ops Operations) judgeSmoke(paths state.ProjectPaths, options projectrun.Options, trial *smokeTrial, executeErr error) {
	record := smoke.Record{SourceProject: trial.request.Project, Settings: trial.request.Settings, ThenRun: trial.request.ThenRun, Finished: true}
	runDir, err := state.SafeJoin(paths.RunsDir, options.RunID)
	if err != nil {
		ops.logf("smoke run %s: %v", options.RunID, err)
		return
	}
	var loaded runlineage.Run
	if executeErr != nil {
		err = fmt.Errorf("the smoke run failed before it ran its jobs: %w", executeErr)
	} else {
		loaded, err = runview.LoadRun(paths, options.RunID, ops.Runner.Store)
	}
	if err != nil {
		record.Error = fmt.Sprintf("cannot judge the smoke run: %v", err)
	} else {
		jobs := make([]model.JobSpec, len(loaded.Jobs))
		for index, job := range loaded.Jobs {
			jobs[index] = job.Spec
		}
		ops.Runner.ResolveJobWorkingDirectories(paths, options, jobs)
		workingDirs := make(map[string]string, len(jobs))
		for _, job := range jobs {
			workingDirs[job.ID] = job.WorkingDirectory
		}
		record.Jobs = smoke.Evaluate(loaded, runDir, workingDirs, trial.request.Settings)
		record.Passed = smoke.Passed(record.Jobs)
	}
	if record.Passed && trial.request.ThenRun {
		record.ThenRunID, record.ThenRunError = ops.startThenRun(trial.thenRun)
	}
	if err := smoke.WriteRecord(ops.Runner.Store, runDir, record); err != nil {
		ops.logf("smoke run %s: write its record: %v", options.RunID, err)
	}
}

// startThenRun starts the real run of a passed trial and returns its ID, or
// why it did not start.
func (ops Operations) startThenRun(request server.Request) (string, string) {
	if ops.StartThenRun == nil {
		return "", "this supervisor cannot start another project's run"
	}
	response, err := ops.StartThenRun(request)
	switch {
	case err != nil:
		return "", err.Error()
	case !response.OK && strings.HasPrefix(response.Message, project.ErrRevisionChanged.Error()):
		// The guard's advice to preview again is for an agent's edit; here
		// the trial itself must be run again.
		return "", fmt.Sprintf("project %q changed while the smoke run ran, so the real run would not run what was tried; run rotari run --smoke --then-run again", request.QueueName)
	case !response.OK:
		return "", response.Message
	case response.RunID == "":
		return "", "the real run's supervisor named no run"
	}
	return response.RunID, ""
}

// writeSmokeRecord records, as Begin records the run, what the smoke run
// tries; judgeSmoke completes it.
func (ops Operations) writeSmokeRecord(paths state.ProjectPaths, runID string, trial *smokeTrial) error {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	return smoke.WriteRecord(ops.Runner.Store, runDir, smoke.Record{SourceProject: trial.request.Project, Settings: trial.request.Settings, ThenRun: trial.request.ThenRun})
}

// smokeStartDetails returns the lines a smoke run's start message adds
// after its project: the project it tries and, with ThenRun, what follows.
func smokeStartDetails(trial *smokeTrial) string {
	if trial == nil {
		return ""
	}
	details := fmt.Sprintf("  Smoke run of: %s\n", trial.request.Project)
	if trial.request.ThenRun {
		details += fmt.Sprintf("  Then: the real run in %s, once every job passed\n", trial.request.Project)
	}
	return details
}
