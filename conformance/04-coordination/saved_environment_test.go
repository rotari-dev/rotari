package coordination

import (
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

const savedEnvironmentVariable = "CONFORMANCE_SAVED_ENV"

// interruptSavedRun starts a run whose first job runs for a few seconds and
// whose second, a fake Slurm job never submitted when the supervisor is
// killed, writes its environment to the returned file. sbatch is only on the
// PATH the run started with.
func interruptSavedRun(t *testing.T, args ...string) (e, later *support.Env, runID, environment string) {
	t.Helper()
	later = support.NewEnv(t)
	bin := t.TempDir()
	for name, script := range map[string]string{
		"sbatch": `for arg in "$@"; do case "$arg" in --*) ;; *) wrapper="$arg" ;; esac; done
sh "$wrapper" >/dev/null 2>&1 &
echo 4321`,
		"squeue": "exit 0",
		"sacct":  "echo 'COMPLETED|0:0'",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e = later.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH")).WithVar(savedEnvironmentVariable, "original \xff")
	later = later.WithVar(savedEnvironmentVariable, "changed").WithVar("CONFORMANCE_ADDED_ENV", "added")
	environment = filepath.Join(t.TempDir(), "environment")
	first := support.AddedJobID(t, e.MustRotari("add", "-p", "p", "--job-name", "first", "--", "sleep", "3"))
	e.MustRotari("add", "-p", "p", "-e", "slurm", "--depends-on", "first", "--", "sh", "-c", "env > '"+environment+"'")
	e.MustRotari(append([]string{"run", "-p", "p", "--async"}, args...)...)
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, first) == 1, "the first job did not start"
	})
	support.KillSupervisors(t, e.Root)
	support.WaitForInterrupted(t, e, "p")
	return e, later, e.LastRunID("p"), environment
}

// savedEnvironmentFiles are the saved environments under dir.
func savedEnvironmentFiles(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if entry.Name() == "saved_environment.json" {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

type continuationPreviewJSON struct {
	Allowed            bool     `json:"allowed"`
	RefusalCode        string   `json:"refusal_code"`
	EnvironmentSaved   bool     `json:"environment_saved"`
	EnvironmentChanged []string `json:"environment_changed"`
}

func previewContinuation(t *testing.T, e *support.Env, runID string) continuationPreviewJSON {
	t.Helper()
	result := e.MustRotari("continue", "-p", "p", "--run-id", runID, "--dry-run", "--json")
	var preview continuationPreviewJSON
	if err := json.Unmarshal([]byte(result.Stdout), &preview); err != nil {
		t.Fatalf("decode preview %q: %v", result.Stdout, err)
	}
	return preview
}

// A run --save-env is continued from another environment without accepting a
// change: its later jobs, and the scheduler commands that submit them, get the
// environment the run started in. The values are readable by their owner only,
// not served, and gone once the run has finished.
func TestContinueRestoresTheSavedEnvironment(t *testing.T) {
	covers(t, "ADOPT-6")
	e, later, runID, environment := interruptSavedRun(t, "--save-env")
	files := savedEnvironmentFiles(t, e.Base)
	if len(files) != 1 {
		t.Fatalf("saved environments = %v, want one", files)
	}
	if info, err := os.Stat(files[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("saved environment mode = %v, %v; want 0600", info, err)
	}
	web := later.StartWeb()
	child, err := filepath.Rel(filepath.Dir(e.Base), files[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"artifact-text", "artifact-file"} {
		query := url.Values{"project_name": {"p"}, "run_id": {runID}, "entry": {"basedir_parent"}, "child": {child}}
		if response := later.HTTPGet(web + "/api/" + route + "?" + query.Encode()); response.Status != 403 {
			t.Errorf("%s of the saved environment = %d %s", route, response.Status, response.Body)
		}
		query.Set("child", filepath.Join(filepath.Dir(child), "commands.json"))
		if response := later.HTTPGet(web + "/api/" + route + "?" + query.Encode()); response.Status != 200 {
			t.Errorf("%s of a file beside it = %d %s", route, response.Status, response.Body)
		}
	}
	if preview := previewContinuation(t, later, runID); !preview.Allowed || !preview.EnvironmentSaved || len(preview.EnvironmentChanged) != 0 {
		t.Fatalf("preview from another environment = %+v", preview)
	}
	later.MustRotari("continue", "-p", "p", "--run-id", runID, "--async")
	later.MustRotari("wait", "-p", "p", runID, "--timeout", "60s")
	data, err := os.ReadFile(environment)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), savedEnvironmentVariable+"=original \xff\n") || strings.Contains(string(data), "CONFORMANCE_ADDED_ENV") {
		t.Errorf("the job submitted after the takeover ran in:\n%s", data)
	}
	if files := savedEnvironmentFiles(t, e.Base); len(files) != 0 {
		t.Errorf("saved environments after the run finished = %v", files)
	}
}

// Without --save-env a changed environment is refused, naming the option. A
// config turns the option on. unlock, after which the run cannot be
// continued, removes the values.
func TestSavedEnvironmentIsOptionalAndRemovedByUnlock(t *testing.T) {
	covers(t, "ADOPT-6")
	e, later, runID, _ := interruptSavedRun(t)
	if files := savedEnvironmentFiles(t, e.Base); len(files) != 0 {
		t.Fatalf("saved without being asked: %v", files)
	}
	if preview := previewContinuation(t, later, runID); preview.Allowed || preview.RefusalCode != "environment_changed" || preview.EnvironmentSaved {
		t.Fatalf("preview = %+v", preview)
	}
	if refused := later.Rotari("continue", "-p", "p", "--run-id", runID); refused.Code == 0 || !strings.Contains(refused.Stderr, "--save-env") {
		t.Errorf("refusal does not name --save-env: %s", refused)
	}

	config := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(config, []byte("save-env = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, later, runID, _ = interruptSavedRun(t, "--config", config)
	if files := savedEnvironmentFiles(t, e.Base); len(files) != 1 {
		t.Fatalf("saved environments with save-env in the config = %v", files)
	}
	// unlock refuses while the first job still runs.
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		result := later.Rotari("unlock", "-p", "p", "--run-id", runID)
		return result.Code == 0, result.String()
	})
	if files := savedEnvironmentFiles(t, e.Base); len(files) != 0 {
		t.Errorf("saved environments after unlock = %v", files)
	}
}
