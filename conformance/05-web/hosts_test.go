package web

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// hostsJSON decodes a host report and drops since and until, the window's
// ends, which two reads a moment apart differ in.
func hostsJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var report map[string]any
	if err := json.Unmarshal([]byte(body), &report); err != nil {
		t.Fatalf("host report is not JSON: %v\n%s", err, body)
	}
	for _, key := range []string{"since", "until"} {
		if value, _ := report[key].(string); value == "" {
			t.Fatalf("host report has no %s:\n%s", key, body)
		}
		delete(report, key)
	}
	return report
}

// GET /api/hosts answers what `rotari host-report --json` prints for the
// same options, over every registered basedir or the one basedir names, and
// refuses what the CLI refuses. The application serves the Hosts page with
// a sidebar link, Recent jobs links to it, and a static export has none.
func TestHostsAPIMatchesTheCLI(t *testing.T) {
	covers(t, "WEB-95")
	e := support.NewEnv(t)
	other := filepath.Join(e.Root, "other-state")
	gone := filepath.Join(e.Root, "gone-state")
	e.MustRotari("add", "-p", "alpha", "--job-name", "prep", "--", "true")
	e.MustRotari("add", "-p", "alpha", "--job-name", "broken", "--", "false")
	e.RotariRun("run", "-p", "alpha", "--quiet")
	e.MustRotari("add", "-b", other, "-p", "beta", "--job-name", "train", "--", "true")
	e.MustRotari("run", "-b", other, "-p", "beta", "--quiet")
	e.MustRotari("add", "-b", gone, "-p", "gamma", "--", "true")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	tests := []struct {
		query url.Values
		args  []string
	}{
		{url.Values{}, nil},
		{url.Values{"since": {"1d"}}, []string{"--since", "1d"}},
		{url.Values{"basedir": {basedirIDOf(t, other)}}, []string{"-b", other}},
		{url.Values{"project": {"alpha"}}, []string{"--project-name", "alpha"}},
	}
	for _, test := range tests {
		response := e.HTTPGet(base + "/api/hosts?" + test.query.Encode())
		if response.Status != 200 {
			t.Fatalf("GET /api/hosts?%s = %d %s", test.query.Encode(), response.Status, response.Body)
		}
		cli := e.MustRotari(append([]string{"host-report", "--json"}, test.args...)...)
		web, want := hostsJSON(t, response.Body), hostsJSON(t, cli.Stdout)
		if !reflect.DeepEqual(web, want) {
			t.Errorf("GET /api/hosts?%s =\n%s\nwant rotari host-report %s --json:\n%s", test.query.Encode(), response.Body, strings.Join(test.args, " "), cli.Stdout)
		}
	}
	// The reads were not of an empty state: the jobs ran on a host, and
	// both basedirs' runs are counted.
	if report := hostsJSON(t, e.HTTPGet(base+"/api/hosts").Body); report["runs"] != float64(2) || len(report["hosts"].([]any)) == 0 {
		t.Errorf("GET /api/hosts = %v, want 2 runs on a host", report)
	}
	// A report gathered within a minute for the same options is answered
	// again, until telling when it was gathered; refresh=true reads the runs
	// again.
	until := func(body string) string {
		var report struct {
			Until string `json:"until"`
			Runs  int    `json:"runs"`
		}
		if err := json.Unmarshal([]byte(body), &report); err != nil {
			t.Fatalf("host report is not JSON: %v\n%s", err, body)
		}
		return report.Until + " " + strconv.Itoa(report.Runs)
	}
	cached := until(e.HTTPGet(base + "/api/hosts").Body)
	e.MustRotari("add", "-p", "alpha", "--job-name", "again", "--", "true")
	e.MustRotari("run", "-p", "alpha", "--quiet")
	if again := until(e.HTTPGet(base + "/api/hosts").Body); again != cached {
		t.Errorf("GET /api/hosts within a minute = %s, want the report gathered before, %s", again, cached)
	}
	if fresh := until(e.HTTPGet(base + "/api/hosts?refresh=true").Body); !strings.HasSuffix(fresh, " 3") {
		t.Errorf("GET /api/hosts?refresh=true = %s, want the third run counted", fresh)
	}
	for query, want := range map[string]string{
		"since=soon":                      `invalid since duration "soon"`,
		"since=":                          `invalid since duration ""`,
		"since=1d&since=2d":               "since is given more than once",
		"project=":                        "project must not be empty",
		"project=a%2Fb":                   `invalid project name "a/b"`,
		"project=missing":                 `project "missing" does not exist`,
		"basedir=unknown":                 `unknown basedir "unknown"`,
		"basedir=" + basedirIDOf(t, gone): "no longer exists",
		"all=true":                        `unknown parameter "all"`,
		"refresh=maybe":                   `refresh must be true or false, not "maybe"`,
	} {
		response := e.HTTPGet(base + "/api/hosts?" + query)
		if response.Status != 400 || !strings.Contains(response.Body, want) {
			t.Errorf("GET /api/hosts?%s = %d %q, want 400 naming %q", query, response.Status, response.Body, want)
		}
	}
	if response := e.HTTPDo("POST", base+"/api/hosts", nil, "{}"); response.Status != 405 {
		t.Errorf("POST /api/hosts = %d, want 405", response.Status)
	}
	page := e.HTTPGet(base + "/hosts/")
	if page.Status != 200 || !strings.Contains(page.Body, `class="sidebar-link sidebar-hosts-link" href="/hosts/"`) ||
		!strings.Contains(page.Body, "function renderHostsPage") {
		t.Errorf("GET /hosts/ = %d, want the page with its sidebar link", page.Status)
	}
	if jobs := e.HTTPGet(base + "/jobs/"); jobs.Status != 200 || !strings.Contains(jobs.Body, `href="/hosts/"`) {
		t.Errorf("Recent jobs does not link to Hosts")
	}
	export := filepath.Join(e.Root, "export")
	e.MustRotari("web", "--static-dir", export)
	if _, err := os.Stat(filepath.Join(export, "hosts")); !os.IsNotExist(err) {
		t.Errorf("the static export has a hosts directory: %v", err)
	}
}
