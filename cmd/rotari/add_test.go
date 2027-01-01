package main

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// enqueueCommand appends one command to the project queue, as `add` does.
func enqueueCommand(baseDir, queueName string, command []string, executor string, executorOptions, environment []string, jobName string, dependsOn []string, arrays ...*model.ArraySpec) (string, error) {
	var array *model.ArraySpec
	if len(arrays) > 0 {
		array = arrays[0]
	}
	queued := model.QueuedCommand{Command: command, Executor: executor, ExecutorOptions: executorOptions, Environment: environment, Name: jobName, DependsOn: dependsOn}
	added, err := queueEditor().Add(baseDir, queueName, []model.QueuedCommand{queued}, array)
	if err != nil {
		return "", err
	}
	return addedMessage(queueName, added), nil
}

// TestEnqueueCommandAddsBesideAnInterruptedRun checks that add works while a
// run is interrupted, leaving the interrupted run's phase for unlock.
func TestEnqueueCommandAddsBesideAnInterruptedRun(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	original := model.Queue{Commands: []model.QueuedCommand{{ID: "existing", Command: []string{"existing"}}}}
	if err := writeJSON(paths.QueueFile, original); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: "interrupted-run"}); err != nil {
		t.Fatal(err)
	}
	writeTestRunStateFiles(t, paths, "interrupted-run")

	if _, err := enqueueCommand(baseDir, "default", []string{"next"}, "", nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	queue, err := loadQueue(paths.QueueFile)
	if err != nil || len(queue.Commands) != 2 || queue.Commands[0].ID != "existing" {
		t.Fatalf("queue = %#v, err = %v", queue.Commands, err)
	}
	if meta, err := loadMeta(paths.MetaFile); err != nil || meta.Phase != "running" || meta.LastRunID != "interrupted-run" {
		t.Fatalf("meta = %+v, err = %v; want the interrupted run kept", meta, err)
	}
}

func TestCmdAddEnqueuesJob(t *testing.T) {
	baseDir := t.TempDir()

	oldStdout := os.Stdout
	reader, writer, err := outputPipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	code := cmdAdd([]string{
		"--basedir", baseDir, "--project-name", "demo", "--job-name", "job",
		"--stage", "prepare", "--executor", "local", "--env", "TOKEN=secret", "echo", "hello",
	})
	os.Stdout = oldStdout
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 || !strings.Contains(string(output), "added project=demo") {
		t.Fatalf("cmdAdd exit code = %d, stdout = %q", code, output)
	}

	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	queue, err := loadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 1 || queue.Commands[0].Name != "job" || queue.Commands[0].Stage != "prepare" || queue.Commands[0].Executor != "local" ||
		len(queue.Commands[0].Environment) != 1 || queue.Commands[0].Environment[0] != "TOKEN=secret" {
		t.Fatalf("queue commands = %#v, want persisted job with executor and env", queue.Commands)
	}
}

func TestCmdAddPersistsLogDestinationsAndMode(t *testing.T) {
	baseDir := t.TempDir()
	if code := cmdAdd([]string{
		"--basedir", baseDir, "--project-name", "demo", "--output", "logs/a", "--output", "logs/b",
		"--error", "logs/errors", "--log-mode", "separate", "--open-mode", "truncate", "--", "true",
	}); code != 0 {
		t.Fatalf("cmdAdd exit code = %d", code)
	}
	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	queue, err := loadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 1 {
		t.Fatalf("queue commands = %#v", queue.Commands)
	}
	command := queue.Commands[0]
	if strings.Join(command.Output, ",") != "logs/a,logs/b" || strings.Join(command.Error, ",") != "logs/errors" || command.LogMode != model.LogModeSeparate || command.OpenMode != model.OpenModeTruncate {
		t.Fatalf("log settings = %#v", command)
	}
}

func TestValidateOutputPathsDeduplicatesWithinStreamOnly(t *testing.T) {
	if err := validateOutputPaths([]string{"logs/out", "logs/./out"}, nil); err == nil {
		t.Fatal("validateOutputPaths accepted duplicate stdout destinations")
	}
	if err := validateOutputPaths([]string{"logs/shared"}, []string{"logs/./shared"}); err != nil {
		t.Fatalf("validateOutputPaths rejected one shared stdout/stderr sink: %v", err)
	}
}

func TestCmdAddRejectsMissingCommand(t *testing.T) {
	baseDir := t.TempDir()
	if code := cmdAdd([]string{"--basedir", baseDir, "--project-name", "demo"}); code != 1 {
		t.Fatalf("cmdAdd exit code = %d, want 1 for missing command", code)
	}
}

func TestCmdAddRejectsInvalidArrayRange(t *testing.T) {
	baseDir := t.TempDir()
	code := cmdAdd([]string{"--basedir", baseDir, "--project-name", "demo", "--array", "not-a-range", "echo", "hello"})
	if code != 1 {
		t.Fatalf("cmdAdd exit code = %d, want 1 for invalid array range", code)
	}
}

func TestCmdAddRejectsInvalidEnv(t *testing.T) {
	baseDir := t.TempDir()
	code := cmdAdd([]string{"--basedir", baseDir, "--project-name", "demo", "--env", "NOVALUE", "echo", "hello"})
	if code != 1 {
		t.Fatalf("cmdAdd exit code = %d, want 1 for invalid --env", code)
	}
}

func TestCmdAddRejectsDuplicateJobNameWithoutWriting(t *testing.T) {
	baseDir := t.TempDir()
	if code := cmdAdd([]string{"--basedir", baseDir, "--project-name", "demo", "--job-name", "prepare", "echo", "one"}); code != 0 {
		t.Fatalf("first cmdAdd exit code = %d, want 0", code)
	}

	if code := cmdAdd([]string{"--basedir", baseDir, "--project-name", "demo", "--job-name", "prepare", "echo", "two"}); code == 0 {
		t.Fatal("cmdAdd accepted a duplicate job name")
	}

	paths, err := state.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	queue, err := loadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 1 || queue.Commands[0].Command[len(queue.Commands[0].Command)-1] != "one" {
		t.Fatalf("queue commands = %#v, want only the first job (rejected add must not write)", queue.Commands)
	}
}

func TestAddJSONReportsOnlyNewIDsIncludingArrayTasks(t *testing.T) {
	base := t.TempDir()
	add := func(args ...string) machineAddResult {
		t.Helper()
		flags := []string{"--basedir", base, "--project-name", "demo", "--json", "--quiet"}
		code, output := captureWorkflowStdout(t, func() int { return cmdAdd(append(flags, args...)) })
		var reply machineAddResult
		if err := json.Unmarshal(output, &reply); err != nil || code != 0 {
			t.Fatalf("add %v: exit %d, stdout %q, err %v", args, code, output, err)
		}
		return reply
	}
	first := add("echo", "--json")
	if first.JobID == nil || !slices.Equal(first.JobIDs, []string{*first.JobID}) || !slices.Equal(first.Command, []string{"echo", "--json"}) {
		t.Fatalf("plain add: %+v", first)
	}
	args := []string{"--array", "0,3", "--matrix", "SIZE=S,L", "--job-name", "train", "--", "echo", "two words"}
	preview := add(append([]string{"--dry-run"}, args...)...)
	if !preview.DryRun || preview.Revision == "" || len(preview.Jobs) != 4 {
		t.Fatalf("preview: %+v", preview)
	}
	added := add(append([]string{"--if-revision", preview.Revision}, args...)...)
	paths, err := state.ResolveProjectPaths(base, "demo")
	if err != nil {
		t.Fatal(err)
	}
	queue, err := loadQueue(paths.QueueFile)
	if err != nil || len(queue.Commands) != 3 {
		t.Fatalf("queue = %+v, err %v", queue, err)
	}
	if added.DryRun || added.SchemaVersion != 1 || added.Project != "demo" || added.JobName == nil || *added.JobName != "train" ||
		added.JobID != nil || !slices.Equal(added.Command, []string{"echo", "two words"}) ||
		!slices.Equal(added.JobIDs, []string{queue.Commands[1].ID, queue.Commands[2].ID}) ||
		added.MatrixGroupID == nil || *added.MatrixGroupID != queue.Commands[1].Matrix.GroupID || len(added.Jobs) != 4 {
		t.Fatalf("matrix add: %+v, queue %+v", added, queue)
	}
	for i, job := range model.QueueToJobs(queue.Commands[1:]) {
		got := added.Jobs[i]
		if got.JobID != job.ID || got.JobName == nil || *got.JobName != job.Name || got.ArrayGroup == nil || *got.ArrayGroup != job.ArrayGroup ||
			got.ArrayTaskID == nil || *got.ArrayTaskID != *job.ArrayTaskID {
			t.Fatalf("expanded job %+v, want %+v", got, job)
		}
	}
}
