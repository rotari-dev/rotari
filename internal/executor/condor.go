package executor

import (
	"bytes"
	"context"
	"encoding/json"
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

const condorAccountingWait = 60 * time.Second
const condorCommandTimeout = 30 * time.Second

// condorNotStarted is a job-side expression that is true until HTCondor has
// started the job once. In the job's requirements it keeps HTCondor from
// starting an evicted job again: that takes a few seconds, while
// periodic_remove is evaluated only about once a minute.
const condorNotStarted = "(NumJobStarts =?= undefined || NumJobStarts == 0)"

// condorEnded removes a job that has started and is idle or held again, even
// with no coordinator running to do so.
const condorEnded = "(NumJobStarts > 0) && (JobStatus == 1 || JobStatus == 5)"

// JobStatus values of a job ClassAd.
const (
	condorIdle               = 1
	condorRunning            = 2
	condorRemoved            = 3
	condorCompleted          = 4
	condorHeld               = 5
	condorTransferringOutput = 6
	condorSuspended          = 7
)

// HoldReasonCode values of a hold the user asked for: with condor_hold, and
// with hold = true at submission.
const (
	condorHeldByUser   = 1
	condorHeldAtSubmit = 15
)

type condorJobMetadata struct {
	Executor    string   `json:"executor"`
	JobID       string   `json:"job_id"`
	AttemptID   string   `json:"attempt_id,omitempty"`
	Command     []string `json:"command"`
	CondorJobID string   `json:"condor_job_id"`
	// Schedd names the schedd that holds the job: job IDs are only unique
	// within one, and another host may use another by default.
	Schedd      string `json:"condor_schedd"`
	SubmittedAt string `json:"submitted_at"`
	// PendingLimit is the job's pending limit, which the wait enforces.
	PendingLimit string `json:"pending_limit,omitempty"`
}

// Condor submits jobs to HTCondor through the condor_* commands, in a pool
// whose execute hosts see the state directory at the same path; it does not
// use HTCondor's file transfer. Array tasks are submitted independently.
type Condor struct {
	Store              state.Store
	Logf               func(string, ...any)
	SubmissionRetry    schedulerSubmissionRetryPolicy
	SubmissionSpacing  *schedulerSubmissionGate
	SubmissionInterval time.Duration
}

func NewCondor(store state.Store, logf func(string, ...any)) Condor {
	return Condor{Store: store, Logf: logf, SubmissionRetry: schedulerSubmissionRetries, SubmissionSpacing: schedulerSubmissionSpacing}
}

func (Condor) Name() string { return "condor" }

// WithWarnf reports submission retries with warnf; see WarningConfigurer.
func (condor Condor) WithWarnf(warnf func(string, ...any)) JobExecutor {
	condor.SubmissionRetry.Warnf = warnf
	return condor
}

func (condor Condor) WithRunSettings(settings RunSettings) JobExecutor {
	if settings.SubmitRetryLimit > 0 {
		condor.SubmissionRetry.RetryLimit = settings.SubmitRetryLimit
	}
	if settings.SubmitInterval > 0 {
		condor.SubmissionInterval = settings.SubmitInterval
	}
	return condor
}

func (condor Condor) Submit(runDir string, job model.JobSpec, options []string) (JobHandle, error) {
	metadata, err := condor.submit(runDir, job, options)
	if err != nil {
		return JobHandle{}, err
	}
	return JobHandle{Job: job, Native: metadata.CondorJobID}, nil
}

func (condor Condor) Wait(runDir string, handle JobHandle) model.JobResult {
	failed := func(err error) model.JobResult {
		return model.JobResult{ID: handle.Job.ID, Command: handle.Job.Command, ExitCode: 1, Error: err.Error()}
	}
	jobDir, err := state.AttemptJobDir(runDir, handle.Job)
	if err != nil {
		return failed(err)
	}
	// The handle has the job ID alone; the record also names its schedd.
	metadata, err := readCondorMetadata(condor.Store, jobDir)
	if err != nil {
		return failed(err)
	}
	return waitCondorJob(condor.Store, jobDir, metadata, schedulerTiming{})
}

func (condor Condor) Reattach(runDir string, job model.JobSpec) (JobHandle, error) {
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return JobHandle{}, err
	}
	metadata, err := readCondorMetadata(condor.Store, jobDir)
	if err != nil {
		return JobHandle{}, err
	}
	if metadata.Executor != "condor" || metadata.JobID != job.ID || metadata.AttemptID != job.AttemptID {
		return JobHandle{}, fmt.Errorf("HTCondor metadata does not match job %s attempt %s", job.ID, job.AttemptID)
	}
	return JobHandle{Job: job, Native: metadata.CondorJobID}, nil
}

func (condor Condor) Cancel(jobDir string) error { return condor.act(jobDir, "condor_rm") }

func (condor Condor) Suspend(jobDir string) error { return condor.act(jobDir, "condor_suspend") }

func (condor Condor) Resume(jobDir string) error { return condor.act(jobDir, "condor_continue") }

func (condor Condor) act(jobDir, command string) error {
	metadata, err := readCondorMetadata(condor.Store, jobDir)
	if err != nil {
		return err
	}
	return condorAct(command, metadata)
}

func condorAct(command string, metadata condorJobMetadata) error {
	if output, err := runCondorCommand(command, append(condorScheddArguments(metadata.Schedd), metadata.CondorJobID)...); err != nil {
		return fmt.Errorf("%s %s: %w", command, metadata.CondorJobID, SchedulerCommandHint(command, output, err))
	}
	return nil
}

func readCondorMetadata(store state.Store, jobDir string) (condorJobMetadata, error) {
	var metadata condorJobMetadata
	if err := store.ReadJSON(filepath.Join(jobDir, "job.json"), &metadata); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return condorJobMetadata{}, errors.New("job is not running")
		}
		return condorJobMetadata{}, fmt.Errorf("invalid HTCondor metadata: %w", err)
	}
	if metadata.CondorJobID == "" || metadata.Schedd == "" {
		return condorJobMetadata{}, errors.New("job is not running")
	}
	return metadata, nil
}

func (condor Condor) submit(runDir string, job model.JobSpec, options []string) (condorJobMetadata, error) {
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return condorJobMetadata{}, err
	}
	// The submit description needs absolute paths: HTCondor reads relative
	// ones from the job's initial directory.
	if jobDir, err = filepath.Abs(jobDir); err != nil {
		return condorJobMetadata{}, err
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return condorJobMetadata{}, err
	}
	description, err := condorDescription(job, jobDir, workingDirectory, options)
	if err != nil {
		return condorJobMetadata{}, err
	}
	if err := os.MkdirAll(jobDir, condor.Store.DirectoryMode); err != nil {
		return condorJobMetadata{}, err
	}
	if err := state.WriteJSON(filepath.Join(jobDir, "command.json"), job); err != nil {
		return condorJobMetadata{}, err
	}
	checks, err := JobPrestart(job, job.EnvMode)
	if err != nil {
		return condorJobMetadata{}, err
	}
	wrapper := condorWrapperScript(job, jobDir, checks)
	if err := os.WriteFile(filepath.Join(jobDir, condorWrapperName), []byte(wrapper), condor.Store.ScriptMode); err != nil {
		return condorJobMetadata{}, err
	}
	descriptionPath := filepath.Join(jobDir, "condor.sub")
	if err := os.WriteFile(descriptionPath, []byte(description), condor.Store.FileMode); err != nil {
		return condorJobMetadata{}, err
	}
	output, err := condor.SubmissionRetry.submitJobs(condor.Store, condor.Logf, runDir, []model.JobSpec{job}, "condor", func() ([]byte, error) {
		condor.SubmissionSpacing.wait("condor", condor.SubmissionInterval)
		return runCondorCommand("condor_submit", "-terse", descriptionPath)
	})
	if err != nil {
		return condorJobMetadata{}, fmt.Errorf("condor_submit: %w: %s", err, strings.TrimSpace(string(output)))
	}
	jobID, err := parseCondorJobID(string(output))
	if err != nil {
		return condorJobMetadata{}, err
	}
	schedd, err := condorScheddOf(jobID, job.AttemptID, time.Sleep)
	if err != nil {
		// Without its schedd's name the job could not be followed from
		// another host, so it is not left behind.
		err = fmt.Errorf("HTCondor accepted job %s, but its schedd could not be identified: %w", jobID, err)
		if output, removeErr := runCondorCommand("condor_rm", jobID); removeErr != nil {
			return condorJobMetadata{}, fmt.Errorf("%w; it may still run, since condor_rm failed: %w", err, SchedulerCommandHint("condor_rm", output, removeErr))
		}
		return condorJobMetadata{}, fmt.Errorf("%w; rotari removed it", err)
	}
	metadata := condorJobMetadata{
		Executor: "condor", JobID: job.ID, AttemptID: job.AttemptID, Command: job.Command,
		CondorJobID: jobID, Schedd: schedd, SubmittedAt: nowRFC3339(), PendingLimit: job.PendingLimit,
	}
	if err := state.WriteJSON(filepath.Join(jobDir, "job.json"), metadata); err != nil {
		return condorJobMetadata{}, err
	}
	if condor.Logf != nil {
		condor.Logf("[%s] submit job=%s condor_job_id=%s command=%s\n", metadata.SubmittedAt, job.ID, jobID, strings.Join(job.Command, " "))
	}
	return metadata, nil
}

const condorWrapperName = "condor-wrapper.sh"

// condorDescription is the submit description of job. The user's submit
// commands are in it too, after CondorOptions checked them.
func condorDescription(job model.JobSpec, jobDir, workingDirectory string, options []string) (string, error) {
	commands, err := CondorOptions(options)
	if err != nil {
		return "", err
	}
	stdoutPath := filepath.Join(jobDir, state.StdoutFileName)
	stderrPath := filepath.Join(jobDir, state.StderrFileName)
	if job.EffectiveLogMode() == model.LogModeMerge {
		stdoutPath, stderrPath = filepath.Join(jobDir, "output"), filepath.Join(jobDir, "output")
	}
	getenv := "true"
	if job.EnvMode == model.EnvModeNone {
		getenv = "false"
	}
	var description strings.Builder
	line := func(name, value string) { description.WriteString(name + " = " + value + "\n") }
	line("universe", "vanilla")
	for _, path := range []struct{ name, value string }{
		{"executable", filepath.Join(jobDir, condorWrapperName)},
		{"initialdir", workingDirectory},
		{"output", stdoutPath},
		{"error", stderrPath},
	} {
		value, err := condorLiteral(path.value)
		if err != nil {
			return "", fmt.Errorf("HTCondor cannot take the %s path: %w", path.name, err)
		}
		line(path.name, value)
	}
	name, err := condorLiteral(schedulerJobName(job))
	if err != nil {
		return "", fmt.Errorf("HTCondor cannot take the job name: %w", err)
	}
	line("batch_name", name)
	line("transfer_executable", "false")
	line("should_transfer_files", "NO")
	line("getenv", getenv)
	line("periodic_remove", condorEnded)
	line("MY."+condorAttemptAttribute, strconv.Quote(job.AttemptID))
	requirements := condorNotStarted
	for _, command := range commands {
		if command.normalized == "requirements" {
			requirements += " && (" + command.Value + ")"
			continue
		}
		line(command.Name, command.Value)
	}
	line("requirements", requirements)
	description.WriteString("queue\n")
	return description.String(), nil
}

// condorLiteral is text as the value of a submit command, which would expand
// $(NAME), end at a line break, continue after a final backslash, and lose
// spaces at its ends.
func condorLiteral(text string) (string, error) {
	switch {
	case strings.ContainsAny(text, "\n\r\x00"):
		return "", fmt.Errorf("%q contains a line break or NUL", text)
	case strings.HasSuffix(text, `\`):
		return "", fmt.Errorf("%q ends with a backslash", text)
	case strings.TrimSpace(text) != text:
		return "", fmt.Errorf("%q starts or ends with a space", text)
	}
	return strings.ReplaceAll(text, "$", "$(DOLLAR)"), nil
}

const condorAttemptAttribute = "RotariAttemptID"

// CondorOption is one submit command given as an executor option.
type CondorOption struct {
	Name, Value string
	// normalized is Name in lowercase without "MY." and underscores, so
	// that submit commands and job attributes compare alike.
	normalized string
}

var condorOptionName = regexp.MustCompile(`^(?:\+|[Mm][Yy]\.)?[A-Za-z_][A-Za-z0-9_]*$`)

// condorReservedOptions are the submit commands, and the job attributes they
// set, that an executor option may not set, with what to do instead.
var condorReservedOptions = func() map[string]string {
	reserved := map[string]string{}
	for reason, names := range map[string]string{
		"rotari sets it": "executable cmd arguments args universe jobuniverse output out error err initialdir iwd jobiwd " +
			"periodicremove queue " + strings.ToLower(condorAttemptAttribute),
		"use --env and the job's environment mode":                                 "getenv environment env",
		"rotari needs a filesystem the hosts share and transfers no files":         "shouldtransferfiles whentotransferoutput",
		"rotari never lets HTCondor run an attempt twice; use rotari's --retry":    "maxretries jobmaxretries retryuntil onexitremove onexithold periodicrelease successexitcode",
		"the condor executor runs jobs of the vanilla universe, not of containers": "dockerimage containerimage",
	} {
		for _, name := range strings.Fields(names) {
			reserved[name] = reason
		}
	}
	return reserved
}()

// CondorOptions reads executor options as submit commands, KEY=VALUE, and
// refuses those that rotari sets or that break what it relies on. Queue
// validation uses it too, so a refused option stops a run before it starts.
func CondorOptions(options []string) ([]CondorOption, error) {
	words, err := ExpandShellOptions(options)
	if err != nil {
		return nil, err
	}
	commands := make([]CondorOption, 0, len(words))
	for _, word := range words {
		name, value, ok := strings.Cut(word, "=")
		if !ok || !condorOptionName.MatchString(name) {
			return nil, fmt.Errorf("invalid HTCondor option %q: want a submit command as KEY=VALUE without spaces around =, such as request_gpus=1 or 'request_memory=16 GB'; condor_submit's own flags are not taken", word)
		}
		if strings.ContainsAny(value, "\n\r\x00") || strings.HasSuffix(value, `\`) {
			return nil, fmt.Errorf("invalid HTCondor option %q: its value contains a line break or ends with a backslash", word)
		}
		attribute := strings.TrimPrefix(name, "+")
		if len(attribute) > 3 && strings.EqualFold(attribute[:3], "MY.") {
			attribute = attribute[3:]
		}
		normalized := strings.ReplaceAll(strings.ToLower(attribute), "_", "")
		reason, reserved := condorReservedOptions[normalized]
		switch {
		case strings.HasPrefix(normalized, "transfer"):
			reason, reserved = condorReservedOptions["shouldtransferfiles"], true
		case strings.HasPrefix(normalized, "stream"):
			reason, reserved = condorReservedOptions["output"], true
		case normalized == "requirements" && attribute != name:
			reason, reserved = "give it as requirements=EXPRESSION", true
		}
		if reserved {
			return nil, fmt.Errorf("HTCondor option %q is not allowed: %s", name, reason)
		}
		if normalized == "requirements" && strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("HTCondor option %q has no expression", name)
		}
		commands = append(commands, CondorOption{Name: name, Value: value, normalized: normalized})
	}
	return commands, nil
}

var condorTerseRange = regexp.MustCompile(`^([1-9][0-9]*\.[0-9]+) - ([1-9][0-9]*\.[0-9]+)$`)

// parseCondorJobID reads `condor_submit -terse`, which prints the range of
// submitted jobs, "12.0 - 12.0" for one.
func parseCondorJobID(output string) (string, error) {
	text := strings.TrimSpace(output)
	if text == "" {
		return "", errors.New("condor_submit returned an empty job id")
	}
	match := condorTerseRange.FindStringSubmatch(text)
	if match == nil || match[1] != match[2] {
		return "", fmt.Errorf("condor_submit returned an invalid job id %q", text)
	}
	return match[1], nil
}

// condorAd holds the attributes rotari reads of a job ClassAd. An attribute
// that is not set is missing from the JSON.
type condorAd struct {
	ClusterID      int    `json:"ClusterId"`
	ProcID         int    `json:"ProcId"`
	JobStatus      int    `json:"JobStatus"`
	GlobalJobID    string `json:"GlobalJobId"`
	AttemptID      string `json:"RotariAttemptID"`
	NumJobStarts   int    `json:"NumJobStarts"`
	HoldReason     string `json:"HoldReason"`
	HoldReasonCode int    `json:"HoldReasonCode"`
	LastJobStatus  int    `json:"LastJobStatus"`
	LastHoldReason string `json:"LastHoldReason"`
	RemoveReason   string `json:"RemoveReason"`
	ExitBySignal   bool   `json:"ExitBySignal"`
	ExitCode       *int   `json:"ExitCode"`
	ExitSignal     int    `json:"ExitSignal"`
}

const condorAttributes = "ClusterId,ProcId,JobStatus,GlobalJobId," + condorAttemptAttribute + ",NumJobStarts,HoldReason,HoldReasonCode,LastJobStatus,LastHoldReason,RemoveReason,ExitBySignal,ExitCode,ExitSignal"

// condorQueueCommand and condorAccountingCommand query one job, of the local
// default schedd when schedd is "".
func condorQueueCommand(schedd, jobID string) []string {
	return condorQueryCommand("condor_q", schedd, jobID)
}

func condorAccountingCommand(schedd, jobID string) []string {
	return append(condorQueryCommand("condor_history", schedd, jobID), "-limit", "1")
}

// condorHostname is this host's name, a variable for tests.
var condorHostname = os.Hostname

// condorScheddArguments name schedd to a condor command. The schedd of a host
// without a domain has the bare hostname, which -name refuses as an unknown
// host, so on that host it is asked as the default one.
func condorScheddArguments(schedd string) []string {
	if schedd == "" {
		return nil
	}
	if !strings.ContainsAny(schedd, ".@") {
		if host, err := condorHostname(); err == nil && strings.EqualFold(host, schedd) {
			return nil
		}
	}
	return []string{"-name", schedd}
}

func condorQueryCommand(command, schedd, jobID string) []string {
	words := append([]string{command}, condorScheddArguments(schedd)...)
	return append(words, jobID, "-json", "-attributes", condorAttributes)
}

// parseCondorAd reads the answer about the job jobID of the attempt
// attemptID; ok is false when it lists no job. condor_q prints nothing then,
// and condor_history an empty list. An answer about another job, as from a
// schedd whose IDs started over, is an error.
func parseCondorAd(output []byte, jobID, attemptID string) (ad condorAd, ok bool, err error) {
	if len(bytes.TrimSpace(output)) == 0 {
		return condorAd{}, false, nil
	}
	var ads []condorAd
	if err := json.Unmarshal(output, &ads); err != nil {
		return condorAd{}, false, fmt.Errorf("parse HTCondor JSON: %w", err)
	}
	if len(ads) == 0 {
		return condorAd{}, false, nil
	}
	if len(ads) > 1 {
		return condorAd{}, false, fmt.Errorf("HTCondor listed %d jobs for %s", len(ads), jobID)
	}
	ad = ads[0]
	if id := fmt.Sprintf("%d.%d", ad.ClusterID, ad.ProcID); id != jobID || ad.AttemptID != attemptID {
		return condorAd{}, false, fmt.Errorf("HTCondor job %s is not attempt %s: it answered with job %s of attempt %q", jobID, attemptID, id, schedulerSafeText(ad.AttemptID))
	}
	return ad, true, nil
}

func queryCondorAd(command []string, jobID, attemptID string) (condorAd, bool, error) {
	output, err := runCondorCommand(command[0], command[1:]...)
	if err != nil {
		return condorAd{}, false, SchedulerCommandHint(command[0], output, err)
	}
	return parseCondorAd(output, jobID, attemptID)
}

// condorScheddOf is the name of the schedd a job was just submitted to, from
// its GlobalJobId, SCHEDD#JOB#TIME. A short job may have left the queue.
func condorScheddOf(jobID, attemptID string, sleep func(time.Duration)) (string, error) {
	var failure error
	for try := 0; try < 3; try++ {
		if try > 0 {
			sleep(time.Second)
		}
		for _, command := range [][]string{condorQueueCommand("", jobID), condorAccountingCommand("", jobID)} {
			ad, ok, err := queryCondorAd(command, jobID, attemptID)
			if err != nil {
				failure = err
				break
			}
			if !ok {
				failure = fmt.Errorf("neither condor_q nor condor_history lists the job")
				continue
			}
			if schedd, _, found := strings.Cut(ad.GlobalJobID, "#"); found && schedd != "" && !strings.HasPrefix(schedd, "-") {
				return schedd, nil
			}
			return "", fmt.Errorf("the job has no usable GlobalJobId: %q", schedulerSafeText(ad.GlobalJobID))
		}
	}
	return "", failure
}

// Errors of an attempt that started and that HTCondor stopped without ending
// it.
const (
	condorEvictedError = "HTCondor evicted the job after it started; rotari removed it rather than let it run again"
	condorHeldError    = "HTCondor held the job after it started: "
)

// condorQueueState is what ad, a job in the queue, says of the attempt.
// failure is not "" for a job that must not go on: one that started and
// stopped running without ending, since HTCondor would run it again from the
// beginning, or one that HTCondor holds because it cannot run.
func condorQueueState(ad condorAd, started bool) (query schedulerQuery, failure string) {
	started = started || ad.NumJobStarts > 0
	reason := schedulerReasonText(ad.HoldReason)
	switch ad.JobStatus {
	case condorIdle:
		if started {
			return schedulerQuery{State: "evicted", Terminal: true}, condorEvictedError
		}
		return schedulerQuery{State: "pending"}, ""
	case condorHeld:
		if started {
			return schedulerQuery{State: "held", Terminal: true}, condorHeldError + reason
		}
		if ad.HoldReasonCode == condorHeldByUser || ad.HoldReasonCode == condorHeldAtSubmit {
			return schedulerQuery{State: "held", Reason: reason}, ""
		}
		return schedulerQuery{State: "held", Terminal: true}, "HTCondor could not start the job and held it: " + reason
	case condorRunning, condorTransferringOutput:
		return schedulerQuery{State: "running"}, ""
	case condorSuspended:
		return schedulerQuery{State: "suspended"}, ""
	case condorRemoved:
		return schedulerQuery{State: "completing"}, ""
	case condorCompleted:
		return schedulerQuery{State: "completed", Terminal: true}, ""
	}
	return schedulerQuery{Err: fmt.Errorf("condor_q reported the unknown JobStatus %d", ad.JobStatus)}, ""
}

// condorOutcome is the result ad records; ok is false for a job that has not
// ended. A removed job can carry an exit code of 0, so its removal decides.
func condorOutcome(ad condorAd) (status WrapperStatus, ok bool) {
	status = WrapperStatus{Phase: "finished", ExitCode: 1, FinishedAt: nowRFC3339()}
	switch ad.JobStatus {
	case condorRemoved:
		// The job's periodic_remove, condorEnded, can remove it before
		// rotari does; HTCondor's reason is then only that expression.
		if strings.Contains(ad.RemoveReason, "attribute PeriodicRemove ") {
			switch ad.LastJobStatus {
			case condorIdle:
				status.Error = condorEvictedError
				return status, true
			case condorHeld:
				status.Error = condorHeldError + schedulerReasonText(ad.LastHoldReason)
				return status, true
			}
		}
		status.Error = "HTCondor removed the job"
		if reason := schedulerReasonText(ad.RemoveReason); reason != "" {
			status.Error += ": " + reason
		}
	case condorCompleted:
		switch {
		case ad.ExitBySignal:
			if code := signalExitCode(ad.ExitSignal); code != 0 {
				status.ExitCode = code
			}
		case ad.ExitCode != nil:
			status.ExitCode = *ad.ExitCode
		default:
			return WrapperStatus{}, false
		}
	default:
		return WrapperStatus{}, false
	}
	return status, true
}

func waitCondorJob(store state.Store, jobDir string, job condorJobMetadata, timing schedulerTiming) model.JobResult {
	statusPath := filepath.Join(jobDir, "status.json")
	// outcome is the result once the queue query itself has settled it.
	var outcome *WrapperStatus
	return waitForSchedulerResult(store, jobDir, job.JobID, job.Command, schedulerPollingPolicy{
		AccountingWait: condorAccountingWait, PollInterval: time.Second, Timing: timing,
		UnavailableError: "HTCondor job history and wrapper status are unavailable",
		JobState: func() schedulerQuery {
			outcome = nil
			// Read before the query: a job that starts just after HTCondor
			// answered "idle" has not been evicted.
			started := wrapperStarted(store, statusPath)
			ad, listed, err := queryCondorAd(condorQueueCommand(job.Schedd, job.CondorJobID), job.CondorJobID, job.AttemptID)
			if err != nil || !listed {
				return schedulerQuery{Err: err}
			}
			query, failure := condorQueueState(ad, started)
			if failure != "" {
				// Until it is removed the job could still run, so it has
				// not failed yet; the next poll tries again.
				if err := condorAct("condor_rm", job); err != nil {
					return schedulerQuery{Err: err}
				}
				outcome = &WrapperStatus{Phase: "finished", ExitCode: 1, Error: failure, FinishedAt: nowRFC3339()}
			} else if status, ended := condorOutcome(ad); ended && ad.JobStatus == condorCompleted {
				outcome = &status
			}
			return query
		},
		Accounting: func() schedulerAccounting {
			if outcome != nil {
				return schedulerAccounting{Status: *outcome, Resolved: true}
			}
			ad, listed, err := queryCondorAd(condorAccountingCommand(job.Schedd, job.CondorJobID), job.CondorJobID, job.AttemptID)
			if err != nil || !listed {
				return schedulerAccounting{Err: err}
			}
			status, ended := condorOutcome(ad)
			return schedulerAccounting{Status: status, Resolved: ended}
		},
		Cancel: func() error { return condorAct("condor_rm", job) },
	})
}

// runCondorCommand returns the command's standard output, or everything it
// printed when it failed: condor_submit warns on standard error about a
// submission it accepts.
func runCondorCommand(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), condorCommandTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, name, args...)
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s %w after %s", name, ErrCommandTimeout, condorCommandTimeout)
	}
	if err != nil {
		return append(stdout.Bytes(), stderr.Bytes()...), err
	}
	return stdout.Bytes(), nil
}
