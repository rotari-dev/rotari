package executor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

type slurmJobMetadata struct {
	Executor    string   `json:"executor"`
	JobID       string   `json:"job_id"`
	AttemptID   string   `json:"attempt_id,omitempty"`
	Command     []string `json:"command"`
	SlurmJobID  string   `json:"slurm_job_id"`
	SubmittedAt string   `json:"submitted_at"`
	// PendingLimit is the job's pending limit, which the wait enforces.
	PendingLimit string `json:"pending_limit,omitempty"`
}

const slurmCommandTimeout = 30 * time.Second

var slurmAccountingWait = 60 * time.Second
var slurmPollInterval = time.Second

// Slurm submits jobs to Slurm via sbatch and tracks them through
// squeue/sacct. See submitSlurmJob and waitSlurmJob for the details.
type Slurm struct {
	Store              state.Store
	Logf               func(string, ...any)
	SubmissionRetry    schedulerSubmissionRetryPolicy
	SubmissionSpacing  *schedulerSubmissionGate
	SubmissionInterval time.Duration
}

func NewSlurm(store state.Store, logf func(string, ...any)) Slurm {
	return Slurm{Store: store, Logf: logf, SubmissionRetry: schedulerSubmissionRetries, SubmissionSpacing: schedulerSubmissionSpacing}
}

func (Slurm) Name() string { return "slurm" }

// WithWarnf reports submission retries with warnf; see WarningConfigurer.
func (slurm Slurm) WithWarnf(warnf func(string, ...any)) JobExecutor {
	slurm.SubmissionRetry.Warnf = warnf
	return slurm
}

func (slurm Slurm) WithRunSettings(settings RunSettings) JobExecutor {
	if settings.SubmitRetryLimit > 0 {
		slurm.SubmissionRetry.RetryLimit = settings.SubmitRetryLimit
	}
	if settings.SubmitInterval > 0 {
		slurm.SubmissionInterval = settings.SubmitInterval
	}
	return slurm
}

func (slurm Slurm) Submit(runDir string, job model.JobSpec, options []string) (JobHandle, error) {
	metadata, err := submitSlurmJobWithPolicies(slurm.Store, slurm.Logf, runDir, job, options, slurm.SubmissionRetry, slurm.SubmissionSpacing, slurm.SubmissionInterval)
	if err != nil {
		return JobHandle{}, err
	}
	return JobHandle{Job: job, Native: metadata.SlurmJobID}, nil
}

func (slurm Slurm) SubmitArray(runDir string, jobs []model.JobSpec, options []string) ([]JobHandle, error) {
	return submitSlurmArrayWithPolicies(slurm.Store, slurm.Logf, runDir, jobs, options, slurm.SubmissionRetry, slurm.SubmissionSpacing, slurm.SubmissionInterval)
}

func (Slurm) SupportsSparseArray() bool { return true }

// SupportsArrayThrottle reports that Slurm limits a native array's running
// tasks with --array=...%N.
func (Slurm) SupportsArrayThrottle() bool { return true }

func (slurm Slurm) Wait(runDir string, handle JobHandle) model.JobResult {
	metadata := slurmJobMetadata{
		Executor:   "slurm",
		JobID:      handle.Job.ID,
		AttemptID:  handle.Job.AttemptID,
		Command:    handle.Job.Command,
		SlurmJobID: handle.Native,
	}
	return waitSlurmJob(slurm.Store, runDir, metadata)
}

func (slurm Slurm) Reattach(runDir string, job model.JobSpec) (JobHandle, error) {
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return JobHandle{}, err
	}
	metadata, err := readSlurmMetadata(slurm.Store, jobDir)
	if err != nil {
		return JobHandle{}, err
	}
	if metadata.JobID != job.ID || metadata.AttemptID != "" && metadata.AttemptID != job.AttemptID {
		return JobHandle{}, fmt.Errorf("Slurm metadata does not match job %s attempt %s", job.ID, job.AttemptID)
	}
	return JobHandle{Job: job, Native: metadata.SlurmJobID}, nil
}

func (slurm Slurm) Suspend(jobDir string) error {
	return slurm.scontrol(jobDir, "suspend")
}

func (slurm Slurm) Resume(jobDir string) error {
	return slurm.scontrol(jobDir, "resume")
}

func (slurm Slurm) Cancel(jobDir string) error {
	metadata, err := readSlurmMetadata(slurm.Store, jobDir)
	if err != nil {
		return err
	}
	if output, err := runSlurmCommand("scancel", metadata.SlurmJobID); err != nil {
		return fmt.Errorf("scancel %s: %w", metadata.SlurmJobID, SchedulerCommandHint("scancel", output, err))
	}
	return nil
}

func (slurm Slurm) scontrol(jobDir, command string) error {
	metadata, err := readSlurmMetadata(slurm.Store, jobDir)
	if err != nil {
		return err
	}
	if output, err := runSlurmCommand("scontrol", command, metadata.SlurmJobID); err != nil {
		return fmt.Errorf("scontrol %s %s: %w", command, metadata.SlurmJobID, SchedulerCommandHint("scontrol", output, err))
	}
	return nil
}

func readSlurmMetadata(store state.Store, jobDir string) (slurmJobMetadata, error) {
	var metadata slurmJobMetadata
	if err := store.ReadJSON(filepath.Join(jobDir, "job.json"), &metadata); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return slurmJobMetadata{}, fmt.Errorf("job is not running")
		}
		return slurmJobMetadata{}, fmt.Errorf("invalid Slurm metadata: %w", err)
	}
	if metadata.SlurmJobID == "" {
		return slurmJobMetadata{}, fmt.Errorf("job is not running")
	}
	return metadata, nil
}

func submitSlurmJob(store state.Store, logf func(string, ...any), runDir string, job model.JobSpec, executorOptions []string) (slurmJobMetadata, error) {
	return submitSlurmJobWithPolicies(store, logf, runDir, job, executorOptions, schedulerSubmissionRetries, schedulerSubmissionSpacing, 0)
}

func submitSlurmJobWithPolicies(store state.Store, logf func(string, ...any), runDir string, job model.JobSpec, executorOptions []string, retryPolicy schedulerSubmissionRetryPolicy, spacing *schedulerSubmissionGate, interval time.Duration) (slurmJobMetadata, error) {
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return slurmJobMetadata{}, err
	}
	if err := os.MkdirAll(jobDir, store.DirectoryMode); err != nil {
		return slurmJobMetadata{}, err
	}
	if err := state.WriteJSON(filepath.Join(jobDir, "command.json"), job); err != nil {
		return slurmJobMetadata{}, err
	}
	checks, err := JobPrestart(job, job.EnvMode)
	if err != nil {
		return slurmJobMetadata{}, err
	}
	wrapperPath := filepath.Join(jobDir, "slurm-wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(StatusWrapperScriptWithDestinations(job.Command, jobDir, jobEnvironment(job), job.WorkingDirectory, checks, job.Timeout, job.EffectiveLogMode(), job.OpenMode, job.Output, job.Error, job.EnvMode)), store.ScriptMode); err != nil {
		return slurmJobMetadata{}, err
	}
	stdoutPath := filepath.Join(jobDir, state.StdoutFileName)
	stderrPath := filepath.Join(jobDir, state.StderrFileName)
	if job.EffectiveLogMode() == model.LogModeMerge {
		stdoutPath, stderrPath = filepath.Join(jobDir, "output"), filepath.Join(jobDir, "output")
	}
	args := []string{"--parsable", "--job-name=" + schedulerJobName(job), "--output=" + stdoutPath, "--error=" + stderrPath}
	expandedOptions, err := ExpandShellOptions(executorOptions)
	if err != nil {
		return slurmJobMetadata{}, err
	}
	args = append(args, expandedOptions...)
	if job.EnvMode == model.EnvModeNone {
		args = append(args, "--export=NONE")
	} else {
		args = append(args, "--export=ALL")
	}
	args = append(args, wrapperPath)
	output, err := retryPolicy.submitJobs(store, logf, runDir, []model.JobSpec{job}, "slurm", func() ([]byte, error) {
		spacing.wait("slurm", interval)
		return runSlurmCommand("sbatch", args...)
	})
	if err != nil {
		return slurmJobMetadata{}, sbatchFailure("sbatch", err, output)
	}
	slurmJobID, err := slurmSubmissionID(output)
	if err != nil {
		return slurmJobMetadata{}, err
	}
	metadata := slurmJobMetadata{
		Executor: "slurm", JobID: job.ID, AttemptID: job.AttemptID, Command: job.Command,
		SlurmJobID: slurmJobID, SubmittedAt: nowRFC3339(), PendingLimit: job.PendingLimit,
	}
	if err := state.WriteJSON(filepath.Join(jobDir, "job.json"), metadata); err != nil {
		return slurmJobMetadata{}, &slurmSubmissionError{cause: err, kind: model.SubmissionAmbiguous, jobID: slurmJobID}
	}
	logf("[%s] submit job=%s slurm_job_id=%s command=%s\n", metadata.SubmittedAt, job.ID, slurmJobID, strings.Join(job.Command, " "))
	return metadata, nil
}

func submitSlurmArray(store state.Store, logf func(string, ...any), runDir string, jobs []model.JobSpec, executorOptions []string) ([]JobHandle, error) {
	return submitSlurmArrayWithPolicies(store, logf, runDir, jobs, executorOptions, schedulerSubmissionRetries, schedulerSubmissionSpacing, 0)
}

func submitSlurmArrayWithPolicies(store state.Store, logf func(string, ...any), runDir string, jobs []model.JobSpec, executorOptions []string, retryPolicy schedulerSubmissionRetryPolicy, spacing *schedulerSubmissionGate, interval time.Duration) ([]JobHandle, error) {
	if len(jobs) == 0 || jobs[0].ArrayTaskID == nil {
		return nil, errors.New("empty Slurm array")
	}
	command := jobs[0].Command
	first, last := jobs[0].ArrayFirst, jobs[0].ArrayLast
	for _, job := range jobs {
		if job.ArrayTaskID == nil || job.ArrayFirst != first || job.ArrayLast != last || !sameStrings(job.Command, command) {
			return nil, errors.New("Slurm array tasks must share one command and range")
		}
		jobDir, err := state.AttemptJobDir(runDir, job)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(jobDir, store.DirectoryMode); err != nil {
			return nil, err
		}
		if err := state.WriteJSON(filepath.Join(jobDir, "command.json"), job); err != nil {
			return nil, err
		}
	}
	wrapperPath := filepath.Join(runDir, jobs[0].ArrayGroup+"-array-wrapper.sh")
	wrapper, err := schedulerArrayWrapperScript(jobs, "SLURM_ARRAY_TASK_ID")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(wrapperPath, []byte(wrapper), store.ScriptMode); err != nil {
		return nil, err
	}
	expandedOptions, err := ExpandShellOptions(executorOptions)
	if err != nil {
		return nil, err
	}
	for _, option := range expandedOptions {
		if option == "--array" || strings.HasPrefix(option, "--array=") {
			return nil, errors.New("executor options must not include --array when rotari --array is used")
		}
	}
	args := []string{
		"--parsable",
		"--array=" + slurmArrayOption(jobs, first, last),
		"--job-name=" + schedulerArrayName(jobs[0]),
		"--output=/dev/null",
		"--error=/dev/null",
	}
	args = append(args, expandedOptions...)
	if jobs[0].EnvMode == model.EnvModeNone {
		args = append(args, "--export=NONE")
	} else {
		args = append(args, "--export=ALL")
	}
	args = append(args, wrapperPath)
	output, err := retryPolicy.submitJobs(store, logf, runDir, jobs, "slurm", func() ([]byte, error) {
		spacing.wait("slurm", interval)
		return runSlurmCommand("sbatch", args...)
	})
	if err != nil {
		return nil, sbatchFailure("sbatch array", err, output)
	}
	masterID, err := slurmSubmissionID(output)
	if err != nil {
		return nil, err
	}
	handles := make([]JobHandle, 0, len(jobs))
	for _, job := range jobs {
		task := *job.ArrayTaskID
		nativeID := fmt.Sprintf("%s_%d", masterID, task)
		metadata := slurmJobMetadata{Executor: "slurm", JobID: job.ID, AttemptID: job.AttemptID, Command: job.Command, SlurmJobID: nativeID, SubmittedAt: nowRFC3339(), PendingLimit: job.PendingLimit}
		jobDir, err := state.AttemptJobDir(runDir, job)
		if err != nil {
			return nil, err
		}
		if err := state.WriteJSON(filepath.Join(jobDir, "job.json"), metadata); err != nil {
			return nil, &slurmSubmissionError{cause: err, kind: model.SubmissionAmbiguous, jobID: masterID, array: true}
		}
		handles = append(handles, JobHandle{Job: job, Native: nativeID})
	}
	return handles, nil
}

func slurmSubmissionID(output []byte) (string, error) {
	raw := strings.TrimSpace(string(output))
	id, _, _ := strings.Cut(raw, ";")
	if n, err := strconv.ParseUint(id, 10, 64); err != nil || n == 0 {
		return "", &slurmSubmissionError{cause: fmt.Errorf("sbatch returned no valid job id: %q", limitSchedulerEventText(raw)), kind: model.SubmissionAmbiguous}
	}
	return id, nil
}

func slurmArrayOption(jobs []model.JobSpec, first, last int) string {
	return slurmTaskList(jobs, first, last) + arrayThrottleSuffix(jobs)
}

func slurmTaskList(jobs []model.JobSpec, first, last int) string {
	if completeTaskRange(jobs, first, last) {
		return fmt.Sprintf("%d-%d", first, last)
	}
	tasks := make([]string, 0, len(jobs))
	for _, job := range jobs {
		tasks = append(tasks, strconv.Itoa(*job.ArrayTaskID))
	}
	return strings.Join(tasks, ",")
}

// arrayThrottleSuffix is the "%N" that Slurm and LSF append to an array's
// index list to run at most N tasks at once, or "" for an array without a
// limit.
func arrayThrottleSuffix(jobs []model.JobSpec) string {
	if len(jobs) == 0 || jobs[0].ArrayConcurrency <= 0 {
		return ""
	}
	return "%" + strconv.Itoa(jobs[0].ArrayConcurrency)
}

func completeTaskRange(jobs []model.JobSpec, first, last int) bool {
	if len(jobs) != last-first+1 {
		return false
	}
	seen := make(map[int]bool, len(jobs))
	for _, job := range jobs {
		if job.ArrayTaskID == nil || *job.ArrayTaskID < first || *job.ArrayTaskID > last || seen[*job.ArrayTaskID] {
			return false
		}
		seen[*job.ArrayTaskID] = true
	}
	return len(seen) == len(jobs)
}

func waitSlurmJob(store state.Store, runDir string, job slurmJobMetadata) model.JobResult {
	jobDir, err := state.AttemptJobDir(runDir, model.JobSpec{ID: job.JobID, AttemptID: job.AttemptID})
	if err != nil {
		return model.JobResult{ID: job.JobID, Command: job.Command, ExitCode: 1, Error: err.Error()}
	}
	return waitForSchedulerResult(store, jobDir, job.JobID, job.Command, schedulerPollingPolicy{
		SlurmJobID:     job.SlurmJobID,
		AccountingWait: slurmAccountingWait, PollInterval: slurmPollInterval,
		UnavailableError: "Slurm accounting result and wrapper status are unavailable",
		JobState: func() schedulerQuery {
			state, reason, err := slurmJobState(job.SlurmJobID)
			return schedulerQuery{State: state, Reason: reason, Err: err, Terminal: slurmTerminalStates[strings.ToUpper(state)]}
		},
		Accounting: func() schedulerAccounting {
			return slurmAccounting(job.SlurmJobID)
		},
		MemoryAccounting: func() (model.SlurmMemoryEvidence, bool, error) {
			return slurmMemoryAccounting(job.SlurmJobID)
		},
		Cancel: func() error { return cancelNativeJob(runSlurmCommand, "scancel", job.SlurmJobID) },
	})
}

// ValidSlurmJobID accepts the job and array task IDs rotari records.
func ValidSlurmJobID(jobID string) bool {
	return validNativeIdentity("slurm", jobID)
}

func slurmJobActive(jobID string) (bool, error) {
	schedulerState, _, err := slurmJobState(jobID)
	return schedulerState != "", err
}

// slurmQueueCommand asks for the job's state and, for a pending job, Slurm's
// reason for not starting it (%r), such as Resources or
// QOSMaxJobsPerUserLimit.
func slurmQueueCommand(jobID string) []string {
	return []string{"squeue", "--noheader", "--jobs", jobID, "--format=%T|%r"}
}

func slurmAccountingCommand(jobID string) []string {
	return []string{"sacct", "--noheader", "--parsable2", "--allocations", "--jobs", jobID, "--format=State,ExitCode,NodeList,ElapsedRaw"}
}

// slurmJobState returns the job's state and pending reason from squeue, or
// no state once slurmctld no longer holds the job.
func slurmJobState(jobID string) (string, string, error) {
	command := slurmQueueCommand(jobID)
	output, err := runSlurmCommand(command[0], command[1:]...)
	if err != nil {
		if schedulerForgotJob("slurm", err, output) {
			// slurmctld no longer holds the job, which MinJobAge allows once
			// it has ended.
			return "", "", nil
		}
		return "", "", SchedulerCommandHint("squeue", output, err)
	}
	state, reason := parseSlurmQueueLine(string(output))
	return state, reason, nil
}

// parseSlurmQueueLine reads "STATE|REASON" from squeue. A running job's
// reason is "None", which is no reason.
func parseSlurmQueueLine(output string) (string, string) {
	line, _, _ := strings.Cut(strings.TrimSpace(output), "\n")
	state, reason, _ := strings.Cut(line, "|")
	return strings.ToLower(strings.TrimSpace(state)), schedulerReasonText(reason)
}

// slurmTerminalStates are the sacct states of a job that has ended; any other
// state, such as RUNNING or REQUEUED, is not a result yet.
var slurmTerminalStates = map[string]bool{
	"BOOT_FAIL": true, "CANCELLED": true, "COMPLETED": true, "DEADLINE": true, "FAILED": true,
	"NODE_FAIL": true, "OUT_OF_MEMORY": true, "PREEMPTED": true, "TIMEOUT": true,
}

func slurmAccounting(jobID string) schedulerAccounting {
	command := slurmAccountingCommand(jobID)
	output, err := runSlurmCommand(command[0], command[1:]...)
	if err != nil {
		return schedulerAccounting{Err: SchedulerCommandHint("sacct", output, err)}
	}
	accounting := parseSlurmAccounting(output)
	if accounting.Resolved {
		accounting.Status.FinishedAt = nowRFC3339()
	}
	return accounting
}

var slurmExitCodeField = regexp.MustCompile(`^[0-9]+:[0-9]+$`)

func parseSlurmAccounting(output []byte) schedulerAccounting {
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		fields := strings.Split(strings.TrimSpace(scanner.Text()), "|")
		if len(fields) < 2 || strings.TrimSpace(fields[0]) == "" {
			continue
		}
		// sacct reports states such as "CANCELLED by 1234" or "CANCELLED+".
		state := strings.TrimRight(strings.Fields(fields[0])[0], "+")
		if !slurmTerminalStates[state] {
			return schedulerAccounting{State: strings.ToLower(state)}
		}
		exitCode := parseSlurmExitCode(fields[1])
		if state == "COMPLETED" {
			exitCode = 0
		} else if exitCode == 0 {
			// A job cancelled while pending, or ended by a time limit, can report 0:0.
			exitCode = 1
		}
		phase := strings.ToLower(state)
		record := schedulerAccounting{Status: WrapperStatus{Phase: phase, ExitCode: exitCode, Error: phase}, Resolved: true}
		if raw := strings.TrimSpace(fields[1]); slurmExitCodeField.MatchString(raw) {
			record.Slurm.SacctExitCode = raw
		}
		// Optional fields must never invalidate a known outcome. Older
		// clients and the recovery probes supply only State and ExitCode.
		if len(fields) >= 3 {
			nodes := strings.TrimSpace(fields[2])
			switch strings.ToLower(nodes) {
			case "", "unknown", "none", "(null)", "n/a", "none assigned", "null", "unassigned":
			default:
				record.Slurm.NodeList = schedulerSafeText(nodes)
			}
		}
		if len(fields) >= 4 {
			if seconds, err := strconv.ParseInt(strings.TrimSpace(fields[3]), 10, 64); err == nil && seconds >= 0 {
				record.Slurm.ElapsedSeconds = &seconds
			}
		}
		return record
	}
	if err := scanner.Err(); err != nil {
		return schedulerAccounting{Err: err}
	}
	if text := strings.TrimSpace(string(output)); text != "" {
		return schedulerAccounting{Err: fmt.Errorf("unrecognized sacct record: %s", limitSchedulerEventText(text))}
	}
	return schedulerAccounting{}
}

func runSlurmCommand(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), slurmCommandTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s %w after %s", name, ErrCommandTimeout, slurmCommandTimeout)
	}
	return output, err
}

// parseSlurmExitCode reads sacct's "code:signal". A job ended by a signal
// reports code 0, so the signal gives its exit code as a shell would report it.
func parseSlurmExitCode(value string) int {
	codeText, signalText, _ := strings.Cut(value, ":")
	code, err := strconv.Atoi(codeText)
	if err != nil {
		return 1
	}
	if code == 0 {
		if signal, err := strconv.Atoi(signalText); err == nil {
			return signalExitCode(signal)
		}
	}
	return code
}
