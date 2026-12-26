package hostreport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
)

// Collect reads the runs of project, or of every project when it is empty,
// in each of baseDirs, and returns those with attempts last seen at or after
// since. A state directory that does not exist yet adds nothing; one, a
// project, or a run that cannot be read is returned in problems, and the
// others are still read.
func Collect(store state.Store, baseDirs []string, project string, since, now time.Time) (runs []RunRecord, problems []joblist.Problem) {
	type collected struct {
		runs     []RunRecord
		problems []joblist.Problem
	}
	results := make([]collected, len(baseDirs))
	state.ReadEach(len(baseDirs), func(index int) {
		baseDir := baseDirs[index]
		projects, err := joblist.Projects(baseDir, project)
		if errors.Is(err, state.ErrBaseDirMissing) {
			return
		}
		if err != nil {
			results[index].problems = []joblist.Problem{{BaseDir: baseDir, Err: err}}
			return
		}
		for _, name := range projects {
			found, problems := collectProject(store, baseDir, name, since, now)
			results[index].runs = append(results[index].runs, found...)
			results[index].problems = append(results[index].problems, problems...)
		}
	})
	for _, result := range results {
		runs = append(runs, result.runs...)
		problems = append(problems, result.problems...)
	}
	return runs, problems
}

func collectProject(store state.Store, baseDir, project string, since, now time.Time) ([]RunRecord, []joblist.Problem) {
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return nil, []joblist.Problem{{BaseDir: baseDir, Project: project, Err: err}}
	}
	entries, err := os.ReadDir(paths.RunsDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, []joblist.Problem{{BaseDir: baseDir, Project: project, Err: fmt.Errorf("failed to read runs: %w", err)}}
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && state.IsValidPathElement(entry.Name()) {
			ids = append(ids, entry.Name())
		}
	}
	records := make([]RunRecord, len(ids))
	errs := make([]error, len(ids))
	state.ReadEach(len(ids), func(index int) {
		records[index], errs[index] = collectRun(store, paths, ids[index], since, now)
	})
	runs := make([]RunRecord, 0, len(ids))
	var problems []joblist.Problem
	for index, record := range records {
		if errs[index] != nil {
			problems = append(problems, joblist.Problem{BaseDir: baseDir, Project: project, RunID: ids[index], Err: errs[index]})
			continue
		}
		if len(record.Attempts) > 0 {
			runs = append(runs, record)
		}
	}
	return runs, problems
}

// collectRun reads one run's attempts in the window. A run that finished
// before since is decided from its summary's head and not read further.
func collectRun(store state.Store, paths state.ProjectPaths, runID string, since, now time.Time) (RunRecord, error) {
	runDir := filepath.Join(paths.RunsDir, runID)
	record := RunRecord{BaseDir: paths.BaseDir, Project: paths.ProjectName, RunID: runID}
	head, err := state.LoadRunSummaryHead(filepath.Join(runDir, "summary.json"))
	if errors.Is(err, state.ErrNewerStateVersion) {
		return RunRecord{}, err
	}
	if err == nil {
		if finished, parseErr := jobfilter.ParseTimestamp(head.FinishedAt); head.FinishedAt != "" && parseErr == nil && finished.Before(since) {
			return record, nil
		}
	}
	run, err := runview.LoadRun(paths, runID, store)
	if err != nil {
		return RunRecord{}, err
	}
	if started, err := jobfilter.ParseTimestamp(run.StartedAt); run.StartedAt != "" && err == nil {
		record.StartedAt = started
	}
	for _, job := range run.Jobs {
		latestID, _, err := state.LatestAttempt(runDir, job.Spec.ID)
		if err != nil {
			return RunRecord{}, fmt.Errorf("job %s: %w", job.Spec.ID, err)
		}
		for _, fact := range jobstatus.ListAttempts(store, runDir, job.Spec) {
			if _, err := state.DecodeAttemptIDForRun(fact.ID, runID); err != nil {
				// An attempt of another run, such as the one a carried result
				// came from, counts in that run.
				continue
			}
			attempt, ok := countedAttempt(run, job, fact, fact.ID == latestID, now)
			if ok && !attempt.At.Before(since) {
				record.Attempts = append(record.Attempts, attempt)
			}
		}
	}
	if len(record.Attempts) > 0 {
		record.Nodes = runlineage.NodeFailures(run)
	}
	return record, nil
}

// countedAttempt is fact as an Attempt, and false when it does not count:
// it ran on several hosts or recorded no host or start, it was cancelled, or
// its outcome is unknown. The latest attempt's outcome is job's, as the run
// resolved it (runview.LoadRun); an older attempt's is its own result.
func countedAttempt(run runlineage.Run, job runlineage.Job, fact jobstatus.AttemptFacts, latest bool, now time.Time) (Attempt, bool) {
	ran := runview.Execution(fact.Outcome, job.Spec, fact.FinishedAt)
	if ran == nil || len(ran.Hosts) != 1 {
		return Attempt{}, false
	}
	attempt := Attempt{AttemptID: fact.ID, JobID: job.Spec.ID, JobName: job.Spec.Name, Host: ran.Hosts[0], Hostname: ran.Hostname, Elapsed: ran.Elapsed, NodeAtFinish: ran.NodeAtFinish}
	outcome := job
	if !latest {
		if fact.Result == nil || fact.Outcome.Resubmitted {
			return Attempt{}, false
		}
		outcome = runlineage.Job{Spec: job.Spec, Result: *fact.Result, Status: runlineage.StatusFailed}
		switch {
		case fact.Result.OutcomeUnknown:
			return Attempt{}, false
		case fact.Result.ExitCode == 0:
			outcome.Status = runlineage.StatusSuccess
		}
	} else if job.Carried {
		return Attempt{}, false
	}
	// A hostname that differs is recorded beside the node's Slurm name.
	attempt.SlurmNode = attempt.Hostname != "" || outcome.Result.SlurmNodeName() == attempt.Host
	attempt.AllocatedGPUs = executor.AllocatedGPUs(fact.GPUs, fact.GPUsSource)
	command := job.Spec.Command
	attempt.ProbeOnly = len(command) > 1 && filepath.Base(command[0]) == "rotari" && command[1] == "probe"
	attempt.Status = outcome.Status
	switch outcome.Status {
	case runlineage.StatusSuccess:
	case runlineage.StatusUnfinished:
		attempt.At = now
	case runlineage.StatusFailed:
		failure, _ := runlineage.Failure(outcome)
		if failure.Kind == model.FailureKindCancelled {
			return Attempt{}, false
		}
		attempt.Failure = failure
	default:
		return Attempt{}, false
	}
	if attempt.At.IsZero() {
		finished, err := jobfilter.ParseTimestamp(fact.FinishedAt)
		if fact.FinishedAt == "" || err != nil {
			started, startErr := jobfilter.ParseTimestamp(fact.StartedAt)
			if fact.StartedAt == "" || startErr != nil {
				return Attempt{}, false
			}
			finished = started.Add(ran.Elapsed)
		}
		attempt.At = finished
	}
	for _, probe := range fact.Probes {
		if probe.Report != nil {
			attempt.Probes = append(attempt.Probes, *probe.Report)
		}
	}
	ran.Probes = attempt.probed()
	ran.FinishedAt = attempt.At
	attempt.Need = run.Need(outcome, *ran)
	attempt.Unreadable = run.Unreadable(outcome, *ran)
	_, attempt.FewerGPUs = jobstatus.FewestGPUsSeen(attempt.AllocatedGPUs, fact.Probes)
	return attempt, true
}
