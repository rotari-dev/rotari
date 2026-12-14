package web

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// usageJSON decodes a usage report and drops computed_at, the one field two
// reads of the same attempts differ in.
func usageJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var report map[string]any
	if err := json.Unmarshal([]byte(body), &report); err != nil {
		t.Fatalf("usage report is not JSON: %v\n%s", err, body)
	}
	if report["computed_at"] == "" || report["computed_at"] == nil {
		t.Fatalf("usage report has no computed_at:\n%s", body)
	}
	delete(report, "computed_at")
	return report
}

func basedirIDOf(t *testing.T, path string) string {
	t.Helper()
	absolute, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(absolute)))
}

// GET /api/usage answers what `rotari usage --json` prints for the same
// options, over every registered basedir or the one basedir names.
func TestUsageAPIMatchesTheCLI(t *testing.T) {
	covers(t, "WEB-76")
	e := support.NewEnv(t)
	other := filepath.Join(e.Root, "other-state")
	e.MustRotari("add", "-p", "alpha", "--job-name", "prep", "--tag", "idea=I-1", "--assume-gpus", "2", "--assume-cpus", "4", "--", "true")
	e.MustRotari("add", "-p", "alpha", "--job-name", "broken", "--tag", "idea=I-2", "--assume-gpus", "1", "--assume-cpus", "2", "--", "false")
	e.RotariRun("run", "-p", "alpha", "--quiet")
	e.MustRotari("add", "-b", other, "-p", "beta", "--job-name", "train", "--tag", "idea=I-1", "--", "true")
	e.MustRotari("run", "-b", other, "-p", "beta", "--quiet")
	base := e.StartWeb()
	for _, test := range []struct {
		query url.Values
		args  []string
	}{
		{url.Values{"by": {"idea", "project"}, "attempts": {"true"}}, []string{"--by", "idea", "--by", "project", "--attempts"}},
		{url.Values{"by": {"project"}, "success": {"true"}, "since": {"7d"}}, []string{"--by", "project", "--success", "--since", "7d"}},
		{url.Values{"by": {"script"}, "estimate": {"true"}, "basedir": {basedirIDOf(t, e.Base)}, "project": {"alpha"}}, []string{"--by", "script", "--estimate", "-b", e.Base, "--project-name", "alpha"}},
		{url.Values{"by": {"job-name"}, "attempts": {"true"}, "basedir": {basedirIDOf(t, other)}}, []string{"--by", "job-name", "--attempts", "-b", other}},
		{url.Values{"by": {"stage"}, "since": {"0s"}}, []string{"--by", "stage", "--since", "0s"}},
	} {
		response := e.HTTPGet(base + "/api/usage?" + test.query.Encode())
		if response.Status != 200 {
			t.Fatalf("GET /api/usage?%s = %d %s", test.query.Encode(), response.Status, response.Body)
		}
		cli := e.MustRotari(append([]string{"usage", "--json"}, test.args...)...)
		web, want := usageJSON(t, response.Body), usageJSON(t, cli.Stdout)
		if !reflect.DeepEqual(web, want) {
			t.Errorf("GET /api/usage?%s =\n%s\nwant rotari usage %s --json:\n%s", test.query.Encode(), response.Body, strings.Join(test.args, " "), cli.Stdout)
		}
	}
	// The first read was not of an empty state: both basedirs are counted.
	response := e.HTTPGet(base + "/api/usage?by=project")
	if report := usageJSON(t, response.Body); len(report["groups"].([]any)) != 2 {
		t.Errorf("usage by project = %s, want alpha and beta", response.Body)
	}
}

// /api/usage refuses what `rotari usage` refuses, with 400 and the reason;
// /usage/ is the Usage page, linked from the sidebar; a static export has no
// Usage page.
func TestUsageAPIRejectsInvalidRequestsAndServesThePage(t *testing.T) {
	covers(t, "WEB-77", "WEB-79")
	e := support.NewEnv(t)
	gone := filepath.Join(e.Root, "gone-state")
	e.MustRotari("add", "-p", "alpha", "--", "true")
	e.MustRotari("add", "-b", gone, "-p", "gamma", "--", "true")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	for query, want := range map[string]string{
		"":                                           "at least one --by key is required",
		"by=bad%20key":                               `invalid --by key "bad key"`,
		"by=project&by=project":                      `--by key "project" is given more than once`,
		"by=project&since=soon":                      `invalid since duration "soon"`,
		"by=project&success=maybe":                   `success must be true or false`,
		"by=project&estimate=true":                   "duration estimates require exactly one --by script",
		"by=project&project=missing":                 `project "missing" does not exist`,
		"by=project&project=":                        "project must not be empty",
		"by=project&basedir=unknown":                 `unknown basedir "unknown"`,
		"by=project&basedir=" + basedirIDOf(t, gone): "no longer exists",
		"by=project&colour=red":                      `unknown parameter "colour"`,
	} {
		response := e.HTTPGet(base + "/api/usage?" + query)
		if response.Status != 400 || !strings.Contains(response.Body, want) {
			t.Errorf("GET /api/usage?%s = %d %q, want 400 naming %q", query, response.Status, response.Body, want)
		}
	}
	if response := e.HTTPDo("POST", base+"/api/usage?by=project", nil, ""); response.Status != 405 {
		t.Errorf("POST /api/usage = %d, want 405", response.Status)
	}
	page := e.HTTPGet(base + "/usage/")
	if page.Status != 200 || !strings.Contains(page.Body, `class="sidebar-link sidebar-usage-link" href="/usage/"`) ||
		!strings.Contains(page.Body, "function renderUsagePage") || !strings.Contains(page.Body, "usage-metric") {
		t.Errorf("GET /usage/ = %d, want the page with its sidebar link", page.Status)
	}
	jobs := e.HTTPGet(base + "/jobs/")
	if jobs.Status != 200 || !strings.Contains(jobs.Body, `href="/usage/"`) {
		t.Errorf("Recent jobs does not link to Usage")
	}
	export := filepath.Join(e.Root, "export")
	e.MustRotari("web", "--static-dir", export)
	if _, err := os.Stat(filepath.Join(export, "usage")); !os.IsNotExist(err) {
		t.Errorf("the static export has a usage directory: %v", err)
	}
}

// GET /api/queue-estimates?project_name=P estimates each queued job as
// `rotari run --dry-run --json` does when it would execute every queued job,
// each array task under its array, and the total at the default local
// concurrency; a job without successful history has a null estimate and so
// does the total.
func TestQueueEstimatesMatchTheRunPreview(t *testing.T) {
	covers(t, "WEB-78")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "p1", "--", "sleep", "1")
	e.MustRotari("add", "-p", "p1", "--array", "1-2", "--", "sh", "-c", "sleep 1")
	e.RotariRun("run", "-p", "p1", "--quiet")
	e.MustRotari("add", "-p", "p1", "--", "sleep", "1")
	e.MustRotari("add", "-p", "p1", "--job-name", "sweep", "--array", "1-2", "--", "sh", "-c", "sleep 1")
	base := e.StartWeb()

	type preview struct {
		Execute []struct {
			JobID    string          `json:"job_id"`
			Estimate json.RawMessage `json:"estimate"`
		} `json:"execute"`
		TotalEstimate json.RawMessage `json:"total_estimate"`
	}
	type estimates struct {
		Jobs []struct {
			JobID      string          `json:"job_id"`
			ArrayGroup string          `json:"array_group"`
			Estimate   json.RawMessage `json:"estimate"`
		} `json:"jobs"`
		TotalEstimate json.RawMessage `json:"total_estimate"`
		ComputedAt    string          `json:"computed_at"`
	}
	compare := func(label string) estimates {
		t.Helper()
		response := e.HTTPGet(base + "/api/queue-estimates?project_name=p1&refresh=true")
		if response.Status != 200 {
			t.Fatalf("GET /api/queue-estimates = %d %s", response.Status, response.Body)
		}
		var web estimates
		if err := json.Unmarshal([]byte(response.Body), &web); err != nil {
			t.Fatal(err)
		}
		output := e.MustRotari("run", "-p", "p1", "--dry-run", "--json").Stdout
		var cli preview
		if err := json.Unmarshal([]byte(output), &cli); err != nil {
			t.Fatal(err)
		}
		if web.ComputedAt == "" || len(web.Jobs) != len(cli.Execute) {
			t.Fatalf("%s: queue estimates = %s, want one per job of %s", label, response.Body, output)
		}
		for index, job := range web.Jobs {
			want := cli.Execute[index]
			if job.JobID != want.JobID || string(job.Estimate) != string(want.Estimate) {
				t.Errorf("%s: estimate %d = %s %s, want the preview's %s %s", label, index, job.JobID, job.Estimate, want.JobID, want.Estimate)
			}
		}
		if string(web.TotalEstimate) != string(cli.TotalEstimate) {
			t.Errorf("%s: total = %s, want the preview's %s", label, web.TotalEstimate, cli.TotalEstimate)
		}
		return web
	}
	web := compare("with history")
	arrayTasks := 0
	for _, job := range web.Jobs {
		if job.ArrayGroup != "" {
			arrayTasks++
		}
		if string(job.Estimate) == "null" {
			t.Errorf("job %s has no estimate, but its command ran", job.JobID)
		}
	}
	if arrayTasks != 2 || string(web.TotalEstimate) == "null" {
		t.Errorf("queue estimates = %+v, want two array tasks under their array and a total", web)
	}

	e.MustRotari("add", "-p", "p1", "--", "sh", "-c", "exit 0")
	web = compare("with a new script")
	if last := web.Jobs[len(web.Jobs)-1]; string(last.Estimate) != "null" || string(web.TotalEstimate) != "null" {
		t.Errorf("a job without history = %s, total %s, want both null", last.Estimate, web.TotalEstimate)
	}
	for query, want := range map[string]string{
		"":                             "project_name is required",
		"project_name=missing":         `project "missing" does not exist`,
		"project_name=p1&refresh=soon": "refresh must be true or false",
		"project_name=p1&colour=red":   `unknown parameter "colour"`,
	} {
		response := e.HTTPGet(base + "/api/queue-estimates?" + query)
		if response.Status != 400 || !strings.Contains(response.Body, want) {
			t.Errorf("GET /api/queue-estimates?%s = %d %q, want 400 naming %q", query, response.Status, response.Body, want)
		}
	}
}
