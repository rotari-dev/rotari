package queueops

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestChangeSetsAndClearsRetryConditions(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "asr-id", Name: "asr", Command: []string{"true"}, RetryOn: []string{"kind:signal"}}}}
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
	message, err := editor.Change(baseDir, "default", "", model.CommandSelector{Name: "asr"}, Mutation{NoRetryOn: []string{"exit:3"}})
	if changed := load(); err != nil || !reflect.DeepEqual(changed.NoRetryOn, []string{"exit:3"}) || !reflect.DeepEqual(changed.RetryOn, []string{"kind:signal"}) || !strings.Contains(message, "no-retry-on exit:3") {
		t.Fatalf("set no-retry-on: err=%v, job=%+v, message=%q; want it added beside the kept retry-on", err, changed, message)
	}
	if _, err := editor.Change(baseDir, "default", "", model.CommandSelector{Name: "asr"}, Mutation{ClearRetryOn: true}); err != nil || load().RetryOn != nil || load().NoRetryOn != nil {
		t.Fatalf("clear: err=%v, job=%+v", err, load())
	}
	if err := ValidateJobs(model.Queue{Commands: []model.QueuedCommand{{ID: "a", Command: []string{"true"}, RetryOn: []string{"kind:nope"}}}}); err == nil || !strings.Contains(err.Error(), "unknown failure kind") {
		t.Fatalf("ValidateJobs with an unknown kind: %v, want a refusal", err)
	}
}
