package lifecycle

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// gatedScript waits until the file its first argument names exists.
const gatedScript = `until test -f "$1"; do sleep 0.05; done`

// Kinds of jobs in the limit cases.
const (
	quickJob = "quick" // a local job that touches its marker and ends
	gatedJob = "gated" // a local job that runs until the gate opens
	slurmJob = "slurm" // a fake Slurm job that runs until the gate opens
)

type limitCaseJob struct {
	name string
	kind string
	tags []string
	// held is the wait reason the job is held with once its run starts;
	// without it the job starts: a quick job succeeds, a gated or Slurm
	// job is running.
	held string
	// cancel cancels the job while it is held.
	cancel bool
	// array makes the job a Slurm array of that many tasks.
	array int
}

type limitCaseRun struct {
	// base is the basedir under the test root, empty for the default.
	base    string
	project string
	args    []string
	jobs    []limitCaseJob
}

type limitCase struct {
	name string
	// files are config files by path under the test root, written first.
	files map[string]string
	runs  []limitCaseRun
	// status lists text `rotari status -b BASE` prints while the runs
	// wait, by basedir as limitCaseRun.base names it; {root} is the test
	// root.
	status map[string][]string
	// submitted is how many Slurm submissions there are while the runs
	// wait, when set.
	submitted int
	// web checks that the Web API gives the held jobs of the default
	// basedir their waits.
	web bool
}

type limitedJob struct {
	ID     string `json:"job_id"`
	Status string `json:"status"`
	Wait   string `json:"wait_reason"`
}

func writeConfigFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// lastRunIn returns the ID of the last run of project in base.
func lastRunIn(t *testing.T, base, project string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(base, "projects", project, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		LastRunID string `json:"last_run_id"`
	}
	if err := json.Unmarshal(data, &meta); err != nil || meta.LastRunID == "" {
		t.Fatalf("meta.json of %s: %s, %v", project, data, err)
	}
	return meta.LastRunID
}

// limitedJobs returns the jobs of a run by ID, as show --json gives them.
func limitedJobs(t *testing.T, e *support.Env, base, project, runID string) map[string]limitedJob {
	t.Helper()
	var shown struct {
		Jobs []limitedJob `json:"jobs"`
	}
	out := e.MustRotari("show", "-b", base, "-p", project, "-r", runID, "--json").Stdout
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("show --json: %v: %s", err, out)
	}
	jobs := make(map[string]limitedJob, len(shown.Jobs))
	for _, job := range shown.Jobs {
		jobs[job.ID] = job
	}
	return jobs
}

// limitCounts are the counts of one level in status --json.
type limitCounts struct {
	Running struct {
		Total int `json:"total"`
	} `json:"running"`
	Error string `json:"error"`
}

// countedLimits returns the counts of each level status --json gives for
// base, by level name ("project NAME" for a project).
func countedLimits(t *testing.T, e *support.Env, base string) map[string]limitCounts {
	t.Helper()
	var status struct {
		Limits struct {
			Global   *limitCounts            `json:"global"`
			BaseDir  *limitCounts            `json:"basedir"`
			Projects map[string]*limitCounts `json:"projects"`
		} `json:"limits"`
	}
	out := e.MustRotari("status", "-b", base, "--json").Stdout
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		t.Fatalf("status --json: %v: %s", err, out)
	}
	levels := map[string]limitCounts{}
	if status.Limits.Global != nil {
		levels["global"] = *status.Limits.Global
	}
	if status.Limits.BaseDir != nil {
		levels["basedir"] = *status.Limits.BaseDir
	}
	for name, level := range status.Limits.Projects {
		levels["project "+name] = *level
	}
	return levels
}

// useFakeSlurm puts a Slurm on PATH whose jobs run until gate exists and
// then complete; each submission leaves a file in submitted.
func useFakeSlurm(t *testing.T, e *support.Env, gate, submitted string) {
	t.Helper()
	bin := filepath.Join(e.Root, "scheduler-bin")
	for name, script := range map[string]string{
		"sbatch":   fmt.Sprintf(`: > %q/$$; echo $$`, submitted),
		"squeue":   fmt.Sprintf(`if [ ! -f %q ]; then echo 'RUNNING|None'; fi`, gate),
		"sacct":    fmt.Sprintf(`if [ -f %q ]; then echo 'COMPLETED|0:0'; else echo 'RUNNING|0:0'; fi`, gate),
		"scancel":  "exit 0",
		"scontrol": "exit 0",
	} {
		writeConfigFile(t, filepath.Join(bin, name), "#!/bin/sh\n"+script+"\n")
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(submitted, 0o755); err != nil {
		t.Fatal(err)
	}
	e.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestConcurrencyLimitsHoldOnlyTheJobsTheyApplyTo starts runs, in order,
// in one or two basedirs under the limits of each case, and checks that
// each job a limit has no room for waits, named by that limit, while the
// others start; that status counts them; and that, once the running jobs
// end, every held job runs, except one cancelled while held.
func TestConcurrencyLimitsHoldOnlyTheJobsTheyApplyTo(t *testing.T) {
	covers(t, "RUN-38", "RUN-45")
	const globalConfig = "config/rotari/config.toml"
	for _, test := range []limitCase{
		{
			name: "global total across basedirs, also with --config",
			files: map[string]string{
				globalConfig:        "[concurrency.global]\ntotal = 1\n",
				"other/config.toml": "[concurrency.basedir]\ntotal = 5\n",
				"plain.toml":        "[run]\nretry = 0\n",
			},
			runs: []limitCaseRun{
				{project: "first", jobs: []limitCaseJob{{name: "a", kind: gatedJob}}},
				{base: "other", project: "second", args: []string{"--config", "{root}/plain.toml"}, jobs: []limitCaseJob{
					{name: "b", kind: quickJob, held: "global total limit (1/1)"},
					{name: "c", kind: quickJob, held: "global total limit (1/1)", cancel: true},
				}},
			},
			status: map[string][]string{"other": {
				"Limits:",
				"  global: total 1/1 (from {root}/" + globalConfig + ")",
				"  basedir: total 0/5 (from {root}/other/config.toml)",
			}},
		},
		{
			name:  "basedir total, not in another basedir",
			files: map[string]string{"base/config.toml": "[concurrency.basedir]\ntotal = 1\n"},
			runs: []limitCaseRun{
				{project: "one", jobs: []limitCaseJob{{name: "a", kind: gatedJob}}},
				{project: "two", jobs: []limitCaseJob{{name: "b", kind: quickJob, held: "basedir total limit (1/1)"}}},
				{base: "other", project: "three", jobs: []limitCaseJob{{name: "c", kind: quickJob}}},
			},
			status: map[string][]string{"": {"  basedir: total 1/1 (from {root}/base/config.toml)"}},
		},
		{
			name:  "project total, not in another project",
			files: map[string]string{"base/projects/p/config.toml": "[concurrency.project]\ntotal = 1\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{{name: "a", kind: gatedJob}}},
				{project: "p", jobs: []limitCaseJob{{name: "b", kind: quickJob, held: "project total limit (1/1)"}}},
				{project: "q", jobs: []limitCaseJob{{name: "c", kind: quickJob}}},
			},
			status: map[string][]string{"": {"  project p: total 1/1 (from {root}/base/projects/p/config.toml)"}},
		},
		{
			name: "run tag limit, not across runs",
			runs: []limitCaseRun{
				{project: "p", args: []string{"--tag-concurrency", "idea=1"}, jobs: []limitCaseJob{
					{name: "a", kind: gatedJob, tags: []string{"idea=foo"}},
					{name: "b", kind: quickJob, tags: []string{"idea=foo"}, held: "run tag limit idea=foo (1/1)"},
					{name: "c", kind: quickJob, tags: []string{"idea=bar"}},
					{name: "d", kind: quickJob},
				}},
				{project: "p", jobs: []limitCaseJob{{name: "e", kind: quickJob, tags: []string{"idea=foo"}}}},
			},
		},
		{
			name:  "run total from [concurrency.run]",
			files: map[string]string{"base/projects/p/config.toml": "[concurrency.run]\ntotal = 1\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{
					{name: "a", kind: gatedJob},
					{name: "b", kind: quickJob, held: "run total limit (1/1)"},
				}},
				{project: "p", args: []string{"--total-concurrency", "2"}, jobs: []limitCaseJob{{name: "c", kind: quickJob}}},
			},
		},
		{
			name:  "basedir tag limit across runs",
			files: map[string]string{"base/config.toml": "[concurrency.basedir]\ntag.idea = 1\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{{name: "a", kind: gatedJob, tags: []string{"idea=foo"}}}},
				{project: "q", jobs: []limitCaseJob{
					{name: "b", kind: quickJob, tags: []string{"idea=foo"}, held: "basedir tag limit idea=foo (1/1)"},
					{name: "c", kind: quickJob, tags: []string{"idea=bar"}},
					{name: "d", kind: quickJob},
				}},
			},
			status: map[string][]string{"": {"  basedir: tag idea 1 each: foo 1 (from {root}/base/config.toml)"}},
			web:    true,
		},
		{
			name:  "project local limit, not for Slurm",
			files: map[string]string{"base/projects/p/config.toml": "[concurrency.project]\nlocal = 1\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{
					{name: "a", kind: gatedJob},
					{name: "b", kind: quickJob, held: "project local limit (1/1)"},
					{name: "c", kind: slurmJob},
				}},
			},
			status:    map[string][]string{"": {"  project p: local 1/1 (from {root}/base/projects/p/config.toml)"}},
			submitted: 1,
		},
		{
			name:  "basedir batch limit of each scheduler, array tasks one by one",
			files: map[string]string{"base/config.toml": "[concurrency.basedir]\nbatch = 2\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{{name: "a", kind: slurmJob, array: 3}, {name: "b", kind: gatedJob}}},
				{project: "q", jobs: []limitCaseJob{{name: "c", kind: slurmJob, held: "basedir slurm limit (2/2)"}}},
			},
			status:    map[string][]string{"": {"  basedir: batch 2 each: slurm 2 (from {root}/base/config.toml)"}},
			submitted: 2,
		},
		{
			name: "levels together, the widest named",
			files: map[string]string{
				"base/config.toml":            "[concurrency.basedir]\ntotal = 2\n",
				"base/projects/p/config.toml": "[concurrency.project]\ntag.idea = 1\n",
			},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{{name: "a", kind: gatedJob, tags: []string{"idea=foo"}}}},
				{project: "p", jobs: []limitCaseJob{{name: "b", kind: quickJob, tags: []string{"idea=foo"}, held: "project tag limit idea=foo (1/1)"}}},
				{project: "q", jobs: []limitCaseJob{{name: "c", kind: gatedJob, tags: []string{"idea=foo"}}}},
				{project: "q", jobs: []limitCaseJob{{name: "d", kind: quickJob, held: "basedir total limit (2/2)"}}},
			},
			status: map[string][]string{"": {
				"  basedir: total 2/2 (from {root}/base/config.toml)",
				"  project p: tag idea 1 each: foo 1 (from {root}/base/projects/p/config.toml)",
			}},
		},
		{
			name:  "global config's basedir level in each basedir",
			files: map[string]string{globalConfig: "[concurrency.basedir]\ntotal = 1\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{{name: "a", kind: gatedJob}}},
				{project: "q", jobs: []limitCaseJob{{name: "b", kind: quickJob, held: "basedir total limit (1/1)"}}},
				{base: "other", project: "p", jobs: []limitCaseJob{{name: "c", kind: gatedJob}}},
				{base: "other", project: "q", jobs: []limitCaseJob{{name: "d", kind: quickJob, held: "basedir total limit (1/1)"}}},
			},
			status: map[string][]string{"other": {"  basedir: total 1/1 (from {root}/" + globalConfig + ")"}},
		},
		{
			name:  "run batch limit keeps its lane",
			files: map[string]string{"base/config.toml": "[concurrency.run]\nbatch = 1\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{
					{name: "a", kind: slurmJob},
					{name: "b", kind: slurmJob, held: "slurm concurrency limit (1/1)"},
					{name: "c", kind: gatedJob},
				}},
			},
			submitted: 1,
		},
		{
			name:  "[run] batch-concurrency keeps working",
			files: map[string]string{"base/projects/p/config.toml": "[run]\nbatch-concurrency = 1\n"},
			runs: []limitCaseRun{
				{project: "p", jobs: []limitCaseJob{
					{name: "a", kind: slurmJob},
					{name: "b", kind: slurmJob, held: "slurm concurrency limit (1/1)"},
				}},
			},
			submitted: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			runLimitCase(t, test)
		})
	}
}

func runLimitCase(t *testing.T, test limitCase) {
	e := support.NewEnv(t)
	expand := func(text string) string { return strings.ReplaceAll(text, "{root}", e.Root) }
	for path, content := range test.files {
		writeConfigFile(t, filepath.Join(e.Root, path), content)
	}
	gate := filepath.Join(e.Root, "release")
	submitted := filepath.Join(e.Root, "submitted")
	useFakeSlurm(t, e, gate, submitted)
	marker := func(name string) string { return filepath.Join(e.Root, name+".ran") }
	baseDir := func(base string) string {
		if base == "" {
			return e.Base
		}
		return filepath.Join(e.Root, base)
	}
	type started struct {
		limitCaseRun
		id  string
		ids map[string]string
	}
	var runs []started
	t.Cleanup(func() {
		_ = os.WriteFile(gate, nil, 0o600)
		bases := map[string]bool{}
		for _, run := range runs {
			base := baseDir(run.base)
			bases[base] = true
			e.Rotari("wait", "-b", base, "-p", run.project, "-r", run.id, "--timeout", "30s", "--quiet")
		}
		for base := range bases {
			result := e.Rotari("server", "shutdown", "-b", base)
			if result.Code != 0 && !strings.Contains(result.Stderr, "server is not running") {
				t.Errorf("stop supervisors in %s during cleanup: %s", base, result)
			}
		}
	})
	held := 0
	for _, run := range test.runs {
		base := baseDir(run.base)
		ids := map[string]string{}
		for _, job := range run.jobs {
			args := []string{"add", "-b", base, "-p", run.project, "--job-name", job.name}
			for _, tag := range job.tags {
				args = append(args, "--tag", tag)
			}
			switch job.kind {
			case quickJob:
				args = append(args, "--", "touch", marker(job.name))
			case gatedJob:
				args = append(args, "--", "sh", "-c", gatedScript, "gate", gate)
			case slurmJob:
				args = append(args, "-e", "slurm")
				if job.array > 0 {
					args = append(args, "--array", fmt.Sprintf("1-%d", job.array))
				}
				args = append(args, "--", "true")
			}
			ids[job.name] = support.AddedJobID(t, e.MustRotari(args...))
		}
		args := []string{"run", "-b", base, "-p", run.project, "--async", "--quiet"}
		for _, arg := range run.args {
			args = append(args, expand(arg))
		}
		e.MustRotari(args...)
		current := started{limitCaseRun: run, id: lastRunIn(t, base, run.project), ids: ids}
		runs = append(runs, current)
		support.WaitUntil(t, 20*time.Second, func() (bool, string) {
			jobs := limitedJobs(t, e, base, run.project, current.id)
			for _, job := range run.jobs {
				shown := jobs[ids[job.name]]
				switch {
				case job.array > 0:
					continue
				case job.held != "":
					if shown.Wait != job.held {
						return false, fmt.Sprintf("%s waits for %q, not %q (%s)", job.name, shown.Wait, job.held, shown.Status)
					}
				case job.kind == quickJob:
					if shown.Status != "success" {
						return false, fmt.Sprintf("%s is %s, waiting for %q", job.name, shown.Status, shown.Wait)
					}
				default:
					if !strings.HasPrefix(shown.Status, "running") {
						return false, fmt.Sprintf("%s is %s, waiting for %q", job.name, shown.Status, shown.Wait)
					}
				}
			}
			return true, ""
		})
		shown := e.MustRotari("show", "-b", base, "-p", run.project, "-r", current.id).Stdout
		for _, job := range run.jobs {
			if job.held == "" {
				continue
			}
			held++
			if !strings.Contains(shown, job.held) {
				t.Errorf("show does not name %s's limit %q:\n%s", job.name, job.held, shown)
			}
			if job.cancel {
				e.MustRotari("cancel", "-b", base, "-p", run.project, ids[job.name])
				support.WaitUntil(t, 15*time.Second, func() (bool, string) {
					status := limitedJobs(t, e, base, run.project, current.id)[ids[job.name]].Status
					return status == "cancelled", job.name + " is " + status
				})
			}
		}
	}
	if test.submitted > 0 {
		support.WaitUntil(t, 15*time.Second, func() (bool, string) {
			entries, _ := os.ReadDir(submitted)
			return len(entries) == test.submitted, fmt.Sprintf("%d Slurm submissions, want %d", len(entries), test.submitted)
		})
	}
	for base, wants := range test.status {
		status := e.MustRotari("status", "-b", baseDir(base)).Stdout
		for _, want := range wants {
			if !strings.Contains(status, expand(want)) {
				t.Errorf("status -b %s lacks %q:\n%s", baseDir(base), expand(want), status)
			}
		}
	}
	if test.web {
		checkWebWaits(t, e, runs[len(runs)-1].project, runs[len(runs)-1].id, runs[len(runs)-1].jobs, runs[len(runs)-1].ids)
	}
	// Held jobs have not run, and the Slurm jobs held were not submitted.
	time.Sleep(500 * time.Millisecond)
	for _, run := range runs {
		jobs := limitedJobs(t, e, baseDir(run.base), run.project, run.id)
		for _, job := range run.jobs {
			if job.held == "" || job.cancel {
				continue
			}
			// A later run can fill a wider level, which the wait then names.
			shown := jobs[run.ids[job.name]]
			if !strings.Contains(shown.Wait, " limit ") || job.kind == quickJob && fileExists(marker(job.name)) {
				t.Errorf("%s ran or stopped waiting while held: %+v", job.name, shown)
			}
		}
	}
	if entries, _ := os.ReadDir(submitted); test.submitted > 0 && len(entries) != test.submitted {
		t.Errorf("%d Slurm submissions while jobs were held, want %d", len(entries), test.submitted)
	}
	if held == 0 {
		t.Fatal("the case holds no job")
	}

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		e.Rotari("wait", "-b", baseDir(run.base), "-p", run.project, "-r", run.id, "--timeout", "60s", "--quiet")
		jobs := limitedJobs(t, e, baseDir(run.base), run.project, run.id)
		for _, job := range run.jobs {
			want := "success"
			if job.cancel {
				want = "cancelled"
			}
			ids := []string{run.ids[job.name]}
			if job.array > 0 {
				ids = nil
				for task := 1; task <= job.array; task++ {
					ids = append(ids, fmt.Sprintf("%s-%d", run.ids[job.name], task))
				}
			}
			for _, id := range ids {
				if got := jobs[id]; got.Status != want {
					t.Errorf("%s ended %q, want %s: %+v", id, got.Status, want, got)
				}
			}
			if job.kind == quickJob && fileExists(marker(job.name)) == job.cancel {
				t.Errorf("%s ran: %t, cancelled: %t", job.name, fileExists(marker(job.name)), job.cancel)
			}
		}
	}
	bases := map[string]bool{}
	for _, run := range runs {
		bases[baseDir(run.base)] = true
	}
	for base := range bases {
		for name, level := range countedLimits(t, e, base) {
			if level.Running.Total != 0 || level.Error != "" {
				t.Errorf("after the runs ended, %s of %s counts %d (%s)", name, base, level.Running.Total, level.Error)
			}
		}
	}
}

// checkWebWaits checks that /api/run gives each held job of a run of the
// default basedir its wait reason, as a rotari limit.
func checkWebWaits(t *testing.T, e *support.Env, project, runID string, jobs []limitCaseJob, ids map[string]string) {
	t.Helper()
	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + url.QueryEscape(project) + "&run_id=" + url.QueryEscape(runID))
	var detail struct {
		Jobs []struct {
			ID     string `json:"id"`
			Reason string `json:"wait_reason"`
			Wait   *struct {
				Kind string `json:"kind"`
			} `json:"wait"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	reasons := map[string]string{}
	for _, job := range detail.Jobs {
		reason := job.Reason
		if job.Wait == nil || job.Wait.Kind != "rotari_limit" {
			reason += " (not a rotari limit)"
		}
		reasons[job.ID] = reason
	}
	for _, job := range jobs {
		if job.held != "" && reasons[ids[job.name]] != job.held {
			t.Errorf("/api/run gives %s the wait %q, want %q", job.name, reasons[ids[job.name]], job.held)
		}
	}
}

// TestCrashedRunKeepsItsSlotsUntilUnlock kills the coordinators of runs
// whose jobs are counted by a basedir limit. A job that goes on and records
// a finished status frees its slot without unlock; a job killed with its
// coordinator never records one, so it stays counted and a later run waits,
// until unlock recovers the interrupted run.
func TestCrashedRunKeepsItsSlotsUntilUnlock(t *testing.T) {
	covers(t, "RUN-39")
	e := support.NewEnv(t)
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	writeConfigFile(t, filepath.Join(e.Base, "config.toml"), "[concurrency.basedir]\ntotal = 1\n")
	counted := func(want int) {
		t.Helper()
		support.WaitUntil(t, 15*time.Second, func() (bool, string) {
			levels := countedLimits(t, e, e.Base)
			return levels["basedir"].Running.Total == want, fmt.Sprintf("want %d counted: %+v", want, levels)
		})
	}
	// started waits until a crashed run's job runs, so that killing its
	// coordinator cannot keep it from starting.
	started := func() {
		t.Helper()
		support.WaitUntil(t, 15*time.Second, func() (bool, string) {
			return support.JobProcesses(t, e.Root, "") == 1, "the job has not started"
		})
		counted(1)
	}
	// later adds a job to project and runs it; the job waits for the
	// crashed run's slot.
	later := func(project string) (ran, run string) {
		t.Helper()
		ran = filepath.Join(e.Root, project+".ran")
		job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "touch", ran))
		e.MustRotari("run", "-p", project, "--async", "--quiet")
		run = e.LastRunID(project)
		t.Cleanup(func() { e.Rotari("wait", "-p", project, "-r", run, "--timeout", "15s", "--quiet") })
		support.WaitUntil(t, 15*time.Second, func() (bool, string) {
			shown := limitedJobs(t, e, e.Base, project, run)[job]
			return shown.Wait == "basedir total limit (1/1)", project + " waits for " + shown.Wait
		})
		time.Sleep(time.Second)
		if fileExists(ran) {
			t.Fatalf("%s ran while the crashed run's job was counted", project)
		}
		return ran, run
	}

	gate := filepath.Join(e.Root, "release")
	e.MustRotari("add", "-p", "finishing", "--", "sh", "-c", gatedScript, "gate", gate)
	e.MustRotari("run", "-p", "finishing", "--async", "--quiet")
	started()
	support.KillSupervisors(t, e.Root)
	support.WaitForInterrupted(t, e, "finishing")
	ran, run := later("after-finishing")
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("wait", "-p", "after-finishing", "-r", run, "--timeout", "30s", "--quiet")
	if !fileExists(ran) {
		t.Fatal("the waiting job did not run after the crashed run's job finished")
	}

	e.MustRotari("add", "-p", "killed", "--", "sleep", "300")
	e.MustRotari("run", "-p", "killed", "--async", "--quiet")
	killed := e.LastRunID("killed")
	started()
	support.KillStrays(t, e.Root)
	support.WaitForInterrupted(t, e, "killed")
	ran, run = later("after-killed")
	counted(1)
	e.MustRotari("unlock", "killed", "--run-id", killed)
	e.MustRotari("wait", "-p", "after-killed", "-r", run, "--timeout", "30s", "--quiet")
	if !fileExists(ran) {
		t.Fatal("the waiting job did not run after unlock")
	}
	counted(0)
}
