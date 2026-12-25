package executor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

const schedulerMaxJobNameBytes = 96

// schedulerJobName names a single scheduler job so a listing such as squeue
// identifies it: "JOB_NAME (rotari show ATTEMPT_ID)" for a named job, the
// name first because listings cut names to their column width, and
// "rotari show ATTEMPT_ID (COMMAND)" for a job without a name. A long name is
// shortened before the attempt ID, which is always kept.
func schedulerJobName(job model.JobSpec) string {
	prefix := "rotari show " + job.AttemptID
	if name, ok := schedulerNameOf(job); ok {
		suffix := " (" + prefix + ")"
		if len(name)+len(suffix) <= schedulerMaxJobNameBytes {
			return name + suffix
		}
		nameBytes := schedulerMaxJobNameBytes - len(suffix) - len("...")
		if nameBytes <= 0 {
			return truncateSchedulerJobName(name)
		}
		return truncateUTF8(name, nameBytes) + "..." + suffix
	}
	command := strings.Join(job.Command, " ")
	if command == "" {
		return truncateSchedulerJobName(prefix)
	}
	if len(prefix)+3+len(command) <= schedulerMaxJobNameBytes {
		return prefix + " (" + command + ")"
	}
	commandBytes := schedulerMaxJobNameBytes - len(prefix) - 3 - len("...")
	if commandBytes <= 0 {
		return truncateSchedulerJobName(prefix)
	}
	return prefix + " (" + truncateUTF8(command, commandBytes) + "...)"
}

// schedulerNameOf returns the job's own name for a scheduler, with control
// and format characters, which a job name may contain, replaced by "_". A job without
// --job-name has no name, or its job ID as one.
func schedulerNameOf(job model.JobSpec) (string, bool) {
	if job.Name == "" || job.Name == job.ID {
		return "", false
	}
	return schedulerSafeText(job.Name), true
}

// schedulerSafeText replaces control and format characters, such as a
// bidirectional override that would reorder a listing's text, with "_".
func schedulerSafeText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '_'
		}
		return r
	}, text)
}

// schedulerArrayName names a native array after its project and array job,
// "rotari:PROJECT/JOB_NAME", so scheduler listings can be matched to rotari.
// JOB_NAME is the array's --job-name, or its job ID when it has none.
func schedulerArrayName(job model.JobSpec) string {
	name := schedulerSafeText(arrayJobName(job))
	if job.ProjectName != "" {
		name = job.ProjectName + "/" + name
	}
	return truncateSchedulerJobName("rotari:" + name)
}

// arrayJobName is the name of the array job a task belongs to: its name
// without the "[N]" task suffix, or the array's job ID when it has none.
func arrayJobName(job model.JobSpec) string {
	name := job.Name
	if job.ArrayTaskID != nil {
		name = strings.TrimSuffix(name, fmt.Sprintf("[%d]", *job.ArrayTaskID))
	}
	if name == "" || name == job.ID {
		if job.ArrayGroup != "" {
			return job.ArrayGroup
		}
		return job.ID
	}
	return name
}

func truncateSchedulerJobName(value string) string {
	if len(value) <= schedulerMaxJobNameBytes {
		return value
	}
	return truncateUTF8(value, schedulerMaxJobNameBytes-len("...")) + "..."
}

func truncateUTF8(value string, maxBytes int) string {
	var result strings.Builder
	for _, r := range value {
		if result.Len()+utf8.RuneLen(r) > maxBytes {
			break
		}
		result.WriteRune(r)
	}
	return result.String()
}

// ExpandShellOptions splits shell-quoted option strings (e.g. "-p short --cpus-per-task=2")
// into individual CLI arguments. Shared by any executor that accepts free-form option strings,
// and by cmd/rotari's queue validation, which checks option quoting before a run starts.
func ExpandShellOptions(options []string) ([]string, error) {
	expanded := make([]string, 0, len(options))
	for _, option := range options {
		words, err := splitShellWords(option)
		if err != nil {
			return nil, fmt.Errorf("invalid executor option %q: %w", option, err)
		}
		expanded = append(expanded, words...)
	}
	return expanded, nil
}

func splitShellWords(input string) ([]string, error) {
	var words []string
	var word strings.Builder
	inSingleQuote := false
	inDoubleQuote := false
	escaped := false
	hasContent := false

	flush := func() {
		if hasContent {
			words = append(words, word.String())
			word.Reset()
			hasContent = false
		}
	}

	for _, char := range input {
		if escaped {
			word.WriteRune(char)
			hasContent = true
			escaped = false
			continue
		}
		if inSingleQuote {
			if char == '\'' {
				inSingleQuote = false
			} else {
				word.WriteRune(char)
				hasContent = true
			}
			continue
		}
		if inDoubleQuote {
			switch char {
			case '"':
				inDoubleQuote = false
			case '\\':
				escaped = true
			default:
				word.WriteRune(char)
				hasContent = true
			}
			continue
		}
		switch {
		case char == '\\':
			escaped = true
		case char == '\'':
			inSingleQuote = true
			hasContent = true
		case char == '"':
			inDoubleQuote = true
			hasContent = true
		case char == ' ' || char == '\t' || char == '\n':
			flush()
		default:
			word.WriteRune(char)
			hasContent = true
		}
	}

	if escaped {
		return nil, errors.New("trailing escape")
	}
	if inSingleQuote || inDoubleQuote {
		return nil, errors.New("unterminated quote")
	}
	flush()
	return words, nil
}

// JoinShellWords joins words into one option string that ExpandShellOptions
// splits back into the same words, single-quoting only the words that need
// it, so "--mem=56G -p gpu" stays as written.
func JoinShellWords(words []string) string {
	quoted := make([]string, len(words))
	for index, word := range words {
		if word != "" && strings.IndexFunc(word, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=:,+@%", r))
		}) < 0 {
			quoted[index] = word
			continue
		}
		quoted[index] = "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

// SchedulerCommandHint clarifies two common causes of an opaque scheduler
// control command failure: the scheduler's client tools (scontrol/qsig/
// bstop/...) not being installed on this host -- e.g. a web/CLI host outside
// the cluster that only shares the state directory over NFS, where the raw
// "executable file not found in $PATH" is easy to mistake for the job itself
// not running -- and the command running fine but being rejected by the
// scheduler itself (e.g. suspending a job that is still queued/pending
// rather than actually running), where Go's generic "exit status 1" hides
// the scheduler's own explanation unless the command's output is folded in.
func SchedulerCommandHint(binary string, output []byte, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%q is not installed on this host; run this command from a host with that scheduler's client tools (%w)", binary, err)
	}
	if text := strings.TrimSpace(string(output)); text != "" {
		return fmt.Errorf("%w: %s", err, text)
	}
	return err
}

// schedulerForgottenJobAnswers are what each scheduler's queue command says,
// exiting non-zero, about a job it no longer holds: Slurm once MinJobAge has
// passed, Torque and OpenPBS for a purged job (OpenPBS with job history says
// it has finished), and LSF once CLEAN_PERIOD has passed. Polling and recovery
// probes both read these as the job having left the queue.
var schedulerForgottenJobAnswers = map[string][]string{
	"slurm": {"invalid job id specified"},
	"pbs":   {"unknown job id", "job has finished"},
	"lsf":   {"is not found"},
}

// schedulerForgotJob reports whether backend's queue command answered, by
// failing, that the scheduler no longer holds the job.
func schedulerForgotJob(backend string, err error, output []byte) bool {
	answers := schedulerForgottenJobAnswers[backend]
	return len(answers) > 0 && schedulerAnsweredUnknownJob(err, output, answers...)
}

// schedulerAnsweredUnknownJob reports whether a queue command that ran and
// exited non-zero said that the scheduler no longer knows the job, which
// answers that the job has left the queue. Any other failure, such as an
// unreachable controller, a timeout, or a missing command, leaves that
// unknown. Messages are matched case-insensitively.
func schedulerAnsweredUnknownJob(err error, output []byte, messages ...string) bool {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	text := strings.ToLower(string(output))
	for _, message := range messages {
		if strings.Contains(text, message) {
			return true
		}
	}
	return false
}

type schedulerSubmissionFailureKind uint8

const (
	schedulerSubmissionPermanent schedulerSubmissionFailureKind = iota
	schedulerSubmissionTransient
	schedulerSubmissionAmbiguous
)

func classifySchedulerSubmissionFailure(err error, output []byte) schedulerSubmissionFailureKind {
	if errors.Is(err, exec.ErrNotFound) {
		var execErr *exec.Error
		if errors.As(err, &execErr) && schedulerCommandUnreachable(execErr.Name) {
			return schedulerSubmissionTransient
		}
		return schedulerSubmissionPermanent
	}
	message := strings.ToLower(err.Error() + " " + string(output))
	if strings.Contains(message, "timed out after") || strings.Contains(message, "returned an empty job id") || strings.Contains(message, "returned no job id") || strings.Contains(message, "connection reset") || strings.Contains(message, "broken pipe") {
		return schedulerSubmissionAmbiguous
	}
	for _, pattern := range []string{
		"permission denied", "not authorized", "unauthorized", "access denied",
		"invalid partition", "invalid queue", "invalid account", "invalid qos",
		"invalid resource", "invalid option", "unrecognized option", "illegal option",
	} {
		if strings.Contains(message, pattern) {
			return schedulerSubmissionPermanent
		}
	}
	for _, pattern := range []string{
		"controller unavailable", "unable to contact", "temporarily unavailable",
		"try again", "connection refused",
		"service unavailable", "server unavailable", "not responding",
		"unable to process configuration file",
	} {
		if strings.Contains(message, pattern) {
			return schedulerSubmissionTransient
		}
	}
	return schedulerSubmissionPermanent
}

// schedulerCommandUnreachable reports whether a PATH entry names the command
// but cannot be followed, as when it is a symlink into a shared mount that has
// stopped responding. A command no PATH entry names, or one that is there but
// not executable, is not installed and is not retried.
func schedulerCommandUnreachable(name string) bool {
	if strings.ContainsRune(name, filepath.Separator) {
		return false
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		path := filepath.Join(dir, name)
		if _, err := os.Lstat(path); err != nil {
			if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) && !errors.Is(err, syscall.ENOTDIR) {
				return true
			}
			continue
		}
		if _, err := os.Stat(path); err != nil && !errors.Is(err, fs.ErrPermission) {
			return true
		}
	}
	return false
}

type schedulerSubmissionRetryPolicy struct {
	RetryLimit   int
	InitialDelay time.Duration
	MaxDelay     time.Duration
	Timing       schedulerTiming
	// Warnf, when set, reports each retry as a warning of the run instead
	// of a log line; see WarningConfigurer.
	Warnf func(string, ...any)
}

// schedulerSubmissionRetries outlasts a scheduler controller or shared mount
// that stops answering for about a minute: retries wait 1, 2, 4, 8, 16, and
// 30 seconds.
var schedulerSubmissionRetries = schedulerSubmissionRetryPolicy{
	RetryLimit: 6, InitialDelay: time.Second, MaxDelay: 30 * time.Second,
}

var schedulerSubmissionSpacing = newSchedulerSubmissionGate(100 * time.Millisecond)

type schedulerSubmissionGate struct {
	mu       sync.Mutex
	interval time.Duration
	timing   schedulerTiming
	next     map[string]time.Time
}

// schedulerQueryGate spaces out scheduler state and accounting queries
// (squeue, qstat, bjobs, sacct, ...) across every job this process waits
// for, so waiting on many jobs at once does not flood the scheduler. Reading
// a job's wrapper status.json is not gated.
var schedulerQueryGate = newSchedulerSubmissionGate(200 * time.Millisecond)

func newSchedulerSubmissionGate(interval time.Duration) *schedulerSubmissionGate {
	return &schedulerSubmissionGate{interval: interval, next: make(map[string]time.Time)}
}

func (gate *schedulerSubmissionGate) wait(scheduler string, interval time.Duration) {
	if delay := gate.delay(scheduler, interval); delay > 0 {
		gate.timing.withDefaults().Sleep(delay)
	}
}

func (gate *schedulerSubmissionGate) delay(scheduler string, interval time.Duration) time.Duration {
	if interval <= 0 {
		interval = gate.interval
	}
	if interval <= 0 {
		return 0
	}
	timing := gate.timing.withDefaults()
	gate.mu.Lock()
	now := timing.Now()
	scheduled := now
	if next := gate.next[scheduler]; next.After(scheduled) {
		scheduled = next
	}
	gate.next[scheduler] = scheduled.Add(interval)
	gate.mu.Unlock()
	return scheduled.Sub(now)
}

// submitJobs keeps failures with each affected attempt, including every task
// in a native array, before retrying. It does not depend on supervisor stdio.
func (policy schedulerSubmissionRetryPolicy) submitJobs(store state.Store, logf func(string, ...any), runDir string, jobs []model.JobSpec, scheduler string, submit func() ([]byte, error)) ([]byte, error) {
	logs := make([]*schedulerEventLog, 0, len(jobs))
	for _, job := range jobs {
		jobDir, err := state.AttemptJobDir(runDir, job)
		if err != nil {
			return nil, err
		}
		logs = append(logs, newSchedulerEventLog(store, jobDir, policy.Timing.withDefaults().Now))
	}
	return policy.submit(logf, scheduler, func(event SchedulerEvent) error {
		var err error
		for _, log := range logs {
			err = errors.Join(err, log.write(event))
		}
		return err
	}, submit)
}

func (policy schedulerSubmissionRetryPolicy) submit(logf func(string, ...any), scheduler string, record func(SchedulerEvent) error, submit func() ([]byte, error)) ([]byte, error) {
	timing := policy.Timing.withDefaults()
	for retry := 0; ; retry++ {
		output, err := submit()
		if err == nil {
			return output, nil
		}
		transient := classifySchedulerSubmissionFailure(err, output) == schedulerSubmissionTransient
		event := SchedulerEvent{
			Query: "submit", State: "failed", Attempt: retry + 1, RetryLimit: policy.RetryLimit,
			Error: limitSchedulerEventText(schedulerFailureText(err, output)),
		}
		var delay time.Duration
		if transient && retry < policy.RetryLimit {
			delay = policy.retryDelay(retry, timing)
			event.State, event.Delay = "retrying", delay.String()
		}
		if record != nil {
			if recordErr := record(event); recordErr != nil {
				return output, errors.Join(err, fmt.Errorf("failed to record %s submission failure: %w", scheduler, recordErr))
			}
		}
		if !transient {
			return output, err
		}
		if retry >= policy.RetryLimit {
			return output, fmt.Errorf("%w (still failing after %d retries; allow more with --%s-submit-retry-limit or ROTARI_RUN_%s_SUBMIT_RETRY_LIMIT)", err, retry, scheduler, strings.ToUpper(scheduler))
		}
		if policy.Warnf != nil {
			policy.Warnf("%s submission failed; retry %d/%d in %s: %s", scheduler, retry+1, policy.RetryLimit, delay, schedulerFailureText(err, output))
		} else if logf != nil {
			logf("retry scheduler=%s attempt=%d/%d delay=%s error=%q\n", scheduler, retry+1, policy.RetryLimit, delay, schedulerFailureText(err, output))
		}
		timing.Sleep(delay)
	}
}

// schedulerFailureText puts a failed scheduler command's error and output on
// one line.
func schedulerFailureText(err error, output []byte) string {
	parts := []string{err.Error()}
	for _, line := range strings.Split(string(output), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " | ")
}

func (policy schedulerSubmissionRetryPolicy) retryDelay(retry int, timing schedulerTiming) time.Duration {
	delay := policy.InitialDelay
	for attempt := 0; attempt < retry && delay < policy.MaxDelay; attempt++ {
		delay *= 2
	}
	if delay > policy.MaxDelay {
		delay = policy.MaxDelay
	}
	delay = timing.Jitter(delay)
	if delay < 0 {
		return 0
	}
	if delay > policy.MaxDelay {
		return policy.MaxDelay
	}
	return delay
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// RejectArraySchedulerOptions rejects executor options that would conflict
// with the array-index flags rotari itself supplies (e.g. Slurm's --array),
// used both by array submission and by cmd/rotari's queue validation.
func RejectArraySchedulerOptions(options []string, names ...string) error {
	expanded, err := ExpandShellOptions(options)
	if err != nil {
		return err
	}
	for _, option := range expanded {
		for _, name := range names {
			if option == name || strings.HasPrefix(option, name+"=") {
				return fmt.Errorf("executor options must not include %s when rotari --array is used", name)
			}
		}
	}
	return nil
}

// schedulerArrayWrapperScript is the script every task of one scheduler
// array runs. It is an error for a task it could not run: one without a
// valid ID, a task ID, or the job directory its environment names.
func schedulerArrayWrapperScript(jobs []model.JobSpec, taskVariable string) (string, error) {
	caseLines := make([]string, 0, len(jobs))
	for _, job := range jobs {
		caseLine, err := schedulerArrayCaseLine(job)
		if err != nil {
			return "", err
		}
		caseLines = append(caseLines, caseLine)
	}
	// Tasks of one array share the command and its timeout.
	seconds := model.TimeoutSeconds(jobs[0].Timeout)
	job := jobs[0]
	redirect := "exec >\"$job_dir/" + state.StdoutFileName + "\" 2>\"$job_dir/" + state.StderrFileName + "\"\n"
	if job.EffectiveLogMode() == model.LogModeMerge {
		redirect = "exec >\"$job_dir/output\" 2>&1\n"
	}
	commandLine := schedulerJobCommandLine(job)
	if len(job.Output) > 0 || len(job.Error) > 0 {
		commandLine = wrapEnvironment(jobEnvironment(job), job.EnvMode, logForwardCommandLine("rotari", job.OpenMode, job.Output, job.Error, job.Command))
	}
	script := "#!/bin/sh\nset +e\n" + processGroupLeaderShell(seconds) + "case \"$" + taskVariable + "\" in\n" + strings.Join(caseLines, "\n") + "\n    *) exit 1 ;;\nesac\n" + redirect + "status_path=\"$job_dir/status.json\"\n" +
		statusWrapperBody(commandLine, seconds, schedulerDetectionShell(), "job_prestart\n")
	return script, nil
}

func schedulerJobCommandLine(job model.JobSpec) string {
	command := shellCommandLine(job.Command)
	return wrapEnvironment(jobEnvironment(job), job.EnvMode, command)
}

func wrapEnvironment(environment []string, envMode, command string) string {
	if envMode != model.EnvModeNone {
		return command
	}
	assignments := []string{"'PATH=/usr/local/bin:/usr/bin:/bin'"}
	for _, entry := range environment {
		if strings.HasPrefix(entry, OutputSearchesVariable+"=") {
			continue
		}
		assignments = append(assignments, ShellQuote(entry))
	}
	return "env -i " + strings.Join(assignments, " ") + " " + command
}

func schedulerArrayCaseLine(job model.JobSpec) (string, error) {
	if !state.IsValidPathElement(job.ID) {
		return "", fmt.Errorf("invalid job ID %q for an array task", job.ID)
	}
	if job.ArrayTaskID == nil {
		return "", fmt.Errorf("job %s is in a scheduler array but has no task ID", job.ID)
	}
	environment := jobEnvironment(job)
	exports := make([]string, 0, len(environment))
	jobDir := ""
	for _, entry := range environment {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) != 2 {
			continue
		}
		if parts[0] == model.EnvJobDir {
			jobDir = parts[1]
			continue
		}
		exports = append(exports, "export "+parts[0]+"="+ShellQuote(parts[1]))
	}
	if jobDir == "" {
		return "", fmt.Errorf("array task %s has no %s in its environment", job.ID, model.EnvJobDir)
	}
	// The shared body runs the task's prestart once its status records the
	// host, so a task that cannot reach its working directory or a required
	// path records that failure too.
	checks, err := JobPrestart(job, job.EnvMode)
	if err != nil {
		return "", err
	}
	prestart := "        job_prestart() {\n" + prestartShell(job.WorkingDirectory, checks) + "        }\n"
	commandLine := ShellQuote(schedulerJobCommandLine(job))
	return fmt.Sprintf("    %d)\n        %s\n        job_dir=%s\n        export %s=%s\n        mkdir -p \"$job_dir\" || exit 1\n%s        job_command_line=%s\n        ;;", *job.ArrayTaskID, strings.Join(exports, "\n        "), ShellQuote(jobDir), model.EnvJobDir, ShellQuote(jobDir), prestart, commandLine), nil
}

type schedulerPollingPolicy struct {
	SlurmJobID       string
	AccountingWait   time.Duration
	PollInterval     time.Duration
	UnavailableError string
	// NotStartedError, when set, replaces UnavailableError for a job that
	// left the queue before it started: the queue never showed it in a state
	// other than pending and its wrapper never wrote a status. A scheduler
	// that keeps no accounting record of a job deleted while queued sets it.
	NotStartedError  string
	JobState         func() schedulerQuery
	Accounting       func() schedulerAccounting
	MemoryAccounting func() (model.SlurmMemoryEvidence, bool, error)
	// Cancel removes the job from the scheduler; the wait calls it for a
	// job still pending past its pending limit (see pendingLimitOf).
	Cancel func() error
	Timing schedulerTiming
}

const schedulerPollingBackoffMax = 30 * time.Second

type schedulerQuery struct {
	State string
	// Reason is the scheduler's reason for not starting a pending job, such
	// as Slurm's Resources, or "" when it gave none.
	Reason   string
	Err      error
	Terminal bool
}

type schedulerAccounting struct {
	Status   WrapperStatus
	Resolved bool
	Err      error
	Slurm    model.SlurmAllocation
	// State is set when accounting shows the job has not ended yet.
	State string
}

type schedulerTiming struct {
	Now    func() time.Time
	Sleep  func(time.Duration)
	Jitter func(time.Duration) time.Duration
}

func (timing schedulerTiming) withDefaults() schedulerTiming {
	if timing.Now == nil {
		timing.Now = time.Now
	}
	if timing.Sleep == nil {
		timing.Sleep = time.Sleep
	}
	if timing.Jitter == nil {
		timing.Jitter = func(delay time.Duration) time.Duration { return delay }
	}
	return timing
}

// waitForSchedulerResult implements the scheduler-independent polling contract.
// Each scheduler supplies only its native queue and accounting queries.
// signalExitCode returns the exit code a shell reports for a process ended by
// signal, and 0 for a value that is not a signal number, such as the 125 sacct
// can report for a job that ran out of memory.
func signalExitCode(signal int) int {
	if signal < 1 || signal > 64 {
		return 0
	}
	return 128 + signal
}

// pendingLimitOf is when a job recorded in jobDir's job.json with a pending
// limit must have started, and the limit as written; ok is false for a job
// without one, or whose record cannot say.
func pendingLimitOf(jobDir string) (deadline time.Time, limit string, ok bool) {
	data, err := os.ReadFile(filepath.Join(jobDir, "job.json"))
	if err != nil {
		return time.Time{}, "", false
	}
	var recorded struct {
		SubmittedAt  string `json:"submitted_at"`
		PendingLimit string `json:"pending_limit"`
	}
	if json.Unmarshal(data, &recorded) != nil || recorded.PendingLimit == "" {
		return time.Time{}, "", false
	}
	duration, err := model.ParsePendingLimit(recorded.PendingLimit)
	if err != nil {
		return time.Time{}, "", false
	}
	submitted, err := time.Parse(time.RFC3339, recorded.SubmittedAt)
	if err != nil {
		return time.Time{}, "", false
	}
	return submitted.Add(duration), recorded.PendingLimit, true
}

// queuedStates are the normalized queue states of a job that has not
// started: pending, held, or waiting for a start time.
var queuedStates = map[string]bool{"pending": true, "held": true, "waiting": true}

// PendingLimitMessage is the error of a job rotari cancelled because the
// scheduler had not started it within its pending limit.
func PendingLimitMessage(limit string) string {
	return fmt.Sprintf("the scheduler did not start the job within its pending limit of %s; rotari cancelled it", limit)
}

// unstartedStop is what UnstartedStopFileName holds.
type unstartedStop struct {
	Reason string `json:"reason"`
}

// RequestUnstartedStop asks the wait for the scheduler job of the attempt in
// attemptDir to cancel it, unless the scheduler has started it; the job then
// fails with reason as its error. The first request stands.
func RequestUnstartedStop(store state.Store, attemptDir, reason string) error {
	path, err := state.ValidatedStateFile(attemptDir, state.UnstartedStopFileName)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return store.WriteJSON(path, unstartedStop{Reason: reason})
}

// unstartedStopOf is the reason RequestUnstartedStop gave for the attempt in
// jobDir, "" without a request.
func unstartedStopOf(store state.Store, jobDir string) string {
	path, err := state.ValidatedStateFile(jobDir, state.UnstartedStopFileName)
	if err != nil {
		return ""
	}
	var request unstartedStop
	if store.ReadJSON(path, &request) != nil {
		return ""
	}
	return request.Reason
}

// wrapperStarted reports whether the job's wrapper has written a status,
// which it does once the job starts on a host.
func wrapperStarted(store state.Store, statusPath string) bool {
	_, ok := LoadWrapperStatus(store, statusPath)
	return ok
}

func waitForSchedulerResult(store state.Store, jobDir, jobID string, command []string, policy schedulerPollingPolicy) model.JobResult {
	statusPath := filepath.Join(jobDir, "status.json")
	timing := policy.Timing.withDefaults()
	pendingDeadline, pendingLimit, limited := pendingLimitOf(jobDir)
	limited = limited && policy.Cancel != nil
	// cancelled is why the wait cancelled the job before it started: its
	// pending limit, or a request to stop it unstarted. A result with no
	// host, which the job did not start on, then says so. (Accounting may
	// have recorded a status by then, so the status file cannot tell.)
	cancelled := ""
	// queued stays true while every state the queue reported for the job
	// is one before it starts.
	queued := true
	tracker := &schedulerTracker{schedulerEventLog: newSchedulerEventLog(store, jobDir, timing.Now), dir: jobDir}
	if policy.SlurmJobID != "" {
		tracker.snapshot.Slurm = &model.SlurmEvidence{JobID: policy.SlurmJobID}
	}
	notStarted := func(result model.JobResult) model.JobResult {
		if cancelled != "" && len(result.Hosts) == 0 {
			result.ExitCode, result.Error, result.OutcomeUnknown = 1, cancelled, false
			// Readers take the attempt's status before its final result, and
			// accounting recorded only that the job was cancelled.
			status := WrapperStatus{Phase: "finished", ExitCode: 1, Error: cancelled, FinishedAt: timing.Now().UTC().Format(time.RFC3339)}
			if err := store.WriteJSON(statusPath, status); err != nil {
				tracker.observe("unstarted-stop", "record", err)
			}
		}
		return result
	}
	var accountingDeadline time.Time
	failures := 0
	// onlyPending stays true while every state the queue or accounting
	// reported for the job was pending.
	onlyPending := true
	// ended is the ended state the queue last reported for the job, until it
	// reports the job active again. The queue can forget the job, as Slurm
	// does after MinJobAge, before the accounting wait is over.
	ended := ""
	for {
		if result, finished := wrapperJobResult(store, statusPath, jobID, command); finished {
			return tracker.finishSlurmMemory(policy, "wrapper", result)
		}
		schedulerQueryGate.wait("query", 0)
		query := policy.JobState()
		tracker.queried("queue", query.State, query.Reason, query.Err, query.State != "")
		if query.State != "" {
			ended = ""
			if query.Terminal {
				ended = query.State
			}
		}
		onlyPending = onlyPending && (query.State == "" || query.State == "pending")
		queued = queued && (query.State == "" || queuedStates[query.State])
		if limited && cancelled == "" && queued && queuedStates[query.State] {
			// The record is read again, so the limit counts from the
			// submission it holds now.
			if deadline, limit, ok := pendingLimitOf(jobDir); ok {
				pendingDeadline, pendingLimit = deadline, limit
			}
		}
		if policy.Cancel != nil && cancelled == "" && queued && queuedStates[query.State] {
			source, reason := "", ""
			if limited && !timing.Now().Before(pendingDeadline) {
				source, reason = "pending-limit", PendingLimitMessage(pendingLimit)
			} else if stop := unstartedStopOf(store, jobDir); stop != "" {
				source, reason = "unstarted-stop", stop
			}
			if reason != "" && !wrapperStarted(store, statusPath) {
				err := policy.Cancel()
				tracker.observe(source, "cancelled", err)
				if err == nil {
					cancelled = reason
				}
			}
		}
		if query.State != "" && !query.Terminal {
			failures = 0
			accountingDeadline = time.Time{}
		} else {
			result, resolved, accountingFailed := policy.resolveMissingSchedulerState(store, jobDir, statusPath, jobID, command, timing, &accountingDeadline, &onlyPending, tracker, query.Err == nil, ended)
			if resolved {
				return notStarted(result)
			}
			failures = nextSchedulerPollingFailures(failures, query.Err != nil || accountingFailed)
		}
		timing.Sleep(policy.pollingDelay(failures, timing))
	}
}

func nextSchedulerPollingFailures(failures int, failed bool) int {
	if failed {
		return failures + 1
	}
	return 0
}

func (policy schedulerPollingPolicy) pollingDelay(failures int, timing schedulerTiming) time.Duration {
	delay := policy.PollInterval
	for attempt := 1; attempt < failures && delay < schedulerPollingBackoffMax; attempt++ {
		delay *= 2
	}
	if delay > schedulerPollingBackoffMax {
		delay = schedulerPollingBackoffMax
	}
	delay = timing.Jitter(delay)
	if delay < 0 {
		return 0
	}
	if delay > schedulerPollingBackoffMax {
		return schedulerPollingBackoffMax
	}
	return delay
}

func wrapperJobResult(store state.Store, statusPath, jobID string, command []string) (model.JobResult, bool) {
	status, ok := LoadWrapperStatus(store, statusPath)
	if !ok || status.Phase != "finished" {
		return model.JobResult{}, false
	}
	return jobResultFromStatus(jobID, command, status), true
}

// A failed queue query, unlike a successful empty answer, cannot establish
// that a job disappeared. Only an answer may start or end the accounting wait.
func (policy schedulerPollingPolicy) resolveMissingSchedulerState(store state.Store, jobDir, statusPath, jobID string, command []string, timing schedulerTiming, accountingDeadline *time.Time, onlyPending *bool, tracker *schedulerTracker, queueAnswered bool, ended string) (model.JobResult, bool, bool) {
	// Nudge NFS clients to discard stale cache entries before reading the
	// scheduler-independent wrapper result a second time.
	_, _ = os.ReadDir(jobDir)
	if result, finished := wrapperJobResult(store, statusPath, jobID, command); finished {
		return tracker.finishSlurmMemory(policy, "wrapper", result), true, false
	}
	if queueAnswered && accountingDeadline.IsZero() {
		*accountingDeadline = timing.Now().Add(policy.AccountingWait)
	}
	schedulerQueryGate.wait("query", 0)
	accounting := policy.Accounting()
	accountingFailed := accounting.Err != nil
	if accounting.Resolved {
		// Prefer the wrapper's own hosts and start to allocation information.
		if recorded, ok := LoadWrapperStatus(store, statusPath); ok {
			if len(accounting.Status.Hosts) == 0 {
				accounting.Status.Hosts = recorded.Hosts
			}
			if accounting.Status.SlurmNode == "" {
				accounting.Status.SlurmNode = recorded.SlurmNode
			}
			if accounting.Status.StartedAt == "" {
				accounting.Status.StartedAt = recorded.StartedAt
			}
			if accounting.Status.GPUs == nil {
				accounting.Status.GPUs, accounting.Status.GPUsSource = recorded.GPUs, recorded.GPUsSource
			}
			if accounting.Status.CPUs == nil {
				accounting.Status.CPUs, accounting.Status.CPUsSource = recorded.CPUs, recorded.CPUsSource
			}
		}
		if evidence := tracker.snapshot.Slurm; evidence != nil {
			evidence.SlurmAllocation = accounting.Slurm
			if node := evidence.SingleNode(); node != "" {
				if len(accounting.Status.Hosts) == 0 {
					accounting.Status.Hosts = []string{node}
				}
				if accounting.Status.SlurmNode == "" {
					accounting.Status.SlurmNode = node
				}
			}
		}
		_ = state.WriteJSON(statusPath, accounting.Status)
		result := jobResultFromStatus(jobID, command, accounting.Status)
		tracker.queried("accounting", accounting.Status.Phase, "", accounting.Err, false)
		return tracker.finishSlurmMemory(policy, "accounting", result), true, accountingFailed
	}
	tracker.queried("accounting", accounting.State, "", accounting.Err, accounting.State != "")
	if accounting.State != "" {
		*onlyPending = *onlyPending && accounting.State == "pending"
		*accountingDeadline = time.Time{}
		return model.JobResult{}, false, false
	}
	// A terminal queue state settles the job only once the accounting wait
	// is over: the wrapper's status or the accounting, which keep the real
	// exit code and hosts, may still be delayed by an NFS attribute cache
	// or the accounting daemon. It does so even if the queue has forgotten
	// the job since.
	if queueAnswered && ended != "" && timing.Now().After(*accountingDeadline) {
		exitCode, _ := SchedulerStateExitCode(ended)
		if evidence := tracker.snapshot.Slurm; evidence != nil {
			evidence.Squeue = &model.SchedulerObservation{State: ended}
		}
		return tracker.finish("queue", model.JobResult{ID: jobID, Command: command, ExitCode: exitCode, Error: ended}), true, accountingFailed
	}
	if queueAnswered && timing.Now().After(*accountingDeadline) {
		message := policy.UnavailableError
		var markerErr error
		cancelled, err := cancellationRecorded(jobDir)
		switch {
		case err != nil:
			markerErr = err
		case cancelled:
			result := model.JobResult{ID: jobID, Command: command, ExitCode: 1, Error: model.MarkedCancelledError}
			return tracker.finish("cancel_marker", result), true, accountingFailed
		}
		if _, started := LoadWrapperStatus(store, statusPath); policy.NotStartedError != "" && *onlyPending && !started {
			message = policy.NotStartedError
		}
		if markerErr != nil {
			message = fmt.Sprintf("%s (cancellation marker: %v)", message, markerErr)
		}
		return tracker.finish("unavailable", model.JobResult{ID: jobID, Command: command, ExitCode: 1, Error: message, OutcomeUnknown: true}), true, accountingFailed
	}
	return model.JobResult{}, false, accountingFailed
}
