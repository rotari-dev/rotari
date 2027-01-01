package interfaces

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/mcptransport"
)

func TestMCPListenerCLIProfileSurvivesClientAndListenerExit(t *testing.T) {
	covers(t, "MCP-8", "MCP-10", "MCP-11", "MCP-12", "MCP-13")
	e := support.NewEnv(t)
	e.UseShortMaster()
	marker := filepath.Join(e.Root, "completed")
	listener, listenerStderr := startMCPListener(t, e)
	defer stopMCPListener(listener)

	client, bridge := startMCPWithArgs(t, e, "--connect")
	var listed struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(client.request("tools/list", map[string]any{}), &listed); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	if !reflect.DeepEqual(names, []string{"add", "cancel", "change", "continue", "host_report", "notes_add", "notes_append", "notes_list", "notes_remove", "notes_update", "retry", "run", "show", "status", "stickies_add", "stickies_append", "stickies_list", "stickies_remove", "stickies_update", "unlock", "usage"}) {
		t.Fatalf("CLI profile tools = %q", names)
	}
	properties := make(map[string]bool)
	for _, tool := range listed.Tools {
		if tool.Name == "add" || tool.Name == "change" {
			for name := range tool.InputSchema.Properties {
				properties[tool.Name+":"+name] = true
			}
		}
	}
	otherClient, otherBridge := startMCPWithArgs(t, e, "--connect")
	otherClient.request("tools/list", map[string]any{})
	if err := otherClient.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := otherBridge.Wait(); err != nil {
		t.Fatalf("concurrent MCP client bridge: %v; stderr=%q", err, listenerStderr.String())
	}
	for _, name := range []string{"cwd", "project", "command", "env", "executor_options", "job_name", "tags", "require_written", "expect_written", "require_readable", "depends_on", "stage"} {
		if !properties["add:"+name] {
			t.Errorf("add schema has no %q property", name)
		}
	}
	for _, name := range []string{"cwd", "project", "max_lines", "job_id", "set_env", "clear_require_written", "restore_run_id", "dry_run", "if_revision"} {
		if !properties["change:"+name] {
			t.Errorf("change schema has no %q property", name)
		}
	}

	var added struct {
		JobIDs []string `json:"job_ids"`
	}
	var addResult map[string]any
	if message := client.call("add", map[string]any{
		"cwd": e.Root, "basedir": e.Base, "project": "demo",
		"command":  []string{"sh", "-c", "sleep 2; touch " + marker},
		"job_name": "delayed",
	}, &addResult); message != "" {
		t.Fatalf("add: %s", message)
	}
	rawResult, err := json.Marshal(addResult["result"])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawResult, &added); err != nil {
		t.Fatal(err)
	}
	if len(added.JobIDs) != 1 || added.JobIDs[0] == "" {
		t.Fatalf("add result = %#v", addResult)
	}

	var started struct {
		RunID string `json:"run_id"`
	}
	if message := client.call("run", map[string]any{
		"cwd": e.Root, "basedir": e.Base, "project": "demo", "run_name": "listener-test",
	}, &started); message != "" || started.RunID == "" {
		t.Fatalf("run = %+v, %s", started, message)
	}
	if err := client.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := bridge.Wait(); err != nil {
		t.Fatalf("MCP client bridge: %v; stderr=%q", err, listenerStderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("job completed before the listener was stopped: %v", err)
	}
	if err := listener.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := listener.Wait(); err == nil {
		t.Fatal("killed MCP listener exited successfully")
	}

	listener, listenerStderr = startMCPListener(t, e)
	defer stopMCPListener(listener)
	client, bridge = startMCPWithArgs(t, e, "--connect")
	var status struct {
		Runs []struct {
			RunID string `json:"run_id"`
		} `json:"runs"`
	}
	var statusResult map[string]any
	if message := client.call("status", map[string]any{
		"cwd": e.Root, "basedir": e.Base, "project": "demo", "run_id": started.RunID, "format": "json",
	}, &statusResult); message != "" {
		t.Fatalf("status: %s", message)
	}
	rawStatus, err := json.Marshal(statusResult["result"])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawStatus, &status); err != nil {
		t.Fatal(err)
	}
	if len(status.Runs) != 1 || status.Runs[0].RunID != started.RunID {
		t.Fatalf("status result = %#v", statusResult)
	}
	var boundedStatus map[string]any
	if message := client.call("status", map[string]any{
		"cwd": e.Root, "basedir": e.Base, "project": "demo", "max_lines": float64(1),
	}, &boundedStatus); message != "" {
		t.Fatalf("bounded status: %s", message)
	}
	if boundedStatus["truncated"] != true || !strings.Contains(fmt.Sprint(boundedStatus["text"]), "lines omitted") {
		t.Fatalf("status did not respect max_lines: %#v", boundedStatus)
	}
	var shown map[string]any
	if message := client.call("show", map[string]any{
		"cwd": e.Root, "basedir": e.Base, "project": "demo", "selector": started.RunID,
	}, &shown); message != "" {
		t.Fatalf("show: %s", message)
	}
	if err := client.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := bridge.Wait(); err != nil {
		t.Fatalf("second MCP client bridge: %v; stderr=%q", err, listenerStderr.String())
	}
	if err := listener.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := listener.Wait(); err == nil {
		t.Fatal("killed MCP listener exited successfully")
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		_, err := os.Stat(marker)
		return err == nil, fmt.Sprintf("marker stat: %v", err)
	})
	runList := e.MustRotari("runs", "--basedir", e.Base, "--json")
	if !strings.Contains(runList.Stdout, `"interface": "mcp"`) {
		t.Fatalf("listener-started run has no MCP started_by: %s", runList.Stdout)
	}
}

func TestMCPConnectMissingListenerFailsBeforeProtocolTraffic(t *testing.T) {
	covers(t, "MCP-10")
	e := support.NewEnv(t)
	command := e.Command("mcp", "--connect", "--endpoint", "unix:"+filepath.Join(support.ShortTempDir(t), "missing.sock"))
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if err == nil || stdout.Len() != 0 || !strings.Contains(stderr.String(), "connect to MCP socket") {
		t.Fatalf("connect error=%v stdout=%q stderr=%q; want explicit pre-protocol failure", err, stdout.String(), stderr.String())
	}
}

func TestMCPRejectsOptionsTheModeWouldIgnore(t *testing.T) {
	covers(t, "MCP-10", "MCP-14")
	e := support.NewEnv(t)
	missing := "unix:" + filepath.Join(support.ShortTempDir(t), "missing.sock")
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{"tools with connect", []string{"--connect", "--endpoint", missing, "--tools", "agent"}, "--tools cannot be used with --connect"},
		{"masterdir with endpoint", []string{"--connect", "--endpoint", missing, "--masterdir", e.Master}, "--masterdir cannot be used with --endpoint"},
		{"listen with connect", []string{"--listen", "--connect"}, "--listen and --connect cannot be used together"},
		{"tcp listen", []string{"--listen", "tcp:127.0.0.1:9"}, "TCP is not supported"},
		{"tcp endpoint", []string{"--connect", "--endpoint", "tcp:127.0.0.1:9"}, "TCP is not supported"},
		{"call without tool", []string{"--call", ""}, "--call needs a tool name"},
		{"call with list-tools", []string{"--call", "status", "--list-tools"}, "--call and --list-tools cannot be used together"},
		{"call with listen", []string{"--call", "status", "--listen"}, "they cannot be used with --listen or --connect"},
		{"list-tools with connect", []string{"--list-tools", "--connect"}, "they cannot be used with --listen or --connect"},
		{"arguments without call", []string{"--list-tools", "--arguments", "{}"}, "--arguments requires --call"},
		{"json without call", []string{"--connect", "--endpoint", missing, "--json"}, "--json requires --call or --list-tools"},
		{"tools with call", []string{"--call", "status", "--endpoint", missing, "--tools", "cli"}, "--tools cannot be used with --connect, --call, or --list-tools"},
		{"call arguments not an object", []string{"--call", "status", "--endpoint", missing, "--arguments", "[1]"}, "--arguments must be a JSON object"},
	} {
		t.Run(test.name, func(t *testing.T) {
			command := e.Command(append([]string{"mcp"}, test.args...)...)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			err := command.Run()
			if err == nil || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.want) {
				t.Fatalf("mcp %v: error=%v stdout=%q stderr=%q; want failure mentioning %q", test.args, err, stdout.String(), stderr.String(), test.want)
			}
		})
	}
}

func TestMCPCallMakesOneToolCallFromAShell(t *testing.T) {
	covers(t, "MCP-11", "MCP-13", "MCP-14")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, listenerStderr := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	call := func(stdin string, args ...string) (int, string, string) {
		t.Helper()
		command := e.Command(append([]string{"mcp"}, args...)...)
		command.Dir = workdir
		command.Stdin = strings.NewReader(stdin)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		code := 0
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return code, stdout.String(), stderr.String()
	}
	arguments := func(values map[string]any) string {
		values["basedir"] = e.Base
		data, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	code, stdout, stderr := call("", "--list-tools")
	if code != 0 || !strings.Contains(stdout, "\nrun: Start the queued run asynchronously") ||
		!strings.Contains(stdout, "\n  arguments: cwd (default: the current directory), command (required), ") {
		t.Fatalf("--list-tools exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = call("", "--list-tools", "--json")
	var tools []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(stdout), &tools); code != 0 || err != nil || len(tools) != 21 {
		t.Fatalf("--list-tools --json exit %d (%v) stdout=%q stderr=%q; want the listener's 21 tools", code, err, stdout, stderr)
	}

	// cwd defaults to the caller's directory, where the job then runs.
	code, stdout, stderr = call("", "--call", "add", "--arguments", arguments(map[string]any{
		"project": "demo", "job_name": "probe", "command": []string{"sh", "-c", "pwd; echo from-call; exit 3"},
	}))
	if code != 0 || !strings.Contains(stdout, "Added job IDs:") {
		t.Fatalf("--call add exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = call(arguments(map[string]any{"project": "demo"}), "--call", "run", "--arguments", "-", "--json")
	var started struct {
		RunID    string  `json:"run_id"`
		ExitCode float64 `json:"exit_code"`
	}
	if err := json.Unmarshal([]byte(stdout), &started); code != 0 || err != nil || started.RunID == "" {
		t.Fatalf("--call run --json exit %d (%v) stdout=%q stderr=%q; want its structured result with run_id", code, err, stdout, stderr)
	}
	support.WaitUntil(t, 20*time.Second, func() (bool, string) {
		code, stdout, stderr := call("", "--call", "status", "--arguments", arguments(map[string]any{"project": "demo", "run_id": started.RunID}))
		return code == 0 && strings.Contains(stdout, started.RunID) && strings.Contains(stdout, "failed"),
			fmt.Sprintf("--call status exit %d stdout=%q stderr=%q", code, stdout, stderr)
	})
	code, stdout, stderr = call("", "--call", "show", "--arguments", arguments(map[string]any{"run_id": started.RunID, "failed_logs": true, "tail": 5}))
	if code != 0 || !strings.Contains(stdout, "from-call") || !strings.Contains(stdout, "/work\n") {
		t.Fatalf("--call show exit %d stdout=%q stderr=%q; want the failed job's log, run in the caller's directory", code, stdout, stderr)
	}
	code, stdout, stderr = call("", "--call", "retry", "--arguments", arguments(map[string]any{"project": "demo", "run_id": started.RunID, "use_resubmit_options": true, "dry_run": true}))
	if code != 4 || !strings.Contains(stderr, "no saved resubmit options") {
		t.Fatalf("--call retry should refuse missing resubmit options: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	// usage and unlock accept project, which usage's run_id requires; a by
	// key that is neither built in nor a tag names the built-in keys.
	code, stdout, stderr = call("", "--call", "usage", "--arguments", arguments(map[string]any{"project": "demo", "run_id": started.RunID, "by": []string{"run-id"}}))
	if code != 0 || !strings.Contains(stdout, started.RunID) {
		t.Fatalf("--call usage of one run exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = call("", "--call", "usage", "--arguments", arguments(map[string]any{"project": "demo", "by": []string{"run"}}))
	if code != 0 || !strings.Contains(stdout, `--by key "run" is not present on any counted job`) || !strings.Contains(stdout, "run-id, job-id") {
		t.Fatalf("--call usage by an unknown key exit %d stdout=%q stderr=%q; want a warning naming the built-in keys", code, stdout, stderr)
	}
	code, stdout, stderr = call("", "--call", "unlock", "--arguments", arguments(map[string]any{"project": "demo", "dry_run": true}))
	if code != 0 || !strings.Contains(stdout, "project=demo already unlocked") {
		t.Fatalf("--call unlock of a project exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// A failed tool call prints its error on stderr and exits with the
	// tool's exit_code.
	code, stdout, stderr = call("", "--call", "status", "--arguments", arguments(map[string]any{"run_id": "nosuch"}))
	if code != 1 || stdout != "" || !strings.Contains(stderr, `run "nosuch" was not found`) {
		t.Fatalf("--call status of a missing run exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = call("", "--call", "nosuch")
	if code != 1 || stdout != "" || !strings.Contains(stderr, `has no tool "nosuch"; it offers: add, cancel, change, continue, host_report, notes_add, notes_append, notes_list, notes_remove, notes_update, retry, run, show, status, stickies_add, stickies_append, stickies_list, stickies_remove, stickies_update, unlock, usage`) {
		t.Fatalf("--call of an unknown tool exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(listenerStderr.String(), `client="rotari mcp --call" tool="run" run_id="`+started.RunID+`"`) {
		t.Fatalf("listener log does not name the --call client:\n%s", listenerStderr.String())
	}
}

func TestMCPListenRefusesSocketPathsTooLongForTheSystem(t *testing.T) {
	covers(t, "MCP-8")
	e := support.NewEnv(t)
	// Linux allows 107 bytes in a socket path and macOS 103.
	long := strings.Repeat("s", 110)
	explicit := e.Command("mcp", "--listen", "unix:"+filepath.Join(support.ShortTempDir(t), long+".sock"))
	byDefault := e.Command("mcp", "--listen")
	byDefault.Env = append(byDefault.Env, "ROTARI_MASTERDIR="+filepath.Join(e.Root, long))
	for name, command := range map[string]*exec.Cmd{"explicit path": explicit, "default path": byDefault} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			err := command.Run()
			for _, want := range []string{"socket path is too long", "choose a shorter path with --listen unix:/absolute/path"} {
				if err == nil || !strings.Contains(stderr.String(), want) {
					t.Fatalf("listen error=%v stdout=%q stderr=%q; want failure mentioning %q", err, stdout.String(), stderr.String(), want)
				}
			}
		})
	}
}

func TestMCPConnectOverSSHReachesTheListener(t *testing.T) {
	covers(t, "MCP-10", "MCP-14")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	endpoint, err := mcptransport.EndpointRecord(e.Master)
	if err != nil {
		t.Fatal(err)
	}

	// The fake ssh runs the remote command here, as sshd would on the
	// listener's host, and finds rotari on PATH there.
	bin := filepath.Join(e.Root, "fake-ssh-bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(e.Binary(), filepath.Join(bin, "rotari")); err != nil {
		t.Fatal(err)
	}
	remoteCommands := filepath.Join(e.Root, "ssh-remote-commands")
	fakeSSH := `#!/bin/sh
if [ "$4" = "unreachable-host" ]; then
	echo "ssh: connect to host unreachable-host port 22: Connection refused" >&2
	exit 255
fi
if [ "$#" -ne 5 ] || [ "$1 $2 $3 $4" != "-T -o BatchMode=yes listener-host" ]; then
	echo "fake ssh: unexpected arguments: $*" >&2
	exit 255
fi
printf '%s\n' "$5" >> ` + "'" + remoteCommands + "'" + `
exec /bin/sh -c "$5"
`
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(fakeSSH), 0o755); err != nil {
		t.Fatal(err)
	}
	client := e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	// A listener recorded on another host is reached through SSH, as from a
	// compute node to a login host.
	elsewhere := filepath.Join(support.ShortTempDir(t), "master")
	recorded := endpoint
	recorded.Host = "listener-host"
	data, err := json.Marshal(recorded)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(elsewhere, "mcp"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mcptransport.EndpointPath(elsewhere), data, 0o600); err != nil {
		t.Fatal(err)
	}

	for name, args := range map[string][]string{
		"explicit ssh endpoint": {"--connect", "--endpoint", "ssh:listener-host:" + endpoint.Socket},
		"recorded remote host":  {"--connect"},
	} {
		t.Run(name, func(t *testing.T) {
			env := client
			if name == "recorded remote host" {
				env = client.WithVar("ROTARI_MASTERDIR", elsewhere)
			}
			session, bridge := startMCPWithArgs(t, env, args...)
			var listed struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			}
			if err := json.Unmarshal(session.request("tools/list", map[string]any{}), &listed); err != nil {
				t.Fatal(err)
			}
			names := make([]string, 0, len(listed.Tools))
			for _, tool := range listed.Tools {
				names = append(names, tool.Name)
			}
			if !slices.Contains(names, "add") || !slices.Contains(names, "run") {
				t.Fatalf("tools over SSH = %v; want the listener's cli tools", names)
			}
			_ = session.stdin.Close()
			if err := bridge.Wait(); err != nil {
				t.Fatalf("SSH bridge exit: %v", err)
			}
		})
	}
	// A one-shot request takes the same bridge.
	listTools := client.Command("mcp", "--list-tools", "--endpoint", "ssh:listener-host:"+endpoint.Socket)
	var listed, listErrors bytes.Buffer
	listTools.Stdout, listTools.Stderr = &listed, &listErrors
	if err := listTools.Run(); err != nil || !strings.Contains(listed.String(), "\nrun: ") {
		t.Fatalf("--list-tools over SSH: error=%v stdout=%q stderr=%q", err, listed.String(), listErrors.String())
	}
	commands, err := os.ReadFile(remoteCommands)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(commands), " mcp --connect --endpoint 'unix:"+endpoint.Socket+"'"); got != 3 {
		t.Fatalf("remote commands:\n%s\nwant three that connect to unix:%s", commands, endpoint.Socket)
	}

	// When SSH fails, the bridge exits with its error while the client still
	// holds stdin open, as an agent does, instead of waiting for a reply.
	unreachable := client.Command("mcp", "--connect", "--endpoint", "ssh:unreachable-host:"+endpoint.Socket)
	stdin, err := unreachable.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	var stdout, stderr synchronizedBuffer
	unreachable.Stdout, unreachable.Stderr = &stdout, &stderr
	if err := unreachable.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- unreachable.Wait() }()
	select {
	case err := <-exited:
		if err == nil || stdout.String() != "" || !strings.Contains(stderr.String(), "Connection refused") || !strings.Contains(stderr.String(), "SSH MCP bridge failed") {
			t.Fatalf("unreachable SSH endpoint: error=%v stdout=%q stderr=%q; want a nonzero exit with the SSH error", err, stdout.String(), stderr.String())
		}
	case <-time.After(10 * time.Second):
		_ = unreachable.Process.Kill()
		<-exited
		t.Fatalf("the bridge kept running after SSH failed; stderr=%q", stderr.String())
	}
}

func startMCPListener(t *testing.T, e *support.Env) (*exec.Cmd, *synchronizedBuffer) {
	t.Helper()
	return startMCPListenerWithArgs(t, e, "cli")
}

func startMCPListenerWithArgs(t *testing.T, e *support.Env, profile string, args ...string) (*exec.Cmd, *synchronizedBuffer) {
	t.Helper()
	command := e.Command(append([]string{"mcp", "--listen"}, args...)...)
	stdout, stderr := &synchronizedBuffer{}, &synchronizedBuffer{}
	command.Stdout, command.Stderr = stdout, stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopMCPListener(command) })
	var endpoint mcptransport.Endpoint
	support.WaitUntil(t, 5*time.Second, func() (bool, string) {
		data, err := os.ReadFile(mcptransport.EndpointPath(e.Master))
		if err != nil {
			return false, fmt.Sprintf("endpoint read: %v; stderr=%s", err, stderr.String())
		}
		if err := json.Unmarshal(data, &endpoint); err != nil {
			return false, fmt.Sprintf("endpoint decode: %v; stderr=%s", err, stderr.String())
		}
		return endpoint.PID == command.Process.Pid, fmt.Sprintf("endpoint PID %d, want %d; stderr=%s", endpoint.PID, command.Process.Pid, stderr.String())
	})
	// The listener announces where it is and how to reach it.
	wantBanner := []string{
		"rotari mcp listening on unix:" + endpoint.Socket,
		"master directory: " + e.Master,
		"tools: " + profile,
		"rotari mcp --connect --endpoint unix:" + endpoint.Socket,
		"rotari mcp --connect --endpoint ssh:" + endpoint.Host + ":" + endpoint.Socket,
	}
	support.WaitUntil(t, 5*time.Second, func() (bool, string) {
		for _, want := range wantBanner {
			if !strings.Contains(stdout.String(), want) {
				return false, fmt.Sprintf("listener stdout lacks %q:\n%s", want, stdout.String())
			}
		}
		return true, ""
	})
	return command, stderr
}

type synchronizedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (buffer *synchronizedBuffer) Write(data []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.Write(data)
}

func (buffer *synchronizedBuffer) String() string {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.String()
}

func stopMCPListener(command *exec.Cmd) {
	if command == nil || command.Process == nil || command.ProcessState != nil {
		return
	}
	_ = command.Process.Signal(syscall.SIGTERM)
	_ = command.Wait()
}

func startMCPWithArgs(t *testing.T, e *support.Env, args ...string) (*mcpSession, *exec.Cmd) {
	t.Helper()
	command := e.Command(append([]string{"mcp"}, args...)...)
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if command.ProcessState != nil {
			return
		}
		_ = stdin.Close()
		_ = command.Wait()
	})
	session := &mcpSession{t: t, stdin: stdin, stdout: bufio.NewReader(stdout)}
	session.request("initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "listener-conformance", "version": "1"},
	})
	session.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	return session, command
}
