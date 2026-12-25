// Package runview loads a run's persisted snapshot and resolves its displayed
// job statuses for read-side consumers such as the CLI and Web UI.
package runview

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

// LoadRun loads a run's command snapshot and resolves every job through the
// shared jobstatus fallback chain. An active run without a snapshot, which
// only an earlier rotari could leave, has no jobs yet; for any other run a
// missing snapshot is an error.
func LoadRun(paths state.ProjectPaths, runID string, store state.Store) (runlineage.Run, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return runlineage.Run{}, fmt.Errorf("run %q not found", runID)
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return runlineage.Run{}, fmt.Errorf("failed to load run %s state versions: %w", runID, err)
	}
	commands, err := files.Commands, files.CommandsErr
	if errors.Is(err, os.ErrNotExist) {
		if phase, phaseErr := project.RunPhaseOf(paths, runID); phaseErr == nil && phase == project.RunPhaseRunning {
			return runlineage.Run{ID: runID}, nil
		}
	}
	if err != nil {
		return runlineage.Run{}, fmt.Errorf("failed to load run %s commands: %w", runID, err)
	}
	summary, err := files.Summary, files.SummaryErr
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return runlineage.Run{}, fmt.Errorf("failed to load run %s summary: %w", runID, err)
	}
	results := jobstatus.RecordedResults(files)
	origins := model.QueueOriginsByJobID(commands)
	run := runlineage.Run{ID: runID, Name: summary.RunName, StartedAt: summary.StartedAt, FinishedAt: summary.FinishedAt, Error: RunError(summary)}
	sources, recordedSources, err := state.LoadRunSources(runDir)
	if err != nil {
		return runlineage.Run{}, fmt.Errorf("failed to load run %s sources: %w", runID, err)
	}
	if recordedSources {
		run.Sources = &sources
	}
	if run.Notes, err = state.LoadRunNotes(runDir); err != nil {
		return runlineage.Run{}, fmt.Errorf("failed to load run %s notes: %w", runID, err)
	}
	context, err := state.LoadRecordedContext(store, runDir)
	if err != nil {
		return runlineage.Run{}, fmt.Errorf("failed to load run %s context: %w", runID, err)
	}
	run.StartedBy, run.CWD = context.StartedBy, context.CWD
	if context.Concurrency != nil {
		run.DefaultExecutor = context.Concurrency.DefaultExecutor
	}
	specs := model.QueueToJobs(commands.Commands)
	jobs := make([]runlineage.Job, len(specs))
	errs := make([]error, len(specs))
	state.ReadEach(len(specs), func(index int) {
		jobs[index], errs[index] = loadRunJob(store, runDir, specs[index], results, origins)
	})
	for _, err := range errs {
		if err != nil {
			return runlineage.Run{}, err
		}
	}
	run.Jobs = append(run.Jobs, jobs...)
	return run, nil
}

// loadRunJob resolves one job of LoadRun. It only reads results and origins.
func loadRunJob(store state.Store, runDir string, spec model.JobSpec, results map[string]model.JobResult, origins map[string]*model.JobOrigin) (runlineage.Job, error) {
	attemptID, jobDir, err := state.LatestAttempt(runDir, spec.ID)
	if err != nil {
		return runlineage.Job{}, fmt.Errorf("invalid job ID %q: %w", spec.ID, err)
	}
	summaryResult, hasSummary := results[spec.ID]
	resolved := jobstatus.ReadJob(store, jobDir, summaryResult, hasSummary)
	status := LineageStatus(resolved, spec)
	origin := origins[spec.ID]
	carried := runlineage.IsCarried(origin, attemptID, resolved.Blocked(), hasSummary)
	// While the run is active, a job that reached its final result has
	// recorded it, diagnosis included, beside its attempt; DetailResult is
	// the one rule that reads it, as show and the Web do.
	final, err := resolved.Final()
	if err != nil {
		return runlineage.Job{}, fmt.Errorf("job %s: %w", spec.ID, err)
	}
	var result model.JobResult
	if detail := resolved.DetailResult(store, jobDir, spec, true); detail != nil {
		result = *detail
	}
	diagnoses := make([]string, 0, len(result.Diagnoses))
	for _, diagnosis := range result.Diagnoses {
		diagnoses = append(diagnoses, diagnosis.Name)
	}
	job := runlineage.Job{
		Spec: spec, Status: status, Origin: origin, Carried: carried,
		DiagnosisStatus: result.DiagnosisStatus, Diagnoses: diagnoses, Result: result, Final: final,
	}
	if !carried {
		job.Ran = Execution(resolved.Attempt, spec, state.ResolveAttemptTimestamp(jobDir, "finished_at"))
	}
	// Only failure groups list labels, so only a failed job's is read.
	if status == runlineage.StatusFailed {
		label, err := jobstatus.ShownLabel(filepath.Dir(runDir), jobDir, origin, carried)
		job.Label = label
		if job.Ran != nil {
			job.Ran.Probes = Probes(jobDir, resolved.Attempt)
			job.Ran.GPUFault = GPUFault(jobDir)
		}
		if err != nil {
			job.LabelError = err.Error()
		}
	}
	return job, nil
}

// Probes are the readable probe reports of the attempt in jobDir, for a
// failed job's runlineage.Execution. One that cannot be read adds nothing to
// what a new probe of its host checks; show JOB and the Web UI report it.
func Probes(jobDir string, attempt jobstatus.Attempt) []hostprobe.Probed {
	reports, _ := jobstatus.ReadProbes(jobDir)
	var probes []hostprobe.Probed
	for _, probe := range reports {
		if probe.Report != nil {
			probes = append(probes, hostprobe.Probed{Report: *probe.Report, AllocatedGPUs: executor.AllocatedGPUs(attempt.Wrapper.GPUs, attempt.Wrapper.GPUsSource)})
		}
	}
	return probes
}

// gpuFaultLogLimit is how much of the end of each log GPUFault reads.
const gpuFaultLogLimit = 64 << 10

// GPUFault gives the runlineage.Execution.GPUFault of the failed attempt in
// jobDir, which reads the end of each of its logs when called. A log that
// cannot be read shows nothing, as one that is missing; show JOB reports it.
func GPUFault(jobDir string) func() string {
	return func() string {
		for _, name := range []string{"output", state.StderrFileName, state.StdoutFileName} {
			tail, err := readTail(filepath.Join(jobDir, name), gpuFaultLogLimit)
			if err != nil {
				continue
			}
			if line := diagnose.GPUFault(string(tail)); line != "" {
				return line
			}
		}
		return ""
	}
}

// readTail reads at most the last limit bytes of the file at path.
func readTail(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return io.ReadAll(io.NewSectionReader(file, max(info.Size()-limit, 0), limit))
}

// Execution is where a job's own attempt in its run ran and for how long,
// as jobstatus.Execution measures it, for runlineage.NodeFailures; nil when
// either is unknown. spec is its job's, and finishedAt the attempt's
// recorded finish. lineage and the Web UI both read it here.
func Execution(attempt jobstatus.Attempt, spec model.JobSpec, finishedAt string) *runlineage.Execution {
	hosts, elapsed, ok := jobstatus.Execution(attempt, finishedAt, time.Now())
	if !ok {
		return nil
	}
	some := func(count *int) bool { return count != nil && *count > 0 }
	if finishedAt == "" {
		finishedAt = attempt.Wrapper.FinishedAt
	}
	// A time that cannot be read is unknown, as one not recorded.
	finished, err := jobfilter.ParseTimestamp(finishedAt)
	if err != nil {
		finished = time.Time{}
	}
	return &runlineage.Execution{
		Hosts: hosts, Hostname: jobstatus.Hostname(attempt), Elapsed: elapsed, FinishedAt: finished,
		GPUs:         some(attempt.Wrapper.GPUs) || some(spec.GPUs) || some(spec.RequireGPUs),
		NodeAtFinish: attempt.Wrapper.NodeAtFinish,
	}
}

// LineageStatus classifies a resolved job for run lineage summaries, which
// count cancellations as failures. spec is the job's queued spec, whose
// declared outputs decide a success the run left unchecked, as show does.
func LineageStatus(job jobstatus.Job, spec model.JobSpec) string {
	result, hasResult := job.Result(spec)
	exitCode := job.ExitCode
	if hasResult {
		exitCode = result.ExitCode
	}
	switch {
	case !job.Finished():
		return runlineage.StatusUnfinished
	case hasResult && result.OutcomeUnknown:
		return runlineage.StatusUnknown
	case job.Accepted() || exitCode == 0:
		return runlineage.StatusSuccess
	case job.Blocked():
		return runlineage.StatusBlocked
	default:
		return runlineage.StatusFailed
	}
}
