package lifecycle

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func gitRepo(t *testing.T, dir, script string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "job.sh"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "first")
	return git(t, dir, "rev-parse", "HEAD")
}

type recordedSource struct {
	Root      string `json:"root"`
	VCS       string `json:"vcs"`
	CommitID  string `json:"commit_id"`
	Dirty     bool   `json:"dirty"`
	Untracked int    `json:"untracked"`
}

func runSources(t *testing.T, e *support.Env, runID string) []recordedSource {
	t.Helper()
	var summary struct {
		Run struct {
			Sources []recordedSource `json:"sources"`
		} `json:"run"`
	}
	output := e.MustRotari("lineage", runID, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &summary); err != nil {
		t.Fatalf("lineage %s --json: %v\n%s", runID, err, output)
	}
	return summary.Run.Sources
}

// latestRun returns the project's latest run, the one show prints.
func latestRun(t *testing.T, e *support.Env, project string) string {
	t.Helper()
	var shown struct {
		RunID string `json:"run_id"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || shown.RunID == "" {
		t.Fatalf("show -p %s --json: %v\n%s", project, err, output)
	}
	return shown.RunID
}

// TestRunRecordsTheSourceItExecuted runs a failing job in one git repository
// and a passing job in another, commits a fix to the first, and retries. Each
// run records the commit of the repositories its executed jobs ran from; the
// retry, which carries the passing job, records only the first. show,
// lineage, and the Web API report the recorded commits, and lineage compares
// them.
func TestRunRecordsTheSourceItExecuted(t *testing.T) {
	covers(t, "RUN-15")
	e := support.NewEnv(t)
	fixed := filepath.Join(e.Root, "fixed")
	carried := filepath.Join(e.Root, "carried")
	firstCommit := gitRepo(t, fixed, "exit 3\n")
	carriedCommit := gitRepo(t, carried, "exit 0\n")
	fixedJob := support.AddedJobID(t, e.MustRotari("add", "-p", "src", "--job-name", "fixed", "--working-directory", fixed, "--", "sh", "job.sh"))
	e.MustRotari("add", "-p", "src", "--job-name", "carried", "--working-directory", carried, "--", "sh", "job.sh")
	e.RotariRun("run", "-p", "src", "--quiet")
	firstRun := latestRun(t, e, "src")

	sources := runSources(t, e, firstRun)
	if len(sources) != 2 || sources[0].Root != fixed || sources[0].CommitID != firstCommit || sources[1].Root != carried || sources[1].CommitID != carriedCommit || sources[0].Dirty || sources[0].VCS != "git" {
		t.Fatalf("first run sources = %+v, want %s at %s and %s at %s", sources, fixed, firstCommit, carried, carriedCommit)
	}

	if err := os.WriteFile(filepath.Join(fixed, "job.sh"), []byte("exit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, fixed, "commit", "-qam", "fix")
	secondCommit := git(t, fixed, "rev-parse", "HEAD")
	e.MustRotari("retry", "-p", "src", "--quiet")
	secondRun := latestRun(t, e, "src")
	sources = runSources(t, e, secondRun)
	if len(sources) != 1 || sources[0].Root != fixed || sources[0].CommitID != secondCommit {
		t.Fatalf("retry sources = %+v, want only %s at %s", sources, fixed, secondCommit)
	}

	short := func(id string) string { return id[:12] }
	runView := e.MustRotari("show", "-r", secondRun, "--no-pager").Stdout
	if !strings.Contains(runView, "Source: git "+short(secondCommit)+" (clean) in "+fixed) {
		t.Fatalf("show for the retry does not name its source:\n%s", runView)
	}
	jobView := e.MustRotari("show", "-r", secondRun, "-j", fixedJob, "--no-pager").Stdout
	if !strings.Contains(jobView, "Source: git "+short(secondCommit)+" (clean) in "+fixed) {
		t.Fatalf("show -j does not name the job's source:\n%s", jobView)
	}
	comparison := e.MustRotari("lineage", firstRun, secondRun).Stdout
	for _, want := range []string{
		"Source: changed git " + short(firstCommit) + " (clean) -> git " + short(secondCommit) + " (clean) in " + fixed,
		"Source: unknown git " + short(carriedCommit) + " (clean) -> not recorded in " + carried,
	} {
		if !strings.Contains(comparison, want) {
			t.Fatalf("lineage comparison lacks %q:\n%s", want, comparison)
		}
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=src&run_id=" + url.QueryEscape(secondRun))
	if response.Status != 200 {
		t.Fatalf("GET run: status %d: %s", response.Status, response.Body)
	}
	var detail struct {
		Sources      []recordedSource `json:"sources"`
		SourceLabels []string         `json:"source_labels"`
	}
	if err := json.Unmarshal([]byte(response.Body), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Sources) != 1 || detail.Sources[0].CommitID != secondCommit || len(detail.SourceLabels) != 1 || detail.SourceLabels[0] != "git "+short(secondCommit)+" (clean) in "+fixed {
		t.Fatalf("Web run sources = %+v, labels %q", detail.Sources, detail.SourceLabels)
	}
}

// TestRunRecordsUncommittedGitChanges adds an untracked script, then edits
// a tracked file without committing. The run records the untracked path
// apart from tracked changes: lineage still compares the commit as
// unchanged after the first, and cannot tell after the second.
func TestRunRecordsUncommittedGitChanges(t *testing.T) {
	covers(t, "RUN-15")
	e := support.NewEnv(t)
	repo := filepath.Join(e.Root, "repo")
	commit := gitRepo(t, repo, "exit 0\n")
	short := commit[:12]
	e.In(repo).MustRotari("add", "-p", "dirty", "--", "sh", "job.sh")
	e.In(repo).MustRotari("run", "-p", "dirty", "--quiet")
	clean := latestRun(t, e, "dirty")
	if err := os.MkdirAll(filepath.Join(repo, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "scripts", "new.sh"), []byte("exit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.In(repo).MustRotari("add", "-p", "dirty", "--", "sh", "scripts/new.sh")
	e.In(repo).MustRotari("run", "-p", "dirty", "--quiet")
	untracked := latestRun(t, e, "dirty")
	if sources := runSources(t, e, untracked); len(sources) != 1 || sources[0].CommitID != commit || sources[0].Dirty || sources[0].Untracked != 1 {
		t.Fatalf("sources with an untracked script = %+v, want %s with 1 untracked path", sources, commit)
	}
	if view := e.MustRotari("show", "-r", untracked, "--no-pager").Stdout; !strings.Contains(view, "Source: git "+short+" (1 untracked path) in "+repo) {
		t.Fatalf("show does not report the untracked path:\n%s", view)
	}
	comparison := e.MustRotari("lineage", clean, untracked).Stdout
	if want := "Source: unchanged git " + short + " (clean) -> git " + short + " (1 untracked path) in " + repo; !strings.Contains(comparison, want) {
		t.Fatalf("lineage comparison lacks %q:\n%s", want, comparison)
	}

	if err := os.WriteFile(filepath.Join(repo, "job.sh"), []byte("echo edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.In(repo).MustRotari("add", "-p", "dirty", "--", "sh", "job.sh")
	e.In(repo).MustRotari("run", "-p", "dirty", "--quiet")
	dirty := latestRun(t, e, "dirty")
	if sources := runSources(t, e, dirty); len(sources) != 1 || sources[0].CommitID != commit || !sources[0].Dirty || sources[0].Untracked != 1 {
		t.Fatalf("sources = %+v, want %s dirty with 1 untracked path", sources, commit)
	}
	comparison = e.MustRotari("lineage", untracked, dirty).Stdout
	if want := "Source: unknown git " + short + " (1 untracked path) -> git " + short + " (uncommitted changes, 1 untracked path) in " + repo; !strings.Contains(comparison, want) {
		t.Fatalf("lineage comparison lacks %q:\n%s", want, comparison)
	}
}

// TestRunRecordsAJJWorkingCopy snapshots a jj working copy, so a run records
// a new commit ID, in the same change, after an edit nobody committed.
func TestRunRecordsAJJWorkingCopy(t *testing.T) {
	covers(t, "RUN-15")
	if _, err := exec.LookPath("jj"); err != nil {
		if os.Getenv("ROTARI_REQUIRE_JJ_TESTS") != "" {
			t.Fatal("jj is not installed, and ROTARI_REQUIRE_JJ_TESTS is set")
		}
		t.Skip("jj is not installed")
	}
	e := support.NewEnv(t).WithVar("JJ_USER", "t").WithVar("JJ_EMAIL", "t@example.invalid")
	repo := support.MemoryTempDir(t)
	cmd := exec.Command("jj", "git", "init")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "HOME="+filepath.Join(e.Root, "home"), "JJ_USER=t", "JJ_EMAIL=t@example.invalid")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("jj git init: %v\n%s", err, output)
	}
	if err := os.WriteFile(filepath.Join(repo, "job.sh"), []byte("exit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.In(repo).MustRotari("add", "-p", "jj", "--", "sh", "job.sh")
	e.In(repo).MustRotari("run", "-p", "jj", "--quiet")
	older := latestRun(t, e, "jj")
	if err := os.WriteFile(filepath.Join(repo, "job.sh"), []byte("echo edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.In(repo).MustRotari("add", "-p", "jj", "--", "sh", "job.sh")
	e.In(repo).MustRotari("run", "-p", "jj", "--quiet")
	newer := latestRun(t, e, "jj")
	before, after := runSources(t, e, older), runSources(t, e, newer)
	if len(before) != 1 || len(after) != 1 || before[0].VCS != "jj" || before[0].CommitID == "" || before[0].CommitID == after[0].CommitID {
		t.Fatalf("jj sources before %+v, after %+v; want two jj commits", before, after)
	}
	if comparison := e.MustRotari("lineage", older, newer).Stdout; !strings.Contains(comparison, "Source: changed jj ") {
		t.Fatalf("lineage comparison does not report the change:\n%s", comparison)
	}
}

// TestRunPreviewWarnsAboutUncommittedCode previews runs of jobs that run an
// untracked, an ignored, and a committed script. The preview warns about
// the first two, in text on stderr and as uncommitted_files in JSON; the
// run itself does not. A retry preview checks only the job it executes,
// whose script now has uncommitted changes, not the files of carried jobs.
func TestRunPreviewWarnsAboutUncommittedCode(t *testing.T) {
	covers(t, "RUN-24")
	e := support.NewEnv(t)
	target := filepath.Join(e.Root, "physical-repo")
	gitRepo(t, target, "exit 1\n")
	repo := filepath.Join(e.Root, "repo")
	if err := os.Symlink(target, repo); err != nil {
		t.Fatal(err)
	}
	repoRoot, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{".gitignore": "out/\n", "scripts/new.sh": "exit 0\n", "out/keep.sh": "exit 0\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, repo, "add", ".gitignore")
	git(t, repo, "commit", "-qm", "ignore out")
	fresh := support.AddedJobID(t, e.In(repo).MustRotari("add", "-p", "code", "--job-name", "fresh", "--", "sh", "scripts/new.sh"))
	kept := support.AddedJobID(t, e.In(repo).MustRotari("add", "-p", "code", "--job-name", "kept", "--", "sh", "out/keep.sh"))
	e.In(repo).MustRotari("add", "-p", "code", "--job-name", "steady", "--", "sh", "job.sh")

	preview := e.In(repo).MustRotari("run", "-p", "code", "--dry-run")
	for _, want := range []string{
		"WARNING: job fresh runs scripts/new.sh, which is untracked in the git repository " + repoRoot + ", so the commit the run records will not hold it",
		"WARNING: job kept runs out/keep.sh, which is ignored in the git repository " + repoRoot + ",",
	} {
		if !strings.Contains(preview.Stderr, want) {
			t.Fatalf("run --dry-run stderr lacks %q:\n%s", want, preview.Stderr)
		}
	}
	if strings.Count(preview.Stderr, "WARNING:") != 2 || strings.Contains(preview.Stdout, "WARNING") {
		t.Fatalf("run --dry-run warns about other files, or on stdout:\nstdout:\n%s\nstderr:\n%s", preview.Stdout, preview.Stderr)
	}

	machine := e.In(repo).MustRotari("run", "-p", "code", "--dry-run", "--json")
	var planned struct {
		UncommittedFiles []struct {
			Path   string   `json:"path"`
			Root   string   `json:"root"`
			VCS    string   `json:"vcs"`
			State  string   `json:"state"`
			JobIDs []string `json:"job_ids"`
		} `json:"uncommitted_files"`
	}
	if err := json.Unmarshal([]byte(machine.Stdout), &planned); err != nil {
		t.Fatalf("run --dry-run --json: %v\n%s", err, machine.Stdout)
	}
	var files []string
	for _, file := range planned.UncommittedFiles {
		if file.Root != repoRoot || file.VCS != "git" || len(file.JobIDs) != 1 {
			t.Fatalf("uncommitted file %+v, want one job in git %s", file, repoRoot)
		}
		files = append(files, file.Path+" "+file.State+" "+file.JobIDs[0])
	}
	want := []string{filepath.Join(repo, "scripts/new.sh") + " untracked " + fresh, filepath.Join(repo, "out/keep.sh") + " ignored " + kept}
	if strings.Join(files, "\n") != strings.Join(want, "\n") || machine.Stderr != "" {
		t.Fatalf("run --dry-run --json uncommitted_files = %q, want %q; stderr:\n%s", files, want, machine.Stderr)
	}

	started := e.In(repo).Rotari("run", "-p", "code", "--quiet")
	if started.Code == 0 || strings.Contains(started.Stderr, "WARNING: job") {
		t.Fatalf("run = exit %d, want the steady job to fail without code warnings; stderr:\n%s", started.Code, started.Stderr)
	}
	if err := os.WriteFile(filepath.Join(repo, "job.sh"), []byte("exit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	retried := e.In(repo).MustRotari("retry", "-p", "code", "--dry-run")
	if want := "WARNING: job steady runs job.sh, which has uncommitted changes in the git repository " + repoRoot; !strings.Contains(retried.Stderr, want) || strings.Count(retried.Stderr, "WARNING:") != 1 {
		t.Fatalf("retry --dry-run stderr lacks %q alone:\n%s", want, retried.Stderr)
	}
}
