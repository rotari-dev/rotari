package executor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestSSHExecutorRunsRemoteCommandAndRecordsResult(t *testing.T) {
	requireLinuxRemote(t)
	binDir := t.TempDir()
	helperDir := installTestRotari(t)
	oldSSHCommandPath := SSHCommandPath
	SSHCommandPath = filepath.Join(binDir, "ssh")
	t.Cleanup(func() { SSHCommandPath = oldSSHCommandPath })
	argumentsPath := filepath.Join(t.TempDir(), "ssh-args")
	writeExecutable(t, binDir, "ssh", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
cat > "$ROTARI_SSH_SCRIPT"
env -i PATH=%q:/usr/local/bin:/usr/bin:/bin sh "$ROTARI_SSH_SCRIPT"
`, argumentsPath, helperDir))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	remoteDir := t.TempDir()
	scriptPath := filepath.Join(remoteDir, "remote.sh")
	t.Setenv("ROTARI_SSH_SCRIPT", scriptPath)
	t.Setenv("XDG_RUNTIME_DIR", remoteDir)
	t.Setenv("HOST_ONLY_VALUE", "remote-host-only")

	runDir := filepath.Join(t.TempDir(), "runs", "run-1")
	job := model.JobSpec{
		ID: "job-1", EnvMode: model.EnvModeAll, LogMode: model.LogModeSeparate,
		Command:     []string{"sh", "-c", "printf '%s:%s:%s' \"$ROTARI_JOB_ID\" \"$CALLER_VALUE\" \"$HOST_ONLY_VALUE\"; printf ssh-error >&2"},
		Environment: []string{"ROTARI_JOB_ID=job-1", "PATH=" + helperDir + ":/usr/local/bin:/usr/bin:/bin"}, InheritedEnvironment: []string{"CALLER_VALUE=caller"}, WorkingDirectory: remoteDir,
		Output: []string{"nested/stdout.log", "archive/stdout.log"}, Error: []string{"nested/stderr.log"},
	}
	ssh := SSH{Store: testStore()}
	handle, err := ssh.Submit(runDir, job, []string{"builder@example.test", "-p 2222"})
	if err != nil {
		t.Fatal(err)
	}
	result := ssh.Wait(runDir, handle)
	if result.ExitCode != 0 || len(result.Hosts) != 1 || result.Hosts[0] != "builder@example.test" {
		t.Fatalf("result = %#v", result)
	}
	stdout, err := os.ReadFile(filepath.Join(runDir, "job-1", state.StdoutFileName))
	if err != nil || string(stdout) != "job-1:caller:" {
		t.Fatalf("stdout = %q, err = %v", stdout, err)
	}
	stderr, err := os.ReadFile(filepath.Join(runDir, "job-1", state.StderrFileName))
	if err != nil || string(stderr) != "ssh-error" {
		t.Fatalf("stderr = %q, err = %v", stderr, err)
	}
	for path, want := range map[string]string{
		filepath.Join(remoteDir, "nested", "stdout.log"):  "job-1:caller:",
		filepath.Join(remoteDir, "archive", "stdout.log"): "job-1:caller:",
		filepath.Join(remoteDir, "nested", "stderr.log"):  "ssh-error",
	} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Errorf("external destination %s = %q, err=%v; want %q", path, data, err, want)
		}
	}
	noneJob := model.JobSpec{
		ID: "job-none", EnvMode: model.EnvModeNone, LogMode: model.LogModeSeparate,
		Command:     []string{"sh", "-c", `printf '%s:%s:%s' "$ROTARI_JOB_ID" "$HOST_ONLY_VALUE" "$DATA"`},
		Environment: []string{"ROTARI_JOB_ID=job-none", "DATA=~/$HOME"}, WorkingDirectory: remoteDir,
	}
	noneHandle, err := ssh.Submit(runDir, noneJob, []string{"builder@example.test", "-p", "2222"})
	if err != nil {
		t.Fatal(err)
	}
	if result := ssh.Wait(runDir, noneHandle); result.ExitCode != 0 {
		t.Fatalf("NONE SSH result = %#v", result)
	}
	noneOutput, err := os.ReadFile(filepath.Join(runDir, "job-none", state.StdoutFileName))
	if err != nil || string(noneOutput) != "job-none::~/$HOME" {
		t.Fatalf("NONE SSH stdout = %q, err=%v", noneOutput, err)
	}
	arguments, err := os.ReadFile(argumentsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(arguments), "-p\n2222\n--\nbuilder@example.test\nsh\n-s\n") {
		t.Fatalf("ssh arguments = %q", arguments)
	}
}

// A run gives each job an attempt ID, and Submit records the job in that
// attempt's directory; Wait must read it from there too.
func TestSSHExecutorWaitsForAttemptInItsDirectory(t *testing.T) {
	requireLinuxRemote(t)
	binDir := t.TempDir()
	oldSSHCommandPath := SSHCommandPath
	SSHCommandPath = filepath.Join(binDir, "ssh")
	t.Cleanup(func() { SSHCommandPath = oldSSHCommandPath })
	writeExecutable(t, binDir, "ssh", `#!/bin/sh
exec sh -s
`)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	runDir := filepath.Join(t.TempDir(), "runs", "run-1")
	job := model.JobSpec{
		ID: "job-1", AttemptID: "att-1", LogMode: model.LogModeSeparate,
		Command: []string{"sh", "-c", "printf attempt-output"},
	}
	ssh := SSH{Store: testStore()}
	handle, err := ssh.Submit(runDir, job, []string{"builder@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	result := ssh.Wait(runDir, handle)
	if result.ExitCode != 0 || result.Error != "" {
		t.Fatalf("result = %#v", result)
	}
	attemptDir := filepath.Join(runDir, "job-1", "attempts", "att-1")
	stdout, err := os.ReadFile(filepath.Join(attemptDir, state.StdoutFileName))
	if err != nil || string(stdout) != "attempt-output" {
		t.Fatalf("stdout = %q, err = %v", stdout, err)
	}
	if _, err := os.Stat(filepath.Join(attemptDir, "status.json")); err != nil {
		t.Fatalf("attempt status: %v", err)
	}
}

func TestSSHExecutorCancelsRemoteProcessGroup(t *testing.T) {
	requireLinuxRemote(t)
	binDir := t.TempDir()
	oldSSHCommandPath := SSHCommandPath
	SSHCommandPath = filepath.Join(binDir, "ssh")
	t.Cleanup(func() { SSHCommandPath = oldSSHCommandPath })
	writeExecutable(t, binDir, "ssh", `#!/bin/sh
script="${ROTARI_SSH_SCRIPT_DIR}/ssh-$$"
cat > "$script"
sh "$script"
status=$?
rm -f "$script"
exit "$status"
`)
	remoteDir := t.TempDir()
	t.Setenv("ROTARI_SSH_SCRIPT_DIR", remoteDir)
	t.Setenv("XDG_RUNTIME_DIR", remoteDir)

	runDir := filepath.Join(t.TempDir(), "runs", "run-1")
	job := model.JobSpec{ID: "job-1", Command: []string{"sh", "-c", "trap 'exit 0' TERM; while :; do sleep 1; done"}}
	ssh := SSH{Store: testStore()}
	handle, err := ssh.Submit(runDir, job, []string{"builder@example.test", "-p 2222"})
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := readSSHMetadata(ssh.Store, filepath.Join(runDir, job.ID))
	if err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(remoteDir, "rotari-"+fmt.Sprint(os.Getuid()), metadata.RemoteToken, "process")
	if err := ssh.Cancel(filepath.Join(runDir, job.ID)); err != nil {
		t.Fatal(err)
	}
	result := ssh.Wait(runDir, handle)
	if result.ExitCode != 0 {
		t.Fatalf("result = %#v", result)
	}
	if _, err := os.Stat(stateFile); err != nil {
		t.Fatalf("remote process identity was not retained for termination assessment: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(stateFile), "finished")); err != nil {
		t.Fatalf("remote completion marker was not retained: %v", err)
	}
}

func TestSSHWrapperPrunesOldStoppedRemoteState(t *testing.T) {
	requireLinuxRemote(t)
	runtimeDir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	stateRoot := filepath.Join(runtimeDir, "rotari-"+fmt.Sprint(os.Getuid()))
	if err := os.Mkdir(stateRoot, 0700); err != nil {
		t.Fatal(err)
	}
	oldToken := "0123456789abcdef0123456789abcdef"
	oldDir := filepath.Join(stateRoot, oldToken)
	if err := os.Mkdir(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "process"), []byte("1073741824 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-sshRemoteStateRetention - time.Minute)
	if err := os.Chtimes(oldDir, old, old); err != nil {
		t.Fatal(err)
	}
	active := exec.Command("sleep", "30")
	active.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := active.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = active.Process.Kill()
		_ = active.Wait()
	}()
	activeToken := "fedcba9876543210fedcba9876543210"
	activeDir := filepath.Join(stateRoot, activeToken)
	if err := os.Mkdir(activeDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(activeDir, "process"), []byte(fmt.Sprintf("%d %s\n", active.Process.Pid, state.ProcessStart(active.Process.Pid))), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(activeDir, old, old); err != nil {
		t.Fatal(err)
	}
	// A job that ended before its process could be recorded leaves only
	// its finished marker; one with neither file may still be starting.
	oldState := func(token string, files ...string) string {
		dir := filepath.Join(stateRoot, token)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("1\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	unrecordedDir := oldState("11111111111111111111111111111111", "finished")
	startingDir := oldState("22222222222222222222222222222222")
	newToken := "abcdef0123456789abcdef0123456789"
	script := sshWrapperScript([]string{"true"}, nil, "", newToken, "", Prestart{})
	cmd := exec.Command("sh", "-c", script)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("SSH wrapper failed: %v: %s", err, output)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("old stopped state remains: %v", err)
	}
	if _, err := os.Stat(unrecordedDir); !os.IsNotExist(err) {
		t.Fatalf("old finished state without a recorded process remains: %v", err)
	}
	if _, err := os.Stat(startingDir); err != nil {
		t.Fatalf("old state with neither a process nor a finish was pruned: %v", err)
	}
	if _, err := os.Stat(activeDir); err != nil {
		t.Fatalf("old active state was pruned: %v", err)
	}
	newDir := filepath.Join(stateRoot, newToken)
	for _, name := range []string{"process", "finished"} {
		if _, err := os.Stat(filepath.Join(newDir, name)); err != nil {
			t.Fatalf("new execution evidence %s missing: %v", name, err)
		}
	}
}

// The wrapper starts the job and records its process before it prunes, and
// pruning examines only directories past the retention, so retained state
// never delays a job however much of it a host has (F1 in the test-flakiness
// plan: 891 retained directories delayed each start by 5 to 45 seconds).
func TestSSHWrapperStartsTheJobBeforePruning(t *testing.T) {
	requireLinuxRemote(t)
	realStat, err := exec.LookPath("stat")
	if err != nil {
		t.Skipf("stat not found: %v", err)
	}
	runtimeDir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	stateRoot := filepath.Join(runtimeDir, "rotari-"+fmt.Sprint(os.Getuid()))
	if err := os.Mkdir(stateRoot, 0700); err != nil {
		t.Fatal(err)
	}
	makeState := func(token string, modified time.Time) string {
		dir := filepath.Join(stateRoot, token)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		// A PID above the kernel's limit names no process.
		if err := os.WriteFile(filepath.Join(dir, "process"), []byte("1073741824 1\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, modified, modified); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	expiredToken, retainedToken, newToken := "0123456789abcdef0123456789abcdef", "00112233445566778899aabbccddeeff", "abcdef0123456789abcdef0123456789"
	expiredDir := makeState(expiredToken, time.Now().Add(-sshRemoteStateRetention-time.Minute))
	retainedDir := makeState(retainedToken, time.Now().Add(-time.Hour))

	// stat reports each token directory the wrapper examines, and whether
	// the new job's process was recorded by then.
	binDir, logPath := t.TempDir(), filepath.Join(t.TempDir(), "examined")
	writeExecutable(t, binDir, "stat", fmt.Sprintf(`#!/bin/sh
for arg in "$@"; do
	case "$arg" in
	%[1]s/*)
		if [ -f %[2]s ]; then when=recorded; else when=unrecorded; fi
		printf '%%s %%s\n' "${arg##*/}" "$when" >> %[3]s ;;
	esac
done
exec %[4]s "$@"
`, ShellQuote(stateRoot), ShellQuote(filepath.Join(stateRoot, newToken, "process")), ShellQuote(logPath), ShellQuote(realStat)))
	cmd := exec.Command("sh", "-c", sshWrapperScript([]string{"sleep", "0.2"}, nil, "", newToken, "", Prestart{}))
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("SSH wrapper failed: %v: %s", err, output)
	}
	data, err := os.ReadFile(logPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	examined := string(data)
	if strings.Contains(examined, retainedToken) {
		t.Errorf("pruning examined a directory within the retention:\n%s", examined)
	}
	if !strings.Contains(examined, expiredToken+" recorded") || strings.Contains(examined, "unrecorded") {
		t.Errorf("pruning must examine the expired directory only after the job's process is recorded:\n%s", examined)
	}
	if _, err := os.Stat(expiredDir); !os.IsNotExist(err) {
		t.Errorf("expired stopped state remains: %v", err)
	}
	if _, err := os.Stat(retainedDir); err != nil {
		t.Errorf("retained state was pruned: %v", err)
	}
}

func TestSSHCancelRefusesReusedPID(t *testing.T) {
	requireLinuxRemote(t)
	remoteDir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", remoteDir)
	token := "0123456789abcdef0123456789abcdef"
	stateDir := filepath.Join(remoteDir, "rotari-"+fmt.Sprint(os.Getuid()), token)
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "process"), []byte(fmt.Sprintf("%d 0\n", os.Getpid())), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(sshCancelScript(token))
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "remote PID has been reused") {
		t.Fatalf("cancel error = %v, output = %q", err, output)
	}
}

func TestReadSSHMetadataRejectsInvalidRemoteToken(t *testing.T) {
	jobDir := t.TempDir()
	metadata := sshJobMetadata{Executor: "ssh", RemoteToken: "'; echo unsafe; '"}
	if err := state.WriteJSON(filepath.Join(jobDir, "job.json"), metadata); err != nil {
		t.Fatal(err)
	}
	if _, err := readSSHMetadata(testStore(), jobDir); err == nil {
		t.Fatal("readSSHMetadata accepted an invalid remote token")
	}
}

func TestReadSSHMetadataSeparatesMissingAndUnreadableState(t *testing.T) {
	missingJobDir := t.TempDir()
	if _, err := readSSHMetadata(testStore(), missingJobDir); err == nil || !strings.Contains(err.Error(), "job is not running") {
		t.Fatalf("missing metadata error = %v, want job is not running", err)
	}

	jobDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(jobDir, "job.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := readSSHMetadata(testStore(), jobDir); err == nil || strings.Contains(err.Error(), "job is not running") {
		t.Fatalf("unreadable metadata error = %v, want distinct read failure", err)
	}
}

func TestSSHTargetRequiresHost(t *testing.T) {
	if _, _, err := SSHTarget(nil); err == nil {
		t.Fatal("SSHTarget accepted no target host")
	}
}

func TestSSHWrapperScriptChangesWorkingDirectory(t *testing.T) {
	script := sshWrapperScript([]string{"pwd"}, nil, "/remote/work", "0123456789abcdef", "", Prestart{})
	if !strings.Contains(script, `cd '\''/remote/work'\'' || prestart_failed `) {
		t.Fatalf("script = %q", script)
	}
}

// A submitted SSH job records a running phase on its target host, as the
// local wrapper does, with its explicit resource fallbacks, which the SSH
// wrapper does not detect, and keeps both once it finishes.
func TestSSHExecutorRecordsRunningPhaseAtSubmission(t *testing.T) {
	requireLinuxRemote(t)
	binDir := t.TempDir()
	oldSSHCommandPath := SSHCommandPath
	SSHCommandPath = filepath.Join(binDir, "ssh")
	t.Cleanup(func() { SSHCommandPath = oldSSHCommandPath })
	release := filepath.Join(t.TempDir(), "release")
	writeExecutable(t, binDir, "ssh", fmt.Sprintf(`#!/bin/sh
while [ ! -f %q ]; do sleep 0.02; done
exec sh -s
`, release))
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	runDir := filepath.Join(t.TempDir(), "runs", "run-1")
	gpus := 2
	cpus := 4
	job := model.JobSpec{ID: "job-1", AttemptID: "att-1", LogMode: model.LogModeSeparate, Command: []string{"sh", "-c", `printf '%s|%s|%s|%s' "$ROTARI_GPU_COUNT" "${ROTARI_ASSUMED_GPU_COUNT-}" "$ROTARI_CPU_COUNT" "${ROTARI_ASSUMED_CPU_COUNT-}"`}, GPUs: &gpus, CPUs: &cpus}
	ssh := SSH{Store: testStore()}
	handle, err := ssh.Submit(runDir, job, []string{"builder@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(runDir, "job-1", "attempts", "att-1", "status.json")
	running, ok := LoadWrapperStatus(testStore(), statusPath)
	if !ok || running.Phase != "running" || running.StartedAt == "" || len(running.Hosts) != 1 || running.Hosts[0] != "builder@example.test" ||
		running.GPUs == nil || *running.GPUs != 2 || running.GPUsSource != GPUsFromAssumption ||
		running.CPUs == nil || *running.CPUs != 4 || running.CPUsSource != CPUsFromAssumption {
		t.Errorf("status after submission = %#v, %v, want running on builder@example.test with a start time and assumed resource counts", running, ok)
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if result := ssh.Wait(runDir, handle); result.ExitCode != 0 {
		t.Fatalf("result = %#v", result)
	}
	finished, ok := LoadWrapperStatus(testStore(), statusPath)
	if !ok || finished.Phase != "finished" || finished.StartedAt != running.StartedAt || finished.FinishedAt == "" ||
		finished.GPUs == nil || *finished.GPUs != 2 || finished.GPUsSource != GPUsFromAssumption ||
		finished.CPUs == nil || *finished.CPUs != 4 || finished.CPUsSource != CPUsFromAssumption {
		t.Fatalf("status after Wait = %#v, want finished with start time %q and assumed resource counts", finished, running.StartedAt)
	}
	output, err := os.ReadFile(filepath.Join(runDir, "job-1", "attempts", "att-1", state.StdoutFileName))
	if err != nil || string(output) != "2||4|" {
		t.Fatalf("remote job environment output = %q, %v; want resolved counts and no assumption variables", output, err)
	}
}

// requireLinuxRemote skips a test that runs the SSH remote scripts on this
// machine as if it were the remote host. Those scripts target a Linux host:
// they use GNU stat, setsid(1), and /proc (docs/EXECUTORS.md).
func requireLinuxRemote(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skipf("the SSH remote scripts need a Linux host (GNU stat, setsid, /proc), and this test runs them on %s", runtime.GOOS)
	}
}
