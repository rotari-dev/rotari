package interfaces

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// mcpSession talks JSON-RPC to `rotari mcp` over its stdin and stdout.
type mcpSession struct {
	t      *testing.T
	stdin  io.WriteCloser
	stdout *bufio.Reader
	nextID int
}

func startMCP(t *testing.T, e *support.Env) *mcpSession {
	t.Helper()
	command := e.Command("mcp")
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
		_ = stdin.Close()
		_ = command.Wait()
	})
	session := &mcpSession{t: t, stdin: stdin, stdout: bufio.NewReader(stdout)}
	session.request("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "conformance", "version": "1"}})
	session.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	return session
}

func (session *mcpSession) send(message map[string]any) {
	session.t.Helper()
	data, err := json.Marshal(message)
	if err != nil {
		session.t.Fatal(err)
	}
	if _, err := session.stdin.Write(append(data, '\n')); err != nil {
		session.t.Fatal(err)
	}
}

func (session *mcpSession) request(method string, params map[string]any) json.RawMessage {
	session.t.Helper()
	session.nextID++
	session.send(map[string]any{"jsonrpc": "2.0", "id": session.nextID, "method": method, "params": params})
	for {
		line, err := session.stdout.ReadBytes('\n')
		if err != nil {
			session.t.Fatalf("rotari mcp: %v", err)
		}
		var reply struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(line, &reply); err != nil {
			session.t.Fatalf("rotari mcp reply %q: %v", line, err)
		}
		if reply.ID == session.nextID {
			if reply.Error != nil {
				session.t.Fatalf("rotari mcp %s: %s", method, reply.Error)
			}
			return reply.Result
		}
	}
}

// call calls tool and decodes its structured result into output, returning
// the error text of a tool error.
func (session *mcpSession) call(tool string, arguments map[string]any, output any) string {
	session.t.Helper()
	var result struct {
		IsError           bool            `json:"isError"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		Content           []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(session.request("tools/call", map[string]any{"name": tool, "arguments": arguments}), &result); err != nil {
		session.t.Fatal(err)
	}
	if result.IsError {
		var texts []string
		for _, content := range result.Content {
			texts = append(texts, content.Text)
		}
		return strings.Join(texts, "\n")
	}
	if output != nil {
		if err := json.Unmarshal(result.StructuredContent, output); err != nil {
			session.t.Fatalf("%s result %s: %v", tool, result.StructuredContent, err)
		}
	}
	return ""
}

func baseDirRef(t *testing.T, session *mcpSession, project string) string {
	t.Helper()
	var listed struct {
		Projects []struct {
			BaseDirRef string `json:"basedir_ref"`
			Project    string `json:"project"`
		} `json:"projects"`
	}
	session.call("rotari_list_projects", map[string]any{}, &listed)
	for _, item := range listed.Projects {
		if item.Project == project {
			return item.BaseDirRef
		}
	}
	t.Fatalf("rotari_list_projects does not list %s: %+v", project, listed)
	return ""
}

type mcpRunSummary struct {
	State   string `json:"state"`
	Reason  string `json:"reason"`
	Summary struct {
		Counts struct {
			Jobs   int `json:"jobs"`
			Failed int `json:"failed"`
		} `json:"counts"`
	} `json:"summary"`
}

// waitWithMCP follows a run with rotari_run_summary right after it starts,
// and then with rotari_wait_run, as an agent without the CLI does.
func waitWithMCP(t *testing.T, session *mcpSession, runID string, untilFailure bool) mcpRunSummary {
	t.Helper()
	var summary mcpRunSummary
	if message := session.call("rotari_run_summary", map[string]any{"run_id": runID}, &summary); message != "" {
		t.Fatalf("rotari_run_summary of run %s: %s", runID, message)
	}
	arguments := map[string]any{"run_id": runID, "timeout_seconds": 30, "until_failure": untilFailure}
	if message := session.call("rotari_wait_run", arguments, &summary); message != "" || summary.Reason == "timeout" {
		t.Fatalf("rotari_wait_run of run %s: %q %+v", runID, message, summary)
	}
	return summary
}

func TestMCPWarnsAndExplainsCoordinatorInterruption(t *testing.T) {
	covers(t, "RUN-26", "DUR-13")
	e := support.NewEnv(t)
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	e.Setenv("SLURM_JOB_ID", "812345")
	e.MustRotari("add", "-p", "demo", "--", "sleep", "60")
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "demo"), "project": "demo"}
	var preview struct {
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	target["if_revision"] = preview.Revision
	var started struct {
		RunID    string   `json:"run_id"`
		Warnings []string `json:"warnings"`
	}
	if message := session.call("rotari_start_run", target, &started); message != "" ||
		!strings.Contains(strings.Join(started.Warnings, "\n"), "Slurm job 812345") {
		t.Fatalf("MCP startup did not warn: %+v, %s", started, message)
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		output := e.MustRotari("jobs", "--basedir", e.Base, "demo", "--format", "%s").Stdout
		return strings.Contains(output, "running"), output
	})
	data, err := os.ReadFile(filepath.Join(e.Base, "projects", "demo", "runs", started.RunID, "context.json"))
	if err != nil {
		t.Fatal(err)
	}
	var context struct {
		Coordinator struct {
			PID int `json:"pid"`
		} `json:"coordinator"`
	}
	if err := json.Unmarshal(data, &context); err != nil || context.Coordinator.PID <= 1 {
		t.Fatalf("missing coordinator identity: %s, %v", data, err)
	}
	if err := syscall.Kill(context.Coordinator.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	support.WaitProcessGone(t, context.Coordinator.PID, 15*time.Second)
	for _, tool := range []string{"rotari_run_summary", "rotari_wait_run"} {
		var output struct {
			State        string `json:"state"`
			Interruption struct {
				Running  int    `json:"running"`
				Message  string `json:"message"`
				Recovery string `json:"recovery"`
			} `json:"interruption"`
		}
		if message := session.call(tool, map[string]any{"run_id": started.RunID}, &output); message != "" ||
			output.State != "interrupted" || output.Interruption.Running != 1 ||
			!strings.Contains(output.Interruption.Message, "signal SIGTERM") ||
			!strings.Contains(output.Interruption.Recovery, "rotari continue --run-id "+started.RunID+" --dry-run") ||
			!strings.Contains(output.Interruption.Recovery, "rotari run --unfinished --run-id "+started.RunID) {
			t.Fatalf("%s omitted interruption: %+v, %s", tool, output, message)
		}
		if strings.Contains(output.Interruption.Recovery, e.Root) {
			t.Fatalf("MCP leaked the absolute basedir: %+v", output)
		}
	}
}

func TestMCPStartRunReplaysAcceptedRevision(t *testing.T) {
	covers(t, "RUN-49")
	e := support.NewEnv(t)
	const project = "idempotent-mcp-retry"
	marker := filepath.Join(e.Root, "retry-success")
	e.MustRotari("add", "-p", project, "--", "test", "-f", marker)
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("initial run unexpectedly succeeded: %s", result)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	session := startMCP(t, e)
	target := map[string]any{
		"basedir_ref": baseDirRef(t, session, project),
		"project":     project,
		"retry":       true,
	}
	var preview struct {
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" || preview.Revision == "" {
		t.Fatalf("preview retry: %q %+v", message, preview)
	}
	target["if_revision"] = preview.Revision
	var first, second struct {
		RunID string `json:"run_id"`
	}
	if message := session.call("rotari_start_run", target, &first); message != "" || first.RunID == "" {
		t.Fatalf("first start: %q %+v", message, first)
	}
	summary := waitWithMCP(t, session, first.RunID, false)
	if summary.State != "finished" || summary.Summary.Counts.Failed != 0 {
		t.Fatalf("first retry run summary = %+v, want finished success", summary)
	}
	if message := session.call("rotari_start_run", target, &second); message != "" || second.RunID != first.RunID {
		t.Fatalf("replayed start: %q %+v, want run %s", message, second, first.RunID)
	}
	different := make(map[string]any, len(target)+1)
	for key, value := range target {
		different[key] = value
	}
	different["note"] = "different request"
	if message := session.call("rotari_start_run", different, nil); !strings.Contains(message, "already accepted with different inputs") {
		t.Fatalf("same revision with different inputs: %q, want a clear refusal", message)
	}
	runs, err := os.ReadDir(filepath.Join(e.Base, "projects", project, "runs"))
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs after replay = %d, %v; want source plus one retry", len(runs), err)
	}
}

func TestRetryWarnsAboutAnActiveRerunInCLIAndMCP(t *testing.T) {
	covers(t, "RUN-52")
	e := support.NewEnv(t)
	e.UseShortMaster()
	const project = "overlap"
	ready, release := filepath.Join(e.Root, "ready"), filepath.Join(e.Root, "release")
	add := func(name string) string {
		return support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", name, "--",
			"sh", "-c", `test -f "$1" || exit 1; until test -f "$2"; do sleep 0.05; done`, "gate", ready, release))
	}
	first, other := add("first"), add("other")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("initial run unexpectedly succeeded: %s", result)
	}
	source := e.LastRunID(project)
	if err := os.WriteFile(ready, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var runs []string
	t.Cleanup(func() {
		if err := os.WriteFile(release, nil, 0o600); err != nil {
			t.Error(err)
		}
		for _, id := range runs {
			e.Rotari("wait", "-r", id, "--timeout", "15s", "--quiet")
		}
	})
	e.MustRotari("retry", "-p", project, "-r", source, "-j", first, "--async", "--quiet")
	active := e.LastRunID(project)
	runs = append(runs, active)
	if text := e.MustRotari("retry", "-p", project, "-r", source, "-j", other, "--dry-run").Stdout; strings.Contains(text, active) {
		t.Fatalf("warned for a carried job with the same command: %s", text)
	}
	type result struct {
		Warnings []string `json:"warnings"`
		Revision string   `json:"revision"`
		RunID    string   `json:"run_id"`
	}
	check := func(warnings []string) {
		t.Helper()
		text := strings.Join(warnings, "\n")
		if !strings.Contains(text, active) || !strings.Contains(text, source) || !strings.Contains(text, first) || strings.Contains(text, other) {
			t.Fatalf("warnings = %q, want only job %s from %s already being rerun in %s", warnings, first, source, active)
		}
	}
	var cli, cliProfile, preview, start result
	if err := json.Unmarshal([]byte(e.MustRotari("retry", "-p", project, "--dry-run", "--json").Stdout), &cli); err != nil {
		t.Fatal(err)
	}
	check(cli.Warnings)
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	code, stdout, stderr := mcpCLICall(t, e, mcpWorkdir(t, e), "retry", map[string]any{
		"project": project, "run_id": source, "dry_run": true,
	}, "--json")
	if err := json.Unmarshal([]byte(stdout), &cliProfile); err != nil || code != 0 {
		t.Fatalf("MCP CLI retry preview: exit %d stdout=%q stderr=%q (%v)", code, stdout, stderr, err)
	}
	check(cliProfile.Warnings)
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, project), "project": project, "retry": true, "run_id": source}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	check(preview.Warnings)
	target["if_revision"] = preview.Revision
	if message := session.call("rotari_start_run", target, &start); message != "" || start.RunID == "" || start.RunID == active {
		t.Fatalf("independent retry was not accepted: %q %+v", message, start)
	}
	runs = append(runs, start.RunID)
	check(start.Warnings)
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// The first retry still carries the other job's failure.
	if waited := e.Rotari("wait", "-r", active, "--timeout", "15s", "--quiet"); waited.Code != 1 {
		t.Fatalf("expected a carried failure: %s", waited)
	}
	e.MustRotari("wait", "-r", start.RunID, "--timeout", "15s", "--quiet")
	runs = nil
	if text := e.MustRotari("retry", "-p", project, "-r", source, "--dry-run").Stdout; strings.Contains(text, active) || strings.Contains(text, start.RunID) {
		t.Fatalf("warned for a completed rerun: %s", text)
	}
}

// TestRetryWarnsAboutAnInterruptedRerunInCLIAndMCP checks that a rerun whose
// coordinator was killed while its job ran still warns: the job may still be
// running although no coordinator is left to record it.
func TestRetryWarnsAboutAnInterruptedRerunInCLIAndMCP(t *testing.T) {
	covers(t, "RUN-52")
	e := support.NewEnv(t)
	e.UseShortMaster()
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	const project = "orphaned"
	ready, release, started := filepath.Join(e.Root, "ready"), filepath.Join(e.Root, "release"), filepath.Join(e.Root, "started")
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o600) })
	first := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "first", "--",
		"sh", "-c", `test -f "$1" || exit 1; touch "$3"; until test -f "$2"; do sleep 0.05; done`, "gate", ready, release, started))
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("initial run unexpectedly succeeded: %s", result)
	}
	source := e.LastRunID(project)
	if err := os.WriteFile(ready, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("retry", "-p", project, "-r", source, "-j", first, "--async", "--quiet")
	orphaned := e.LastRunID(project)
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		_, err := os.Stat(started)
		return err == nil, "the rerun's job has not started"
	})
	data, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "run-locks", orphaned))
	var lock struct {
		PID int `json:"pid"`
	}
	if err != nil || json.Unmarshal(data, &lock) != nil || lock.PID <= 0 {
		t.Fatalf("run ownership: %s, %v", data, err)
	}
	if args, alive, err := support.ProcessArgs(lock.PID); err != nil || !alive || !strings.Contains(strings.Join(args, " "), e.Root) {
		t.Fatalf("not the fixture's supervisor: %q, alive=%v, %v", args, alive, err)
	}
	if err := syscall.Kill(lock.PID, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		var view struct {
			Lifecycle string `json:"lifecycle"`
		}
		r := e.MustRotari("show", "-p", project, "-r", orphaned, "--json")
		return json.Unmarshal([]byte(r.Stdout), &view) == nil && view.Lifecycle == "interrupted", "run not interrupted: " + r.Stdout
	})
	want := "interrupted run " + orphaned + " may still be rerunning job " + first + " from run " + source + " (rotari continue -r " + orphaned + " --dry-run)"
	check := func(name string, warnings []string) {
		t.Helper()
		if !slices.ContainsFunc(warnings, func(warning string) bool { return strings.Contains(warning, want) }) {
			t.Fatalf("%s warnings = %q, want %q", name, warnings, want)
		}
	}
	type result struct {
		Warnings []string `json:"warnings"`
		Revision string   `json:"revision"`
		RunID    string   `json:"run_id"`
	}
	var cli, cliProfile, preview, start result
	if err := json.Unmarshal([]byte(e.MustRotari("retry", "-p", project, "-r", source, "--dry-run", "--json").Stdout), &cli); err != nil {
		t.Fatal(err)
	}
	check("CLI preview", cli.Warnings)
	if text := e.MustRotari("retry", "-p", project, "-r", source, "--dry-run").Stdout; !strings.Contains(text, want) {
		t.Fatalf("text preview lacks %q:\n%s", want, text)
	}
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	code, stdout, stderr := mcpCLICall(t, e, mcpWorkdir(t, e), "retry", map[string]any{
		"project": project, "run_id": source, "dry_run": true,
	}, "--json")
	if err := json.Unmarshal([]byte(stdout), &cliProfile); err != nil || code != 0 {
		t.Fatalf("MCP CLI retry preview: exit %d stdout=%q stderr=%q (%v)", code, stdout, stderr, err)
	}
	check("MCP CLI profile preview", cliProfile.Warnings)
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, project), "project": project, "retry": true, "run_id": source}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	check("MCP preview", preview.Warnings)
	target["if_revision"] = preview.Revision
	if message := session.call("rotari_start_run", target, &start); message != "" || start.RunID == "" || start.RunID == orphaned {
		t.Fatalf("independent retry was not accepted: %q %+v", message, start)
	}
	check("MCP start", start.Warnings)
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("wait", "-r", start.RunID, "--timeout", "15s", "--quiet")
}

func TestMCPWritesApplyOnlyAtThePreviewedRevision(t *testing.T) {
	covers(t, "MCP-1", "MCP-3", "CLI-41", "RUN-34")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	session := startMCP(t, e)
	ref := baseDirRef(t, session, run.Project)
	before := projectSnapshot(t, e)

	// A retry preview lists the failed job, changes nothing, and gives the
	// queue revision `check` reports.
	target := map[string]any{"basedir_ref": ref, "project": run.Project, "retry": true}
	var preview struct {
		Execute []struct {
			ID string `json:"id"`
		} `json:"execute"`
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	if len(preview.Execute) != 1 || preview.Execute[0].ID != run.BadJob || !strings.HasPrefix(preview.Revision, checkQueueRevision(t, e)+".") {
		t.Fatalf("retry preview = %+v, want only %s at the checked queue revision", preview, run.BadJob)
	}
	if projectSnapshot(t, e) != before {
		t.Fatal("rotari_preview_run changed the project")
	}

	stale := map[string]any{"basedir_ref": ref, "project": run.Project, "retry": true, "if_revision": "q0000000000000000"}
	if message := session.call("rotari_start_run", stale, nil); !strings.Contains(message, "project changed since the planned revision") {
		t.Fatalf("start at a stale revision: %q", message)
	}
	if projectSnapshot(t, e) != before {
		t.Fatal("a refused rotari_start_run changed the project")
	}

	var started struct {
		RunID string `json:"run_id"`
	}
	apply := map[string]any{"basedir_ref": ref, "project": run.Project, "retry": true, "if_revision": preview.Revision}
	if message := session.call("rotari_start_run", apply, &started); message != "" || started.RunID == "" {
		t.Fatalf("start at the previewed revision: %q %+v", message, started)
	}
	if summary := waitWithMCP(t, session, started.RunID, false); summary.State != "finished" || summary.Reason != "settled" || summary.Summary.Counts.Jobs != 2 {
		t.Fatalf("summary of the started run: %+v", summary)
	}

	// An import preview gives a revision that the import then needs.
	manifest := `{"version":1,"jobs":[{"name":"imported","command":["true"],"expect_written":["results/*.csv"]},{"name":"second","command":["true"],"require_written":["results/summary.csv"]}]}`
	importInput := map[string]any{"basedir_ref": ref, "project": "fresh", "manifest": manifest, "format": "json"}
	var plan struct {
		Revision string   `json:"revision"`
		Warnings []string `json:"warnings"`
	}
	if message := session.call("rotari_preview_import", importInput, &plan); message != "" || plan.Revision == "" ||
		len(plan.Warnings) == 0 || !strings.Contains(strings.Join(plan.Warnings, "\n"), "may name the same output") {
		t.Fatalf("import preview: %q %+v", message, plan)
	}
	if _, err := os.Stat(filepath.Join(e.Base, "projects", "fresh")); !os.IsNotExist(err) {
		t.Fatal("rotari_preview_import created the project")
	}
	importInput["if_revision"] = plan.Revision
	if message := session.call("rotari_import", importInput, &plan); message != "" {
		t.Fatalf("import at the previewed revision: %q", message)
	}
	var checked struct {
		Warnings []string `json:"warnings"`
	}
	if message := session.call("rotari_check_project", map[string]any{"basedir_ref": ref, "project": "fresh"}, &checked); message != "" ||
		len(checked.Warnings) == 0 || !strings.Contains(strings.Join(checked.Warnings, "\n"), "may name the same output") {
		t.Fatalf("check did not report imported output collisions: %q %+v", message, checked)
	}
	if output := e.MustRotari("show", "-p", "fresh", "--queue").Stdout; !strings.Contains(output, "imported") {
		t.Fatalf("the imported queue does not hold the job:\n%s", output)
	}
	var runPreview struct {
		Revision string   `json:"revision"`
		Warnings []string `json:"warnings"`
	}
	runInput := map[string]any{"basedir_ref": ref, "project": "fresh"}
	if message := session.call("rotari_preview_run", runInput, &runPreview); message != "" ||
		len(runPreview.Warnings) == 0 || !strings.Contains(strings.Join(runPreview.Warnings, "\n"), "may name the same output") {
		t.Fatalf("run preview did not report declared-output collisions: %q %+v", message, runPreview)
	}
	runInput["if_revision"] = runPreview.Revision
	var startResponse struct {
		RunID    string   `json:"run_id"`
		Warnings []string `json:"warnings"`
	}
	if message := session.call("rotari_start_run", runInput, &startResponse); message != "" ||
		startResponse.RunID == "" || len(startResponse.Warnings) == 0 ||
		!strings.Contains(strings.Join(startResponse.Warnings, "\n"), "may name the same output") {
		t.Fatalf("run start did not report declared-output collisions: %q %+v", message, startResponse)
	}
	if summary := waitWithMCP(t, session, startResponse.RunID, false); summary.State != "finished" {
		t.Fatalf("collision-warning run did not finish: %+v", summary)
	}
	if message := session.call("rotari_import", importInput, nil); !strings.Contains(message, "project changed since the planned revision") {
		t.Fatalf("a second import at the old revision: %q", message)
	}
}

func TestMCPRetryFromSavedRunKeepsNextQueue(t *testing.T) {
	covers(t, "RUN-13")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	e.MustRotari("add", "-p", run.Project, "--job-name", "next", "--", "true")
	queuePath := filepath.Join(e.Base, "projects", run.Project, "queue.json")
	before, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatal(err)
	}
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, run.Project), "project": run.Project, "retry": true, "run_id": run.RunID}
	var preview struct {
		Revision string `json:"revision"`
		Source   string `json:"source_run"`
		Bypassed int    `json:"bypassed_queue_jobs"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" || preview.Revision == "" || preview.Source != run.RunID || preview.Bypassed != 1 {
		t.Fatalf("source preview: %q %+v", message, preview)
	}
	target["if_revision"] = preview.Revision
	var started struct {
		RunID    string `json:"run_id"`
		Source   string `json:"source_run"`
		Bypassed int    `json:"bypassed_queue_jobs"`
	}
	if message := session.call("rotari_start_run", target, &started); message != "" || started.RunID == "" || started.Source != run.RunID || started.Bypassed != 1 {
		t.Fatalf("source start: %q %+v", message, started)
	}
	if summary := waitWithMCP(t, session, started.RunID, false); summary.State != "finished" || summary.Summary.Counts.Jobs != 2 {
		t.Fatalf("saved source run: %+v", summary)
	}
	if after, err := os.ReadFile(queuePath); err != nil || string(after) != string(before) {
		t.Fatalf("saved-run retry changed next queue: %v", err)
	}
}

func TestMCPRetryReportsFailedJobsOmittedByQueue(t *testing.T) {
	covers(t, "RUN-14")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	e.MustRotari("add", "-p", run.Project, "--job-name", "next", "--", "true")
	session := startMCP(t, e)
	ref := baseDirRef(t, session, run.Project)
	target := map[string]any{"basedir_ref": ref, "project": run.Project, "retry": true}
	var preview struct {
		SourceRun string   `json:"source_run"`
		Omitted   []string `json:"omitted_source_jobs"`
		Revision  string   `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" || preview.SourceRun != run.RunID || len(preview.Omitted) != 1 || preview.Omitted[0] != run.BadJob || preview.Revision == "" {
		t.Fatalf("retry preview: %q %+v, want failed source job %s omitted", message, preview, run.BadJob)
	}
	var started struct {
		RunID   string   `json:"run_id"`
		Source  string   `json:"source_run"`
		Omitted []string `json:"omitted_source_jobs"`
	}
	apply := map[string]any{"basedir_ref": ref, "project": run.Project, "retry": true, "if_revision": preview.Revision}
	if message := session.call("rotari_start_run", apply, &started); message != "" || started.RunID == "" || started.Source != preview.SourceRun || strings.Join(started.Omitted, ",") != strings.Join(preview.Omitted, ",") {
		t.Fatalf("retry start: %q %+v", message, started)
	}
	if summary := waitWithMCP(t, session, started.RunID, false); summary.State != "finished" {
		t.Fatalf("started retry: %+v", summary)
	}
	if after := e.Rotari("check", run.Project).Stdout; !strings.Contains(after, "queued=0") {
		t.Fatalf("queue-based retry did not consume its selected queue: %s", after)
	}
	var summary struct {
		Summary struct {
			Results []struct {
				ID string `json:"id"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", run.Project, "--run-id", started.RunID, "--json").Stdout), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Summary.Results) != 1 || summary.Summary.Results[0].ID == run.BadJob {
		t.Fatalf("MCP retry executed source jobs instead of queue: %+v", summary.Summary.Results)
	}
}

func TestMCPExportIsARedactedViewThatImportRefuses(t *testing.T) {
	covers(t, "MCP-2")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "secret", "--env", "API_TOKEN=s3cret", "--working-directory", e.Root, "--", "true")
	e.MustRotari("run", "-p", "secret", "--quiet")
	var shown struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "secret", "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	session := startMCP(t, e)
	var exported struct {
		BaseDirRef string `json:"basedir_ref"`
		Manifest   string `json:"manifest"`
	}
	if message := session.call("rotari_export_run", map[string]any{"run_id": shown.RunID}, &exported); message != "" {
		t.Fatal(message)
	}
	if strings.Contains(exported.Manifest, "s3cret") || strings.Contains(exported.Manifest, e.Root) || !strings.Contains(exported.Manifest, "API_TOKEN") {
		t.Fatalf("rotari_export_run is not a redacted view:\n%s", exported.Manifest)
	}
	full := e.MustRotari("export", shown.RunID).Stdout
	if !strings.Contains(full, "s3cret") {
		t.Fatalf("rotari export lost the environment value:\n%s", full)
	}
	importInput := map[string]any{"basedir_ref": exported.BaseDirRef, "project": "secret", "manifest": exported.Manifest, "overwrite": true}
	if message := session.call("rotari_preview_import", importInput, nil); !strings.Contains(message, "redacted placeholders") {
		t.Fatalf("import of the redacted view: %q", message)
	}
}

// TestMCPWaitReturnsOnTheFirstFinalFailure starts a run whose first job
// fails while the second still runs, and checks that rotari_wait_run with
// until_failure returns while the run goes on, as wait --until-failure does.
func TestMCPWaitReturnsOnTheFirstFinalFailure(t *testing.T) {
	covers(t, "MCP-3")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "p1", "--job-name", "bad", "--", "sh", "-c", "exit 3")
	e.MustRotari("add", "-p", "p1", "--job-name", "slow", "--", "sleep", "30")
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "p1"), "project": "p1"}
	var preview struct {
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	target["if_revision"] = preview.Revision
	var started struct {
		RunID string `json:"run_id"`
	}
	if message := session.call("rotari_start_run", target, &started); message != "" {
		t.Fatal(message)
	}
	t.Cleanup(func() {
		e.Rotari("cancel", "-p", "p1")
		e.Rotari("wait", "-p", "p1", "-r", started.RunID, "--timeout", "30s")
	})
	summary := waitWithMCP(t, session, started.RunID, true)
	if summary.Reason != "failure" || summary.State != "running" || summary.Summary.Counts.Failed != 1 {
		t.Fatalf("wait until failure = %+v, want the failure while the run goes on", summary)
	}
}

// TestMCPJobControlActsOnlyOnThePreviewedRunningRun previews job control on
// a running run, suspends, resumes, and cancels one job, cancels the rest of
// the run, and checks that a cancel naming the run fails once it has ended.
func TestMCPJobControlActsOnlyOnThePreviewedRunningRun(t *testing.T) {
	covers(t, "MCP-4")
	e := support.NewEnv(t)
	run := e.StartRun("live", 2, true)
	t.Cleanup(func() { e.Rotari("cancel", "-p", run.Project, "--wait") })
	session := startMCP(t, e)
	first, second := run.Jobs[0], run.Jobs[1]

	var preview struct {
		RunID  string   `json:"run_id"`
		JobIDs []string `json:"job_ids"`
	}
	if message := session.call("rotari_preview_job_control", map[string]any{"run_id": run.RunID, "operation": "cancel"}, &preview); message != "" {
		t.Fatal(message)
	}
	want := append([]string(nil), run.Jobs...)
	sort.Strings(want)
	if preview.RunID != run.RunID || strings.Join(preview.JobIDs, ",") != strings.Join(want, ",") {
		t.Fatalf("cancel preview = %+v, want %v", preview, want)
	}
	if message := session.call("rotari_preview_job_control", map[string]any{"run_id": run.RunID, "operation": "stop"}, nil); !strings.Contains(message, "cancel, suspend, or resume") {
		t.Fatalf("unknown operation: %q", message)
	}

	one := map[string]any{"run_id": run.RunID, "job_ids": []string{first}}
	for _, operation := range []string{"rotari_suspend", "rotari_resume", "rotari_cancel"} {
		var output struct {
			Message string `json:"message"`
		}
		if message := session.call(operation, one, &output); message != "" || !strings.Contains(output.Message, "Jobs: 1") {
			t.Fatalf("%s of %s: %q %+v", operation, first, message, output)
		}
	}
	support.WaitUntil(t, 30*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, first) == 0, "the cancelled job is still running"
	})
	if support.JobProcesses(t, e.Root, second) == 0 {
		t.Fatalf("job %s stopped too; only %s was cancelled", second, first)
	}

	if message := session.call("rotari_cancel", map[string]any{"run_id": run.RunID}, nil); message != "" {
		t.Fatal(message)
	}
	if summary := waitWithMCP(t, session, run.RunID, false); summary.State != "finished" {
		t.Fatalf("the cancelled run: %+v", summary)
	}
	if message := session.call("rotari_cancel", map[string]any{"run_id": run.RunID}, nil); !strings.Contains(message, "is not running") {
		t.Fatalf("cancel of an ended run: %q", message)
	}
}

// TestMCPResetOnlyClearsTheQueue interrupts a run, then previews and applies
// a reset through MCP: it clears the next queue but leaves the interrupted run
// and its history unchanged, and the removed recovery argument names unlock.
func TestMCPResetOnlyClearsTheQueue(t *testing.T) {
	covers(t, "MCP-5")
	e := support.NewEnv(t)
	run := e.StartRun("live", 1, false)
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, "") == 1, "the job did not start"
	})
	support.KillStrays(t, e.Root)
	support.WaitForInterrupted(t, e, "live")
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "live"), "project": "live"}

	var preview struct {
		Cleared  int    `json:"cleared"`
		Revision string `json:"revision"`
	}
	e.MustRotari("add", "-p", "live", "--", "true")
	if message := session.call("rotari_preview_reset", target, &preview); message != "" || preview.Cleared != 1 || preview.Revision == "" {
		t.Fatalf("reset preview: %q %+v", message, preview)
	}
	if state := e.RunLifecycle("live", run.RunID); state != "interrupted" {
		t.Fatalf("after the preview: state %q", state)
	}

	apply := map[string]any{"basedir_ref": target["basedir_ref"], "project": "live", "if_revision": "0000000000000000"}
	if message := session.call("rotari_reset", apply, nil); !strings.Contains(message, "project changed since the planned revision") {
		t.Fatalf("reset at a stale revision: %q", message)
	}
	if state := e.RunLifecycle("live", run.RunID); state != "interrupted" {
		t.Fatalf("after stale reset: state %q", state)
	}
	apply["if_revision"] = preview.Revision
	apply["recover_interrupted"] = true
	if message := session.call("rotari_reset", apply, nil); !strings.Contains(message, "unlock") {
		t.Fatalf("removed recovery argument: %q", message)
	}
	delete(apply, "recover_interrupted")
	if message := session.call("rotari_reset", apply, nil); message != "" {
		t.Fatal(message)
	}
	if state := e.RunLifecycle("live", run.RunID); state != "interrupted" {
		t.Fatalf("after the reset: state %q", state)
	}
	if r := e.Rotari("check", "live"); !strings.Contains(r.Stdout, "queued=0") {
		t.Fatalf("after the reset queue was not empty: %s", r)
	}
	if _, err := os.Stat(filepath.Join(e.Base, "projects", "live", "runs", run.RunID)); err != nil {
		t.Errorf("the reset removed run history: %v", err)
	}
}

// TestMCPUnlockRecoversAnInterruptedRun interrupts a run, then previews and
// applies an unlock through MCP: the preview names the run and changes
// nothing, an unlock at a stale revision is refused, and the unlock recovers
// the run and keeps the queue.
func TestMCPUnlockRecoversAnInterruptedRun(t *testing.T) {
	covers(t, "MCP-7", "SAFE-7")
	e := support.NewEnv(t)
	run := e.StartRun("live", 1, false)
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, "") == 1, "the job did not start"
	})
	support.KillStrays(t, e.Root)
	support.WaitForInterrupted(t, e, "live")
	e.MustRotari("add", "-p", "live", "--", "true")
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "live"), "project": "live"}

	var preview struct {
		InterruptedRunID string `json:"interrupted_run_id"`
		JobsMayBeRunning bool   `json:"jobs_may_be_running"`
		ExecutionChecked bool   `json:"execution_checked"`
		Revision         string `json:"revision"`
	}
	if message := session.call("rotari_preview_unlock", target, &preview); message != "" || preview.InterruptedRunID != run.RunID || preview.JobsMayBeRunning || !preview.ExecutionChecked || preview.Revision == "" {
		t.Fatalf("unlock preview: %q %+v", message, preview)
	}
	if state := e.RunLifecycle("live", run.RunID); state != "interrupted" {
		t.Fatalf("after the preview: state %q", state)
	}

	apply := map[string]any{"basedir_ref": target["basedir_ref"], "project": "live", "if_revision": "0000000000000000"}
	if message := session.call("rotari_unlock", apply, nil); !strings.Contains(message, "project changed since the planned revision") {
		t.Fatalf("unlock at a stale revision: %q", message)
	}
	if state := e.RunLifecycle("live", run.RunID); state != "interrupted" {
		t.Fatalf("after the refused unlock: state %q", state)
	}
	apply["if_revision"] = preview.Revision
	if message := session.call("rotari_unlock", apply, nil); message != "" {
		t.Fatal(message)
	}
	if r := e.Rotari("check", "live"); !strings.Contains(r.Stdout, "state=ready") || !strings.Contains(r.Stdout, "queued=1") {
		t.Fatalf("after the unlock: %s", r)
	}
}

func TestMCPRemovesStaleRunLock(t *testing.T) {
	covers(t, "SAFE-11")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "demo", "--", "true")
	projectDir := filepath.Join(e.Base, "projects", "demo")
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	runID := "20261015-120000-00000000"
	runDir := filepath.Join(projectDir, "runs", runID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(projectDir, "running.lock")
	for path, content := range map[string]string{
		filepath.Join(runDir, "context.json"):  `{"hostname":"` + host + `"}`,
		filepath.Join(runDir, "commands.json"): `{"commands":[{"id":"job-a","command":["true"]}]}`,
		filepath.Join(projectDir, "meta.json"): `{"phase":"running","last_run_id":"` + runID + `"}`,
		lockPath:                               `{"pid":999999999,"run_id":"` + runID + `","host":"` + host + `"}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	session := startMCP(t, e)
	baseDirRef(t, session, "demo")
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("rotari_list_projects left the stale lock: %v", err)
	}
	if state := e.CheckState("demo"); state != "interrupted" {
		t.Fatalf("after rotari_list_projects: state %q, want the run still interrupted", state)
	}
}

// TestMCPRunPreviewListsUncommittedCode previews, through
// rotari_preview_run, a run of a job whose script git does not track: the
// preview lists it as rotari run --dry-run --json does.
func TestMCPRunPreviewListsUncommittedCode(t *testing.T) {
	covers(t, "RUN-24")
	e := support.NewEnv(t)
	repo := filepath.Join(e.Root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "first"}} {
		command := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		command.Dir = repo
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "scripts", "new.sh"), []byte("exit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	job := support.AddedJobID(t, e.In(repo).MustRotari("add", "-p", "code", "--", "sh", "scripts/new.sh"))
	session := startMCP(t, e.In(repo))
	var preview struct {
		UncommittedFiles []struct {
			Path   string   `json:"path"`
			State  string   `json:"state"`
			JobIDs []string `json:"job_ids"`
		} `json:"uncommitted_files"`
	}
	if message := session.call("rotari_preview_run", map[string]any{"basedir_ref": baseDirRef(t, session, "code"), "project": "code"}, &preview); message != "" {
		t.Fatal(message)
	}
	files := preview.UncommittedFiles
	if len(files) != 1 || files[0].Path != filepath.Join(repo, "scripts", "new.sh") || files[0].State != "untracked" || strings.Join(files[0].JobIDs, ",") != job {
		t.Fatalf("rotari_preview_run uncommitted_files = %+v, want scripts/new.sh untracked for %s", files, job)
	}
}

// TestMCPSmokeRunTriesJobsThenStartsTheRealRun starts, through
// rotari_start_run with smoke and then_run, a smoke run with the [smoke]
// settings of the MCP server's working directory: it runs in PROJECT.smoke,
// rotari_wait_run reports each job's verdict and the real run it started,
// and that run executes the job's own definition in the project.
func TestMCPSmokeRunTriesJobsThenStartsTheRealRun(t *testing.T) {
	covers(t, "RUN-28", "RUN-29", "RUN-30", "MCP-12")
	e := support.NewEnv(t)
	e.UseShortMaster()
	const settings = `[environment]
mode = "NONE"
set = { STEPS = "10", DATA = "both" }
[smoke]
env = { STEPS = "2" }
`
	if err := os.WriteFile(filepath.Join(e.Root, ".rotari.toml"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(e.Root, "trace.txt")
	job := support.AddedJobID(t, e.MustRotari("add", "-p", "exp", "--env", "STEPS=1000", "--", "sh", "-c", `echo "$STEPS ${ROTARI_SMOKE:-real} $DATA" >> "$0"`, trace))
	startMCPListenerWithArgs(t, e.Without("ROTARI_MASTERDIR"), "agent", "--tools", "agent", "--masterdir", e.Master)
	session, _ := startMCPWithArgs(t, e, "--connect")
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "exp"), "project": "exp", "smoke": true, "then_run": true}

	var preview struct {
		Smoke struct {
			Project string   `json:"project"`
			Try     []string `json:"try"`
			ThenRun bool     `json:"then_run"`
		} `json:"smoke"`
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" || preview.Smoke.Project != "exp.smoke" || strings.Join(preview.Smoke.Try, ",") != job || !preview.Smoke.ThenRun {
		t.Fatalf("smoke preview: %q %+v", message, preview)
	}
	if message := session.call("rotari_preview_run", map[string]any{"basedir_ref": target["basedir_ref"], "project": "exp", "then_run": true}, nil); !strings.Contains(message, "then_run needs smoke") {
		t.Fatalf("then_run without smoke: %q", message)
	}

	target["if_revision"] = preview.Revision
	var started struct {
		Project string `json:"project"`
		RunID   string `json:"run_id"`
		SmokeOf string `json:"smoke_of"`
	}
	if message := session.call("rotari_start_run", target, &started); message != "" || started.Project != "exp.smoke" || started.SmokeOf != "exp" || started.RunID == "" {
		t.Fatalf("start a smoke run: %q %+v", message, started)
	}
	var trial struct {
		State string `json:"state"`
		Smoke struct {
			SourceProject string `json:"source_project"`
			Finished      bool   `json:"finished"`
			Passed        bool   `json:"passed"`
			ThenRunID     string `json:"then_run_id"`
			Jobs          []struct {
				ID        string   `json:"id"`
				Passed    bool     `json:"passed"`
				AttemptID string   `json:"attempt_id"`
				Logs      []string `json:"logs"`
			} `json:"jobs"`
		} `json:"smoke"`
	}
	if message := session.call("rotari_wait_run", map[string]any{"run_id": started.RunID, "timeout_seconds": 30}, &trial); message != "" || trial.State != "finished" {
		t.Fatalf("wait for the smoke run: %q %+v", message, trial)
	}
	if verdict := trial.Smoke; verdict.SourceProject != "exp" || !verdict.Finished || !verdict.Passed || len(verdict.Jobs) != 1 || verdict.Jobs[0].ID != job || !verdict.Jobs[0].Passed || verdict.ThenRunID == "" {
		t.Fatalf("the smoke run's verdict: %+v", verdict)
	}
	if summary := waitWithMCP(t, session, trial.Smoke.ThenRunID, false); summary.State != "finished" {
		t.Fatalf("the real run: %+v", summary)
	}
	if got, err := os.ReadFile(trace); err != nil || string(got) != "2 1 both\n1000 real both\n" {
		t.Fatalf("trace = %q, %v: want the trial's [smoke] env, then the job's own", got, err)
	}
	if last := e.LastRunID("exp"); last != trial.Smoke.ThenRunID {
		t.Fatalf("the project's last run is %s, want the real run %s", last, trial.Smoke.ThenRunID)
	}
	for _, tool := range []string{"rotari_wait_run", "rotari_run_summary"} {
		trial.Smoke.Jobs = nil
		if message := session.call(tool, map[string]any{"run_id": started.RunID}, &trial); message != "" {
			t.Fatalf("%s: %s", tool, message)
		}
		if len(trial.Smoke.Jobs) != 1 {
			t.Fatalf("%s: smoke jobs = %+v", tool, trial.Smoke.Jobs)
		}
		verdict := trial.Smoke.Jobs[0]
		want := filepath.Join("BASEDIR", "projects", "exp.smoke", "runs", started.RunID, job, "attempts", verdict.AttemptID, "output")
		if verdict.AttemptID == "" || len(verdict.Logs) != 1 || verdict.Logs[0] != want {
			t.Errorf("%s: smoke job logs = %q, want %q", tool, verdict.Logs, want)
		}
	}
}

// TestMCPStartRunTakesTheCheckedQueueRevision starts runs at the queue
// revision rotari_check_project reports, which its description says a start
// takes, and repeats a smoke start after the real run it started used up
// the queue, which returns the smoke run.
func TestMCPStartRunTakesTheCheckedQueueRevision(t *testing.T) {
	covers(t, "RUN-49", "MCP-1")
	e := support.NewEnv(t)
	const project = "checked-mcp"
	e.MustRotari("add", "-p", project, "--", "true")
	session := startMCP(t, e)
	target := func(more map[string]any) map[string]any {
		arguments := map[string]any{"basedir_ref": baseDirRef(t, session, project), "project": project}
		for key, value := range more {
			arguments[key] = value
		}
		return arguments
	}
	start := func(more map[string]any) string {
		t.Helper()
		var checked struct {
			QueueRevision string `json:"queue_revision"`
		}
		if _, given := more["if_revision"]; !given {
			if message := session.call("rotari_check_project", target(nil), &checked); message != "" || checked.QueueRevision == "" {
				t.Fatalf("check: %q %+v", message, checked)
			}
			more["if_revision"] = checked.QueueRevision
		}
		var started struct {
			RunID string `json:"run_id"`
		}
		if message := session.call("rotari_start_run", target(more), &started); message != "" || started.RunID == "" {
			t.Fatalf("start %v: %q", more, message)
		}
		waitWithMCP(t, session, started.RunID, false)
		return started.RunID
	}
	smoke := map[string]any{"smoke": true, "then_run": true}
	trial := start(smoke)
	support.WaitUntil(t, 60*time.Second, func() (bool, string) {
		found, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", "*", "summary.json"))
		return len(found) == 1, fmt.Sprintf("the real run has not ended: %v %v", found, err)
	})
	if again := start(smoke); again != trial {
		t.Fatalf("repeating the smoke start returned %s, want %s", again, trial)
	}
	first := start(map[string]any{"run_id": "latest"})
	if second := start(map[string]any{"run_id": "latest"}); second == first {
		t.Fatalf("a start at a freshly checked revision returned run %s again", first)
	}
}
