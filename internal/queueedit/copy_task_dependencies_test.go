package queueedit

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func taskArrays() []model.QueuedCommand {
	return []model.QueuedCommand{
		{ID: "gss", Name: "gss", Command: []string{"gss"}, Array: &model.ArraySpec{First: 0, Last: 2}},
		{ID: "asr", Name: "asr", Command: []string{"asr"}, Array: &model.ArraySpec{First: 0, Last: 2}, DependsOnTask: []string{"gss"}},
	}
}

func TestCopyKeepsTaskDependencyWhenTheSameTasksAreCopied(t *testing.T) {
	source := testRun(taskArrays(),
		model.JobResult{ID: "gss-0"}, model.JobResult{ID: "gss-1", ExitCode: 1}, model.JobResult{ID: "gss-2"},
		model.JobResult{ID: "asr-0"}, model.JobResult{ID: "asr-2"})
	queue, _, err := Copy(model.Queue{}, "demo", source, CopyRequest{Selection: "failed,unfinished", PartialArray: true}, sequentialIDs())
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 2 || !reflect.DeepEqual(queue.Commands[1].DependsOnTask, []string{"gss"}) {
		t.Fatalf("queue = %#v, want asr[1] still waiting for gss[1]", queue.Commands)
	}
}

func TestCopyDropsTaskDependencyOnSucceededOmittedCounterparts(t *testing.T) {
	source := testRun(taskArrays(),
		model.JobResult{ID: "gss-0"}, model.JobResult{ID: "gss-1"}, model.JobResult{ID: "gss-2"},
		model.JobResult{ID: "asr-0"}, model.JobResult{ID: "asr-1", ExitCode: 1}, model.JobResult{ID: "asr-2"})
	queue, _, err := Copy(model.Queue{}, "demo", source, CopyRequest{Selection: "failed", PartialArray: true}, sequentialIDs())
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 1 || queue.Commands[0].DependsOnTask != nil {
		t.Fatalf("queue = %#v, want asr[1] alone without a task dependency", queue.Commands)
	}
}

func TestCopyRejectsOmittedFailedCounterpart(t *testing.T) {
	source := testRun(taskArrays(),
		model.JobResult{ID: "gss-0"}, model.JobResult{ID: "gss-1", ExitCode: 1}, model.JobResult{ID: "gss-2"},
		model.JobResult{ID: "asr-0"}, model.JobResult{ID: "asr-2"})
	_, _, err := Copy(model.Queue{}, "demo", source, CopyRequest{Selection: "job-id", JobIDs: []string{"asr"}}, sequentialIDs())
	if err == nil || !strings.Contains(err.Error(), `excluded dependency "gss[1]" did not succeed`) {
		t.Fatalf("error = %v", err)
	}
	finished := taskArrays()
	finished[1].DependsOnTask, finished[1].DependsOnTaskFinished = nil, []string{"gss"}
	source.Snapshot.Commands = finished
	if _, _, err := Copy(model.Queue{}, "demo", source, CopyRequest{Selection: "job-id", JobIDs: []string{"asr"}}, sequentialIDs()); err != nil {
		t.Fatalf("a failed counterpart that only had to finish was refused: %v", err)
	}
}

func TestCopyRejectsArraysWhoseTasksNoLongerMatch(t *testing.T) {
	source := testRun(taskArrays(),
		model.JobResult{ID: "gss-0"}, model.JobResult{ID: "gss-1", ExitCode: 1}, model.JobResult{ID: "gss-2", ExitCode: 1},
		model.JobResult{ID: "asr-0"}, model.JobResult{ID: "asr-1", ExitCode: 1}, model.JobResult{ID: "asr-2"})
	_, _, err := Copy(model.Queue{}, "demo", source, CopyRequest{Selection: "failed", PartialArray: true}, sequentialIDs())
	if err == nil || !strings.Contains(err.Error(), "no longer match") {
		t.Fatalf("error = %v, want the mismatched tasks refused", err)
	}
}

func TestCopyRewritesTaskDependencyOfPartialMatrix(t *testing.T) {
	dimensions := []model.MatrixDimension{{Name: "lr", Values: []string{"a", "b"}}}
	member := func(id, base, value string, depends []string) model.QueuedCommand {
		values := []model.MatrixValue{{Name: "lr", Value: value}}
		return model.QueuedCommand{ID: id, Name: model.MatrixJobName(base, values), Command: []string{base}, Environment: model.MatrixEnvironment(nil, values),
			DependsOnTask: depends, Matrix: &model.MatrixSpec{GroupID: base + "-g", BaseName: base, Dimensions: dimensions, Values: values}}
	}
	source := testRun([]model.QueuedCommand{
		member("ta", "train", "a", nil), member("tb", "train", "b", nil),
		member("ea", "eval", "a", []string{"train"}), member("eb", "eval", "b", []string{"train"}),
	}, model.JobResult{ID: "ta"}, model.JobResult{ID: "tb", ExitCode: 1}, model.JobResult{ID: "ea"})
	queue, _, err := Copy(model.Queue{}, "demo", source, CopyRequest{Selection: "failed,unfinished"}, sequentialIDs())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(commandIDs(queue), []string{"tb", "eb"}) || queue.Commands[1].DependsOnTask != nil ||
		!reflect.DeepEqual(queue.Commands[1].DependsOn, []string{queue.Commands[0].Name}) {
		t.Fatalf("queue = %#v, want eval-lrb waiting for train-lrb by name", queue.Commands)
	}
	whole, _, err := Copy(model.Queue{}, "demo", source, CopyRequest{Selection: "all"}, sequentialIDs())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(whole.Commands[2].DependsOnTask, []string{"train"}) || whole.Commands[2].DependsOn != nil {
		t.Fatalf("whole copy = %#v, want the task dependency kept", whole.Commands)
	}
}
