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

type attemptSourceJSON struct {
	Revision    *recordedSource `json:"revision"`
	RunRevision *recordedSource `json:"run_revision"`
	Change      string          `json:"change"`
	Differs     bool            `json:"differs"`
	ReadAt      string          `json:"read_at"`
}

// shownAttemptSources returns, for job in runID, the source show -j --json
// gives the job and each of its attempts.
func shownAttemptSources(t *testing.T, e *support.Env, runID, job string) (*attemptSourceJSON, []*attemptSourceJSON) {
	t.Helper()
	var shown struct {
		Jobs []struct {
			Source   *attemptSourceJSON `json:"source"`
			Attempts []struct {
				Source *attemptSourceJSON `json:"source"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-r", runID, "-j", job, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Jobs) != 1 {
		t.Fatalf("show -j %s --json: %v\n%s", job, err, output)
	}
	var attempts []*attemptSourceJSON
	for _, attempt := range shown.Jobs[0].Attempts {
		attempts = append(attempts, attempt.Source)
	}
	return shown.Jobs[0].Source, attempts
}

// TestAttemptRecordsTheRevisionItStartedFrom runs a job that commits a
// change to its repository and a job that depends on it. The run recorded
// the first commit before either started; the second job's attempt records
// the commit it started from, show -j and its JSON and the Web API give it
// beside the run's, and the run warns about the change. A run in which no
// job changes the repository records the same revision for every attempt
// and warns about nothing.
func TestAttemptRecordsTheRevisionItStartedFrom(t *testing.T) {
	covers(t, "RUN-15")
	e := support.NewEnv(t)
	repo := filepath.Join(e.Root, "repo")
	first := gitRepo(t, repo, "exit 0\n")
	committing := support.AddedJobID(t, e.In(repo).MustRotari("add", "-p", "edit", "--job-name", "commit", "--",
		"sh", "-c", "echo 'exit 0 # second' > job.sh && git -c user.name=t -c user.email=t@example.invalid commit -qam second"))
	after := support.AddedJobID(t, e.In(repo).MustRotari("add", "-p", "edit", "--job-name", "after", "--depends-on", "commit", "--", "sh", "job.sh"))
	started := e.In(repo).MustRotari("run", "-p", "edit", "--quiet")
	runID := latestRun(t, e, "edit")
	second := git(t, repo, "rev-parse", "HEAD")
	if second == first {
		t.Fatal("the first job did not commit")
	}
	short := func(id string) string { return id[:12] }

	if sources := runSources(t, e, runID); len(sources) != 1 || sources[0].CommitID != first {
		t.Fatalf("run sources = %+v, want %s", sources, first)
	}
	jobView := e.MustRotari("show", "-r", runID, "-j", after, "--no-pager").Stdout
	if want := "Source: git " + short(second) + " (clean) in " + repo + "; the run recorded git " + short(first) + " (clean)"; !strings.Contains(jobView, want) {
		t.Fatalf("show -j lacks %q:\n%s", want, jobView)
	}
	commitView := e.MustRotari("show", "-r", runID, "-j", committing, "--no-pager").Stdout
	if want := "Source: git " + short(first) + " (clean) in " + repo + "\n"; !strings.Contains(commitView, want) {
		t.Fatalf("show -j for the committing job lacks %q:\n%s", want, commitView)
	}
	shown, attempts := shownAttemptSources(t, e, runID, after)
	if shown == nil || shown.Revision == nil || shown.Revision.CommitID != second || shown.RunRevision == nil || shown.RunRevision.CommitID != first || shown.Change != "changed" || !shown.Differs || shown.ReadAt == "" {
		t.Fatalf("show -j --json source = %+v, want %s against the run's %s", shown, second, first)
	}
	if len(attempts) != 1 || attempts[0] == nil || attempts[0].Revision == nil || attempts[0].Revision.CommitID != second {
		t.Fatalf("show -j --json attempt sources = %+v", attempts)
	}

	var warnings struct {
		RunWarnings struct {
			Recent []string `json:"recent"`
		} `json:"run_warnings"`
	}
	output := e.MustRotari("wait", "-p", "edit", "--run-id", runID, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &warnings); err != nil {
		t.Fatalf("wait --json: %v\n%s", err, output)
	}
	warning := "job " + after + " attempt "
	tail := " started from git " + short(second) + " (clean), the run recorded git " + short(first) + " (clean) in " + repo
	if len(warnings.RunWarnings.Recent) != 1 || !strings.HasPrefix(warnings.RunWarnings.Recent[0], warning) || !strings.HasSuffix(warnings.RunWarnings.Recent[0], tail) {
		t.Fatalf("run warnings = %q, want one %q…%q", warnings.RunWarnings.Recent, warning, tail)
	}
	if !strings.Contains(started.Stdout, "WARNING: "+warning) {
		t.Fatalf("run does not print the warning: %s", started)
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=edit&run_id=" + url.QueryEscape(runID))
	if response.Status != 200 {
		t.Fatalf("GET run: status %d: %s", response.Status, response.Body)
	}
	var detail struct {
		Jobs []struct {
			ID       string `json:"id"`
			Attempts []struct {
				Source *attemptSourceJSON `json:"source"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(response.Body), &detail); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, job := range detail.Jobs {
		if job.ID != after {
			continue
		}
		found = len(job.Attempts) == 1 && job.Attempts[0].Source != nil && job.Attempts[0].Source.Revision != nil &&
			job.Attempts[0].Source.Revision.CommitID == second && job.Attempts[0].Source.Differs
	}
	if !found {
		t.Fatalf("Web run does not give the attempt's source:\n%s", response.Body)
	}

	steady := filepath.Join(e.Root, "steady")
	commit := gitRepo(t, steady, "exit 0\n")
	e.In(steady).MustRotari("add", "-p", "steady", "--job-name", "one", "--", "sh", "job.sh")
	two := support.AddedJobID(t, e.In(steady).MustRotari("add", "-p", "steady", "--job-name", "two", "--depends-on", "one", "--", "sh", "job.sh"))
	quiet := e.In(steady).MustRotari("run", "-p", "steady", "--quiet")
	steadyRun := latestRun(t, e, "steady")
	if strings.Contains(quiet.Stdout+quiet.Stderr, "WARNING") {
		t.Fatalf("a run without edits warns: %s", quiet)
	}
	shown, _ = shownAttemptSources(t, e, steadyRun, two)
	if shown == nil || shown.Revision == nil || shown.Revision.CommitID != commit || shown.Change != "unchanged" || shown.Differs {
		t.Fatalf("show -j --json source without edits = %+v, want %s unchanged", shown, commit)
	}
	if view := e.MustRotari("show", "-r", steadyRun, "-j", two, "--no-pager").Stdout; strings.Contains(view, "the run recorded") {
		t.Fatalf("show -j compares an unchanged source:\n%s", view)
	}
}

// TestAttemptRecordsAJJWorkingCopyEdit edits a jj working copy from a job;
// the job that depends on it records the snapshot that holds the edit.
func TestAttemptRecordsAJJWorkingCopyEdit(t *testing.T) {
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
	e.In(repo).MustRotari("add", "-p", "jj", "--job-name", "edit", "--", "sh", "-c", "echo 'exit 0 # edited' > job.sh")
	after := support.AddedJobID(t, e.In(repo).MustRotari("add", "-p", "jj", "--job-name", "after", "--depends-on", "edit", "--", "sh", "job.sh"))
	e.In(repo).MustRotari("run", "-p", "jj", "--quiet")
	runID := latestRun(t, e, "jj")
	sources := runSources(t, e, runID)
	shown, _ := shownAttemptSources(t, e, runID, after)
	if len(sources) != 1 || shown == nil || shown.Revision == nil || shown.Revision.VCS != "jj" || shown.Revision.CommitID == sources[0].CommitID || shown.Change != "changed" {
		t.Fatalf("run sources %+v, attempt source %+v; want a later jj commit", sources, shown)
	}
	if view := e.MustRotari("show", "-r", runID, "--no-pager").Stdout; !strings.Contains(view, "job "+after+" attempt ") || !strings.Contains(view, "started from jj ") {
		t.Fatalf("show does not list the warning:\n%s", view)
	}
}
