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
