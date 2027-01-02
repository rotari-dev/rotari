package web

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

// TestWebProjectNamesEachRunsSource runs one commit twice, then with an
// uncommitted edit, then the commit of that edit. /api/project gives the
// first two one source_key, the third none, and the fourth another; a
// sources.json that cannot be read is an error there and in /api/run.
func TestWebProjectNamesEachRunsSource(t *testing.T) {
	covers(t, "WEB-111")
	e := support.NewEnv(t)
	repo := filepath.Join(e.Root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		cmd.Dir = repo
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "job.sh"), []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		t.Helper()
		e.In(repo).MustRotari("add", "-p", "src", "--", "sh", "job.sh")
		e.In(repo).MustRotari("run", "-p", "src", "--quiet")
	}
	git("init", "-q")
	write("exit 0\n")
	git("add", "-A")
	git("commit", "-qm", "first")
	first := git("rev-parse", "HEAD")
	run()
	run()
	write("echo edited\n")
	run()
	git("commit", "-qam", "second")
	second := git("rev-parse", "HEAD")
	run()

	type webRun struct {
		RunID   string `json:"run_id"`
		Sources []struct {
			CommitID string `json:"commit_id"`
			Dirty    bool   `json:"dirty"`
		} `json:"sources"`
		SourceLabels []string `json:"source_labels"`
		SourceKey    string   `json:"source_key"`
		SourceError  string   `json:"source_error"`
	}
	web := e.StartWeb()
	get := func(path string, into any) {
		t.Helper()
		response := e.HTTPGet(web + path)
		if response.Status != 200 {
			t.Fatalf("GET %s: status %d: %s", path, response.Status, response.Body)
		}
		if err := json.Unmarshal([]byte(response.Body), into); err != nil {
			t.Fatal(err)
		}
	}
	load := func() []webRun {
		t.Helper()
		var project struct {
			Runs     []webRun `json:"runs"`
			RunOrder []string `json:"run_order"`
		}
		get("/api/project?project_name=src", &project)
		byID := map[string]webRun{}
		for _, item := range project.Runs {
			byID[item.RunID] = item
		}
		var runs []webRun
		for index := len(project.RunOrder) - 1; index >= 0; index-- {
			runs = append(runs, byID[project.RunOrder[index]])
		}
		if len(runs) != 4 {
			t.Fatalf("runs = %+v, want 4", runs)
		}
		return runs
	}
	runs := load()
	for index, commit := range []string{first, first, first, second} {
		got := runs[index]
		if len(got.Sources) != 1 || got.Sources[0].CommitID != commit || got.Sources[0].Dirty != (index == 2) || len(got.SourceLabels) != 1 || got.SourceError != "" {
			t.Fatalf("run %d = %+v, want commit %s", index, got, commit)
		}
	}
	if runs[0].SourceKey == "" || runs[0].SourceKey != runs[1].SourceKey {
		t.Fatalf("keys of two runs of one commit = %q, %q", runs[0].SourceKey, runs[1].SourceKey)
	}
	if runs[2].SourceKey != "" {
		t.Fatalf("a run with uncommitted changes has the key %q", runs[2].SourceKey)
	}
	if runs[3].SourceKey == "" || runs[3].SourceKey == runs[0].SourceKey {
		t.Fatalf("the key of another commit = %q, the first is %q", runs[3].SourceKey, runs[0].SourceKey)
	}

	broken := runs[0].RunID
	if err := os.WriteFile(filepath.Join(e.Base, "projects", "src", "runs", broken, "sources.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	var detail webRun
	get("/api/run?project_name=src&run_id="+url.QueryEscape(broken), &detail)
	for _, got := range []webRun{load()[0], detail} {
		if !strings.Contains(got.SourceError, "sources.json") || got.SourceKey != "" || len(got.Sources) != 0 {
			t.Fatalf("run with an unreadable record = %+v, want its error", got)
		}
	}
}

// TestWebSourceGraphPlacesRuns runs two branches of a git repository and
// then loses it. /api/source-graph has a row for each commit that ran and for
// the one where they part, with the lines between them, and afterwards still
// every run, with the reason. A static export has the graph without titles.
func TestWebSourceGraphPlacesRuns(t *testing.T) {
	covers(t, "WEB-112")
	e := support.NewEnv(t)
	repo := filepath.Join(e.Root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	commit := func(title string) string {
		t.Helper()
		git("commit", "-q", "--allow-empty", "-m", title)
		return git("rev-parse", "HEAD")
	}
	run := func() {
		t.Helper()
		e.In(repo).MustRotari("add", "-p", "src", "--", "true")
		e.In(repo).MustRotari("run", "-p", "src", "--quiet")
	}
	git("init", "-q")
	commit("before")
	fork := commit("secret-fork-title")
	git("checkout", "-q", "-b", "one")
	one := commit("one")
	run()
	git("checkout", "-q", "-b", "two", fork)
	two := commit("two")
	run()

	type version struct {
		CommitID string `json:"commit_id"`
		Runs     []struct {
			RunID string `json:"run_id"`
		} `json:"runs"`
	}
	type sourceGraph struct {
		Repositories []struct {
			Root, VCS, Error string
			Rows             []struct {
				CommitID  string `json:"commit_id"`
				Title     string
				Continues bool
				Versions  []version
			}
			Edges    []struct{ From, To int }
			Unplaced []version
		}
	}
	load := func() sourceGraph {
		t.Helper()
		response := e.HTTPGet(e.StartWeb() + "/api/source-graph?project_name=src")
		var graph sourceGraph
		if err := json.Unmarshal([]byte(response.Body), &graph); response.Status != 200 || err != nil || len(graph.Repositories) != 1 {
			t.Fatalf("GET source graph: status %d, %v: %s", response.Status, err, response.Body)
		}
		return graph
	}
	got := load().Repositories[0]
	rows := map[string]int{}
	for index, row := range got.Rows {
		rows[row.CommitID] = index
		if want := map[string]int{one: 1, two: 1, fork: 0}[row.CommitID]; len(row.Versions) != want {
			t.Errorf("row %+v has %d versions with runs, want %d", row, len(row.Versions), want)
		}
	}
	if len(got.Rows) != 3 || got.VCS != "git" || got.Error != "" || got.Rows[2].CommitID != fork || got.Rows[2].Title != "secret-fork-title" || !got.Rows[2].Continues {
		t.Fatalf("graph = %+v, want both tips above %s", got, fork)
	}
	if len(got.Edges) != 2 || got.Edges[0].To != 2 || got.Edges[1].To != 2 || got.Edges[0].From == got.Edges[1].From {
		t.Fatalf("edges = %+v, want one from each tip to the fork", got.Edges)
	}

	export := filepath.Join(e.Root, "export")
	e.MustRotari("web", "--static-dir", export)
	page, err := os.ReadFile(filepath.Join(export, "project", "src", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(page); !strings.Contains(text, `"titles_omitted":true`) || !strings.Contains(text, fork) || strings.Contains(text, "secret-fork-title") {
		t.Errorf("the export's graph lacks commit %s or has its title", fork)
	}

	if err := os.Rename(repo, repo+"-moved"); err != nil {
		t.Fatal(err)
	}
	got = load().Repositories[0]
	if !strings.Contains(got.Error, "no git repository at") || len(got.Rows) != 0 || len(got.Unplaced) != 2 || got.Unplaced[0].CommitID != two || len(got.Unplaced[0].Runs) != 1 {
		t.Fatalf("graph without the repository = %+v, want its error and both runs", got)
	}
	if response := e.HTTPGet(e.StartWeb() + "/api/source-graph?project_name=../src"); response.Status != 400 {
		t.Errorf("an invalid project: status %d, want 400", response.Status)
	}
}

// TestWebSourceLinksNameTheRemotesPage runs a pushed commit and one that is
// not. /api/source-links gives the first its remote's website without the
// remote's credentials, and null for the second. A static export names no
// website.
func TestWebSourceLinksNameTheRemotesPage(t *testing.T) {
	covers(t, "WEB-113")
	e := support.NewEnv(t)
	repo := filepath.Join(e.Root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	commitAndRun := func(title string) string {
		t.Helper()
		git("commit", "-q", "--allow-empty", "-m", title)
		e.In(repo).MustRotari("add", "-p", "src", "--", "true")
		e.In(repo).MustRotari("run", "-p", "src", "--quiet")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	git("remote", "add", "origin", "https://me:secret@git.example.invalid/o/r.git")
	pushed := commitAndRun("pushed")
	git("update-ref", "refs/remotes/origin/main", pushed)
	local := commitAndRun("local")

	base := e.StartWeb()
	for _, path := range []string{"/api/source-links", "/api/source-graph"} {
		response := e.HTTPGet(base + path + "?project_name=src")
		var links struct {
			Pages map[string]*struct {
				Host, Repository string
				CommitID         string `json:"commit_id"`
			}
		}
		if err := json.Unmarshal([]byte(response.Body), &links); response.Status != 200 || err != nil {
			t.Fatalf("GET %s: status %d, %v: %s", path, response.Status, err, response.Body)
		}
		page, unpublished := links.Pages[pushed], links.Pages[local]
		if page == nil || page.Host != "git.example.invalid" || page.Repository != "https://git.example.invalid/o/r" || page.CommitID != "" {
			t.Errorf("%s: the pushed commit's page = %+v", path, page)
		}
		if _, known := links.Pages[local]; !known || unpublished != nil {
			t.Errorf("%s: the local commit's page = %+v, known %v; want null", path, unpublished, known)
		}
		if strings.Contains(response.Body, "secret") {
			t.Errorf("%s answers the remote's password: %s", path, response.Body)
		}
	}
	if response := e.HTTPGet(base + "/api/source-links?project_name=../src"); response.Status != 400 {
		t.Errorf("an invalid project: status %d, want 400", response.Status)
	}

	export := filepath.Join(e.Root, "export")
	e.MustRotari("web", "--static-dir", export)
	page, err := os.ReadFile(filepath.Join(export, "project", "src", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(page); !strings.Contains(text, pushed) || strings.Contains(text, "git.example.invalid") {
		t.Errorf("the export lacks commit %s or names its website", pushed)
	}
}

// TestWebSourceCommitShowsWhatItChanged asks for a commit that ran and was
// never pushed, which /api/source-commit answers with its files and lines.
// A commit of the repository that no run is connected with is refused, as is
// a name in place of an ID. A static export has no diff.
func TestWebSourceCommitShowsWhatItChanged(t *testing.T) {
	covers(t, "WEB-119")
	e := support.NewEnv(t)
	repo := filepath.Join(e.Root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	commit := func(text string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "train.py"), []byte(text+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-q", "-m", "Set "+text)
		return git("rev-parse", "HEAD")
	}
	run := func() {
		t.Helper()
		e.In(repo).MustRotari("add", "-p", "src", "--", "true")
		e.In(repo).MustRotari("run", "-p", "src", "--quiet")
	}
	git("init", "-q")
	before := commit("lr-before")
	commit("lr-first")
	run()
	between := commit("lr-between")
	second := commit("lr-second")
	run()
	after := commit("lr-after")

	base := e.StartWeb() + "/api/source-commit?project_name=src&commit="
	response := e.HTTPGet(base + second)
	var got struct {
		VCS      string
		CommitID string `json:"commit_id"`
		Message  string
		Files    []struct {
			Path           string
			Added, Removed int
			Lines          []string
		}
	}
	if err := json.Unmarshal([]byte(response.Body), &got); response.Status != 200 || err != nil {
		t.Fatalf("GET the commit: status %d, %v: %s", response.Status, err, response.Body)
	}
	if got.VCS != "git" || got.CommitID != second || got.Message != "Set lr-second" || len(got.Files) != 1 {
		t.Fatalf("commit = %+v", got)
	}
	if file := got.Files[0]; file.Path != "train.py" || file.Added != 1 || file.Removed != 1 || strings.Join(file.Lines[1:], "|") != "-lr-between|+lr-second" {
		t.Errorf("file = %+v", file)
	}
	for _, check := range []struct {
		name, commit string
		status       int
	}{
		{"one between two runs", between, 200}, {"one before the runs", before, 404}, {"one after them", after, 404},
		{"a name", "HEAD", 404}, {"an option", "--all", 404}, {"none", "", 400},
	} {
		if response := e.HTTPGet(base + check.commit); response.Status != check.status {
			t.Errorf("%s: status %d, want %d: %s", check.name, response.Status, check.status, response.Body)
		}
	}

	export := filepath.Join(e.Root, "export")
	e.MustRotari("web", "--static-dir", export)
	page, err := os.ReadFile(filepath.Join(export, "project", "src", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(page); !strings.Contains(text, second) || strings.Contains(text, "lr-second") {
		t.Errorf("the export lacks commit %s or has its text", second)
	}
}
