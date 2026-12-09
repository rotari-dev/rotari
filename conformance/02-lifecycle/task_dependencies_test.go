package lifecycle

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// taskScripts returns a prerequisite whose first task waits until the
// release file exists, and a dependent that requires its own counterpart's
// done file and whose second task creates the release file. A dependent
// that waited for all of the prerequisite would never release the first
// task, which then fails after its wait.
func taskScripts(root, first, second string) (string, string) {
	release := filepath.Join(root, "release")
	prerequisite := fmt.Sprintf(`if test "$TASK" = %[2]s; then i=0; while ! test -e %[1]q; do i=$((i+1)); test $i -gt 200 && exit 7; sleep 0.1; done; fi; touch %[3]q/done-$TASK`, release, first, root)
	dependent := fmt.Sprintf(`test -e %[3]q/done-$TASK || exit 9; if test "$TASK" = %[2]s; then touch %[1]q; fi`, release, second, root)
	return prerequisite, dependent
}

// TestTaskDependenciesWaitOnlyForCounterparts checks that with
// --depends-on-task an array task waits only for the task of the same ID,
// and a matrix member only for the member with the same values (RUN-22).
func TestTaskDependenciesWaitOnlyForCounterparts(t *testing.T) {
	covers(t, "RUN-22")
	e := support.NewEnv(t)

	arrays := filepath.Join(e.Root, "arrays")
	prerequisite, dependent := taskScripts(arrays, "0", "1")
	e.MustRotari("add", "-p", "arrays", "--job-name", "gss", "--array", "0-1", "--", "sh", "-c", "mkdir -p "+arrays+"; TASK=$ROTARI_ARRAY_TASK_ID; "+prerequisite)
	asr := support.AddedJobID(t, e.MustRotari("add", "-p", "arrays", "--job-name", "asr", "--array", "0-1", "--depends-on-task", "gss", "--", "sh", "-c", "TASK=$ROTARI_ARRAY_TASK_ID; "+dependent))
	if queue := e.MustRotari("show", "-p", "arrays", "--no-pager").Stdout; !strings.Contains(queue, "task:gss") {
		t.Errorf("the queue does not show the task dependency as task:gss:\n%s", queue)
	}
	if result := e.RotariRun("run", "-p", "arrays", "--local-concurrency", "4", "--quiet"); result.Code != 0 {
		t.Fatalf("asr[1] did not run before gss[0] finished: %s", result)
	}
	var shown struct {
		Jobs []struct {
			Job struct {
				ID        string   `json:"id"`
				DependsOn []string `json:"depends_on"`
			} `json:"job"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", "arrays", "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	for _, job := range shown.Jobs {
		if job.Job.ID == asr+"-1" && strings.Join(job.Job.DependsOn, ",") != "gss[1]" {
			t.Errorf("show --json depends_on of asr[1] = %v, want [gss[1]]", job.Job.DependsOn)
		}
	}

	matrices := filepath.Join(e.Root, "matrices")
	prerequisite, dependent = taskScripts(matrices, "a", "b")
	e.MustRotari("add", "-p", "matrices", "--job-name", "train", "--matrix", "lr=a,b", "--", "sh", "-c", "mkdir -p "+matrices+"; TASK=$lr; "+prerequisite)
	e.MustRotari("add", "-p", "matrices", "--job-name", "eval", "--matrix", "lr=a,b", "--depends-on-task", "train", "--", "sh", "-c", "TASK=$lr; "+dependent)
	if result := e.RotariRun("run", "-p", "matrices", "--local-concurrency", "4", "--quiet"); result.Code != 0 {
		t.Fatalf("eval-lrb did not run before train-lra finished: %s", result)
	}
}

// TestTaskDependencyFailureBlocksOnlyItsCounterparts checks that a failed
// task blocks only the tasks that depend on it, and that jobs that do not
// match are refused when added and when the run starts (RUN-22).
func TestTaskDependencyFailureBlocksOnlyItsCounterparts(t *testing.T) {
	covers(t, "RUN-22")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "fail", "--job-name", "gss", "--array", "0-1", "--", "sh", "-c", `test "$ROTARI_ARRAY_TASK_ID" = 1`)
	asr := support.AddedJobID(t, e.MustRotari("add", "-p", "fail", "--job-name", "asr", "--array", "0-1", "--depends-on-task", "gss", "--", "true"))
	if result := e.RotariRun("run", "-p", "fail", "--quiet"); result.Code == 0 {
		t.Fatalf("run with a failed task should exit 1: %s", result)
	}
	results := map[string]string{}
	for _, result := range readSummary(t, e, "fail").Results {
		results[result.ID] = fmt.Sprintf("exit %d %s", result.ExitCode, result.Error)
	}
	if got := results[asr+"-0"]; !strings.HasPrefix(got, "exit 1 blocked") {
		t.Errorf("asr[0], after gss[0] failed: %q, want blocked", got)
	}
	if got := results[asr+"-1"]; got != "exit 0 " {
		t.Errorf("asr[1], after gss[1] succeeded: %q, want exit 0", got)
	}

	e.MustRotari("add", "-p", "bad", "--job-name", "gss", "--array", "0-1", "--", "true")
	result := e.Rotari("add", "-p", "bad", "--job-name", "asr", "--array", "0-2", "--depends-on-task", "gss", "--", "true")
	if result.Code == 0 || !strings.Contains(result.Stderr, "different array task IDs") || !strings.Contains(result.Stderr, "--depends-on gss") {
		t.Errorf("add with different task IDs: %s, want a refusal suggesting --depends-on", result)
	}
	e.MustRotari("add", "-p", "later", "--job-name", "asr", "--array", "0-1", "--depends-on-task", "gss", "--", "true")
	if result := e.Rotari("run", "-p", "later", "--quiet"); result.Code == 0 || !strings.Contains(result.Stderr, `unknown job "gss"`) {
		t.Errorf("run with an unknown task dependency: %s, want it refused", result)
	}
	if result := e.Rotari("add", "-p", "later", "--job-name", "gss", "--", "true"); result.Code == 0 || !strings.Contains(result.Stderr, "single job") {
		t.Errorf("adding a single job as a task prerequisite: %s, want it refused", result)
	}
}
