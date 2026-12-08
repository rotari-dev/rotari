package queueops

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestValidateJobsChecksArrayConcurrency(t *testing.T) {
	array := &model.ArraySpec{First: 0, Last: 3}
	for _, test := range []struct {
		name    string
		command model.QueuedCommand
		want    string
	}{
		{name: "limited array", command: model.QueuedCommand{ID: "a", Command: []string{"true"}, Array: array, ArrayConcurrency: 2}},
		{name: "negative", command: model.QueuedCommand{ID: "a", Command: []string{"true"}, Array: array, ArrayConcurrency: -1}, want: "must be a positive number"},
		{name: "not an array", command: model.QueuedCommand{ID: "a", Command: []string{"true"}, ArrayConcurrency: 2}, want: "requires an array job"},
	} {
		err := ValidateJobs(model.Queue{Commands: []model.QueuedCommand{test.command}})
		if test.want == "" && err != nil || test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)) {
			t.Fatalf("%s: ValidateJobs error = %v, want %q", test.name, err, test.want)
		}
	}
}

func TestChangeSetsAndClearsArrayConcurrency(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	queue := model.Queue{Commands: []model.QueuedCommand{
		{ID: "array-id", Name: "gss", Command: []string{"true"}, Array: &model.ArraySpec{First: 0, Last: 9}},
		{ID: "plain-id", Name: "merge", Command: []string{"true"}},
	}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	editor := testEditor()
	load := func() model.QueuedCommand {
		t.Helper()
		changed, err := state.LoadQueue(paths.QueueFile)
		if err != nil {
			t.Fatal(err)
		}
		return changed.Commands[0]
	}
	message, err := editor.Change(baseDir, "default", "", model.CommandSelector{Name: "gss"}, Mutation{ArrayConcurrency: 3})
	if err != nil || load().ArrayConcurrency != 3 || !strings.Contains(message, "array_concurrency=-->3") {
		t.Fatalf("set: err=%v, limit=%d, message=%q", err, load().ArrayConcurrency, message)
	}
	if _, err := editor.Change(baseDir, "default", "", model.CommandSelector{Name: "gss"}, Mutation{ClearArrayConcurrency: true}); err != nil || load().ArrayConcurrency != 0 {
		t.Fatalf("clear: err=%v, limit=%d", err, load().ArrayConcurrency)
	}
	if _, err := editor.Change(baseDir, "default", "", model.CommandSelector{Name: "merge"}, Mutation{ArrayConcurrency: 3}); err == nil || !strings.Contains(err.Error(), "not an array job") {
		t.Fatalf("plain job: err=%v, want a refusal", err)
	}
}
