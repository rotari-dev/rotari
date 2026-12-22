package executor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

type Local struct {
	Store state.Store
	Logf  func(string, ...any)
	// Warnf, when set, reports warnings apart from Logf's lines; see
	// WarningConfigurer.
	Warnf func(string, ...any)
}

func NewLocal(store state.Store, logf func(string, ...any)) Local {
	return Local{Store: store, Logf: logf}
}

func (Local) Name() string { return "local" }

// WithWarnf reports the executor's warnings with warnf; see WarningConfigurer.
func (local Local) WithWarnf(warnf func(string, ...any)) JobExecutor {
	local.Warnf = warnf
	return local
}

// Submit starts the job, which can be cancelled once Submit returns.
func (local Local) Submit(runDir string, job model.JobSpec, options []string) (JobHandle, error) {
	return JobHandle{Job: job, local: startLocalJob(runDir, job, local.Store, local.Logf, local.Warnf)}, nil
}

// Wait waits for the job that Submit started.
func (local Local) Wait(runDir string, handle JobHandle) model.JobResult {
	return handle.local.wait()
}

func (local Local) Reattach(runDir string, job model.JobSpec) (JobHandle, error) {
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return JobHandle{}, err
	}
	identity, err := LocalJobIdentity(local.Store, jobDir)
	if err != nil && !errors.Is(err, errLaunching) {
		return JobHandle{}, err
	}
	if identity.PID > 0 {
		location := state.LocateProcess(identity)
		if location.Verdict == state.ProcessOtherHost || location.Verdict == state.ProcessOtherNamespace || !location.LocationVerified {
			return JobHandle{}, state.Elsewhere(identity, location)
		}
	}
	return JobHandle{Job: job, local: &localJob{
		job: job, jobDir: jobDir, store: local.Store, logf: local.Logf,
		hostname: identity.Host, identity: identity, reattached: true,
	}}, nil
}

func (local Local) Suspend(jobDir string) error { return local.signal(jobDir, syscall.SIGSTOP) }
func (local Local) Resume(jobDir string) error  { return local.signal(jobDir, syscall.SIGCONT) }

// Cancel records the request before signalling. A SIGTERM that reaches the
// wrapper between installing its traps and spawning the command can be
// deferred until that command finishes, so the wrapper also reads this marker
// around the command launch and stops there.
//
// A job can end between the moment a caller selects it and the signal, so a
// process group that is already gone is not an error: the recorded
// cancellation is all that is left to do. Nor is a job still being launched,
// whose process is not recorded yet: the launch reads the marker before it
// starts the process, and the run reads it again once Submit has returned.
func (local Local) Cancel(jobDir string) error {
	identity, observation, err := local.observe(jobDir)
	launching := errors.Is(err, errLaunching)
	if launching {
		err = state.Elsewhere(identity, state.LocateProcess(identity))
	}
	if err != nil {
		return err
	}
	// codeql[go/path-injection]: jobDir is a validated job directory and cancelled is a fixed file name.
	if err := os.WriteFile(filepath.Join(jobDir, "cancelled"), []byte(nowRFC3339()+"\n"), local.Store.FileMode); err != nil { // NOSONAR: jobDir comes from validated job path helpers.
		return fmt.Errorf("record job cancellation: %w", err)
	}
	if launching {
		// The process may have been recorded, and the run may have looked for
		// the marker, before the marker was written.
		identity, observation, err = local.observe(jobDir)
		if errors.Is(err, errLaunching) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	if observation.Verdict == state.ProcessGone || observation.Verdict == state.ProcessReused {
		return nil
	}
	if err := syscall.Kill(-identity.PID, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

func (local Local) signal(jobDir string, sig syscall.Signal) error {
	identity, observation, err := local.observe(jobDir)
	if err != nil {
		return err
	}
	if observation.Verdict == state.ProcessGone || observation.Verdict == state.ProcessReused {
		return fmt.Errorf("job is not running")
	}
	return syscall.Kill(-identity.PID, sig)
}

// observe reads the job's recorded process and observes its process group
// with the shared rule (state.ObserveProcessGroup). A job on another host or
// in another PID namespace is refused with a *state.ElsewhereError before
// anything is written or signalled.
func (local Local) observe(jobDir string) (state.ProcessIdentity, state.ProcessObservation, error) {
	identity, err := LocalJobIdentity(local.Store, jobDir)
	if err != nil {
		return identity, state.ProcessObservation{}, err
	}
	observation := state.ObserveProcessGroup(identity)
	return identity, observation, state.Elsewhere(identity, observation)
}

// errLaunching is LocalJobIdentity's error for a job whose job.json names the
// local executor while no process is recorded: startLocalJob writes the
// location before it starts the process. Only Cancel tells it apart.
var errLaunching = errors.New("job is not running")

// LocalJobIdentity is the process a local attempt recorded: its host, PID
// namespace, and start from job.json, and its PID from there or from the pid
// file. An attempt from an earlier rotari has only the pid file, and its
// identity names no host or namespace. Without a PID the job is not running.
func LocalJobIdentity(store state.Store, jobDir string) (state.ProcessIdentity, error) {
	var recorded localIdentity
	// codeql[go/path-injection]: jobDir is a validated job directory and job.json is a fixed file name.
	if err := store.ReadJSON(filepath.Join(jobDir, "job.json"), &recorded); err != nil && !errors.Is(err, os.ErrNotExist) {
		return state.ProcessIdentity{}, fmt.Errorf("read local process identity: %w", err)
	}
	identity := recorded.process()
	if identity.PID <= 0 {
		// codeql[go/path-injection]: jobDir is a validated job directory and pid is a fixed file name.
		pidData, err := os.ReadFile(filepath.Join(jobDir, "pid"))
		if errors.Is(err, os.ErrNotExist) && recorded.Executor == "local" {
			return identity, errLaunching
		}
		if err != nil {
			return identity, fmt.Errorf("job is not running")
		}
		identity.PID, err = strconv.Atoi(strings.TrimSpace(string(pidData)))
		if err != nil || identity.PID <= 0 {
			return identity, fmt.Errorf("job is not running")
		}
	}
	return identity, nil
}

// LocalProcessGroupAlive reports whether the process group recorded by a local
// attempt may still exist, by the shared rule (state.ObserveProcessGroup).
// known is false when the PID record cannot be inspected, or when the job
// runs on another host or in another PID namespace, where its PID means
// nothing here. A group whose leader's PID was reused may still hold the
// original's descendants, so it counts as alive.
func LocalProcessGroupAlive(jobDir string) (alive, known bool) {
	if _, err := state.ValidatedStateFile(jobDir, "pid"); err != nil {
		return false, false
	}
	identity, err := LocalJobIdentity(state.NewStore(state.DirectoryMode(), state.FileMode()), jobDir)
	if err != nil || identity.PID <= 1 {
		return false, false
	}
	observation := state.ObserveProcessGroup(identity)
	switch {
	case observation.Verdict == state.ProcessOtherHost || observation.Verdict == state.ProcessOtherNamespace:
		return false, false
	case observation.Verdict == state.ProcessGone:
		return false, true
	case observation.ProbeErr != nil && !errors.Is(observation.ProbeErr, syscall.EPERM):
		return false, false
	default:
		return true, true
	}
}

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func RunLocalJob(runDir string, job model.JobSpec, store state.Store, logf func(string, ...any)) model.JobResult {
	return startLocalJob(runDir, job, store, logf, nil).wait()
}

// localJob is a local job's process, or the result of a job that ended
// before its process started.
type localJob struct {
	job        model.JobSpec
	jobDir     string
	store      state.Store
	logf       func(string, ...any)
	hostname   string
	identity   state.ProcessIdentity
	reattached bool
	process    *exec.Cmd
	logs       *jobLogs
	ended      *model.JobResult
}

func endedLocalJob(result model.JobResult) *localJob {
	return &localJob{ended: &result}
}

// startLocalJob starts job's process and records its pid, which makes the
// job cancellable, before it returns.
// warnf, when set, takes the warnings that otherwise go to logf.
func startLocalJob(runDir string, job model.JobSpec, store state.Store, logf, warnf func(string, ...any)) *localJob {
	hostname, _ := os.Hostname()
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return endedLocalJob(failedLocalResult(job, err))
	}
	if err := os.MkdirAll(jobDir, store.DirectoryMode); err != nil {
		return endedLocalJob(failedLocalResult(job, err))
	}
	if err := store.WriteJSON(filepath.Join(jobDir, "command.json"), job); err != nil {
		return endedLocalJob(failedLocalResult(job, err))
	}
	identity := localIdentity{Executor: "local", Host: hostname, PIDNamespace: state.PIDNamespace()}
	if err := store.WriteJSON(filepath.Join(jobDir, "job.json"), identity); err != nil {
		return endedLocalJob(failedLocalResult(job, fmt.Errorf("record local launch location: %w", err)))
	}
	if job.Name != "" {
		_ = os.WriteFile(filepath.Join(jobDir, "name"), []byte(job.Name+"\n"), store.FileMode)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "submitted_at"), []byte(nowRFC3339()+"\n"), store.FileMode); err != nil {
		return endedLocalJob(failedLocalResult(job, err))
	}
	if _, err := os.Stat(filepath.Join(jobDir, "cancelled")); err == nil {
		return endedLocalJob(RecordCancelledJob(jobDir, job, store))
	}
	if len(job.Command) == 0 {
		return endedLocalJob(model.JobResult{ID: job.ID, Command: job.Command, ExitCode: 1, Error: "empty command"})
	}

	logJob := job
	useHelper := len(job.Output) > 0 || len(job.Error) > 0
	if useHelper {
		logJob.Output, logJob.Error = nil, nil
	}
	logs, err := openJobLogs(jobDir, logJob, store)
	if err != nil {
		return endedLocalJob(failedLocalResult(job, err))
	}
	failed := func(err error) *localJob {
		_ = logs.Close()
		return endedLocalJob(failedLocalResult(job, err))
	}

	checks, err := JobPrestart(job, job.EnvMode)
	if err != nil {
		return failed(err)
	}
	var wrapper string
	if useHelper {
		helper, err := os.Executable()
		if err != nil {
			return failed(fmt.Errorf("locate rotari log helper: %w", err))
		}
		wrapper = LocalStatusWrapperScriptWithLogForwarder(job.Command, jobDir, jobEnvironment(job), job.WorkingDirectory, checks, job.Timeout, job.OpenMode, job.Output, job.Error, helper, job.EnvMode)
	} else {
		wrapper = LocalStatusWrapperScript(job.Command, jobDir, jobEnvironment(job), job.WorkingDirectory, checks, job.Timeout, job.EnvMode)
	}
	wrapperPath := filepath.Join(jobDir, "local-wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(wrapper), store.ScriptMode); err != nil {
		return failed(err)
	}
	process := exec.Command("/bin/sh", wrapperPath)
	if job.EnvMode == model.EnvModeNone {
		process.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
	}
	process.Stdout, process.Stderr = logs.stdout, logs.stderr
	process.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := process.Start(); err != nil {
		_ = os.WriteFile(filepath.Join(jobDir, "status"), []byte("1\n"), store.FileMode)
		_ = os.WriteFile(filepath.Join(jobDir, "finished_at"), []byte(nowRFC3339()+"\n"), store.FileMode)
		logf("fail job=%s command=%s error=%v\n", job.ID, strings.Join(job.Command, " "), err)
		return failed(err)
	}
	_ = os.WriteFile(filepath.Join(jobDir, "pid"), []byte(strconv.Itoa(process.Process.Pid)+"\n"), store.FileMode)
	identity.PID = process.Process.Pid
	identity.ProcessStart = state.ProcessStart(identity.PID)
	if err := store.WriteJSON(filepath.Join(jobDir, "job.json"), identity); err != nil {
		if warnf != nil {
			warnf("cannot publish the local execution identity of job %s (pid %d): %v; termination assessment will remain unknown", job.ID, identity.PID, err)
		} else {
			logf("warning: cannot publish local execution identity job=%s pid=%d: %v; termination assessment will remain unknown\n", job.ID, identity.PID, err)
		}
	}
	logf("[%s] submit job=%s pid=%d command=%s\n", nowRFC3339(), job.ID, process.Process.Pid, strings.Join(job.Command, " "))
	return &localJob{job: job, jobDir: jobDir, store: store, logf: logf, hostname: hostname, process: process, logs: logs}
}

// wait waits for the job's process and records its result.
func (started *localJob) wait() model.JobResult {
	if started.ended != nil {
		return *started.ended
	}
	if started.reattached {
		return started.waitReattached()
	}
	job, jobDir, store := started.job, started.jobDir, started.store
	defer started.logs.Close()
	err := started.process.Wait()
	exitCode := 0
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			exitCode = exitError.ExitCode()
		} else {
			exitCode = 1
		}
	}
	errorMessage := ""
	if _, err := os.Stat(filepath.Join(jobDir, "status.json.timed_out")); err == nil {
		exitCode = TimeoutExitCode
		errorMessage = TimeoutMessage(model.TimeoutSeconds(job.Timeout))
	} else if status, ok := LoadWrapperStatus(store, filepath.Join(jobDir, "status.json")); ok && status.Phase == "finished" && status.ExitCode == exitCode {
		// The wrapper records why it ended the job itself, such as a
		// required path that was not readable before the command started.
		errorMessage = status.Error
	}
	_ = os.WriteFile(filepath.Join(jobDir, "status"), []byte(strconv.Itoa(exitCode)+"\n"), store.FileMode)
	_ = os.WriteFile(filepath.Join(jobDir, "finished_at"), []byte(nowRFC3339()+"\n"), store.FileMode)
	started.logf("%s\n", formatJobResult(job.ID, job.Command, exitCode))
	return model.JobResult{ID: job.ID, Command: job.Command, ExitCode: exitCode, Error: errorMessage, Hosts: []string{started.hostname}}
}

func (started *localJob) waitReattached() model.JobResult {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if status, ok := LoadWrapperStatus(started.store, filepath.Join(started.jobDir, "status.json")); ok {
			switch strings.ToLower(status.Phase) {
			case "finished", "unknown":
				result := jobResultFromStatus(started.job.ID, started.job.Command, status)
				result.AttemptID = started.job.AttemptID
				if len(result.Hosts) == 0 && started.hostname != "" {
					result.Hosts = []string{started.hostname}
				}
				return result
			}
		}
		if started.identity.PID > 0 && state.ObserveProcessGroup(started.identity).Verdict == state.ProcessGone {
			return model.JobResult{
				ID: started.job.ID, AttemptID: started.job.AttemptID, Command: started.job.Command,
				ExitCode: 1, OutcomeUnknown: true, Error: "local process ended without terminal wrapper status",
				Hosts: nonemptyHost(started.hostname),
			}
		}
		<-ticker.C
	}
}

func nonemptyHost(host string) []string {
	if host == "" {
		return nil
	}
	return []string{host}
}

func failedLocalResult(job model.JobSpec, err error) model.JobResult {
	return model.JobResult{ID: job.ID, Command: job.Command, ExitCode: 1, Error: err.Error()}
}

type jobLogs struct {
	stdout, stderr *os.File
	files          []*os.File
}

func (logs *jobLogs) Close() error {
	var firstErr error
	for _, file := range logs.files {
		if err := file.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
func openJobLogs(jobDir string, job model.JobSpec, store state.Store) (*jobLogs, error) {
	logs := &jobLogs{}
	open := func(name string) (*os.File, error) {
		file, err := os.OpenFile(filepath.Join(jobDir, name), os.O_RDWR|os.O_CREATE|os.O_TRUNC, store.FileMode)
		if err == nil {
			logs.files = append(logs.files, file)
		}
		return file, err
	}
	if job.EffectiveLogMode() == model.LogModeSeparate {
		var err error
		logs.stdout, err = open(state.StdoutFileName)
		if err != nil {
			return nil, err
		}
		logs.stderr, err = open(state.StderrFileName)
		if err != nil {
			_ = logs.Close()
			return nil, err
		}
		return logs, nil
	}
	merged, err := open("output")
	if err != nil {
		return nil, err
	}
	logs.stdout, logs.stderr = merged, merged
	return logs, nil
}
func RecordCancelledJob(jobDir string, job model.JobSpec, store state.Store) model.JobResult {
	message := "cancelled before start"
	_ = os.MkdirAll(jobDir, store.DirectoryMode)
	_ = store.WriteJSON(filepath.Join(jobDir, "command.json"), job)
	if job.Name != "" {
		_ = os.WriteFile(filepath.Join(jobDir, "name"), []byte(job.Name+"\n"), store.FileMode)
	}
	_ = os.WriteFile(filepath.Join(jobDir, "submitted_at"), []byte(nowRFC3339()+"\n"), store.FileMode)
	name := "output"
	if job.EffectiveLogMode() == model.LogModeSeparate {
		name = state.StderrFileName
	}
	_ = os.WriteFile(filepath.Join(jobDir, name), []byte(message+"\n"), store.FileMode)
	_ = os.WriteFile(filepath.Join(jobDir, "status"), []byte("143\n"), store.FileMode)
	_ = os.WriteFile(filepath.Join(jobDir, "finished_at"), []byte(nowRFC3339()+"\n"), store.FileMode)
	return model.JobResult{ID: job.ID, Command: job.Command, ExitCode: 143, Error: message}
}
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
func formatJobResult(jobID string, command []string, exitCode int) string {
	if exitCode == 0 {
		return fmt.Sprintf("success job=%s", jobID)
	}
	return fmt.Sprintf("fail job=%s exit=%d command=%s", jobID, exitCode, strings.Join(command, " "))
}
