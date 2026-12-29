// Package autocontinue continues interrupted runs that nobody asked to
// continue one by one: the pass that looks for them on a host (rotari
// continue --all), and the clusters (clusters.toml) on which rotari web runs
// that pass over ssh at an interval.
package autocontinue

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/state"
)

const reportVersion = 1

// What became of an interrupted run.
const (
	StatusContinued = "continued"
	// StatusWouldContinue is StatusContinued of a dry run.
	StatusWouldContinue = "would_continue"
	StatusRefused       = "refused"
	StatusFailed        = "failed"
)

// Report is what one pass over a host's interrupted runs did.
type Report struct {
	SchemaVersion int    `json:"schema_version"`
	Host          string `json:"host"`
	// Runs is empty when no run is interrupted.
	Runs []Run `json:"runs"`
	// Problems are the state directories and projects that could not be
	// looked at.
	Problems []string `json:"problems,omitempty"`
}

// Run is one interrupted run, or one whose supervisor on another host seems
// to have stopped.
type Run struct {
	BaseDir string `json:"basedir"`
	Project string `json:"project"`
	RunID   string `json:"run_id"`
	Status  string `json:"status"`
	// Code, Reason, and Command say why a refused run was left alone and
	// which command, on that host, looks into it.
	Code    string `json:"code,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Command string `json:"command,omitempty"`
	// SupervisorHost is where the supervisor of a refused run was, when it
	// is not the host of the pass.
	SupervisorHost string `json:"supervisor_host,omitempty"`
}

// Settled reports whether nothing in the report is left for a person.
func (report Report) Settled() bool {
	for _, run := range report.Runs {
		if run.Status == StatusRefused || run.Status == StatusFailed {
			return false
		}
	}
	return len(report.Problems) == 0
}

// Pass goes over the interrupted runs of a host.
type Pass struct {
	BaseDirs []string
	// DryRun continues nothing.
	DryRun bool
	// Continue starts a new supervisor for the assessed run in the
	// background.
	Continue func(state.ProjectPaths, projectrun.ContinuationAssessment) error
	// Command is the command that previews continuing a run.
	Command func(paths state.ProjectPaths, runID string) string
	Now     func() time.Time
}

// Run continues every interrupted run that can be continued without
// attesting or accepting anything, and reports the others.
func (pass Pass) Run() (Report, error) {
	host, err := os.Hostname()
	if err != nil {
		return Report{}, fmt.Errorf("identify this host: %w", err)
	}
	report := Report{SchemaVersion: reportVersion, Host: host, Runs: []Run{}}
	for _, baseDir := range pass.BaseDirs {
		names, err := state.ProjectNamesOrNone(baseDir)
		if err != nil {
			report.Problems = append(report.Problems, fmt.Sprintf("%s: %v", baseDir, err))
			continue
		}
		for _, name := range names {
			runs, err := pass.project(baseDir, name, host)
			report.Runs = append(report.Runs, runs...)
			if err != nil {
				report.Problems = append(report.Problems, fmt.Sprintf("project %s in %s: %v", name, baseDir, err))
			}
		}
	}
	return report, nil
}

func (pass Pass) project(baseDir, name, host string) ([]Run, error) {
	paths, err := state.ResolveProjectPaths(baseDir, name)
	if err != nil {
		return nil, err
	}
	inspection, err := project.InspectWithoutCleanup(paths)
	if err != nil {
		return nil, err
	}
	var runs []Run
	var errs []error
	for _, open := range inspection.OpenRuns() {
		run := Run{BaseDir: baseDir, Project: name, RunID: open.RunID}
		switch {
		case open.State == project.Interrupted:
			if !pass.interrupted(paths, host, &run) {
				continue
			}
		case open.State == project.Running && open.Lock == state.LockRemote:
			silent, err := pass.elsewhere(paths, host, &run)
			if err != nil {
				errs = append(errs, fmt.Errorf("run %s: %w", open.RunID, err))
			}
			if !silent {
				continue
			}
		default:
			continue
		}
		if run.Status == StatusRefused && pass.Command != nil {
			run.Command = pass.Command(paths, run.RunID)
		}
		runs = append(runs, run)
	}
	return runs, errors.Join(errs...)
}

// interrupted continues an interrupted run or says why not. It reports false
// for a run whose supervisor turned out to be alive.
func (pass Pass) interrupted(paths state.ProjectPaths, host string, run *Run) bool {
	assessment, err := projectrun.AssessUnattended(paths, run.RunID, pass.Now())
	switch {
	case err != nil:
		run.Status, run.Reason = StatusFailed, err.Error()
	case assessment.RefusalCode == "coordinator_live":
		return false
	case !assessment.Allowed:
		run.Status, run.Code, run.Reason = StatusRefused, assessment.RefusalCode, projectrun.ContinuationRefusal(assessment)
		if identity := assessment.Coordinator.Identity; identity != nil && identity.Host != host {
			run.SupervisorHost = identity.Host
		}
	case pass.DryRun:
		run.Status = StatusWouldContinue
	default:
		run.Status = StatusContinued
		if err := pass.Continue(paths, assessment); err != nil {
			run.Status, run.Reason = StatusFailed, err.Error()
		}
	}
	return true
}

// elsewhere reports whether the supervisor of a run on another host has been
// silent for so long that it probably stopped, which only that host can tell.
func (pass Pass) elsewhere(paths state.ProjectPaths, host string, run *Run) (bool, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, run.RunID)
	if err != nil {
		return false, err
	}
	beat, ok, err := state.NewStore(state.DirectoryMode(), state.FileMode()).LoadHeartbeat(runDir)
	if err != nil || !ok {
		return false, err
	}
	at, err := time.Parse(time.RFC3339Nano, beat.At)
	if err != nil || pass.Now().Sub(at) < state.HeartbeatStaleAfter+state.HeartbeatClockMargin {
		return false, nil
	}
	where := "in another container or PID namespace of this host"
	if beat.Host != host {
		run.SupervisorHost = beat.Host
		where = "on " + beat.Host
	}
	run.Status, run.Code = StatusRefused, "coordinator_unknown"
	run.Reason = fmt.Sprintf("run %s has its supervisor %s, last heard of at %s; only there can it be told whether it stopped", run.RunID, where, beat.At)
	return true, nil
}
