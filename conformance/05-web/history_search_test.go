package web

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestMain(m *testing.M) {
	// A launched service started by TestWebLaunchServesServices.
	if os.Getenv(launchServiceRole) == "1" {
		os.Exit(serveLaunchService())
	}
	os.Exit(support.Run(m))
}

func covers(t *testing.T, _ ...string) { t.Helper() }

func TestHistorySearchAcrossProjects(t *testing.T) {
	covers(t, "WEB-2")
	e := support.NewEnv(t)
	workingDirectory := e.Root
	e.MustRotari("add", "-p", "alpha", "--", "true")
	e.MustRotari("run", "-p", "alpha", "--quiet")
	var alphaShown struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "alpha", "--json").Stdout), &alphaShown); err != nil || alphaShown.RunID == "" {
		e.T.Fatalf("show --json did not describe alpha run: %v", err)
	}
	alphaRunID := alphaShown.RunID
	contextPath := filepath.Join(e.Base, "projects", "alpha", "runs", alphaRunID, "context.json")
	contextData, err := os.ReadFile(contextPath)
	if err != nil {
		t.Fatal(err)
	}
	var runContext map[string]any
	if err := json.Unmarshal(contextData, &runContext); err != nil {
		t.Fatal(err)
	}
	runContext["hostname"] = "run-host-fixture"
	contextData, err = json.Marshal(runContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(contextPath, contextData, 0o600); err != nil {
		t.Fatal(err)
	}
	e.FinishedJobRun("beta")
	alphaSummaryPath := filepath.Join(e.Base, "projects", "alpha", "runs", alphaRunID, "summary.json")
	alphaSummaryData, err := os.ReadFile(alphaSummaryPath)
	if err != nil {
		t.Fatal(err)
	}
	var alphaSummary map[string]any
	if err := json.Unmarshal(alphaSummaryData, &alphaSummary); err != nil {
		t.Fatal(err)
	}
	results := alphaSummary["results"].([]any)
	results[0].(map[string]any)["diagnoses"] = []map[string]string{{"name": "Permission denied"}, {"name": "Legacy custom diagnosis"}}
	results[0].(map[string]any)["hosts"] = []string{"gpu-node-07", "gpu-node-08"}
	alphaSummaryData, err = json.Marshal(alphaSummary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(alphaSummaryPath, alphaSummaryData, 0o600); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	absBase, err := filepath.Abs(e.Base)
	if err != nil {
		t.Fatal(err)
	}
	response := e.HTTPPostJSON(base+"/api/history-search", map[string]any{
		"scopes":  []map[string]string{{"basedir_id": base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absBase)))}},
		"filters": []map[string]string{{"target": "job", "field": "command", "word": "true"}},
		"limit":   50,
	})
	if response.Status != 200 {
		t.Fatalf("history search: status %d: %s", response.Status, response.Body)
	}
	var result struct {
		Total int `json:"total"`
		Rows  []struct {
			ProjectName string `json:"project_name"`
			Target      string `json:"target"`
			JobID       string `json:"job_id"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.Rows) != 2 {
		t.Fatalf("history search result = %#v, want jobs from both projects", result)
	}
	projects := map[string]bool{}
	for _, row := range result.Rows {
		if row.Target != "job" || row.JobID == "" {
			t.Errorf("history search row = %#v, want a job result", row)
		}
		projects[row.ProjectName] = true
	}
	if !projects["alpha"] || !projects["beta"] {
		t.Errorf("cross-project results = %#v, want alpha and beta", projects)
	}
	searchTotal := func(target, field, word string, caseSensitive, fuzzy bool) int {
		t.Helper()
		response := e.HTTPPostJSON(base+"/api/history-search", map[string]any{
			"scopes":         []map[string]string{{"basedir_id": base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absBase)))}},
			"target":         target,
			"case_sensitive": caseSensitive,
			"fuzzy":          fuzzy,
			"filters":        []map[string]string{{"target": target, "field": field, "word": word}},
		})
		if response.Status != 200 {
			t.Fatalf("history search for %q: status %d: %s", word, response.Status, response.Body)
		}
		var got struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal([]byte(response.Body), &got); err != nil {
			t.Fatal(err)
		}
		return got.Total
	}
	if got := searchTotal("job", "command", "TRUE", false, false); got != 2 {
		t.Errorf("default ignore-case total = %d, want 2", got)
	}
	if got := searchTotal("job", "command", "TRUE", true, false); got != 0 {
		t.Errorf("case-sensitive total = %d, want 0", got)
	}
	if got := searchTotal("job", "command", "ture", false, true); got != 2 {
		t.Errorf("fuzzy typo total = %d, want 2", got)
	}
	if got := searchTotal("job", "command", "ture", false, false); got != 0 {
		t.Errorf("exact typo total = %d, want 0", got)
	}
	if got := searchTotal("job", "host", "GPU-NODE-08", false, false); got != 1 {
		t.Errorf("host search total = %d, want 1", got)
	}
	if got := searchTotal("job", "working_directory", workingDirectory, false, false); got != 2 {
		t.Errorf("job working-directory fallback search total = %d, want 2", got)
	}
	if got := searchTotal("run", "host", "run-host-fixture", false, false); got != 1 {
		t.Errorf("run host search total = %d, want 1", got)
	}
	if got := searchTotal("run", "working_directory", workingDirectory, false, false); got != 2 {
		t.Errorf("run working-directory search total = %d, want 2", got)
	}
	searchRange := map[string]string{"basedir_id": base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absBase)))}
	diagnosisOptions := e.HTTPGet(base + "/api/history-search-diagnoses")
	if diagnosisOptions.Status != 200 {
		t.Fatalf("diagnosis options: status %d: %s", diagnosisOptions.Status, diagnosisOptions.Body)
	}
	var options struct {
		Diagnoses []string `json:"diagnoses"`
	}
	if err := json.Unmarshal([]byte(diagnosisOptions.Body), &options); err != nil {
		t.Fatal(err)
	}
	containsDiagnosis := false
	containsLegacyDiagnosis := false
	for _, name := range options.Diagnoses {
		containsDiagnosis = containsDiagnosis || name == "Permission denied"
		containsLegacyDiagnosis = containsLegacyDiagnosis || name == "Legacy custom diagnosis"
	}
	if !containsDiagnosis || containsLegacyDiagnosis {
		t.Fatalf("diagnosis options = %#v, want standard names without saved custom labels", options.Diagnoses)
	}
	diagnosisSearch := e.HTTPPostJSON(base+"/api/history-search", map[string]any{
		"scopes":  []map[string]string{searchRange},
		"target":  "job",
		"filters": []map[string]string{{"target": "job", "field": "diagnosis", "word": "Permission denied"}},
	})
	if diagnosisSearch.Status != 200 {
		t.Fatalf("diagnosis search: status %d: %s", diagnosisSearch.Status, diagnosisSearch.Body)
	}
	var diagnosisResult struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal([]byte(diagnosisSearch.Body), &diagnosisResult); err != nil {
		t.Fatal(err)
	}
	if diagnosisResult.Total != 1 {
		t.Errorf("diagnosis search total = %d, want 1", diagnosisResult.Total)
	}
}

func TestHistorySearchFindsRecordedUnfinishedJobStatus(t *testing.T) {
	covers(t, "WEB-2")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "demo", "--", "true")
	e.MustRotari("run", "-p", "demo", "--quiet")
	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "demo", "--json").Stdout), &shown); err != nil || shown.RunID == "" || len(shown.Jobs) != 1 {
		t.Fatalf("show --json did not describe one completed job: %v", err)
	}
	jobID := shown.Jobs[0].Job.ID
	runDir := filepath.Join(e.Base, "projects", "demo", "runs", shown.RunID)
	attemptEntries, err := os.ReadDir(filepath.Join(runDir, jobID, "attempts"))
	if err != nil || len(attemptEntries) != 1 {
		t.Fatalf("attempt directory entries = %v, %v", attemptEntries, err)
	}
	attemptDir := filepath.Join(runDir, jobID, "attempts", attemptEntries[0].Name())
	for _, path := range []string{
		filepath.Join(runDir, "summary.json"),
		filepath.Join(attemptDir, "status"),
		filepath.Join(attemptDir, "finished_at"),
	} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(attemptDir, "status.json"), []byte(`{"phase":"running"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	metaPath := filepath.Join(e.Base, "projects", "demo", "meta.json")
	if err := os.WriteFile(metaPath, []byte(`{"phase":"running","last_run_id":"`+shown.RunID+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	absBase, err := filepath.Abs(e.Base)
	if err != nil {
		t.Fatal(err)
	}
	response := e.HTTPPostJSON(base+"/api/history-search", map[string]any{
		"scopes": []map[string]string{{"basedir_id": base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absBase))), "project_name": "demo"}},
		"target": "job", "filters": []map[string]string{{"target": "job", "field": "status", "word": "running (recorded)"}},
	})
	if response.Status != 200 {
		t.Fatalf("history search: status %d: %s", response.Status, response.Body)
	}
	var result struct {
		Total int `json:"total"`
		Rows  []struct {
			JobID     string `json:"job_id"`
			JobStatus string `json:"job_status"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Rows) != 1 || result.Rows[0].JobID != jobID || result.Rows[0].JobStatus != "running (recorded)" {
		t.Fatalf("history search = %#v, want the interrupted attempt with recorded status", result)
	}
}

// An all-basedirs scope searches every registered basedir and names the ones
// it could not search rather than failing or passing for a complete search.
func TestHistorySearchAllBasedirs(t *testing.T) {
	covers(t, "WEB-2")
	e := support.NewEnv(t)
	other := filepath.Join(e.Root, "other-state")
	gone := filepath.Join(e.Root, "gone-state")
	broken := filepath.Join(e.Root, "broken-state")
	e.MustRotari("add", "-p", "alpha", "--", "true")
	e.MustRotari("run", "-p", "alpha", "--quiet")
	for _, item := range []struct{ baseDir, project string }{{other, "beta"}, {gone, "gamma"}, {broken, "delta"}} {
		e.MustRotari("add", "-b", item.baseDir, "-p", item.project, "--", "true")
		e.MustRotari("run", "-b", item.baseDir, "-p", item.project, "--quiet")
	}
	support.RemoveBaseDir(t, gone)
	support.WaitForSupervisors(t, broken)
	projects := filepath.Join(broken, "projects")
	if err := os.RemoveAll(projects); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projects, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	search := func(scopes ...map[string]any) support.HTTPResult {
		return e.HTTPPostJSON(base+"/api/history-search", map[string]any{
			"scopes":  scopes,
			"target":  "project",
			"filters": []map[string]string{{"target": "project", "field": "project_name", "word": "a"}},
		})
	}
	all := map[string]any{"all_basedirs": true}
	// The repeated scope must not search or report anything twice.
	response := search(all, all)
	if response.Status != 200 {
		t.Fatalf("history search: status %d: %s", response.Status, response.Body)
	}
	var result struct {
		Rows []struct {
			ProjectName string `json:"project_name"`
			BaseDirPath string `json:"basedir_path"`
		} `json:"rows"`
		Unsearched []struct {
			BaseDirPath string `json:"basedir_path"`
			Error       string `json:"error"`
		} `json:"unsearched"`
	}
	if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, row := range result.Rows {
		found[row.ProjectName] = row.BaseDirPath
	}
	abs := func(path string) string {
		absolute, err := filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		return filepath.Clean(absolute)
	}
	if len(result.Rows) != 2 || found["alpha"] != abs(e.Base) || found["beta"] != abs(other) {
		t.Errorf("rows = %+v, want alpha and beta from their own basedirs", result.Rows)
	}
	reasons := map[string]string{}
	for _, item := range result.Unsearched {
		reasons[item.BaseDirPath] = item.Error
	}
	if len(result.Unsearched) != 2 || reasons[abs(gone)] != "basedir does not exist" || reasons[abs(broken)] == "" {
		t.Errorf("unsearched = %+v, want the removed and the unreadable basedir", result.Unsearched)
	}
	for _, scope := range []map[string]any{
		{"all_basedirs": true, "basedir_id": "x"},
		{"all_basedirs": true, "project_name": "alpha"},
		{"all_basedirs": true, "run_id": "x"},
	} {
		if response := search(scope); response.Status == 200 {
			t.Errorf("scope %v: status 200, want it rejected: %s", scope, response.Body)
		}
	}
}

func TestHistorySearchOfRemovedBasedirFails(t *testing.T) {
	covers(t, "WEB-2")
	e := support.NewEnv(t)
	gone := filepath.Join(e.Root, "gone-state")
	e.MustRotari("add", "-b", gone, "-p", "gamma", "--", "true")
	e.MustRotari("run", "-b", gone, "-p", "gamma", "--quiet")
	absolute, err := filepath.Abs(gone)
	if err != nil {
		t.Fatal(err)
	}
	support.RemoveBaseDir(t, gone)
	id := base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absolute)))
	base := e.StartWeb()
	for _, scope := range []map[string]string{
		{"basedir_id": id},
		{"basedir_id": id, "project_name": "default"},
	} {
		response := e.HTTPPostJSON(base+"/api/history-search", map[string]any{
			"scopes":  []map[string]string{scope},
			"target":  "project",
			"filters": []map[string]string{{"target": "project", "field": "project_name", "word": "default"}},
		})
		if response.Status == 200 || !strings.Contains(response.Body, "basedir does not exist") {
			t.Errorf("scope %v: status %d: %s, want the missing basedir reported", scope, response.Status, response.Body)
		}
	}
	for _, query := range []string{"basedir_id=" + id, "basedir_id=" + id + "&project_name=default"} {
		response := e.HTTPGet(base + "/api/history-search-options?" + query)
		if response.Status == 200 || !strings.Contains(response.Body, "basedir does not exist") {
			t.Errorf("options %s: status %d: %s, want the missing basedir reported", query, response.Status, response.Body)
		}
	}
}

// TestHistorySearchForJobsByProjectReturnsOnlyJobs: a job search whose only
// condition is on the project returns the project's jobs, with no extra row
// for a run itself.
func TestHistorySearchForJobsByProjectReturnsOnlyJobs(t *testing.T) {
	covers(t, "WEB-2")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "alpha", "--", "true")
	e.MustRotari("run", "-p", "alpha", "--quiet")
	base := e.StartWeb()
	absBase, err := filepath.Abs(e.Base)
	if err != nil {
		t.Fatal(err)
	}
	response := e.HTTPPostJSON(base+"/api/history-search", map[string]any{
		"scopes":  []map[string]string{{"basedir_id": base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absBase)))}},
		"target":  "job",
		"filters": []map[string]string{{"target": "project", "field": "project_name", "word": "alpha"}},
	})
	if response.Status != 200 {
		t.Fatalf("history search: status %d: %s", response.Status, response.Body)
	}
	var result struct {
		Total int `json:"total"`
		Rows  []struct {
			Target string `json:"target"`
			JobID  string `json:"job_id"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Rows) != 1 || result.Rows[0].Target != "job" || result.Rows[0].JobID == "" {
		t.Fatalf("jobs of alpha = %s, want its one job", response.Body)
	}
}

// TestHistorySearchFindsRecordedFacts: runs are found by who started them,
// their commit, and their notes, and jobs by tag, label, failure kind, matrix,
// Slurm node, and notes. A file that only such a condition reads does not
// affect other searches, and one that cannot be read names its run.
func TestHistorySearchFindsRecordedFacts(t *testing.T) {
	covers(t, "WEB-2")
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
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "first")
	commit := git("rev-parse", "HEAD")

	in := e.In(repo)
	in.MustRotari("add", "-p", "facts", "--job-name", "tagged", "--tag", "lr=0.10", "--", "sh", "-c", `echo fold-three > "$ROTARI_LABEL_FILE"; echo Loss is NaN; echo only-stderr >&2`)
	in.MustRotari("add", "-p", "facts", "--job-name", "slow", "--timeout", "1s", "--", "sleep", "30")
	in.MustRotari("add", "-p", "facts", "--job-name", "sweep", "--matrix", "SEED=1,2", "--", "true")
	in.RotariRun("run", "-p", "facts", "--quiet", "--actor", "agent-seven")
	runID := e.LastRunID("facts")
	e.FinishedJobRun("other")

	runDir := filepath.Join(e.Base, "projects", "facts", "runs", runID)
	summaryPath := filepath.Join(runDir, "summary.json")
	data, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	var summary map[string]any
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	attemptID := ""
	for _, item := range summary["results"].([]any) {
		result := item.(map[string]any)
		if result["name"] == "tagged" {
			attemptID, _ = result["attempt_id"].(string)
			result["hosts"], result["slurm_node"] = []string{"10-0-0-7.internal"}, "gpu-node-07"
		}
	}
	if attemptID == "" {
		t.Fatalf("no attempt of the tagged job in %s", data)
	}
	if data, err = json.Marshal(summary); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(summaryPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("notes", "add", "--page", runID, "--title", "Baseline", "compare with this")
	e.MustRotari("notes", "add", "--page", attemptID, "diverged early")

	base := e.StartWeb()
	type answer struct {
		Total  int `json:"total"`
		Unread []struct {
			ProjectName string `json:"project_name"`
			RunID       string `json:"run_id"`
			Error       string `json:"error"`
		} `json:"unread"`
	}
	search := func(target, field, word string) answer {
		t.Helper()
		response := e.HTTPPostJSON(base+"/api/history-search", map[string]any{
			"scopes":  []map[string]any{{"all_basedirs": true}},
			"target":  target,
			"filters": []map[string]string{{"target": target, "field": field, "word": word}},
		})
		if response.Status != 200 {
			t.Fatalf("search %s %s %q: status %d: %s", target, field, word, response.Status, response.Body)
		}
		var got answer
		if err := json.Unmarshal([]byte(response.Body), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, test := range []struct {
		target, field, word string
		want                int
	}{
		{"run", "started_by", "agent-seven", 1},
		{"run", "commit", commit[:10], 1},
		{"run", "commit", commit[1:11], 0},
		{"run", "note", "baseline", 1},
		{"run", "note", "diverged", 0},
		{"job", "note", "diverged", 1},
		{"job", "tag", "lr=0.10", 1},
		{"job", "tag", "lr=0.1", 0},
		{"job", "tag", "0.1", 1},
		{"job", "label", "fold-three", 1},
		{"job", "failure_kind", "timeout", 1},
		{"job", "matrix", "sweep", 2},
		{"job", "log", "loss is nan", 1},
		{"job", "log", "only-stderr", 1},
		{"job", "log", "not printed", 0},
		{"job", "host", "gpu-node-07", 1},
		{"job", "host", "10-0-0-7", 1},
	} {
		if got := search(test.target, test.field, test.word); got.Total != test.want || len(got.Unread) != 0 {
			t.Errorf("search %s %s %q = %+v, want total %d", test.target, test.field, test.word, got, test.want)
		}
	}

	for _, name := range []string{"sources.json", "notes.jsonl"} {
		if err := os.WriteFile(filepath.Join(runDir, name), []byte("{\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ target, field, file string }{
		{"run", "commit", "sources.json"}, {"run", "note", "notes.jsonl"}, {"job", "note", "notes.jsonl"},
	} {
		got := search(test.target, test.field, "abc")
		if got.Total != 0 || len(got.Unread) != 1 || got.Unread[0].RunID != runID || got.Unread[0].ProjectName != "facts" || !strings.Contains(got.Unread[0].Error, test.file) {
			t.Errorf("search %s %s with a broken %s = %+v, want the run named once", test.target, test.field, test.file, got)
		}
	}
	// The log of a carried job is that of the attempt that produced its result.
	e.RotariRun("retry", "-p", "facts", "--quiet")
	if retried := e.LastRunID("facts"); retried == runID {
		t.Fatal("retry made no run")
	}
	if got := search("job", "log", "loss is nan"); got.Total != 2 || len(got.Unread) != 0 {
		t.Errorf("log search after a retry = %+v, want the job and its carried result", got)
	}
	if got := search("job", "tag", "lr=0.10"); got.Total != 2 || len(got.Unread) != 0 {
		t.Errorf("tag search beside broken files = %+v, want the job in both runs", got)
	}
}
