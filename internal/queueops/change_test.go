package queueops

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestChangeRestoresAndEditsPreviousRun(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.RunsDir, "run-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	snapshot := model.Queue{Commands: []model.QueuedCommand{
		{ID: "prepare-id", Command: []string{"echo", "prepare"}, Name: "prepare"},
		{ID: "train-id", Command: []string{"echo", "train"}, Name: "train", DependsOn: []string{"prepare"}},
	}}
	if err := state.WriteJSON(filepath.Join(paths.RunsDir, "run-1", "commands.json"), snapshot); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "finished", LastRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}

	message, err := testEditor().Change(baseDir, "default", "run-1", model.CommandSelector{IDs: []string{"train-id"}}, Mutation{Executor: "slurm", ExecutorOptions: []string{"-p gpu"}, DependsOn: []string{"prepare"}, Command: []string{"./train-v2"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "job=train-id") {
		t.Fatalf("change message = %q, want train-id", message)
	}
	changed, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Commands[1].ID != "train-id" || changed.Commands[1].Executor != "slurm" ||
		changed.Commands[1].Command[0] != "./train-v2" || len(changed.Commands[1].ExecutorOptions) != 1 {
		t.Fatalf("changed queue = %#v", changed)
	}
	original, err := state.LoadQueue(filepath.Join(paths.RunsDir, "run-1", "commands.json"))
	if err != nil {
		t.Fatal(err)
	}
	if original.Commands[1].Command[0] != "echo" || original.Commands[1].Executor != "" {
		t.Fatalf("snapshot was modified: %#v", original.Commands[1])
	}
}

func TestRemoveRemovesJobsAndRejectsDependencies(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	queue := model.Queue{Commands: []model.QueuedCommand{
		{ID: "prepare-id", Command: []string{"echo", "prepare"}, Name: "prepare"},
		{ID: "train-id", Command: []string{"echo", "train"}, Name: "train", DependsOn: []string{"prepare"}},
		{ID: "other-id", Command: []string{"echo", "other"}, Name: "other"},
	}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, state.DefaultMeta()); err != nil {
		t.Fatal(err)
	}

	if _, err := testEditor().Remove(baseDir, "default", "", model.CommandSelector{IDs: []string{"other-id"}}); err != nil {
		t.Fatal(err)
	}
	remaining, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining.Commands) != 2 || remaining.Commands[0].ID != "prepare-id" || remaining.Commands[1].ID != "train-id" {
		t.Fatalf("remaining queue = %#v", remaining.Commands)
	}

	if _, err := testEditor().Remove(baseDir, "default", "", model.CommandSelector{Name: "prepare"}); err == nil {
		t.Fatal("removing a job referenced by a dependency succeeded")
	}
	remaining, err = state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining.Commands) != 2 {
		t.Fatalf("queue changed after rejected removal: %#v", remaining.Commands)
	}
}

func TestRemoveRestoresOnlyAnExplicitRun(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := model.Queue{Commands: []model.QueuedCommand{
		{ID: "one-id", Command: []string{"echo", "one"}, Name: "one"},
		{ID: "two-id", Command: []string{"echo", "two"}, Name: "two"},
	}}
	if err := os.MkdirAll(filepath.Join(paths.RunsDir, "run-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(paths.RunsDir, "run-1", "commands.json"), snapshot); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "finished", LastRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}

	if _, err := testEditor().Remove(baseDir, "default", "", model.CommandSelector{IDs: []string{"one-id"}}); err == nil || !strings.Contains(err.Error(), "no queued jobs") {
		t.Fatalf("remove from an empty queue error = %v, want no queued jobs", err)
	}
	if queue, err := state.LoadQueue(paths.QueueFile); err != nil || len(queue.Commands) != 0 {
		t.Fatalf("remove from an empty queue restored %#v (err %v)", queue.Commands, err)
	}

	message, err := testEditor().Remove(baseDir, "default", "latest", model.CommandSelector{IDs: []string{"one-id"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "removed 1 job") {
		t.Fatalf("remove message = %q", message)
	}
	remaining, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining.Commands) != 1 || remaining.Commands[0].ID != "two-id" {
		t.Fatalf("restored queue = %#v", remaining.Commands)
	}
}

func TestChangeDoesNotRestoreSnapshotIntoEmptyQueue(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{LastRunID: "previous-run"}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(paths.RunsDir, "previous-run", "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "job-id", Name: "job", Command: []string{"old"}}}}); err != nil {
		t.Fatal(err)
	}

	if _, err := testEditor().Change(baseDir, "default", "", model.CommandSelector{Name: "job"}, Mutation{Command: []string{"new"}}); err == nil {
		t.Fatal("change restored a job from the previous run into an empty queue")
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 0 {
		t.Fatalf("queue commands = %#v, want empty queue", queue.Commands)
	}
}

func TestChangeRejectsUnknownExecutor(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "job-id", Name: "job", Command: []string{"old"}}}}); err != nil {
		t.Fatal(err)
	}

	_, err = testEditor().Change(baseDir, "default", "", model.CommandSelector{IDs: []string{"job-id"}}, Mutation{Executor: "nosuch"})
	if err == nil || !strings.Contains(err.Error(), "unsupported executor: nosuch") {
		t.Fatalf("change error = %v, want unsupported executor", err)
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if queue.Commands[0].Executor != "" {
		t.Fatalf("executor = %q, want unchanged", queue.Commands[0].Executor)
	}
}

func TestApplyMutationArtifacts(t *testing.T) {
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "a", Command: []string{"train"}, Artifacts: []string{"old/"}}}}
	if err := applyMutation(queue, 0, Mutation{Timeout: "1h"}); err != nil || !reflect.DeepEqual(queue.Commands[0].Artifacts, []string{"old/"}) {
		t.Fatalf("an unrelated change touched artifacts: %v %v", queue.Commands[0].Artifacts, err)
	}
	if err := applyMutation(queue, 0, Mutation{Artifacts: []string{"results/", "out/$LR.csv"}}); err != nil || !reflect.DeepEqual(queue.Commands[0].Artifacts, []string{"results/", "out/$LR.csv"}) {
		t.Fatalf("replaced artifacts = %v %v", queue.Commands[0].Artifacts, err)
	}
	if err := applyMutation(queue, 0, Mutation{ClearArtifacts: true}); err != nil || len(queue.Commands[0].Artifacts) != 0 {
		t.Fatalf("cleared artifacts = %v %v", queue.Commands[0].Artifacts, err)
	}
}

func TestApplyMutationTags(t *testing.T) {
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "a", Command: []string{"train"}, Tags: map[string]string{"idea": "I-14", "seed": "3"}}}}
	original := queue.Commands[0].Tags
	if err := applyMutation(queue, 0, Mutation{Tags: map[string]string{"idea": "I-15", "owner": "kamo"}, ClearTags: []string{"seed"}}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"idea": "I-15", "owner": "kamo"}; !reflect.DeepEqual(queue.Commands[0].Tags, want) {
		t.Fatalf("changed tags = %v, want %v", queue.Commands[0].Tags, want)
	}
	if original["idea"] != "I-14" || original["seed"] != "3" {
		t.Fatalf("change modified the previous tag map: %v", original)
	}
	if err := applyMutation(queue, 0, Mutation{ClearTags: []string{"idea", "owner"}}); err != nil || queue.Commands[0].Tags != nil {
		t.Fatalf("clearing every tag left %v, %v", queue.Commands[0].Tags, err)
	}
}

// A change of executor settings while a run is active warns that the run
// keeps its settings and names the resubmit command for its unfinished
// jobs; other changes and runs that are not active add no such warning.
func TestChangeOfExecutorSettingsNamesResubmitForTheActiveRun(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	runID := testRunID()
	runDir := filepath.Join(paths.RunsDir, runID)
	snapshot := model.Queue{Commands: []model.QueuedCommand{
		{ID: "train", Command: []string{"./train"}, Executor: "slurm", ExecutorOptions: []string{"--partition=short"}},
		{ID: "grid", Command: []string{"./grid"}, Executor: "slurm", Array: &model.ArraySpec{First: 1, Last: 2}},
		{ID: "done", Command: []string{"./done"}, Executor: "slurm"},
	}}
	if err := state.WriteJSON(filepath.Join(runDir, "commands.json"), snapshot); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(runDir, "context.json"), model.RunContext{}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(runDir, "done", state.FinalResultFileName), model.JobResult{ID: "done"}); err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.LockFile, model.LockInfo{PID: os.Getpid(), RunID: runID, Host: host}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: runID}); err != nil {
		t.Fatal(err)
	}
	// The first change restores the run's jobs with --run-id; later ones
	// edit the queue it left.
	restore := runID
	change := func(selector []string, mutation Mutation) []string {
		t.Helper()
		var warnings []string
		editor := testEditor()
		editor.Warn = func(warning string) { warnings = append(warnings, warning) }
		if _, err := editor.Change(baseDir, "default", restore, model.CommandSelector{IDs: selector}, mutation); err != nil {
			t.Fatal(err)
		}
		restore = ""
		return warnings
	}

	warnings := change([]string{"train", "grid", "done"}, Mutation{ExecutorOptions: []string{"--partition=long"}})
	project := "-b " + baseDir + " -p default"
	command := "rotari resubmit " + project + " --run-id " + runID + " --executor-option=--partition=long train grid"
	if len(warnings) != 1 || !strings.Contains(warnings[0], "active run "+runID+" keeps the executor options") || !strings.Contains(warnings[0], "\n  "+command+"\n") {
		t.Fatalf("warnings = %q, want one naming %q", warnings, command)
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := queue.Commands[0].ExecutorOptions; !reflect.DeepEqual(got, []string{"--partition=long"}) {
		t.Fatalf("queued options = %q; the change must still edit the queue", got)
	}

	if warnings := change([]string{"train"}, Mutation{ExecutorOptions: []string{"--partition=long"}, SetJobName: "renamed"}); len(warnings) != 0 {
		t.Fatalf("warnings for unchanged executor settings = %q", warnings)
	}
	warnings = change([]string{"train"}, Mutation{Executor: "pbs", ClearExecutorOptions: true})
	if len(warnings) != 1 || !strings.Contains(warnings[0], "active run "+runID+" keeps the executor settings train started with") || strings.Contains(warnings[0], "rotari resubmit") {
		t.Fatalf("warnings for a changed executor = %q", warnings)
	}
	// A set option is all the run's jobs need appended.
	warnings = change([]string{"grid"}, Mutation{SetExecutorOptions: []string{"--mem=56G"}})
	command = "rotari resubmit " + project + " --run-id " + runID + " --executor-option=--mem=56G grid"
	if len(warnings) != 1 || !strings.Contains(warnings[0], "\n  "+command+"\n") {
		t.Fatalf("warnings for a set option = %q, want one naming %q", warnings, command)
	}
	if warnings := change([]string{"done"}, Mutation{ExecutorOptions: []string{"--partition=long"}}); len(warnings) != 0 {
		t.Fatalf("warnings for a finished job = %q", warnings)
	}

	if err := os.Remove(paths.LockFile); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "finished", LastRunID: runID}); err != nil {
		t.Fatal(err)
	}
	if warnings := change([]string{"train"}, Mutation{ExecutorOptions: []string{"--partition=other"}}); len(warnings) != 0 {
		t.Fatalf("warnings without an active run = %q", warnings)
	}
}

// --set-executor-option replaces each word giving the option a value, in
// place and inside an option of several words, and appends the option
// when no word gives it; it never guesses at a value given as a separate
// word, nor sets an option on a job that takes the run's.
func TestApplyMutationSetsSingleExecutorOptions(t *testing.T) {
	for _, test := range []struct {
		name     string
		options  []string
		settings []string
		want     []string
		err      string
	}{
		{"in place", []string{"--mem=32G", "--gres=gpu:1"}, []string{"--mem=56G"}, []string{"--mem=56G", "--gres=gpu:1"}, ""},
		{"inside several words", []string{"-p gpu --mem=32G --time=1:00:00"}, []string{"--mem=56G"}, []string{"-p gpu --mem=56G --time=1:00:00"}, ""},
		{"every occurrence", []string{"--mem=1G", "-p gpu --mem=2G"}, []string{"--mem=56G"}, []string{"--mem=56G", "-p gpu --mem=56G"}, ""},
		{"appended", []string{"-p gpu", "--mem-per-cpu=4G"}, []string{"--mem=56G", "--time=2:00:00"}, []string{"-p gpu", "--mem-per-cpu=4G", "--mem=56G", "--time=2:00:00"}, ""},
		{"quoting kept", []string{`--comment="a b" --mem=1G`}, []string{"--mem=56G", "--job-name=x y"}, []string{"'--comment=a b' --mem=56G", "'--job-name=x y'"}, ""},
		{"value as the next word", []string{"--mem 32G"}, []string{"--mem=56G"}, nil, `gives --mem without "="`},
		{"no options of its own", nil, []string{"--mem=56G"}, nil, "has no executor options of its own"},
	} {
		t.Run(test.name, func(t *testing.T) {
			queue := model.Queue{Commands: []model.QueuedCommand{{ID: "a", Command: []string{"train"}, ExecutorOptions: test.options}}}
			original := append([]string(nil), test.options...)
			err := applyMutation(queue, 0, Mutation{SetExecutorOptions: test.settings})
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), test.err) {
					t.Fatalf("error = %v, want %q", err, test.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(queue.Commands[0].ExecutorOptions, test.want) {
				t.Fatalf("options = %q, %v; want %q", queue.Commands[0].ExecutorOptions, err, test.want)
			}
			if !reflect.DeepEqual(test.options, original) {
				t.Fatalf("the job's previous options changed to %q", test.options)
			}
		})
	}
}

func TestChangeRejectsSetExecutorOptionsItCannotSet(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "job-id", Command: []string{"old"}, Executor: "slurm", ExecutorOptions: []string{"--mem=1G"}}}}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		mutation Mutation
		err      string
	}{
		{Mutation{SetExecutorOptions: []string{"--mem"}}, "give one option as --NAME=VALUE"},
		{Mutation{SetExecutorOptions: []string{"-p=gpu"}}, "give one option as --NAME=VALUE"},
		{Mutation{SetExecutorOptions: []string{"--mem=2G --time=1"}}, "give one option as --NAME=VALUE"},
		{Mutation{SetExecutorOptions: []string{"--=2G"}}, "give one option as --NAME=VALUE"},
		{Mutation{SetExecutorOptions: []string{"--mem='2G"}}, "unterminated quote"},
		{Mutation{SetExecutorOptions: []string{"--mem=2G", "--mem=3G"}}, "gives --mem more than once"},
		{Mutation{SetExecutorOptions: []string{"--mem=2G"}, ExecutorOptions: []string{"-p gpu"}}, "cannot be combined"},
		{Mutation{SetExecutorOptions: []string{"--mem=2G"}, ClearExecutorOptions: true}, "cannot be combined"},
	} {
		_, err := testEditor().Change(baseDir, "default", "", model.CommandSelector{IDs: []string{"job-id"}}, test.mutation)
		if err == nil || !strings.Contains(err.Error(), test.err) {
			t.Errorf("change %+v error = %v, want %q", test.mutation, err, test.err)
		}
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := queue.Commands[0].ExecutorOptions; !reflect.DeepEqual(got, []string{"--mem=1G"}) {
		t.Fatalf("options = %q, want unchanged", got)
	}
}

// TestChangeRejectsSettingAndClearingWrittenPatterns: a written pattern list
// and clearing the same list in one change is refused here, so the Web API
// refuses it as the CLI does, and the job keeps its patterns.
func TestChangeRejectsSettingAndClearingWrittenPatterns(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	original := model.QueuedCommand{ID: "job-id", Command: []string{"true"}, ExpectWritten: []string{"old-expect"}, RequireWritten: []string{"old-require"}}
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{original}}); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []Mutation{
		{ExpectWritten: []string{"new"}, ClearExpectWritten: true},
		{RequireWritten: []string{"new"}, ClearRequireWritten: true},
	} {
		_, err := testEditor().Change(baseDir, "default", "", model.CommandSelector{IDs: []string{"job-id"}}, mutation)
		if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Errorf("change %+v error = %v, want it refused", mutation, err)
		}
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := queue.Commands[0]; !reflect.DeepEqual(got.ExpectWritten, original.ExpectWritten) || !reflect.DeepEqual(got.RequireWritten, original.RequireWritten) {
		t.Fatalf("patterns = %q, %q; want unchanged", got.ExpectWritten, got.RequireWritten)
	}
}
