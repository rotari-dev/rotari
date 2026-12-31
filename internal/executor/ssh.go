package executor

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

type sshJobMetadata struct {
	Executor    string   `json:"executor"`
	JobID       string   `json:"job_id"`
	Command     []string `json:"command"`
	Host        string   `json:"host"`
	PID         int      `json:"pid"`
	SSHOptions  []string `json:"ssh_options,omitempty"`
	RemoteToken string   `json:"remote_token,omitempty"`
	SubmittedAt string   `json:"submitted_at"`
}

// SSHCommandPath is the ssh binary invoked to run remote jobs; overridable
// (e.g. in tests, or validateExecutorCommand's availability check) since it
// is not always at a fixed path.
var SSHCommandPath = "/usr/bin/ssh"

// SSH runs jobs on a remote host over ssh, tracking the local ssh client
// process for the job's lifetime.
type SSH struct {
	Store state.Store
}

func NewSSH(store state.Store) SSH {
	return SSH{Store: store}
}

type sshProcess struct {
	command *exec.Cmd
	stdout  *os.File
	stderr  *os.File
}

var sshProcesses = struct {
	sync.Mutex
	commands map[int]sshProcess
}{commands: make(map[int]sshProcess)}

const sshRemoteStateRetention = 30 * 24 * time.Hour

func (SSH) Name() string { return "ssh" }

func (ssh SSH) Submit(runDir string, job model.JobSpec, options []string) (JobHandle, error) {
	host, sshOptions, err := SSHTarget(options)
	if err != nil {
		return JobHandle{}, err
	}
	remoteToken, err := makeSSHRemoteToken()
	if err != nil {
		return JobHandle{}, err
	}
	jobDir, err := state.AttemptJobDir(runDir, job)
	if err != nil {
		return JobHandle{}, err
	}
	if err := os.MkdirAll(jobDir, ssh.Store.DirectoryMode); err != nil {
		return JobHandle{}, err
	}
	if err := state.WriteJSON(filepath.Join(jobDir, "command.json"), job); err != nil {
		return JobHandle{}, err
	}
	// The remote script runs its checks inside the job's environment.
	checks, err := JobPrestart(job, "")
	if err != nil {
		return JobHandle{}, err
	}
	stdout, err := os.Create(filepath.Join(jobDir, state.StdoutFileName))
	if err != nil {
		return JobHandle{}, err
	}
	stderr, err := os.Create(filepath.Join(jobDir, state.StderrFileName))
	if err != nil {
		_ = stdout.Close()
		return JobHandle{}, err
	}
	if job.EffectiveLogMode() == model.LogModeMerge {
		_ = stderr.Close()
		stderr = stdout
	}
	remoteCommand := []string{"sh", "-s"}
	cmd := exec.Command(SSHCommandPath, append(append(sshOptions, "--", host), remoteCommand...)...)
	remoteEnvironment := MergeEnvironment(jobEnvironment(job), []string{
		GPUsVariable + "=" + model.FormatGPUs(job.GPUs),
		AssumedGPUsVariable + "=",
		CPUsVariable + "=" + model.FormatCPUs(job.CPUs),
		AssumedCPUsVariable + "=",
	})
	cmd.Stdin = strings.NewReader(sshWrapperScript(job.Command, remoteEnvironment, job.WorkingDirectory, remoteToken, job.Timeout, checks, job))
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		if stderr != stdout {
			_ = stderr.Close()
		}
		return JobHandle{}, fmt.Errorf("ssh %s: %w", host, err)
	}
	metadata := sshJobMetadata{Executor: "ssh", JobID: job.ID, Command: job.Command, Host: host, PID: cmd.Process.Pid, SSHOptions: sshOptions, RemoteToken: remoteToken, SubmittedAt: nowRFC3339()}
	err = state.WriteJSON(filepath.Join(jobDir, "job.json"), metadata)
	if err == nil {
		// The remote wrapper cannot write the local run directory, so the job
		// is recorded as running on its target host once ssh has started, as
		// the local wrapper records it once it starts. The SSH wrapper does
		// not detect GPUs, so only --assume-gpus gives a count.
		running := WrapperStatus{Phase: "running", Hosts: []string{host}, StartedAt: metadata.SubmittedAt}
		if job.GPUs != nil {
			running.GPUs, running.GPUsSource = model.CloneGPUs(job.GPUs), GPUsFromAssumption
		}
		if job.CPUs != nil {
			running.CPUs, running.CPUsSource = model.CloneCPUs(job.CPUs), CPUsFromAssumption
		}
		err = state.WriteJSON(filepath.Join(jobDir, "status.json"), running)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = stdout.Close()
		if stderr != stdout {
			_ = stderr.Close()
		}
		return JobHandle{}, err
	}
	sshProcesses.Lock()
	sshProcesses.commands[cmd.Process.Pid] = sshProcess{command: cmd, stdout: stdout, stderr: stderr}
	sshProcesses.Unlock()
	return JobHandle{Job: job, Native: strconv.Itoa(cmd.Process.Pid)}, nil
}

func (ssh SSH) Wait(runDir string, handle JobHandle) model.JobResult {
	jobDir, err := state.AttemptJobDir(runDir, handle.Job)
	if err != nil {
		return model.JobResult{ID: handle.Job.ID, Command: handle.Job.Command, ExitCode: 1, Error: err.Error()}
	}
	metadata, err := readSSHMetadata(ssh.Store, jobDir)
	if err != nil {
		return model.JobResult{ID: handle.Job.ID, Command: handle.Job.Command, ExitCode: 1, Error: err.Error()}
	}
	sshProcesses.Lock()
	process, ok := sshProcesses.commands[metadata.PID]
	sshProcesses.Unlock()
	if !ok {
		return model.JobResult{ID: handle.Job.ID, Command: handle.Job.Command, ExitCode: 1, Error: "SSH job is no longer managed by this process"}
	}
	err = process.command.Wait()
	_ = process.stdout.Close()
	if process.stderr != process.stdout {
		_ = process.stderr.Close()
	}
	sshProcesses.Lock()
	delete(sshProcesses.commands, metadata.PID)
	sshProcesses.Unlock()
	exitCode := 0
	if err != nil {
		exitCode = 1
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		}
	}
	status := WrapperStatus{Phase: "finished", ExitCode: exitCode, FinishedAt: nowRFC3339(), Hosts: []string{metadata.Host}}
	if running, ok := LoadWrapperStatus(ssh.Store, filepath.Join(jobDir, "status.json")); ok {
		status.StartedAt = running.StartedAt
		status.GPUs, status.GPUsSource = running.GPUs, running.GPUsSource
		status.CPUs, status.CPUsSource = running.CPUs, running.CPUsSource
	}
	if err != nil {
		status.Error = err.Error()
	}
	if prestartError := sshPrestartError(jobDir, handle.Job, exitCode); prestartError != "" {
		status.Error = prestartError
	}
	if seconds := model.TimeoutSeconds(handle.Job.Timeout); seconds > 0 && exitCode == TimeoutExitCode {
		status.Error = TimeoutMessage(seconds)
	}
	_ = state.WriteJSON(filepath.Join(jobDir, "status.json"), status)
	return jobResultFromStatus(handle.Job.ID, handle.Job.Command, status)
}

// sshPrestartError returns the error of an SSH attempt whose remote script
// failed a check before the command started, and "" for any other attempt.
// The script then exits 1 and its line on stderr, which the command never
// started to follow, is the last one of the attempt's stderr log.
func sshPrestartError(jobDir string, job model.JobSpec, exitCode int) string {
	if exitCode != 1 {
		return ""
	}
	name := state.StderrFileName
	if job.EffectiveLogMode() == model.LogModeMerge {
		name = state.StdoutFileName
	}
	line, err := lastLogLine(filepath.Join(jobDir, name))
	if err != nil {
		return ""
	}
	text, _ := model.PrestartErrorFromLog(line)
	return text
}

// lastLogLine returns the last line of a log, read from its end.
func lastLogLine(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	const tail = 64 << 10
	offset := max(info.Size()-tail, 0)
	data := make([]byte, info.Size()-offset)
	if _, err := file.ReadAt(data, offset); err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	text := strings.TrimSuffix(string(data), "\n")
	return text[strings.LastIndexByte(text, '\n')+1:], nil
}

func (ssh SSH) Cancel(jobDir string) error {
	metadata, err := readSSHMetadata(ssh.Store, jobDir)
	if err != nil {
		return err
	}
	if metadata.RemoteToken != "" {
		args := append(append([]string{}, metadata.SSHOptions...), "--", metadata.Host, "sh", "-s")
		cmd := exec.Command(SSHCommandPath, args...)
		cmd.Stdin = strings.NewReader(sshCancelScript(metadata.RemoteToken))
		if output, err := cmd.CombinedOutput(); err != nil {
			message := strings.TrimSpace(string(output))
			if message == "" {
				message = err.Error()
			}
			return fmt.Errorf("cancel remote SSH job: %s", message)
		}
		return nil
	}
	sshProcesses.Lock()
	process, ok := sshProcesses.commands[metadata.PID]
	sshProcesses.Unlock()
	if !ok || process.command.Process == nil {
		return fmt.Errorf("SSH job is not managed by this process")
	}
	return process.command.Process.Signal(syscall.SIGTERM)
}

// SSHDestination is the host an SSH job's attempt was sent to, and the options
// ssh took for it; ok is false for another executor's attempt.
func SSHDestination(store state.Store, jobDir string) (host string, options []string, ok bool, err error) {
	var metadata sshJobMetadata
	if err := store.ReadJSON(filepath.Join(jobDir, "job.json"), &metadata); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil, false, nil
		}
		return "", nil, false, fmt.Errorf("read the attempt's executor record: %w", err)
	}
	if metadata.Executor != "ssh" {
		return "", nil, false, nil
	}
	if metadata.Host == "" || strings.HasPrefix(metadata.Host, "-") {
		return "", nil, false, fmt.Errorf("the attempt's SSH record has no valid host: %q", metadata.Host)
	}
	return metadata.Host, metadata.SSHOptions, true, nil
}

func readSSHMetadata(store state.Store, jobDir string) (sshJobMetadata, error) {
	var metadata sshJobMetadata
	if err := store.ReadJSON(filepath.Join(jobDir, "job.json"), &metadata); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return sshJobMetadata{}, fmt.Errorf("job is not running")
		}
		if errors.Is(err, state.ErrInvalidJSON) {
			return sshJobMetadata{}, fmt.Errorf("invalid SSH metadata")
		}
		return sshJobMetadata{}, fmt.Errorf("invalid SSH metadata: %w", err)
	}
	if metadata.Executor != "ssh" {
		return sshJobMetadata{}, fmt.Errorf("invalid SSH metadata")
	}
	if metadata.RemoteToken != "" && !validSSHRemoteToken(metadata.RemoteToken) {
		return sshJobMetadata{}, fmt.Errorf("invalid SSH metadata")
	}
	return metadata, nil
}

// SSHTarget parses the SSH executor's options into a target host and the
// remaining ssh(1) options, shared by both job submission and
// cmd/rotari's up-front queue validation.
func SSHTarget(options []string) (string, []string, error) {
	expanded, err := ExpandShellOptions(options)
	if err != nil {
		return "", nil, err
	}
	if len(expanded) == 0 || expanded[0] == "" {
		return "", nil, fmt.Errorf("SSH executor requires its first executor option to be the target host")
	}
	if strings.HasPrefix(expanded[0], "-") {
		return "", nil, fmt.Errorf("invalid SSH target host %q", expanded[0])
	}
	return expanded[0], expanded[1:], nil
}

func makeSSHRemoteToken() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("generate SSH remote token: %w", err)
	}
	return hex.EncodeToString(value[:]), nil
}

func validSSHRemoteToken(token string) bool {
	if len(token) != 32 {
		return false
	}
	_, err := hex.DecodeString(token)
	return err == nil
}

func sshWrapperScript(command []string, environment []string, workingDirectory, remoteToken, timeout string, checks Prestart, settings ...model.JobSpec) string {
	exports := make([]string, 0, len(environment))
	for _, entry := range environment {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) == 2 {
			exports = append(exports, "export "+parts[0]+"="+ShellQuote(parts[1]))
		}
	}
	remoteCommand := append([]string(nil), command...)
	if len(settings) > 0 && (len(settings[0].Output) > 0 || len(settings[0].Error) > 0) {
		job := settings[0]
		openMode := job.OpenMode
		if openMode == "" {
			openMode = model.OpenModeAppend
		}
		remoteCommand = []string{"rotari", "__log-forward", "--open-mode", openMode}
		for _, path := range job.Output {
			remoteCommand = append(remoteCommand, "--output", path)
		}
		for _, path := range job.Error {
			remoteCommand = append(remoteCommand, "--error", path)
		}
		remoteCommand = append(remoteCommand, "--")
		remoteCommand = append(remoteCommand, command...)
	}
	quoted := make([]string, 0, len(remoteCommand))
	for _, arg := range remoteCommand {
		quoted = append(quoted, ShellQuote(arg))
	}
	// The checks before the command run in its process group, so a cancel or
	// the timeout stops a check that hangs. The remote host's status is
	// recorded locally, so a failed check only writes its line to stderr and
	// exits 1; Wait reads the error from that line (sshPrestartError).
	prestart := `prestart_failed() {
	` + prestartFailureLog(`"$(hostname 2>/dev/null)"`) + `	exit 1
}
` + prestartShell(workingDirectory, checks) + `exec "$@"`
	remoteJobCommand := "setsid sh -c " + ShellQuote(prestart) + " sh " + strings.Join(quoted, " ")
	cleanEnvironment := []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
	cleanEnvironment = MergeEnvironment(cleanEnvironment, environment)
	quotedEnvironment := make([]string, 0, len(cleanEnvironment))
	for _, entry := range cleanEnvironment {
		quotedEnvironment = append(quotedEnvironment, ShellQuote(entry))
	}
	remoteJobCommand = "env -i " + strings.Join(quotedEnvironment, " ") + " " + remoteJobCommand
	script := `#!/bin/sh
set +e
umask 077
runtime_base=${XDG_RUNTIME_DIR:-${TMPDIR:-/tmp}}
state_root="$runtime_base/rotari-$(id -u)"
mkdir "$state_root" 2>/dev/null || { [ -d "$state_root" ] && [ ! -L "$state_root" ]; } || exit 1
[ "$(stat -c %u "$state_root" 2>/dev/null)" = "$(id -u)" ] || exit 1
[ "$(stat -c %a "$state_root" 2>/dev/null)" = "700" ] || exit 1
state_dir="$state_root/` + remoteToken + `"
mkdir "$state_dir" || exit 1
read_start_time() {
	process_stat=$(cat "/proc/$1/stat" 2>/dev/null) || return 1
	process_stat=${process_stat##*) }
	set -- $process_stat
	[ "$#" -ge 20 ] || return 1
	shift 19
	printf '%s\n' "$1"
}
` + sshRemoteStateCleanupScript(sshRemoteStateRetention) + strings.Join(exports, "\n") + "\n" + remoteJobCommand + ` &
remote_pid=$!
if remote_start=$(read_start_time "$remote_pid"); then
	printf '%s %s\n' "$remote_pid" "$remote_start" > "$state_dir/process.tmp" && mv "$state_dir/process.tmp" "$state_dir/process"
fi
cleanup_old_state </dev/null >/dev/null 2>&1 &
cleanup_pid=$!
watchdog_pid=
` + sshTimeoutWatchdog(model.TimeoutSeconds(timeout)) + `wait "$remote_pid"
exit_code=$?
[ -z "$watchdog_pid" ] || kill "$watchdog_pid" 2>/dev/null
if [ -f "$state_dir/timed_out" ]; then
	echo "rotari: job ` + TimeoutMessage(model.TimeoutSeconds(timeout)) + `" >&2
	exit_code=` + fmt.Sprint(TimeoutExitCode) + `
fi
printf '%s\n' "$exit_code" > "$state_dir/finished.tmp" && mv "$state_dir/finished.tmp" "$state_dir/finished"
wait "$cleanup_pid"
exit "$exit_code"
`
	return script
}

// sshRemoteStateCleanupScript defines cleanup_old_state, which removes token
// directories older than retention whose recorded process group is gone, or
// that record no process but the job's finish. The
// wrapper runs it in the background after the job has started and recorded
// its process, so pruning never delays a job. find selects the expired
// directories in one pass: the directories retained cost nothing, however
// many SSH jobs ran on the host within the retention.
func sshRemoteStateCleanupScript(retention time.Duration) string {
	return `cleanup_old_state() {
	[ -r /proc/self/stat ] || return
	uid=$(id -u) || return
	process_groups_read=
	find "$state_root" -mindepth 1 -maxdepth 1 -type d -mmin +` + strconv.FormatInt(int64(retention.Minutes()), 10) + ` 2>/dev/null |
	while IFS= read -r candidate; do
		[ -d "$candidate" ] && [ ! -L "$candidate" ] || continue
		token=${candidate##*/}
		[ "${#token}" -eq 32 ] || continue
		case "$token" in *[!0-9a-f]*) continue ;; esac
		[ "$candidate" != "$state_dir" ] || continue
		owner=$(stat -c %u "$candidate" 2>/dev/null) || continue
		mode=$(stat -c %a "$candidate" 2>/dev/null) || continue
		[ "$owner" = "$uid" ] && [ "$mode" = "700" ] || continue
		if [ ! -e "$candidate/process" ] && [ ! -L "$candidate/process" ]; then
			# The job ended before its process could be recorded, as one
			# that exits at once can; without either file it may still run.
			[ -f "$candidate/finished" ] && [ ! -L "$candidate/finished" ] && rm -rf "$candidate"
			continue
		fi
		[ -f "$candidate/process" ] && [ ! -L "$candidate/process" ] || continue
		read remote_pid recorded_start extra < "$candidate/process" || continue
		case "$remote_pid:$recorded_start" in *[!0-9:]*|:*|*:) continue ;; esac
		[ -z "${extra:-}" ] || continue
		if process_stat=$(cat "/proc/$remote_pid/stat" 2>/dev/null); then
			process_fields=${process_stat##*) }
			set -- $process_fields
			if [ "$#" -ge 20 ]; then
				remote_state=$1
				remote_pgid=$3
				shift 19
				remote_start=$1
				if [ "$remote_pgid" = "$remote_pid" ] && [ "$remote_start" = "$recorded_start" ] && [ "$remote_state" != Z ] && [ "$remote_state" != X ]; then
					continue
				fi
			fi
		fi
		if [ -z "$process_groups_read" ]; then
			process_groups=$(ps -eo pgid=,stat= 2>/dev/null) || continue
			process_groups_read=1
		fi
		if printf '%s\n' "$process_groups" | awk -v pgid="$remote_pid" '$1 == pgid && $2 !~ /^[ZX]/ { found=1 } END { exit !found }'; then
			continue
		fi
		rm -rf "$candidate"
	done
}
`
}

// sshTimeoutWatchdog stops the remote command's process group, which setsid
// gives its own ID, once it has run for seconds; it is empty without a
// timeout.
func sshTimeoutWatchdog(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	return watchdogShell(seconds,
		": > \"$state_dir/timed_out\"\n    kill -TERM \"-$remote_pid\" 2>/dev/null",
		"kill -KILL \"-$remote_pid\" 2>/dev/null")
}

func sshCancelScript(remoteToken string) string {
	return `#!/bin/sh
set -eu
runtime_base=${XDG_RUNTIME_DIR:-${TMPDIR:-/tmp}}
state_root="$runtime_base/rotari-$(id -u)"
state_dir="$state_root/` + remoteToken + `"
attempt=0
while [ ! -f "$state_dir/process" ]; do
	attempt=$((attempt + 1))
	[ "$attempt" -lt 50 ] || { echo 'SSH job is not running' >&2; exit 1; }
	sleep 0.1
done
[ "$(stat -c %u "$state_root" 2>/dev/null)" = "$(id -u)" ] || { echo 'invalid SSH job state owner' >&2; exit 1; }
[ ! -L "$state_root" ] && [ "$(stat -c %a "$state_root" 2>/dev/null)" = "700" ] || { echo 'invalid SSH job state permissions' >&2; exit 1; }
[ -f "$state_dir/process" ] || { echo 'SSH job is not running' >&2; exit 1; }
read remote_pid recorded_start extra < "$state_dir/process"
case "$remote_pid:$recorded_start" in
	*[!0-9:]*|:*|*:) echo 'invalid SSH job state' >&2; exit 1 ;;
esac
[ -z "${extra:-}" ] || { echo 'invalid SSH job state' >&2; exit 1; }
process_stat=$(cat "/proc/$remote_pid/stat" 2>/dev/null) || { echo 'SSH job is not running' >&2; exit 1; }
process_stat=${process_stat##*) }
set -- $process_stat
[ "$#" -ge 20 ] || { echo 'invalid remote process state' >&2; exit 1; }
shift 19
[ "$1" = "$recorded_start" ] || { echo 'remote PID has been reused; refusing to signal it' >&2; exit 1; }
remote_pgid=$(ps -o pgid= -p "$remote_pid" | tr -d ' ')
[ "$remote_pgid" = "$remote_pid" ] || { echo 'remote process group does not match recorded PID' >&2; exit 1; }
kill -TERM "-$remote_pid"
`
}
