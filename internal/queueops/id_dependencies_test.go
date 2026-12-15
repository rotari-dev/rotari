package queueops

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// A new job ID never equals a name in the queue, since a dependency may name
// either; one that does is generated again.
func TestAddGeneratesAJobIDThatIsNotAName(t *testing.T) {
	baseDir := t.TempDir()
	editor := testEditor()
	if _, err := editor.Add(baseDir, "default", []model.QueuedCommand{{Name: "a00000001", Command: []string{"true"}}}, nil); err != nil {
		t.Fatal(err)
	}
	ids := []string{"a00000001", "a00000002"}
	editor.NewJobID = func() string {
		id := ids[0]
		ids = ids[1:]
		return id
	}
	added, err := editor.Add(baseDir, "default", []model.QueuedCommand{{Command: []string{"true"}, DependsOn: []string{"a00000001"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if added[0].ID != "a00000002" {
		t.Fatalf("new job ID = %q, want the one that is not a name", added[0].ID)
	}

	editor.NewJobID = func() string { return "a00000001" }
	if _, err := editor.Add(baseDir, "default", []model.QueuedCommand{{Command: []string{"true"}}}, nil); err == nil || !strings.Contains(err.Error(), "could not generate a job ID") {
		t.Fatalf("error = %v, want the generator's failure reported", err)
	}
}

func TestRemoveRejectsAJobADependencyNamesByID(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	queue := model.Queue{Commands: []model.QueuedCommand{
		{ID: "prepare-id", Command: []string{"echo", "prepare"}},
		{ID: "train-id", Command: []string{"echo", "train"}, DependsOn: []string{"prepare-id"}},
	}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.MetaFile, state.DefaultMeta()); err != nil {
		t.Fatal(err)
	}
	_, err = testEditor().Remove(baseDir, "default", "", model.CommandSelector{IDs: []string{"prepare-id"}})
	if err == nil || !strings.Contains(err.Error(), `job "prepare-id" is referenced by dependency`) {
		t.Fatalf("error = %v, want the referenced job kept", err)
	}
}
