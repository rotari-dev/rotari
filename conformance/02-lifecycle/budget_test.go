package lifecycle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

const budgetProject = "spend"

// setBudget writes the project's config.
func setBudget(t *testing.T, e *support.Env, content string) {
	t.Helper()
	writeConfigFile(t, filepath.Join(e.Base, "projects", budgetProject, "config.toml"), content)
}

// budgetBound is one bound as status --json gives it.
type budgetBound struct {
	Quantity string  `json:"quantity"`
	Tag      string  `json:"tag"`
	Value    string  `json:"value"`
	Window   int64   `json:"window_seconds"`
	Used     float64 `json:"used"`
	Allowed  float64 `json:"allowed"`
	Exceeded bool    `json:"exceeded"`
	Unknown  string  `json:"unknown"`
}

func budgetBounds(t *testing.T, e *support.Env) []budgetBound {
	t.Helper()
	var status struct {
		Budgets []struct {
			Bounds []budgetBound `json:"bounds"`
			Error  string        `json:"error"`
		} `json:"budgets"`
	}
	out := e.MustRotari("status", "--json").Stdout
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		t.Fatalf("status --json: %v: %s", err, out)
	}
	var bounds []budgetBound
	for _, level := range status.Budgets {
		if level.Error != "" {
			t.Fatalf("status reports a budget error: %s", level.Error)
		}
		bounds = append(bounds, level.Bounds...)
	}
	return bounds
}

// addSpendJob adds a job that leaves a file called name in marks and then
// sleeps for seconds.
func addSpendJob(e *support.Env, marks, name string, seconds int, options ...string) {
	args := append([]string{"add", "-p", budgetProject, "--job-name", name}, options...)
	e.MustRotari(append(args, "--", "sh", "-c", `touch "$1"; sleep "$2"`, "sh", filepath.Join(marks, name), fmt.Sprint(seconds))...)
}

func markedJobs(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for index, entry := range entries {
		names[index] = entry.Name()
	}
	return strings.Join(names, " ")
}

func wantMarked(t *testing.T, dir, want string) {
	t.Helper()
	if got := markedJobs(t, dir); got != want {
		t.Fatalf("jobs that ran: %q, want %q", got, want)
	}
}

// failsOnBudget runs the queue and checks that the run fails, not refused.
func failsOnBudget(t *testing.T, e *support.Env, args ...string) string {
	t.Helper()
	run := e.Rotari(append([]string{"run", "-p", budgetProject, "--quiet"}, args...)...)
	if run.Code == 0 || strings.Contains(run.Stderr, "no job can start") {
		t.Fatalf("want a run that fails: %v", run)
	}
	return e.MustRotari("show", "-p", budgetProject, "--failed").Stdout
}

// A used-up budget lets the running job end and fails the rest without
// starting or retrying them, blocks their dependents, refuses the next run
// and its preview, and lets a retry run once it is raised. Deleting the runs
// gives back nothing they used.
func TestBudgetStopsNewStarts(t *testing.T) {
	covers(t, "RUN-56", "RUN-57", "CLI-67")
	e, marks := support.NewEnv(t), t.TempDir()
	setBudget(t, e, "[budget.project]\nwall_hours = 0.0005\n") // 1.8 seconds
	addSpendJob(e, marks, "first", 4)
	addSpendJob(e, marks, "second", 0)
	addSpendJob(e, marks, "third", 0, "--depends-on", "second")
	shown := failsOnBudget(t, e, "--local-concurrency", "1", "--retry", "2")
	wantMarked(t, marks, "first")
	for _, want := range []string{"not started: budget: project wall_hours is used up", "blocked"} {
		if !strings.Contains(shown, want) {
			t.Errorf("show --failed lacks %q:\n%s", want, shown)
		}
	}
	kind := e.MustRotari("show", "-p", budgetProject, "--failed", "--filter-failure-kind", "budget").Stdout
	if !strings.Contains(kind, "second") || strings.Contains(kind, "third") {
		t.Errorf("--filter-failure-kind budget does not select only the job kept from starting:\n%s", kind)
	}
	bounds := budgetBounds(t, e)
	if len(bounds) != 1 || !bounds[0].Exceeded || bounds[0].Used < 4.0/3600 {
		t.Errorf("status gives %+v, want 4 seconds of wall time used", bounds)
	}
	for _, args := range [][]string{{"retry", "-p", budgetProject}, {"retry", "-p", budgetProject, "--dry-run"}} {
		if result := e.Rotari(args...); result.Code == 0 || !strings.Contains(result.Stderr, "no job can start: usage budget: project wall_hours") {
			t.Errorf("want a refusal naming the budget: %v", result)
		}
	}
	setBudget(t, e, "[budget.project]\nwall_hours = 1\n")
	e.MustRotari("retry", "-p", budgetProject, "--quiet")
	wantMarked(t, marks, "first second third")

	used := budgetBounds(t, e)[0].Used
	e.MustRotari("delete", "-p", budgetProject, "--all")
	if after := budgetBounds(t, e)[0].Used; after < used*0.99 || after > used*1.01 {
		t.Errorf("deleting the runs changed the use from %v to %v hours", used, after)
	}
}

// An attempts budget is exact between concurrent runs. Each run holds one job
// until both have started, so both then ask for the one attempt left.
func TestAttemptsBudgetIsSharedExactly(t *testing.T) {
	covers(t, "RUN-56")
	e, marks := support.NewEnv(t), t.TempDir()
	gate := filepath.Join(e.Root, "gate")
	setBudget(t, e, "[budget.project]\nattempts = 3\n")
	var runs []string
	for index, run := range []string{"a", "b"} {
		for _, job := range []string{"1", "2", "3"} {
			e.MustRotari("add", "-p", budgetProject, "--job-name", run+job, "--", "sh", "-c",
				`touch "$1"; while [ ! -e "$2" ]; do sleep 0.1; done`, "sh", filepath.Join(marks, run+job), gate)
		}
		e.MustRotari("run", "-p", budgetProject, "--async", "--local-concurrency", "1")
		runs = append(runs, lastRunIn(t, e.Base, budgetProject))
		support.WaitUntil(t, 20*time.Second, func() (bool, string) {
			ran := markedJobs(t, marks)
			return len(strings.Fields(ran)) == index+1, "jobs that started: " + ran
		})
	}
	writeConfigFile(t, gate, "")
	for _, run := range runs {
		e.Rotari("wait", "-p", budgetProject, "-r", run, "--timeout", "60s", "--quiet")
	}
	if got := strings.Fields(markedJobs(t, marks)); len(got) != 3 {
		t.Errorf("%d attempts ran (%v), want 3", len(got), got)
	}
	if bounds := budgetBounds(t, e); len(bounds) != 1 || bounds[0].Used != 3 {
		t.Errorf("status gives %+v, want 3 attempts used", bounds)
	}
}

// Jobs already with the scheduler, but not started, are cancelled once the
// hours are used up: a run with no concurrency limit submits every job while
// the use is still 0. The running job goes on.
func TestBudgetCancelsJobsStillQueued(t *testing.T) {
	covers(t, "RUN-56")
	e, marks := support.NewEnv(t), t.TempDir()
	bin, cancelled := filepath.Join(e.Root, "scheduler-bin"), filepath.Join(e.Root, "cancelled")
	for name, script := range map[string]string{
		"sbatch":   "echo $$",
		"squeue":   fmt.Sprintf(`for arg; do grep -qsxF -e "$arg" %q && exit 0; done; echo 'PENDING|Resources'`, cancelled),
		"sacct":    "echo 'CANCELLED|0:0'",
		"scancel":  fmt.Sprintf(`echo "$*" >> %q`, cancelled),
		"scontrol": "exit 0",
	} {
		writeConfigFile(t, filepath.Join(bin, name), "#!/bin/sh\n"+script+"\n")
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	setBudget(t, e, "[budget.project]\nwall_hours = 0.001\n") // 3.6 seconds
	addSpendJob(e, marks, "running", 12)
	addSpendJob(e, marks, "queued1", 0, "-e", "slurm")
	addSpendJob(e, marks, "queued2", 0, "-e", "slurm")
	started := time.Now()
	shown := failsOnBudget(t, e)
	if took := time.Since(started); took > 50*time.Second {
		t.Errorf("the run took %v", took)
	}
	wantMarked(t, marks, "running")
	if strings.Count(shown, "not started: budget: project wall_hours") < 1 || !strings.Contains(shown, "failed: 2") {
		t.Errorf("show --failed does not give the two queued jobs the budget's error:\n%s", shown)
	}
	if data, _ := os.ReadFile(cancelled); len(strings.Fields(string(data))) != 2 {
		t.Errorf("scancel ran with %q, want each queued job once", data)
	}
	for _, job := range limitedJobs(t, e, e.Base, budgetProject, lastRunIn(t, e.Base, budgetProject)) {
		if job.Status != "success" && job.Status != "failed" {
			t.Errorf("job %s ended %s", job.ID, job.Status)
		}
	}
}

// An attempt without the count a budget needs stops new starts, whatever is
// left of the budget, until since leaves it out; --assume-gpus gives it.
func TestBudgetNeedsKnownCounts(t *testing.T) {
	covers(t, "RUN-56")
	e, marks := support.NewEnv(t), t.TempDir()
	setBudget(t, e, "[budget.project]\ngpu_hours = 100\n")
	addSpendJob(e, marks, "known", 0, "--assume-gpus", "2")
	e.MustRotari("run", "-p", budgetProject, "--quiet")
	addSpendJob(e, marks, "unknown", 0)
	e.MustRotari("run", "-p", budgetProject, "--quiet")
	addSpendJob(e, marks, "later", 0, "--assume-gpus", "0")
	refused := e.Rotari("run", "-p", budgetProject, "--quiet")
	for _, want := range []string{"project gpu_hours cannot be checked", "recorded no GPU count", "--assume-gpus", "set since"} {
		if refused.Code == 0 || !strings.Contains(refused.Stderr, want) {
			t.Errorf("want a refusal with %q: %v", want, refused)
		}
	}
	wantMarked(t, marks, "known unknown")
	time.Sleep(1100 * time.Millisecond)
	setBudget(t, e, fmt.Sprintf("[budget.project]\ngpu_hours = 100\nsince = %q\n", time.Now().UTC().Format(time.RFC3339)))
	time.Sleep(1100 * time.Millisecond)
	e.MustRotari("run", "-p", budgetProject, "--quiet")
	wantMarked(t, marks, "known later unknown")
}

// Budgets bind the jobs of their level, tag value, and window: a tag budget
// used up by one value leaves other values and untagged jobs alone, and warns
// first; a run's own budget counts only that run; every task of a native
// array counts.
func TestBudgetScopes(t *testing.T) {
	covers(t, "RUN-56", "RES-43")
	t.Run("tag", func(t *testing.T) {
		e, marks := support.NewEnv(t), t.TempDir()
		writeConfigFile(t, filepath.Join(e.Base, "config.toml"), "[budget.basedir.tag.idea.per.\"7d\"]\nattempts = 1\n")
		addSpendJob(e, marks, "x1", 0, "--tag", "idea=x")
		e.MustRotari("run", "-p", budgetProject, "--quiet")
		addSpendJob(e, marks, "x2", 0, "--tag", "idea=x")
		addSpendJob(e, marks, "y1", 0, "--tag", "idea=y")
		addSpendJob(e, marks, "plain", 0)
		preview := e.MustRotari("run", "-p", budgetProject, "--dry-run")
		if text := preview.Stdout + preview.Stderr; !strings.Contains(text, "1 of the 3 jobs to run will fail without starting: usage budget: basedir attempts for idea=x in 7d is used up (1 of 1") {
			t.Errorf("the preview does not warn of the job the budget stops:\n%s", text)
		}
		failsOnBudget(t, e)
		wantMarked(t, marks, "plain x1 y1")
	})
	t.Run("run", func(t *testing.T) {
		e, marks := support.NewEnv(t), t.TempDir()
		setBudget(t, e, "[budget.run]\nattempts = 1\n")
		for _, round := range []string{"a", "b"} {
			addSpendJob(e, marks, round+"1", 0)
			addSpendJob(e, marks, round+"2", 0)
			failsOnBudget(t, e, "--local-concurrency", "1")
		}
		wantMarked(t, marks, "a1 b1")
	})
	t.Run("array", func(t *testing.T) {
		e, marks := support.NewEnv(t), t.TempDir()
		gate, submitted := filepath.Join(e.Root, "gate"), filepath.Join(e.Root, "submitted")
		useFakeSlurm(t, e, gate, submitted)
		setBudget(t, e, "[budget.project]\nattempts = 2\n")
		addSpendJob(e, marks, "array", 0, "-e", "slurm", "--array", "1-5")
		writeConfigFile(t, gate, "")
		if shown := failsOnBudget(t, e); !strings.Contains(shown, "failed: 3") {
			t.Errorf("want three of the five tasks kept from starting:\n%s", shown)
		}
		if got := len(strings.Fields(markedJobs(t, submitted))); got != 1 {
			t.Errorf("%d Slurm submissions, want the two tasks in one array", got)
		}
	})
}

// A run continued after its supervisor died keeps its own budget, and counts
// the attempt it takes over once: of three jobs, a budget of two attempts
// still lets the second start and not the third.
func TestBudgetHoldsInAContinuedRun(t *testing.T) {
	covers(t, "RUN-56")
	for _, level := range []string{"run", "project"} {
		t.Run(level, func(t *testing.T) {
			e, marks := support.NewEnv(t), t.TempDir()
			setBudget(t, e, "[budget."+level+"]\nattempts = 2\n")
			addSpendJob(e, marks, "a", 6)
			addSpendJob(e, marks, "b", 0)
			addSpendJob(e, marks, "c", 0)
			e.MustRotari("run", "-p", budgetProject, "--async", "--local-concurrency", "1")
			runID := lastRunIn(t, e.Base, budgetProject)
			support.WaitUntil(t, 15*time.Second, func() (bool, string) {
				return markedJobs(t, marks) == "a", "the first job did not start"
			})
			support.KillSupervisors(t, e.Root)
			support.WaitForInterrupted(t, e, budgetProject)
			e.MustRotari("continue", "-p", budgetProject, "--run-id", runID, "--async")
			support.WaitUntil(t, 40*time.Second, func() (bool, string) {
				state := e.RunLifecycle(budgetProject, runID)
				return state == "failed", "continued run lifecycle is " + state
			})
			wantMarked(t, marks, "a b")
			shown := e.MustRotari("show", "-p", budgetProject, "--failed").Stdout
			if !strings.Contains(shown, "not started: budget: "+level+" attempts is used up") {
				t.Errorf("show --failed lacks the budget's error:\n%s", shown)
			}
		})
	}
}

// A budget is read only where every run it counts reads it, and one that is
// not valid, or not placed there, starts nothing.
func TestBudgetConfigIsCheckedWhereItIsSet(t *testing.T) {
	covers(t, "RES-43")
	for name, test := range map[string]struct{ file, content, want string }{
		"level in a wider file's place": {"projects/" + budgetProject + "/config.toml", "[budget.basedir]\nattempts = 1\n", "[budget.basedir] belongs in the global or basedir config"},
		"--config":                      {"other.toml", "[budget.project]\nattempts = 1\n", "[budget.project] belongs in the global, basedir, or project config"},
		"unknown key":                   {"config.toml", "[budget.project]\ngpu_hour = 1\n", "unknown key budget.project.gpu_hour"},
		"no amount":                     {"config.toml", "[budget.project]\ngpu_hours = 0\n", "must be a positive number"},
		"window":                        {"config.toml", "[budget.project.per.weekly]\ngpu_hours = 1\n", "invalid window"},
		"on_limit":                      {"config.toml", "[budget.project]\ngpu_hours = 1\non_limit = \"wait\"\n", "on_limit must be"},
		"since":                         {"config.toml", "[budget.project]\ngpu_hours = 1\nsince = \"soon\"\n", "must be a quoted date"},
	} {
		t.Run(name, func(t *testing.T) {
			e, marks := support.NewEnv(t), t.TempDir()
			addSpendJob(e, marks, "job", 0)
			path := filepath.Join(e.Base, filepath.FromSlash(test.file))
			writeConfigFile(t, path, test.content)
			args := []string{"run", "-p", budgetProject, "--quiet"}
			if name == "--config" {
				args = append(args, "--config", path)
			}
			if run := e.Rotari(args...); run.Code == 0 || !strings.Contains(run.Stderr, test.want) {
				t.Errorf("want a refusal with %q: %v", test.want, run)
			}
			wantMarked(t, marks, "")
		})
	}
}
