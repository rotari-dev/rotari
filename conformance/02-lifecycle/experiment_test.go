package lifecycle

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestExperimentRecovery(t *testing.T) {
	covers(t, "RUN-50", "RUN-51")
	e := support.NewEnv(t)
	const project = "cap-e671"
	outputDir, err := filepath.EvalSymlinks(e.Root)
	if err != nil {
		t.Fatal(err)
	}
	gate, submitted := filepath.Join(e.Root, "slurm-release"), filepath.Join(e.Root, "submissions")
	useFakeSlurm(t, e, gate, submitted)
	writeFile(t, gate, "")
	evidence := func(name string) map[string]string {
		path := filepath.Join(e.Root, name)
		writeFile(t, path, name)
		return map[string]string{"path": path, "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(name)))}
	}
	input, checkpoint, evaluation := evidence("input-v1"), evidence("ckpt_120000"), evidence("eval-v2")
	trace := filepath.Join(e.Root, "evaluated")
	enable := filepath.Join(e.Root, "enabled")
	var targets []map[string]any
	var summaries, contents []string
	for i := range 13 {
		name := fmt.Sprintf("eval-%02d", i)
		summary := filepath.Join(outputDir, name+".json")
		content := fmt.Sprintf(`{"target":%q,"input_sha256":%q,"checkpoint_sha256":%q,"evaluation_sha256":%q,"complete":true,"score":0}`,
			name, input["sha256"], checkpoint["sha256"], evaluation["sha256"])
		args := []string{"add", "-p", project, "--job-name", name, "--stage", "evaluate", "--require-written", summary}
		if i == 9 || i == 10 {
			args = append(args, "-e", "slurm", "--executor-option=--mem=64G")
		}
		job := support.AddedJobID(t, e.MustRotari(append(args, "--", "sh", "-c",
			`test -f "$1" || exit 137; echo "$2" >> "$3"; echo "$4" > "$5"`,
			"evaluation", enable, name, trace, content, summary)...))
		targets = append(targets, map[string]any{"target": name, "job_id": job, "input": input,
			"checkpoint": checkpoint, "evaluation": evaluation, "summary": summary})
		summaries, contents = append(summaries, summary), append(contents, content)
	}
	if source := e.RotariRun("run", "-p", project, "--quiet"); source.Code != 1 {
		t.Fatalf("expected failed source: %s", source)
	}
	source := e.LastRunID(project)
	for i := range 9 {
		writeFile(t, summaries[i], contents[i])
	}
	writeFile(t, summaries[12], strings.Replace(contents[12], checkpoint["sha256"], "unknown", 1))
	writeFile(t, enable, "")
	e.MustRotari("add", "-p", project, "--", "false")
	queue := filepath.Join(e.Base, "projects", project, "queue.json")
	before, err := os.ReadFile(queue)
	if err != nil {
		t.Fatal(err)
	}
	submissions := func() int {
		entries, err := os.ReadDir(submitted)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	baseCount := submissions()
	if err := os.Remove(gate); err != nil {
		t.Fatal(err)
	}
	var active string
	t.Cleanup(func() {
		writeFile(t, gate, "")
		if active != "" {
			e.Rotari("wait", "-r", active, "--timeout", "20s", "--quiet")
		}
	})
	goal, approval := filepath.Join(e.Root, "goal.json"), filepath.Join(e.Root, "plan.json")
	writeGoal := func(rows []map[string]any) {
		data, err := json.Marshal(map[string]any{"source_run_id": source, "targets": rows})
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, goal, string(data))
	}
	type plan struct {
		SchemaVersion       int `json:"schema_version"`
		Revision, Validator string
		Satisfied           bool
		RunID               string `json:"run_id"`
		Rows                []struct {
			Target, Decision, Reason, Memory string
			RunID                            string `json:"run_id"`
		}
	}
	preview := func() (plan, string) {
		t.Helper()
		out := e.MustRotari("experiment", "-p", project, "--dry-run", "--json", goal)
		var p plan
		if err := json.Unmarshal([]byte(out.Stdout), &p); err != nil || p.SchemaVersion != 1 || p.Revision == "" || p.Validator != "evaluation-v1" {
			t.Fatalf("invalid preview: %v %s", err, out)
		}
		return p, out.Stdout
	}
	applyArgs := func(p plan, text string) []string {
		writeFile(t, approval, text)
		return []string{"experiment", "-p", project, "--approve", approval, "--if-revision", p.Revision, "--json", goal}
	}
	start := func(args []string) string {
		t.Helper()
		result := e.MustRotari(args...)
		var started plan
		if err := json.Unmarshal([]byte(result.Stdout), &started); err != nil || started.SchemaVersion != 1 || started.RunID == "" || started.Revision == "" {
			t.Fatalf("invalid start: %v %s", err, result)
		}
		return started.RunID
	}
	writeGoal(targets)
	if result := e.Rotari("experiment", "-p", project, goal); result.Code == 0 || !strings.Contains(result.Stderr, "--approve") {
		t.Fatalf("unguarded experiment accepted: %s", result)
	}
	state := support.SavePairTree(t, filepath.Join(e.Base, "projects", project)).Raw()
	early, earlyText := preview()
	if !maps.Equal(state, support.SavePairTree(t, filepath.Join(e.Base, "projects", project)).Raw()) || submissions() != baseCount {
		t.Fatal("preview changed project state or submitted work")
	}
	writeGoal(targets[9:11])
	initial, initialText := preview()
	if len(initial.Rows) != 2 || initial.Rows[0].Memory != "64G" || initial.Rows[1].Memory != "64G" {
		t.Fatalf("Slurm resource requests missing: %s", initialText)
	}
	active = start(applyArgs(initial, initialText))
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		return submissions() == baseCount+2, "two Slurm evaluations did not start"
	})
	already, text := preview()
	if out := e.MustRotari("experiment", "-p", project, "--dry-run", goal); !strings.Contains(out.Stdout, "rotari wait -r "+active) {
		t.Fatalf("text preview did not identify the existing run: %s", out)
	}
	if out := e.MustRotari(applyArgs(already, text)...); already.RunID != active || !strings.Contains(out.Stdout, active) || runCount(t, e, project) != 2 {
		t.Fatalf("fresh client did not recover the open run: %s", out)
	}
	targets[9]["target"] = "other-work"
	writeGoal(targets[9:11])
	if conflict, _ := preview(); conflict.Rows[0].Decision != "hold" || conflict.Rows[0].RunID != active {
		t.Fatalf("conflicting writer not held: %+v", conflict)
	}
	targets[9]["target"] = "eval-09"
	writeGoal(targets)
	if refused := e.Rotari(applyArgs(early, earlyText)...); refused.Code == 0 || !strings.Contains(refused.Stderr, "eval-09") {
		t.Fatalf("previous approval did not notice another client's reservation: %s", refused)
	}
	p, text := preview()
	if _, second := preview(); second != text || len(p.Rows) != 13 {
		t.Fatalf("two plans differ or omit targets: %s\n%s", text, second)
	}
	if p.Satisfied || runCount(t, e, project) != 2 || fileExists(trace) || submissions() != baseCount+2 {
		t.Fatal("preview changed project state or submitted work")
	}
	for i, row := range p.Rows {
		want := []string{"reuse", "reuse", "reuse", "reuse", "reuse", "reuse", "reuse", "reuse", "reuse", "monitor", "monitor", "evaluate", "hold"}[i]
		if row.Decision != want || row.Target != targets[i]["target"] || row.Reason == "" || want == "monitor" && row.RunID != active {
			t.Fatalf("row %d: %+v, want %s", i, row, want)
		}
	}
	args := applyArgs(p, text)
	config := filepath.Join(e.Base, "projects", project, "config.toml")
	writeConfigFile(t, config, "[concurrency.project]\ntotal = 1\n")
	if refused := e.Rotari(args...); refused.Code == 0 || !strings.Contains(refused.Stderr, "changed since approval") {
		t.Fatalf("changed shared limit: %s", refused)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	writeFile(t, checkpoint["path"], "wrong checkpoint")
	if refused := e.Rotari(args...); refused.Code == 0 || !strings.Contains(refused.Stderr, "checkpoint digest mismatch") {
		t.Fatalf("changed checkpoint: %s", refused)
	}
	writeFile(t, checkpoint["path"], "ckpt_120000")
	writeFile(t, summaries[0], strings.Replace(contents[0], `"score":0`, `"score":1`, 1))
	if refused := e.Rotari(args...); refused.Code == 0 || !strings.Contains(refused.Stderr, "eval-00") || fileExists(trace) {
		t.Fatalf("changed evidence with same decision: %s", refused)
	}
	writeFile(t, summaries[0], contents[0])
	writeFile(t, approval, strings.Replace(text, `"evaluate"`, `"reuse"`, 1))
	if refused := e.Rotari(args...); refused.Code == 0 || !strings.Contains(refused.Stderr, "eval-11") {
		t.Fatalf("edited approval: %s", refused)
	}
	writeFile(t, approval, text)
	id := start(args)
	e.MustRotari("wait", "-r", id, "--quiet")
	if replay := start(args); replay != id {
		t.Fatalf("replay started %s, want %s", replay, id)
	}
	if data, err := os.ReadFile(trace); err != nil || string(data) != "eval-11\n" || submissions() != baseCount+2 {
		t.Fatalf("extra or missing evaluations: %q %v; submissions=%d", data, err, submissions()-baseCount)
	}
	if after, err := os.ReadFile(queue); err != nil || string(after) != string(before) {
		t.Fatalf("experiment changed the next queue: %v", err)
	}
	writeGoal(targets[11:12])
	done, text := preview()
	if !done.Satisfied || done.Rows[0].Decision != "reuse" {
		t.Fatalf("evaluation not reusable: %s", text)
	}
	e.MustRotari(applyArgs(done, text)...)
	if runCount(t, e, project) != 3 {
		t.Fatal("a satisfied goal created another run")
	}
	support.KillSupervisors(t, e.Root)
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		return e.RunLifecycle(project, active) == "interrupted", "waiting for the interrupted Slurm run"
	})
	writeGoal(targets[9:11])
	held, text := preview()
	if held.Satisfied || held.RunID != "" || len(held.Rows) != 2 || held.Rows[0].Decision != "hold" || held.Rows[1].Decision != "hold" {
		t.Fatalf("interrupted reservations released too early: %s", text)
	}
	e.MustRotari(applyArgs(held, text)...)
	// Recovery probes require the exact native ID. Wait for ordinary
	// polling by the replacement coordinator before requesting cancellation.
	bin := filepath.Join(e.Root, "scheduler-bin")
	polled := filepath.Join(e.Root, "reattached")
	writeFile(t, filepath.Join(bin, "squeue"), fmt.Sprintf(`#!/bin/sh
if [ ! -f %q ]; then
    case "$4" in
        '--format=%%i|%%T') echo "$3|RUNNING" ;;
        *) echo "$@" >> %q; echo 'RUNNING|None' ;;
    esac
fi
`, gate, polled))
	writeFile(t, filepath.Join(bin, "scancel"), fmt.Sprintf("#!/bin/sh\n: > %q\n", gate))
	writeFile(t, filepath.Join(bin, "sacct"), "#!/bin/sh\necho 'CANCELLED|0:15'\n")
	e.MustRotari("continue", "-r", active, "--async")
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		return fileExists(polled), "replacement coordinator did not resume polling Slurm"
	})
	e.MustRotari("cancel", active, "--yes", "--wait")
	if e.RunLifecycle(project, active) != "cancelled" || submissions() != baseCount+2 {
		t.Fatal("takeover and cancellation did not keep the original two submissions")
	}
	if fresh, _ := preview(); fresh.Rows[0].Decision != "evaluate" || fresh.Rows[1].Decision != "evaluate" {
		t.Fatalf("cancelled work remained reserved: %+v", fresh)
	}
	// An ordinary run has no evaluation identity, even if its outputs match.
	writerGate := filepath.Join(e.Root, "writer-release")
	t.Cleanup(func() { writeFile(t, writerGate, "") })
	e.MustRotari("add", "-p", project, "--job-name", "writer", "--expect-written", filepath.Join(outputDir, "eval-0*.json"),
		"--", "sh", "-c", `while ! test -f "$1"; do sleep 0.1; done`, "writer", writerGate)
	e.MustRotari("run", "-p", project, "--async", "--job-name", "writer")
	writer := e.LastRunID(project)
	blocked, text := preview()
	if blocked.Rows[0].Decision != "hold" || blocked.Rows[0].RunID != writer || blocked.Rows[1].Decision != "evaluate" {
		t.Fatalf("ordinary writer did not block only its declared outputs: %s", text)
	}
	writeFile(t, writerGate, "")
	e.MustRotari("wait", "-r", writer, "--quiet")
}
