package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

type readableAttempt struct {
	Hosts        []string `json:"hosts"`
	StartedAt    string   `json:"started_at"`
	Message      string   `json:"message"`
	FailureKinds []string `json:"failure_kinds"`
}

type readableShown struct {
	RunID string `json:"run_id"`
	Jobs  []struct {
		Job struct {
			ID              string   `json:"id"`
			Name            string   `json:"name"`
			RequireReadable []string `json:"require_readable"`
		} `json:"job"`
		Attempts []readableAttempt `json:"attempts"`
	} `json:"jobs"`
	Queue struct {
		Commands []struct {
			ID              string   `json:"id"`
			RequireReadable []string `json:"require_readable"`
		} `json:"commands"`
	} `json:"commands"`
}

// queuedRequireReadable returns the require_readable paths of a queued job.
func queuedRequireReadable(t *testing.T, e *support.Env, project, id string) []string {
	t.Helper()
	for _, command := range showReadable(t, e, "-p", project).Queue.Commands {
		if command.ID == id {
			return command.RequireReadable
		}
	}
	t.Fatalf("job %s is not queued", id)
	return nil
}

func showReadable(t *testing.T, e *support.Env, args ...string) readableShown {
	t.Helper()
	var shown readableShown
	output := e.MustRotari(append([]string{"show", "--json"}, args...)...).Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	return shown
}

func mustHostname(t *testing.T) string {
	t.Helper()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	return host
}

func assertNotCreated(t *testing.T, path, why string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("%s: %s exists (stat err: %v), want the command never run", why, path, err)
	}
}

// TestRequiredReadablePathsAreCheckedOnTheNodeBeforeTheCommand: a job whose
// --require-readable path is missing fails with exit code 1 before its
// command runs, on every attempt and every array task, with the host and
// the error recorded and the wrapper's line in its log; a job whose paths,
// relative or absolute, are readable runs. lineage groups the failures as
// unreadable_path with their hosts and names the hosts to exclude.
func TestRequiredReadablePathsAreCheckedOnTheNodeBeforeTheCommand(t *testing.T) {
	covers(t, "RUN-42", "RES-40")
	e := support.NewEnv(t)
	const project = "readable"
	host := mustHostname(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "data", "input.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(e.Root, "not mounted", "it's $HOME")
	ran := filepath.Join(e.Root, "ran")
	in := e.In(work)
	in.MustRotari("add", "-p", project, "--job-name", "reads", "--require-readable", "data/input.txt", "--require-readable", filepath.Join(work, "data"), "--", "touch", ran+"-reads")
	needsShared := support.AddedJobID(t, in.MustRotari("add", "-p", project, "--job-name", "needs-shared", "--retry", "1", "--require-readable", "data/input.txt", "--require-readable", missing, "--", "touch", ran+"-shared"))
	array := support.AddedJobID(t, in.MustRotari("add", "-p", project, "--job-name", "tasks", "--array", "1-2", "--require-readable", missing, "--", "sh", "-c", `touch "$0-$ROTARI_ARRAY_TASK_ID"`, ran+"-task"))

	if got := queuedRequireReadable(t, e, project, needsShared); !slices.Equal(got, []string{"data/input.txt", missing}) {
		t.Errorf("queued require_readable = %q, want the paths as given", got)
	}

	if run := in.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run with an unreadable path: %s", run)
	}
	if _, err := os.Stat(ran + "-reads"); err != nil {
		t.Errorf("the job with readable paths did not run: %v", err)
	}
	assertNotCreated(t, ran+"-shared", "unreadable path")
	assertNotCreated(t, ran+"-task-1", "array task 1")
	assertNotCreated(t, ran+"-task-2", "array task 2")

	wantError := "required path not readable on " + host + ": " + missing
	shown := showReadable(t, e, "-p", project)
	failed := map[string]bool{}
	for _, job := range shown.Jobs {
		if job.Job.Name == "reads" {
			continue
		}
		failed[job.Job.ID] = true
		attempts := len(job.Attempts)
		if job.Job.ID == needsShared && attempts != 2 {
			t.Errorf("%s has %d attempts, want 2 with its retry", job.Job.ID, attempts)
		}
		// Every attempt, the older one included, names its host, start, and error.
		for _, attempt := range job.Attempts {
			if !slices.Equal(attempt.Hosts, []string{host}) || attempt.StartedAt == "" || attempt.Message != wantError || !slices.Equal(attempt.FailureKinds, []string{"unreadable_path"}) {
				t.Errorf("%s attempt = %+v, want host %s, a start time, error %q, and kind unreadable_path", job.Job.ID, attempt, host, wantError)
			}
		}
	}
	if !failed[needsShared] || !failed[array+"-1"] || !failed[array+"-2"] {
		t.Fatalf("show --json jobs = %v, want %s and both tasks of %s", failed, needsShared, array)
	}

	text := e.MustRotari("show", "-p", project, "-j", needsShared).Stdout
	for _, want := range []string{
		"Require readable: data/input.txt, " + missing,
		"failed (exit 1, unreadable_path)",
		"Required path not readable on the node",
		"rotari: required path is not readable on " + host + ": " + missing,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("show -j lacks %q:\n%s", want, text)
		}
	}

	var lineage struct {
		Failures []struct {
			Kind       string `json:"kind"`
			Suggestion string `json:"suggestion"`
			Count      int    `json:"count"`
			Hosts      []struct {
				Host  string `json:"host"`
				Count int    `json:"count"`
			} `json:"hosts"`
		} `json:"failures"`
	}
	output := e.MustRotari("lineage", "-p", project, "--json", shown.RunID).Stdout
	if err := json.Unmarshal([]byte(output), &lineage); err != nil {
		t.Fatalf("lineage --json: %v\n%s", err, output)
	}
	exclude := "--executor-option=--exclude=" + host
	if len(lineage.Failures) != 1 || lineage.Failures[0].Kind != "unreadable_path" || lineage.Failures[0].Count != 3 ||
		len(lineage.Failures[0].Hosts) != 1 || lineage.Failures[0].Hosts[0].Host != host || !strings.Contains(lineage.Failures[0].Suggestion, exclude) {
		t.Errorf("lineage failures = %+v, want one unreadable_path group of 3 on %s suggesting %s", lineage.Failures, host, exclude)
	}
	text = e.MustRotari("lineage", "-p", project, shown.RunID).Stdout
	for _, want := range []string{"3 unreadable_path (exit 1)", "hosts: " + host, exclude} {
		if !strings.Contains(text, want) {
			t.Errorf("lineage lacks %q:\n%s", want, text)
		}
	}
	for _, selector := range []string{"--filter-failure-kind", "--filter-failure-cause"} {
		listed := e.MustRotari("retry", "-p", project, selector, "unreadable_path", "--dry-run").Stdout
		if !strings.Contains(listed, "needs-shared") || strings.Contains(listed, "reads") {
			t.Errorf("retry %s unreadable_path --dry-run:\n%s", selector, listed)
		}
	}
}

// TestRequiredReadablePathsAreEditedAndKept: change replaces or clears the
// paths, a manifest keeps them, and invalid paths are refused unchanged.
func TestRequiredReadablePathsAreEditedAndKept(t *testing.T) {
	covers(t, "RUN-42")
	e := support.NewEnv(t)
	const project = "edit"
	id := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--require-readable", "/shared/a", "--require-readable", "~/b", "--", "true"))
	paths := func() []string {
		t.Helper()
		return queuedRequireReadable(t, e, project, id)
	}
	if got := paths(); !slices.Equal(got, []string{"/shared/a", "~/b"}) {
		t.Fatalf("added paths = %q, want them literal", got)
	}
	for _, refused := range [][]string{
		{"add", "-p", project, "--require-readable", "", "--", "true"},
		{"add", "-p", project, "--require-readable", "a\nb", "--", "true"},
		{"change", "-p", project, "-j", id, "--require-readable", ""},
		{"change", "-p", project, "-j", id, "--require-readable", "/x", "--clear-require-readable"},
	} {
		if r := e.Rotari(refused...); r.Code == 0 {
			t.Errorf("%q succeeded: %s", refused, r)
		}
	}
	if got := paths(); !slices.Equal(got, []string{"/shared/a", "~/b"}) {
		t.Fatalf("refused edits changed the paths to %q", got)
	}
	e.MustRotari("change", "-p", project, "-j", id, "--require-readable", "/shared/c")
	if got := paths(); !slices.Equal(got, []string{"/shared/c"}) {
		t.Fatalf("changed paths = %q, want the given path to replace them", got)
	}
	manifest := filepath.Join(e.Root, "jobs.yaml")
	e.MustRotari("export", project, manifest)
	if data, err := os.ReadFile(manifest); err != nil || !strings.Contains(string(data), "require_readable") {
		t.Fatalf("manifest lacks require_readable (%v):\n%s", err, data)
	}
	e.MustRotari("import", "--overwrite", manifest, project)
	imported := showReadable(t, e, "-p", project).Queue.Commands
	if len(imported) != 1 || !slices.Equal(imported[0].RequireReadable, []string{"/shared/c"}) {
		t.Fatalf("imported queue = %+v, want the one job with its path", imported)
	}
	id = imported[0].ID
	e.MustRotari("change", "-p", project, "-j", id, "--clear-require-readable")
	if got := paths(); len(got) != 0 {
		t.Fatalf("cleared paths = %q", got)
	}
}

// TestInaccessibleWorkingDirectoryIsRecordedWithItsHost: a working
// directory that is gone when the job starts fails the attempt with its
// host, start time, and error recorded, as unreadable_path, without
// running the command.
func TestInaccessibleWorkingDirectoryIsRecordedWithItsHost(t *testing.T) {
	covers(t, "RUN-43")
	e := support.NewEnv(t)
	const project = "workdir"
	host := mustHostname(t)
	gone := filepath.Join(e.Root, "gone")
	if err := os.Mkdir(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(e.Root, "ran")
	// The run checks the directory before it starts; the first job removes
	// it before the second starts there.
	e.MustRotari("add", "-p", project, "--job-name", "remove", "--", "rmdir", gone)
	id := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "inside", "--depends-on", "remove", "--working-directory", gone, "--", "touch", ran))
	if run := e.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run in a removed working directory: %s", run)
	}
	assertNotCreated(t, ran, "inaccessible working directory")
	wantError := "working directory not accessible on " + host + ": " + gone
	for _, job := range showReadable(t, e, "-p", project).Jobs {
		if job.Job.ID != id {
			continue
		}
		if len(job.Attempts) != 1 {
			t.Fatalf("attempts = %+v", job.Attempts)
		}
		if attempt := job.Attempts[0]; !slices.Equal(attempt.Hosts, []string{host}) || attempt.StartedAt == "" || attempt.Message != wantError || !slices.Equal(attempt.FailureKinds, []string{"unreadable_path"}) {
			t.Errorf("attempt = %+v, want host %s, a start time, error %q, and kind unreadable_path", attempt, host, wantError)
		}
	}
	if text := e.MustRotari("show", "-p", project, "-j", id).Stdout; !strings.Contains(text, "rotari: working directory is not accessible on "+host+": "+gone) {
		t.Errorf("show -j lacks the wrapper's line:\n%s", text)
	}
}

// fakeRunningSlurm puts sbatch, squeue, and sacct on PATH. sbatch runs the
// wrapper at once on this host, each task of an array with its
// SLURM_ARRAY_TASK_ID, and prints a job ID; squeue and sacct know nothing,
// so rotari reads each result from the wrapper's status.
func fakeRunningSlurm(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	scripts := map[string]string{
		"sbatch": `#!/bin/sh
tasks=
for arg; do
  case $arg in --output=*) out=${arg#--output=} ;; --error=*) err=${arg#--error=} ;; --array=*) tasks=${arg#--array=} ;; esac
  last=$arg
done
if [ -n "$tasks" ]; then
  i=${tasks%-*}
  while [ "$i" -le "${tasks#*-}" ]; do
    SLURM_ARRAY_JOB_ID=4242 SLURM_ARRAY_TASK_ID=$i SLURM_JOB_ID=$((4242 + i)) sh "$last" </dev/null
    i=$((i + 1))
  done
else
  sh "$last" >>"$out" 2>>"$err" </dev/null
fi
echo 4242
`,
		"squeue": "#!/bin/sh\n",
		"sacct":  "#!/bin/sh\n",
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// TestRequiredReadablePathsAreCheckedOnSlurmNodes: the Slurm wrapper and its
// array tasks make the same check on the node, recorded the same way.
func TestRequiredReadablePathsAreCheckedOnSlurmNodes(t *testing.T) {
	covers(t, "RUN-42", "RUN-43")
	e := support.NewEnv(t)
	cluster := e.WithVar("PATH", fakeRunningSlurm(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "cluster"
	host := mustHostname(t)
	missing := filepath.Join(e.Root, "shared", "data")
	ran := filepath.Join(e.Root, "ran")
	gone := filepath.Join(e.Root, "gone")
	if err := os.Mkdir(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "plain", "--require-readable", missing, "--", "touch", ran+"-plain")
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "tasks", "--array", "1-2", "--require-readable", missing, "--", "sh", "-c", `touch "$0-$ROTARI_ARRAY_TASK_ID"`, ran+"-task")
	cluster.MustRotari("add", "-p", project, "--job-name", "remove", "--", "rmdir", gone)
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "inside", "--depends-on", "remove", "--working-directory", gone, "--", "touch", ran+"-inside")
	if run := cluster.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("Slurm run with unreadable paths: %s", run)
	}
	for _, name := range []string{"plain", "task-1", "task-2", "inside"} {
		assertNotCreated(t, ran+"-"+name, name)
	}
	checked := 0
	for _, job := range showReadable(t, e, "-p", project).Jobs {
		if job.Job.Name == "remove" {
			continue
		}
		checked++
		wantError := "required path not readable on " + host + ": " + missing
		if job.Job.Name == "inside" {
			wantError = "working directory not accessible on " + host + ": " + gone
		}
		if len(job.Attempts) != 1 {
			t.Errorf("%s attempts = %+v", job.Job.ID, job.Attempts)
			continue
		}
		if attempt := job.Attempts[0]; !slices.Equal(attempt.Hosts, []string{host}) || attempt.StartedAt == "" || attempt.Message != wantError || !slices.Equal(attempt.FailureKinds, []string{"unreadable_path"}) {
			t.Errorf("%s attempt = %+v, want host %s, a start time, error %q, and kind unreadable_path", job.Job.ID, attempt, host, wantError)
		}
	}
	if checked != 4 {
		t.Fatalf("checked %d Slurm jobs, want the plain job, two tasks, and the job in a removed directory", checked)
	}
}

// TestSlurmHostSuggestionsExcludeNodesBySlurmName: under Slurm the wrapper
// records SLURMD_NODENAME beside the hostname, and lineage excludes the
// node by that name, which sbatch --exclude takes where the hostname is a
// fully qualified name it rejects, while it still names and filters the
// host as recorded.
func TestSlurmHostSuggestionsExcludeNodesBySlurmName(t *testing.T) {
	covers(t, "RES-40")
	e := support.NewEnv(t)
	const node = "conformance-node7"
	cluster := e.WithVar("PATH", fakeRunningSlurm(t)+string(os.PathListSeparator)+os.Getenv("PATH")).WithVar("SLURMD_NODENAME", node)
	const project = "named"
	host := mustHostname(t)
	if host == node {
		t.Fatalf("hostname %q equals the test's node name", host)
	}
	missing := filepath.Join(e.Root, "shared", "data")
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "plain", "--require-readable", missing, "--", "true")
	cluster.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "tasks", "--array", "1-2", "--require-readable", missing, "--", "true")
	if run := cluster.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("Slurm run with unreadable paths: %s", run)
	}
	runID := showReadable(t, e, "-p", project).RunID
	var lineage struct {
		Failures []struct {
			Kind       string `json:"kind"`
			Suggestion string `json:"suggestion"`
			Hosts      []struct {
				Host string `json:"host"`
			} `json:"hosts"`
		} `json:"failures"`
	}
	output := e.MustRotari("lineage", "-p", project, "--json", runID).Stdout
	if err := json.Unmarshal([]byte(output), &lineage); err != nil {
		t.Fatalf("lineage --json: %v\n%s", err, output)
	}
	exclude := "--executor-option=--exclude=" + node + ","
	if len(lineage.Failures) != 1 || lineage.Failures[0].Kind != "unreadable_path" || len(lineage.Failures[0].Hosts) != 1 || lineage.Failures[0].Hosts[0].Host != host ||
		!strings.Contains(lineage.Failures[0].Suggestion, "on "+host+",") || !strings.Contains(lineage.Failures[0].Suggestion, exclude) || strings.Contains(lineage.Failures[0].Suggestion, "--exclude="+host) {
		t.Errorf("lineage failures = %+v, want host %s named and excluded as %s", lineage.Failures, host, node)
	}
	if text := e.MustRotari("lineage", "-p", project, runID).Stdout; !strings.Contains(text, exclude) {
		t.Errorf("lineage text lacks %q:\n%s", exclude, text)
	}
	if listed := e.MustRotari("retry", "-p", project, "--filter-host", host, "--dry-run").Stdout; !strings.Contains(listed, "plain") || !strings.Contains(listed, "tasks") {
		t.Errorf("retry --filter-host %s --dry-run does not select the jobs:\n%s", host, listed)
	}
}
