package executor

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func wrapperHostname(t *testing.T) string {
	t.Helper()
	output, err := exec.Command("hostname").Output()
	if err != nil {
		t.Skipf("hostname: %v", err)
	}
	return strings.TrimSpace(string(output))
}

// runRequireReadableWrapper runs the status wrapper of a command that
// creates a marker, and returns its status, its stderr, and whether the
// command ran.
func runRequireReadableWrapper(t *testing.T, work string, requireReadable []string) (WrapperStatus, string, bool) {
	t.Helper()
	jobDir := filepath.Join(t.TempDir(), "job")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(jobDir, "ran")
	command := []string{"sh", "-c", "pwd > " + ShellQuote(marker)}
	wrapperPath := filepath.Join(jobDir, "wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(StatusWrapperScript(command, jobDir, nil, work, Prestart{RequireReadable: requireReadable}, "")), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", wrapperPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	_ = cmd.Run()
	status, ok := LoadWrapperStatus(testStore(), filepath.Join(jobDir, "status.json"))
	if !ok {
		data, _ := os.ReadFile(filepath.Join(jobDir, "status.json"))
		t.Fatalf("status.json does not parse: %q", data)
	}
	_, err := os.Stat(marker)
	return status, stderr.String(), err == nil
}

func TestWrapperRunsCommandWhenRequiredPathsAreReadable(t *testing.T) {
	work := t.TempDir()
	odd := "it's a \"$HOME\" \\ ~ path"
	for _, name := range []string{"input.txt", odd} {
		if err := os.WriteFile(filepath.Join(work, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data := filepath.Join(t.TempDir(), "data dir")
	if err := os.Mkdir(data, 0o755); err != nil {
		t.Fatal(err)
	}
	status, stderr, ran := runRequireReadableWrapper(t, work, []string{"input.txt", odd, data})
	if !ran || status.Phase != "finished" || status.ExitCode != 0 || status.Error != "" {
		t.Fatalf("ran=%v status=%#v stderr=%q", ran, status, stderr)
	}
}

func TestWrapperFailsBeforeCommandWhenRequiredPathIsNotReadable(t *testing.T) {
	host := wrapperHostname(t)
	work := t.TempDir()
	unreadable := filepath.Join(work, "unreadable")
	unsearchable := filepath.Join(work, "unsearchable")
	for dir, mode := range map[string]os.FileMode{unreadable: 0o300, unsearchable: 0o600} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}
	for _, testCase := range []struct {
		name, path, shown string
		needsNonRoot      bool
	}{
		{name: "missing absolute file", path: "/nonexistent/rotari-test/input.txt", shown: "/nonexistent/rotari-test/input.txt"},
		{name: "missing path relative to the working directory", path: "missing.txt", shown: "missing.txt"},
		{name: "path that needs quoting", path: "/nonexistent/it's \"$HOME\" \\ ~ \t path", shown: "/nonexistent/it's \"$HOME\" \\ ~ \t path"},
		{name: "unreadable directory", path: unreadable, shown: unreadable, needsNonRoot: true},
		{name: "directory that cannot be searched", path: unsearchable, shown: unsearchable, needsNonRoot: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.needsNonRoot && os.Geteuid() == 0 {
				t.Skip("root can read and search any directory")
			}
			status, stderr, ran := runRequireReadableWrapper(t, work, []string{"/", testCase.path})
			if ran {
				t.Fatal("the command ran")
			}
			wantError := model.UnreadablePathErrorPrefix + host + ": " + testCase.shown
			if status.Phase != "finished" || status.ExitCode != 1 || status.Error != wantError {
				t.Fatalf("status = %#v, want finished with exit code 1 and error %q", status, wantError)
			}
			if len(status.Hosts) != 1 || status.Hosts[0] != host || status.StartedAt == "" || status.FinishedAt == "" {
				t.Fatalf("status = %#v, want host %q and start and finish times", status, host)
			}
			if wantLine := model.UnreadablePathLogPrefix + host + ": " + testCase.shown + "\n"; stderr != wantLine {
				t.Fatalf("stderr = %q, want %q", stderr, wantLine)
			}
		})
	}
}

func TestWrapperRecordsInaccessibleWorkingDirectoryWithItsHost(t *testing.T) {
	host := wrapperHostname(t)
	work := filepath.Join(t.TempDir(), "gone")
	status, stderr, ran := runRequireReadableWrapper(t, work, nil)
	if ran {
		t.Fatal("the command ran")
	}
	wantError := model.InaccessibleWorkdirErrorPrefix + host + ": " + work
	if status.Phase != "finished" || status.ExitCode != 1 || status.Error != wantError || len(status.Hosts) != 1 || status.Hosts[0] != host {
		t.Fatalf("status = %#v, want error %q on host %q", status, wantError, host)
	}
	if !strings.HasSuffix(stderr, model.InaccessibleWorkdirLogPrefix+host+": "+work+"\n") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestWrapperRunsCommandInWorkingDirectory(t *testing.T) {
	work := t.TempDir()
	jobDir := filepath.Join(t.TempDir(), "job")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wrapperPath := filepath.Join(jobDir, "wrapper.sh")
	script := StatusWrapperScript([]string{"sh", "-c", `printf '%s %s' "$(pwd -P)" "$PWD"`}, jobDir, nil, work, Prestart{}, "")
	if err := os.WriteFile(wrapperPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", wrapperPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(work)
	if want := resolved + " " + work; string(output) != want {
		t.Fatalf("output = %q, want %q", output, want)
	}
	if status, ok := LoadWrapperStatus(testStore(), filepath.Join(jobDir, "status.json")); !ok || status.ExitCode != 0 {
		t.Fatalf("status = %#v, ok=%v", status, ok)
	}
}

func TestLocalJobResultCarriesUnreadablePathError(t *testing.T) {
	host := wrapperHostname(t)
	runDir := t.TempDir()
	marker := filepath.Join(runDir, "ran")
	job := model.JobSpec{
		ID: "job", LogMode: model.LogModeSeparate,
		Command:         []string{"touch", marker},
		RequireReadable: []string{"/nonexistent/rotari-test"},
	}
	result := RunLocalJob(runDir, job, testStore(), func(string, ...any) {})
	if want := model.UnreadablePathErrorPrefix + host + ": /nonexistent/rotari-test"; result.ExitCode != 1 || result.Error != want {
		t.Fatalf("result = %#v, want exit code 1 and error %q", result, want)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran")
	}
	stderr, _ := os.ReadFile(filepath.Join(runDir, "job", state.StderrFileName))
	if want := model.UnreadablePathLogPrefix + host + ": /nonexistent/rotari-test\n"; string(stderr) != want {
		t.Fatalf("stderr = %q, want %q", stderr, want)
	}
}

func TestLocalJobFailingWithoutAWrapperErrorKeepsItsResult(t *testing.T) {
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job", LogMode: model.LogModeSeparate, Command: []string{"sh", "-c", "exit 1"}}
	result := RunLocalJob(runDir, job, testStore(), func(string, ...any) {})
	if result.ExitCode != 1 || result.Error != "" {
		t.Fatalf("result = %#v", result)
	}
}

func TestSchedulerArrayTaskChecksItsRequiredPathsOnTheNode(t *testing.T) {
	host := wrapperHostname(t)
	for _, testCase := range []struct {
		name      string
		work      string
		readable  []string
		wantError string
	}{
		{name: "readable", work: "", readable: []string{"/"}},
		{name: "unreadable path", readable: []string{"/nonexistent/it's"}, wantError: model.UnreadablePathErrorPrefix + host + ": /nonexistent/it's"},
		{name: "inaccessible working directory", work: "/nonexistent/work dir", wantError: model.InaccessibleWorkdirErrorPrefix + host + ": /nonexistent/work dir"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runDir := t.TempDir()
			task := 1
			jobDir := filepath.Join(runDir, "array-1")
			marker := filepath.Join(runDir, "ran")
			job := model.JobSpec{
				ID: "array-1", LogMode: model.LogModeSeparate, ArrayGroup: "array", ArrayTaskID: &task, ArrayFirst: 1, ArrayLast: 1,
				Command:          []string{"touch", marker},
				WorkingDirectory: testCase.work,
				RequireReadable:  testCase.readable,
				Environment:      []string{"ROTARI_ARRAY_TASK_ID=1", model.EnvJobDir + "=" + jobDir},
			}
			wrapper := filepath.Join(runDir, "wrapper.sh")
			if err := os.WriteFile(wrapper, []byte(mustArrayWrapperScript(t, []model.JobSpec{job}, "SLURM_ARRAY_TASK_ID")), 0o755); err != nil {
				t.Fatal(err)
			}
			command := exec.Command("sh", wrapper)
			command.Env = append(os.Environ(), "SLURM_ARRAY_TASK_ID=1")
			_ = command.Run()
			status, ok := LoadWrapperStatus(testStore(), filepath.Join(jobDir, "status.json"))
			if !ok || status.Phase != "finished" || len(status.Hosts) != 1 || status.Hosts[0] != host {
				t.Fatalf("status = %#v, ok=%v", status, ok)
			}
			_, err := os.Stat(marker)
			if testCase.wantError == "" {
				if status.ExitCode != 0 || err != nil {
					t.Fatalf("status = %#v, marker err = %v; want the task to run", status, err)
				}
				return
			}
			if status.ExitCode != 1 || status.Error != testCase.wantError || err == nil {
				t.Fatalf("status = %#v, ran = %v; want error %q before the command", status, err == nil, testCase.wantError)
			}
			// A shell's own message about a failed cd may come first.
			stderr, _ := os.ReadFile(filepath.Join(jobDir, state.StderrFileName))
			lines := strings.Split(strings.TrimSuffix(string(stderr), "\n"), "\n")
			if line, _ := model.UnreadablePathErrorFromLog(lines[len(lines)-1]); line != testCase.wantError {
				t.Fatalf("stderr = %q", stderr)
			}
		})
	}
}

func TestPrestartShellQuotesThePathForJSON(t *testing.T) {
	script := prestartShell("", Prestart{RequireReadable: []string{"a\"b\\c\td"}})
	if !strings.Contains(script, ShellQuote(`a"b\c`+"\t"+`d`)+" "+ShellQuote(`a\"b\\c\td`)) {
		t.Fatalf("script = %q", script)
	}
}

func TestSSHJobRecordsUnreadablePathFromItsStderr(t *testing.T) {
	requireLinuxRemote(t)
	host := wrapperHostname(t)
	binDir := t.TempDir()
	oldSSHCommandPath := SSHCommandPath
	SSHCommandPath = filepath.Join(binDir, "ssh")
	t.Cleanup(func() { SSHCommandPath = oldSSHCommandPath })
	writeExecutable(t, binDir, "ssh", "#!/bin/sh\nexec sh -s\n")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	for _, testCase := range []struct {
		name, logMode, logName, work string
		readable                     []string
		wantError                    string
	}{
		{name: "separate logs", logMode: model.LogModeSeparate, logName: state.StderrFileName, readable: []string{"/nonexistent/it's"}, wantError: model.UnreadablePathErrorPrefix + host + ": /nonexistent/it's"},
		{name: "merged logs", logMode: model.LogModeMerge, logName: state.StdoutFileName, readable: []string{"/nonexistent/x"}, wantError: model.UnreadablePathErrorPrefix + host + ": /nonexistent/x"},
		{name: "working directory", logMode: model.LogModeSeparate, logName: state.StderrFileName, work: "/nonexistent/work", wantError: model.InaccessibleWorkdirErrorPrefix + host + ": /nonexistent/work"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			runDir := filepath.Join(t.TempDir(), "runs", "run-1")
			marker := filepath.Join(t.TempDir(), "ran")
			job := model.JobSpec{
				ID: "job-1", AttemptID: "att-1", LogMode: testCase.logMode,
				Command: []string{"touch", marker}, WorkingDirectory: testCase.work, RequireReadable: testCase.readable,
			}
			ssh := SSH{Store: testStore()}
			handle, err := ssh.Submit(runDir, job, []string{"builder@example.test"})
			if err != nil {
				t.Fatal(err)
			}
			result := ssh.Wait(runDir, handle)
			if result.ExitCode != 1 || result.Error != testCase.wantError {
				t.Fatalf("result = %#v, want error %q", result, testCase.wantError)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Fatal("the command ran")
			}
			attemptDir := filepath.Join(runDir, "job-1", "attempts", "att-1")
			status, ok := LoadWrapperStatus(testStore(), filepath.Join(attemptDir, "status.json"))
			if !ok || status.Error != testCase.wantError || len(status.Hosts) != 1 || status.Hosts[0] != "builder@example.test" {
				t.Fatalf("status = %#v, ok=%v", status, ok)
			}
			if data, _ := os.ReadFile(filepath.Join(attemptDir, testCase.logName)); !strings.Contains(string(data), "rotari: ") {
				t.Fatalf("%s = %q", testCase.logName, data)
			}
		})
	}
}

func TestSSHPrestartErrorOnlyReadsTheScriptsOwnFailure(t *testing.T) {
	line := model.UnreadablePathLogPrefix + "node1: /data/input\n"
	want := model.UnreadablePathErrorPrefix + "node1: /data/input"
	for _, testCase := range []struct {
		name     string
		logMode  string
		file     string
		content  string
		exitCode int
		want     string
	}{
		{name: "script failure", logMode: model.LogModeSeparate, file: state.StderrFileName, content: line, exitCode: 1, want: want},
		{name: "script failure in merged log", logMode: model.LogModeMerge, file: state.StdoutFileName, content: "out\n" + line, exitCode: 1, want: want},
		{name: "working directory", logMode: model.LogModeSeparate, file: state.StderrFileName, content: model.InaccessibleWorkdirLogPrefix + "node1: /w\n", exitCode: 1, want: model.InaccessibleWorkdirErrorPrefix + "node1: /w"},
		{name: "line printed before other output", logMode: model.LogModeSeparate, file: state.StderrFileName, content: line + "later\n", exitCode: 1},
		{name: "other exit code", logMode: model.LogModeSeparate, file: state.StderrFileName, content: line, exitCode: 2},
		{name: "success", logMode: model.LogModeSeparate, file: state.StderrFileName, content: line, exitCode: 0},
		{name: "other log", logMode: model.LogModeSeparate, file: state.StdoutFileName, content: line, exitCode: 1},
		{name: "no log", logMode: model.LogModeSeparate, file: "", exitCode: 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			jobDir := t.TempDir()
			if testCase.file != "" {
				if err := os.WriteFile(filepath.Join(jobDir, testCase.file), []byte(testCase.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got := sshPrestartError(jobDir, model.JobSpec{LogMode: testCase.logMode}, testCase.exitCode)
			if got != testCase.want {
				t.Fatalf("sshPrestartError = %q, want %q", got, testCase.want)
			}
		})
	}
}

// TestWrapperEscapesTheHostnameInStatus: a hostname with a quote, a
// backslash, or a control character still gives a status.json that parses,
// with the hostname in its hosts and in a prestart failure's error.
func TestWrapperEscapesTheHostnameInStatus(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "hostname"), []byte("#!/bin/sh\nprintf 'we\"ird\\\\ho\\tst\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const host = `we"ird\host`

	status, _, ran := runRequireReadableWrapper(t, t.TempDir(), nil)
	if !ran || status.Phase != "finished" || status.ExitCode != 0 || len(status.Hosts) != 1 || status.Hosts[0] != host {
		t.Fatalf("status = %#v (ran %v), want a success on host %q", status, ran, host)
	}

	work := filepath.Join(t.TempDir(), "gone")
	status, _, ran = runRequireReadableWrapper(t, work, nil)
	wantError := model.InaccessibleWorkdirErrorPrefix + host + ": " + work
	if ran || status.Error != wantError || len(status.Hosts) != 1 || status.Hosts[0] != host {
		t.Fatalf("status = %#v (ran %v), want error %q on host %q", status, ran, wantError, host)
	}
}
