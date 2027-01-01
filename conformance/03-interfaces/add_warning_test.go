package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/model"
)

func TestAddWarnsOnDuplicateFingerprints(t *testing.T) {
	covers(t, "CLI-18")
	for _, test := range []struct {
		name      string
		first     []string
		second    []string
		warnings  int
		unchanged bool
		quiet     bool
	}{
		{name: "plain", warnings: 1},
		{name: "quiet", second: []string{"--quiet"}, warnings: 1, quiet: true},
		{name: "preview", second: []string{"--dry-run"}, warnings: 1, unchanged: true},
		{name: "execution-settings-excluded", first: []string{"--executor", "local", "--timeout", "1s", "--retry", "0"}, second: []string{"--timeout", "2s", "--retry", "1"}, warnings: 1},
		{name: "different-environment", first: []string{"--env", "VALUE=one"}, second: []string{"--env", "VALUE=two"}},
		{name: "normalized-environment", first: []string{"--env", "A=1", "--env", "B=2"}, second: []string{"--env", "B=2", "--env", "A=1"}, warnings: 1},
		{name: "different-directory", first: []string{"--working-directory", "one"}, second: []string{"--working-directory", "two"}},
		{name: "normalized-directory", first: []string{"--working-directory", "one/../two"}, second: []string{"--working-directory", "two"}, warnings: 1},
		{name: "overlapping-array", first: []string{"--array", "1,3,5"}, second: []string{"--array", "3,5,7"}, warnings: 2},
		{name: "disjoint-array", first: []string{"--array", "1,3"}, second: []string{"--array", "2,4"}},
		{name: "plain-versus-array", second: []string{"--array", "1-2"}},
		{name: "overlapping-matrix", first: []string{"--matrix", "VALUE=one,two"}, second: []string{"--matrix", "VALUE=two,three"}, warnings: 1},
		{name: "matrix-array", first: []string{"--matrix", "VALUE=one,two", "--array", "1,3"}, second: []string{"--matrix", "VALUE=two,three", "--array", "3,5"}, warnings: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			add := func(name string, options []string) support.Result {
				args := append([]string{"add", "-p", "duplicates", "--job-name", name}, options...)
				return e.MustRotari(append(args, "--", "true")...)
			}
			first := add("first", test.first)
			if first.Stderr != "" {
				t.Fatalf("first add warned: %s", first)
			}
			queuePath := filepath.Join(e.Base, "projects", "duplicates", "queue.json")
			before, err := os.ReadFile(queuePath)
			if err != nil {
				t.Fatal(err)
			}
			second := add("second", test.second)
			assertFingerprintWarnings(t, second, test.warnings)
			if test.name == "plain" {
				for _, id := range []string{support.AddedJobID(t, first), support.AddedJobID(t, second)} {
					if !strings.Contains(second.Stderr, "job_id="+id) {
						t.Fatalf("warning omitted job %s: %s", id, second)
					}
				}
			}
			if test.quiet && second.Stdout != "" {
				t.Fatalf("quiet add wrote stdout: %s", second)
			}
			want := 2
			if strings.Contains(test.name, "matrix") {
				want = 4
			}
			assertFingerprintQueue(t, queuePath, before, test.unchanged, want)
			// Existing duplicates must not produce warnings on an unrelated add.
			unrelated := e.MustRotari("add", "-p", "duplicates", "--", "echo", "unrelated")
			if unrelated.Stderr != "" {
				t.Fatalf("unrelated add warned: %s", unrelated)
			}
		})
	}
}

// A refused add changes nothing, so it does not warn about the job it did not add.
func TestRefusedAddDoesNotWarnOnDuplicateFingerprints(t *testing.T) {
	covers(t, "CLI-18")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "duplicates", "--job-name", "first", "--", "true")
	queuePath := filepath.Join(e.Base, "projects", "duplicates", "queue.json")
	before, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatal(err)
	}
	refused := e.Rotari("add", "-p", "duplicates", "--if-revision", "stale", "--job-name", "second", "--", "true")
	if refused.Code == 0 || strings.Contains(refused.Stderr, "Did you accidentally add it twice?") {
		t.Fatalf("add at a stale revision: %s", refused)
	}
	after, err := os.ReadFile(queuePath)
	if err != nil || string(after) != string(before) {
		t.Fatalf("refused add changed the queue: %v", err)
	}
}

func assertFingerprintWarnings(t *testing.T, result support.Result, want int) {
	t.Helper()
	if got := strings.Count(result.Stderr, "warning: the same command is queued more than once. Did you accidentally add it twice?"); got != want {
		t.Fatalf("got %d warnings, want %d: %s", got, want, result)
	}
	if want == 0 {
		if result.Stderr != "" {
			t.Fatalf("unexpected stderr: %s", result)
		}
		return
	}
	for _, label := range []string{"job_id=", "first", "second"} {
		if !strings.Contains(result.Stderr, label) {
			t.Fatalf("warning omitted %q: %s", label, result)
		}
	}
}

func assertFingerprintQueue(t *testing.T, path string, before []byte, unchanged bool, want int) {
	t.Helper()
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged {
		if string(after) != string(before) {
			t.Fatal("dry run changed the queue")
		}
		return
	}
	var queue struct {
		Commands []json.RawMessage `json:"commands"`
	}
	if err := json.Unmarshal(after, &queue); err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != want {
		t.Fatalf("queue has %d commands, want %d", len(queue.Commands), want)
	}
}

// TestAddWarnsAboutUnexpandedVariables adds a matrix whose arguments name
// its variables without a shell, a matrix that runs them through sh -c, and
// changes a job to a command with a variable. The jobs are added either way;
// only the commands without a shell are warned about, once.
func TestAddWarnsAboutUnexpandedVariables(t *testing.T) {
	covers(t, "CLI-25")
	e := support.NewEnv(t)
	bare := e.MustRotari("add", "-p", "vars", "--job-name", "bare", "--matrix", "LR=0.1,0.01", "--", "python3", "train.py", "--lr", "$LR", "--seed", "${SEED}")
	if strings.Count(bare.Stderr, "warning: rotari starts commands without a shell") != 1 || !strings.Contains(bare.Stderr, `"$LR", "${SEED}" reach the command as written`) {
		t.Fatalf("add with unexpanded variables did not warn once about both:\n%s", bare.Stderr)
	}
	shell := e.MustRotari("add", "-p", "vars", "--job-name", "shell", "--matrix", "LR=0.1,0.01", "--", "sh", "-c", `python3 train.py --lr "$LR"`)
	if shell.Stderr != "" {
		t.Fatalf("add through sh -c warned:\n%s", shell.Stderr)
	}
	changed := e.MustRotari("change", "-p", "vars", "--job-name", "shell-LR0.1", "--", "python3", "eval.py", "--lr=$LR")
	if !strings.Contains(changed.Stderr, `"--lr=$LR" reach the command as written`) {
		t.Fatalf("change to a command with a variable did not warn:\n%s", changed.Stderr)
	}
	var queue struct {
		Commands []struct{} `json:"commands"`
	}
	data, err := os.ReadFile(filepath.Join(e.Base, "projects", "vars", "queue.json"))
	if err != nil || json.Unmarshal(data, &queue) != nil || len(queue.Commands) != 4 {
		t.Fatalf("queue after the warned adds = %s, %v; want all 4 jobs", data, err)
	}
}

func TestAddWarnsAboutAForgottenEnvironmentVariable(t *testing.T) {
	covers(t, "CLI-35")
	const forgot = `warning: job "e175" does not set STEPS, which the earlier job "e174"`
	for _, test := range []struct {
		name       string
		project    string   // project of the second job; the first is in "first"
		first      []string // options of the first job
		second     []string // options of the second job
		command    []string // command of the second job
		want       []string // stderr fragments; none means no warning
		unchanged  bool
		noneAdded  bool
		quietCheck bool
	}{
		{name: "same project", project: "first", want: []string{forgot, "of the same script train.py set with --env", "--env STEPS=VALUE"}},
		{name: "another project", project: "second", want: []string{forgot, `in project "first"`}},
		{name: "values may differ", project: "first", second: []string{"--env", "STEPS=30000"}},
		{name: "another script", project: "first", command: []string{"python", "eval.py"}},
		{name: "same script through uv", project: "first", command: []string{"uv", "run", "python", "./train.py"}, want: []string{forgot}},
		{name: "only the new job sets", project: "first", second: []string{"--env", "MODE=zoo6"}, want: []string{forgot, "Only the new job sets MODE"}},
		{name: "rotari variables are not compared", project: "first", first: []string{"--env", "ROTARI_X=1"}},
		{name: "quiet", project: "first", second: []string{"--quiet"}, want: []string{forgot}, quietCheck: true},
		{name: "preview", project: "first", second: []string{"--dry-run"}, want: []string{forgot}, unchanged: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			first := test.first
			if first == nil {
				first = []string{"--env", "STEPS=150000"}
			}
			if result := e.MustRotari(append(append([]string{"add", "-p", "first", "--job-name", "e174"}, first...), "--", "python", "train.py")...); result.Stderr != "" {
				t.Fatalf("first add warned: %s", result)
			}
			command := test.command
			if command == nil {
				command = []string{"python", "train.py"}
			}
			queuePath := filepath.Join(e.Base, "projects", test.project, "queue.json")
			before, _ := os.ReadFile(queuePath)
			args := append(append([]string{"add", "-p", test.project, "--job-name", "e175"}, test.second...), "--")
			result := e.MustRotari(append(args, command...)...)
			if len(test.want) == 0 && result.Stderr != "" {
				t.Fatalf("add warned: %s", result)
			}
			for _, want := range test.want {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q: %s", want, result)
				}
			}
			if test.quietCheck && result.Stdout != "" {
				t.Errorf("quiet add wrote stdout: %s", result)
			}
			after, _ := os.ReadFile(queuePath)
			if changed := string(after) != string(before); changed == test.unchanged {
				t.Errorf("queue changed = %v, want %v", changed, !test.unchanged)
			}
		})
	}
}

func TestChangeWarnsWhenEnvDropsAVariable(t *testing.T) {
	covers(t, "CLI-35")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "p", "--job-name", "e174", "--env", "STEPS=150000", "--env", "MODE=a", "--", "python", "train.py")
	result := e.MustRotari("change", "-p", "p", "--job-name", "e174", "--env", "MODE=b")
	if want := `warning: job "e174" no longer sets STEPS: --env replaces a job's whole environment`; !strings.Contains(result.Stderr, want) {
		t.Fatalf("stderr lacks %q: %s", want, result)
	}
	kept := e.MustRotari("change", "-p", "p", "--job-name", "e174", "--env", "MODE=c")
	if kept.Stderr != "" {
		t.Fatalf("change that keeps every variable warned: %s", kept)
	}
}

func TestChangeSetEnvMergesOnlySelectedKeys(t *testing.T) {
	covers(t, "CLI-35", "CLI-37")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "set-env", "--job-name", "train-a", "--stage", "fit",
		"--env", "EXP_ID=E1", "--env", "SEED=7", "--env", "KEEP=x", "--env", "KEEP=y",
		"--env", "DUP=one", "--env", "DUP=old", "--",
		"sh", "-c", `test "$EXP_ID" = E1 && test "$SEED" = 42 && test "$MODE" = eval && test -z "$K" && test "$DUP" = "a=b" && test "$KEEP" = y`)
	e.MustRotari("add", "-p", "set-env", "--job-name", "train-b", "--stage", "fit",
		"--env", "EXP_ID=E2", "--env", "SEED=8", "--",
		"sh", "-c", `test "$EXP_ID" = E2 && test "$SEED" = 8 && test "$MODE" = eval`)
	e.MustRotari("add", "-p", "set-env", "--job-name", "array", "--array", "1-2", "--env", "EXP_ID=array", "--",
		"sh", "-c", `test "$EXP_ID" = array && test "$K" = array`)
	e.MustRotari("add", "-p", "set-env", "--job-name", "grid", "--matrix", "AXIS=cpu,gpu", "--env", "EXP_ID=grid", "--",
		"sh", "-c", `test "$EXP_ID" = grid && test "$SEED" = 12 && { test "$AXIS" = cpu || test "$AXIS" = gpu; }`)

	queuePath := filepath.Join(e.Base, "projects", "set-env", "queue.json")
	before, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatal(err)
	}
	var beforeQueue model.Queue
	if err := json.Unmarshal(before, &beforeQueue); err != nil {
		t.Fatal(err)
	}
	var beforeTrainA model.QueuedCommand
	foundTrainA := false
	for _, command := range beforeQueue.Commands {
		if command.Name == "train-a" {
			beforeTrainA = command
			foundTrainA = true
			break
		}
	}
	if !foundTrainA {
		t.Fatal("initial queue has no train-a job")
	}
	beforeFingerprint, err := model.Fingerprint(beforeTrainA, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.MustRotari("change", "-p", "set-env", "--job-name", "train-a", "--set-env", "DUP=old")
	afterNoop, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatal(err)
	}
	var afterNoopQueue model.Queue
	if err := json.Unmarshal(afterNoop, &afterNoopQueue); err != nil {
		t.Fatal(err)
	}
	foundTrainA = false
	for _, command := range afterNoopQueue.Commands {
		if command.Name != "train-a" {
			continue
		}
		foundTrainA = true
		afterFingerprint, err := model.Fingerprint(command, nil)
		if err != nil {
			t.Fatal(err)
		}
		if afterFingerprint != beforeFingerprint {
			t.Fatalf("same effective DUP value changed fingerprint: %q != %q", afterFingerprint, beforeFingerprint)
		}
	}
	if !foundTrainA {
		t.Fatal("queue after no-op environment edit has no train-a job")
	}
	before = afterNoop
	preview := e.MustRotari("change", "-p", "set-env", "--stage", "fit", "--set-env", "MODE=eval", "--dry-run")
	if preview.Stderr != "" {
		t.Fatalf("merge preview warned about dropped variables: %s", preview.Stderr)
	}
	if after, err := os.ReadFile(queuePath); err != nil || string(after) != string(before) {
		t.Fatalf("merge preview changed queue: %v", err)
	}
	e.MustRotari("change", "-p", "set-env", "--stage", "fit", "--set-env", "MODE=eval")
	e.MustRotari("change", "-p", "set-env", "--job-name", "train-a",
		"--set-env", "SEED=42", "--set-env", "K=", "--set-env", "DUP=one", "--set-env", "DUP=a=b")
	e.MustRotari("change", "-p", "set-env", "--job-name", "array", "--set-env", "K=array")
	e.MustRotari("change", "-p", "set-env", "--matrix", "grid", "--set-env", "SEED=12")

	var queue model.Queue
	data, err := os.ReadFile(queuePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &queue); err != nil {
		t.Fatal(err)
	}
	commands := make(map[string]model.QueuedCommand)
	for _, command := range queue.Commands {
		commands[command.Name] = command
	}
	env := func(command model.QueuedCommand) map[string][]string {
		values := make(map[string][]string)
		for _, assignment := range command.Environment {
			key, value, _ := strings.Cut(assignment, "=")
			values[key] = append(values[key], value)
		}
		return values
	}
	if got := env(commands["train-a"]); strings.Join(got["EXP_ID"], ",") != "E1" ||
		strings.Join(got["SEED"], ",") != "42" || strings.Join(got["MODE"], ",") != "eval" ||
		strings.Join(got["K"], ",") != "" || strings.Join(got["DUP"], ",") != "a=b" ||
		strings.Join(got["KEEP"], ",") != "x,y" {
		t.Fatalf("train-a environment = %v", got)
	}
	if got := env(commands["train-b"]); strings.Join(got["EXP_ID"], ",") != "E2" ||
		strings.Join(got["SEED"], ",") != "8" || strings.Join(got["MODE"], ",") != "eval" {
		t.Fatalf("train-b environment = %v", got)
	}
	if commands["array"].Array == nil || commands["array"].Array.First != 1 || commands["array"].Array.Last != 2 ||
		!strings.Contains(strings.Join(commands["array"].Environment, "\n"), "K=array") {
		t.Fatalf("array environment or shape changed: %+v", commands["array"])
	}
	var matrixCommands []model.QueuedCommand
	axes := make(map[string]bool)
	for _, command := range queue.Commands {
		if command.Matrix == nil || command.Matrix.BaseName != "grid" {
			continue
		}
		matrixCommands = append(matrixCommands, command)
		axes[command.Matrix.Values[0].Value] = true
		if !strings.Contains(strings.Join(command.Environment, "\n"), "SEED=12") {
			t.Errorf("matrix member lost the set variable: %+v", command.Environment)
		}
	}
	if jobs := model.QueueToJobs(matrixCommands); len(jobs) != 2 || len(axes) != 2 || !axes["cpu"] || !axes["gpu"] {
		t.Fatalf("matrix dimensions were not preserved: %+v", matrixCommands)
	}
	for _, args := range [][]string{
		{"change", "-p", "set-env", "--job-name", "train-a", "--set-env", "X=1", "--env", "Y=2"},
		{"change", "-p", "set-env", "--job-name", "train-a", "--set-env", "X=1", "--clear-env"},
		{"change", "-p", "set-env", "--job-name", "train-a", "--set-env", "BAD-KEY=1"},
		{"change", "-p", "set-env", "--matrix", "grid", "--set-env", "AXIS=manual"},
	} {
		if out := e.Rotari(args...); out.Code == 0 {
			t.Errorf("%v unexpectedly succeeded: %s", args, out)
		}
		after, err := os.ReadFile(queuePath)
		if err != nil || string(after) != string(data) {
			t.Fatalf("%v changed the queue: %v", args, err)
		}
	}
	run := e.RotariRun("run", "-p", "set-env")
	if run.Code != 0 {
		t.Fatalf("updated jobs did not receive merged environments: %s", run)
	}
}
