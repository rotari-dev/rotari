package projectrun

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func beginSaved(t *testing.T, options Options) (string, Options) {
	t.Helper()
	runner, paths := testRunner(t)
	options.SaveEnv = true
	if err := runner.Begin(paths, Start{RunID: "run-1", Options: options}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	loaded, err := LoadRunOptions(runDir)
	if err != nil {
		t.Fatal(err)
	}
	return runDir, loaded
}

func TestSavedEnvironmentRestoresAllButSessionAndLocation(t *testing.T) {
	t.Setenv("ROTARI_SAVED_TEST", "before")
	t.Setenv("SSH_CONNECTION", "before")
	t.Setenv(state.MasterDirEnv, "/before")
	runDir, options := beginSaved(t, Options{EnvMode: model.EnvModeAll})
	t.Setenv("ROTARI_SAVED_TEST", "after")
	t.Setenv("ROTARI_SAVED_ADDED", "after")
	t.Setenv("SSH_CONNECTION", "after")
	saved, changed, err := ContinuationEnvironment(runDir, options)
	if err != nil || saved == nil || len(changed) != 0 {
		t.Fatalf("saved = %v, changed = %v, err = %v", saved != nil, changed, err)
	}
	environ := saved.Environ()
	if !slices.Contains(environ, "ROTARI_SAVED_TEST=before") || slices.Contains(environ, "ROTARI_SAVED_ADDED=after") || !slices.Contains(environ, "SSH_CONNECTION=after") {
		t.Fatalf("Environ = %v", environ)
	}
	if os.Getenv("ROTARI_SAVED_TEST") != "after" {
		t.Fatal("Environ changed this process")
	}
	t.Setenv(state.MasterDirEnv, "/after")
	saved, changed, err = ContinuationEnvironment(runDir, options)
	if err != nil || !reflect.DeepEqual(changed, []string{state.MasterDirEnv}) {
		t.Fatalf("changed master directory: %v, %v", changed, err)
	}
	if err := saved.Restore(); err != nil {
		t.Fatal(err)
	}
	if _, added := os.LookupEnv("ROTARI_SAVED_ADDED"); added || os.Getenv("ROTARI_SAVED_TEST") != "before" || os.Getenv(state.MasterDirEnv) != "/after" || os.Getenv("SSH_CONNECTION") != "after" {
		t.Fatalf("restored environment = %v", os.Environ())
	}
}

func TestSavedEnvironmentOfModeNoneHoldsOnlyPassedNames(t *testing.T) {
	t.Setenv("ROTARI_SAVED_TEST", "before")
	t.Setenv("ROTARI_SAVED_OTHER", "not passed")
	runDir, options := beginSaved(t, Options{EnvMode: model.EnvModeNone, EnvPass: []string{"ROTARI_SAVED_TEST", "ROTARI_SAVED_UNSET"}})
	t.Setenv("ROTARI_SAVED_TEST", "after")
	t.Setenv("ROTARI_SAVED_UNSET", "now set")
	t.Setenv("ROTARI_SAVED_OTHER", "after")
	saved, changed, err := ContinuationEnvironment(runDir, options)
	if err != nil || len(changed) != 0 || len(saved.Values) != 1 {
		t.Fatalf("saved = %v, changed = %v, err = %v", saved, changed, err)
	}
	if err := saved.Restore(); err != nil {
		t.Fatal(err)
	}
	if _, set := os.LookupEnv("ROTARI_SAVED_UNSET"); set || os.Getenv("ROTARI_SAVED_TEST") != "before" || os.Getenv("ROTARI_SAVED_OTHER") != "after" {
		t.Fatalf("restored environment = %v", os.Environ())
	}
}

func TestSavedEnvironmentThatWasEditedIsRefused(t *testing.T) {
	t.Setenv("ROTARI_SAVED_TEST", "c2VjcmV0")
	runDir, options := beginSaved(t, Options{EnvMode: model.EnvModeNone, EnvPass: []string{"ROTARI_SAVED_TEST"}})
	path := filepath.Join(runDir, state.SavedEnvironmentFileName)
	for _, content := range []string{
		`{"version":1,"mode":"NONE","values":{"ROTARI_SAVED_TEST":"b3RoZXI="}}`,
		`{"version":1,"mode":"NONE","values":{"LD_PRELOAD":"b3RoZXI="}}`,
		`{"version":2}`, `c2VjcmV0`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ContinuationEnvironment(runDir, options); err == nil || strings.Contains(err.Error(), "c2VjcmV0") {
			t.Errorf("%s: err = %v", content, err)
		}
	}
}

func TestSurroundingArrayTaskDoesNotBlockContinuation(t *testing.T) {
	t.Setenv(model.EnvArrayTaskID, "7")
	runDir, options := beginSaved(t, Options{EnvMode: model.EnvModeAll})
	if err := os.Unsetenv(model.EnvArrayTaskID); err != nil {
		t.Fatal(err)
	}
	saved, changed, err := ContinuationEnvironment(runDir, options)
	if err != nil || len(changed) != 0 {
		t.Fatalf("changed = %v, err = %v", changed, err)
	}
	if slices.Contains(saved.Environ(), model.EnvArrayTaskID+"=7") {
		t.Fatal("the saved environment has the surrounding array task")
	}
}
