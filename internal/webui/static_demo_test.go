package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/autocontinue"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/probehosts"
	"github.com/rotari-dev/rotari/internal/stickies"
)

// staticDemoSite is a site exporting baseDir as the published demo does:
// with --static-demo and a master directory for the inbox.
func staticDemoSite(t *testing.T, baseDir string) site {
	t.Helper()
	s := siteFor(baseDir)
	log := notificationlog.Open(t.TempDir())
	s.NotificationLog = &log
	s.About = About{Version: "v9.9.9-demo"}
	s.StaticDemo = true
	config := t.TempDir()
	clusters := filepath.Join(config, autocontinue.FileName)
	if err := os.WriteFile(clusters, []byte("[[cluster]]\nname = \"university\"\nhost = \"login1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Clusters = autocontinue.NewKind(clusters, config)
	return s
}

// readStaticRecordings reads static-recorded.js of an export: the answers by
// key and the History search examples.
func readStaticRecordings(t *testing.T, outputDir string) (map[string]staticRecording, []staticDemoSearchExample) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(outputDir, staticRecordingsFile))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	read := func(line int, name string, value any) {
		prefix := "window." + name + " = "
		if line >= len(lines) || !strings.HasPrefix(lines[line], prefix) || !strings.HasSuffix(lines[line], ";") {
			t.Fatalf("line %d of %s does not set window.%s", line+1, staticRecordingsFile, name)
		}
		if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(lines[line], prefix), ";")), value); err != nil {
			t.Fatal(err)
		}
	}
	var recordings map[string]staticRecording
	var examples []staticDemoSearchExample
	read(0, "__ROTARI_STATIC_RECORDED__", &recordings)
	read(1, "__ROTARI_STATIC_SEARCH_EXAMPLES__", &examples)
	return recordings, examples
}

// A demo export records the read-only live server's answers for the pages it
// computes, lays its pages out as the live server does, and loads the
// recordings on every page by a relative path; a plain export does none of
// this.
func TestStaticDemoRecordsLivePages(t *testing.T) {
	baseDir := t.TempDir()
	day := time.Now().Add(-2 * time.Hour)
	writeActivityRun(t, baseDir, "train", "run-1", "", day, day.Add(time.Hour))
	if _, err := stickies.Save(baseDir, "project/train", []stickies.Note{{ID: "n1", Text: "check the loss", Color: "yellow"}}); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(t.TempDir(), "site")
	demo := staticDemoSite(t, baseDir)
	if err := demo.generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	recordings, examples := readStaticRecordings(t, outputDir)
	if len(examples) != 0 {
		t.Errorf("a demo without --static-demo-searches offers searches: %+v", examples)
	}
	live := newSite(Options{BaseDir: baseDir, RootBaseDir: baseDir, Store: demo.Store, About: demo.About, NotificationLog: demo.NotificationLog})
	for _, target := range []string{
		"/api/server",
		"/api/queue-estimates?project_name=train",
		"/api/project?project_name=train",
		"/api/usage?attempts=true&by=project",
		"/api/usage?attempts=true&by=project&project=train",
		"/api/hosts",
		"/api/hosts?since=30d",
		"/api/hosts?project=train",
		"/api/stickies",
		"/api/schedules",
		"/api/probe-hosts",
		"/api/clusters",
	} {
		key, err := staticRecordingKey(target)
		if err != nil {
			t.Fatal(err)
		}
		recorded, ok := recordings[key]
		if !ok {
			t.Errorf("the demo did not record %s (key %q)", target, key)
			continue
		}
		if recorded.Status != http.StatusOK || !strings.HasPrefix(recorded.ContentType, "application/json") {
			t.Errorf("%s recorded with status %d and type %q", target, recorded.Status, recorded.ContentType)
		}
		if target == "/api/server" {
			continue // it carries the time it was answered
		}
		if strings.Contains(recorded.Body, `"enabled":`) {
			// The Scheduled page's answers say when the next round is due.
			if !strings.Contains(recorded.Body, `"enabled":true`) || !strings.Contains(recorded.Body, `"can_edit":false`) {
				t.Errorf("%s recorded as %s, want tasks that run and cannot be edited", target, recorded.Body)
			}
			continue
		}
		response := httptest.NewRecorder()
		live.baseHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		// Usage and Host report name the second they were computed, which
		// the recording and this answer may fall either side of.
		if withoutComputedAt(response.Body.String()) != withoutComputedAt(recorded.Body) {
			t.Errorf("%s recorded\n%s\nbut the live server answers\n%s", target, recorded.Body, response.Body.String())
		}
	}
	if body := recordings["/api/stickies?"].Body; !strings.Contains(body, "check the loss") {
		t.Errorf("recorded stickies lack the project's note: %s", body)
	}
	if body := recordings["/api/server?"].Body; !strings.Contains(body, "v9.9.9-demo") {
		t.Errorf("recorded server lacks its version: %s", body)
	}
	for page, script := range map[string]string{
		"index.html":                         `<script src="static-recorded.js"></script>`,
		"projects/index.html":                `<script src="../static-recorded.js"></script>`,
		"usage/index.html":                   `<script src="../static-recorded.js"></script>`,
		"hosts/index.html":                   `<script src="../static-recorded.js"></script>`,
		"scheduled/index.html":               `<script src="../static-recorded.js"></script>`,
		"project/train/run/run-1/index.html": `<script src="../../../../static-recorded.js"></script>`,
	} {
		data, err := os.ReadFile(filepath.Join(outputDir, page))
		if err != nil {
			t.Fatal(err)
		}
		at := strings.Index(string(data), script)
		bootstrap := strings.Index(string(data), "window.__ROTARI_STATIC_STATE__")
		if at < 0 || bootstrap < at {
			t.Errorf("%s does not load the recordings before its bootstrap (%q at %d, bootstrap at %d)", page, script, at, bootstrap)
		}
	}

	plainDir := filepath.Join(t.TempDir(), "plain")
	if err := siteFor(baseDir).generateStaticWeb(plainDir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{staticRecordingsFile, "projects", "usage", "hosts", "scheduled"} {
		if _, err := os.Stat(filepath.Join(plainDir, name)); !os.IsNotExist(err) {
			t.Errorf("a plain export has %s (stat error %v)", name, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(plainDir, "index.html")); err != nil || strings.Contains(string(data), `<script src="static-recorded.js">`) {
		t.Errorf("a plain export's page loads recordings (read error %v)", err)
	}
	// A plain export's Recent jobs page has no Home, and its All projects is
	// the export's root.
	if data, err := os.ReadFile(filepath.Join(plainDir, "jobs", "index.html")); err != nil || strings.Contains(string(data), `class="sidebar-link sidebar-home-link`) || strings.Contains(string(data), `href="../projects/"`) {
		t.Errorf("a plain export's Recent jobs page links Home or projects/ (read error %v)", err)
	}
	// Every page of a demo says it is one, at the top of its body; a plain
	// export's pages do not.
	const banner = `<div class="static-demo-banner" role="note">`
	for _, page := range []string{"index.html", "projects/index.html", "usage/index.html", "hosts/index.html", "scheduled/index.html", "search/index.html", "activity/index.html", "project/train/run/run-1/index.html", "jobs/index.html"} {
		for dir, want := range map[string]bool{outputDir: true, plainDir: false} {
			data, err := os.ReadFile(filepath.Join(dir, page))
			if os.IsNotExist(err) && !want {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			body := strings.Index(string(data), "<body>")
			at := strings.Index(string(data), banner)
			if want && (body < 0 || at < body || strings.TrimSpace(string(data)[body+len("<body>"):at]) != "") {
				t.Errorf("demo page %s lacks the banner at the top of its body (body at %d, banner at %d)", page, body, at)
			}
			if !want && at >= 0 {
				t.Errorf("plain export page %s has the demo banner", page)
			}
		}
	}
}

// A demo whose live server cannot answer a request it records fails rather
// than publish a page that would show the error.
func TestStaticDemoFailsWhenARecordingFails(t *testing.T) {
	baseDir := t.TempDir()
	writeActivityRun(t, baseDir, "train", "run-1", "", time.Now().Add(-time.Hour), time.Now())
	demo := staticDemoSite(t, baseDir)
	demo.NotificationLog = nil
	outputDir := filepath.Join(t.TempDir(), "site")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(outputDir, "previous.txt")
	if err := os.WriteFile(keep, []byte("old export"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := demo.generateStaticWeb(outputDir)
	if err == nil || !strings.Contains(err.Error(), "/api/notifications") {
		t.Fatalf("generateStaticWeb = %v, want the failed /api/notifications recording", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("a failed demo removed the previous export: %v", err)
	}
}

// Keys leave out the parameters a page computes from the time, sort the
// others by name, keep a repeated parameter's values in order, and escape
// only what would make them ambiguous.
func TestStaticRecordingKey(t *testing.T) {
	for target, want := range map[string]string{
		"/api/server": "/api/server?",
		"/_basedir/X/api/stickies?page=project%2Ftrain":            "/api/stickies?page=project/train",
		"/api/activity?to=2026-12-22T00%3A00%3A00Z&from=2026":      "/api/activity?",
		"/api/usage?by=run-id&attempts=true&by=project":            "/api/usage?attempts=true&by=run-id&by=project",
		"/api/queue-estimates?project_name=a%26b%3Dc&refresh=true": "/api/queue-estimates?project_name=a%26b%3Dc",
		"/api/project?project_name=50%25":                          "/api/project?project_name=50%25",
	} {
		got, err := staticRecordingKey(target)
		if err != nil {
			t.Fatalf("staticRecordingKey(%q): %v", target, err)
		}
		if got != want {
			t.Errorf("staticRecordingKey(%q) = %q, want %q", target, got, want)
		}
	}
	if _, err := staticRecordingKey("/projects/"); err == nil {
		t.Error("staticRecordingKey accepted a page that is not an API request")
	}
}

// writeStaticDemoSearches writes an example searches file and returns its
// path.
func writeStaticDemoSearches(t *testing.T, searches string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "searches.json")
	if err := os.WriteFile(path, []byte(searches), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A POST's key is its path and its body with sorted keys, numbers as they
// are, and < > & unescaped, as the page's script writes them.
func TestStaticRecordingBodyKey(t *testing.T) {
	got, err := staticRecordingBodyKey("/api/history-search", []byte(`{"offset":0,"filters":[{"word":"<a&b>","field":"run_name"}],"limit":50}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := `POST /api/history-search {"filters":[{"field":"run_name","word":"<a&b>"}],"limit":50,"offset":0}`; got != want {
		t.Errorf("staticRecordingBodyKey = %s, want %s", got, want)
	}
	if _, err := staticRecordingBodyKey("/api/history-search", []byte(`{`)); err == nil {
		t.Error("staticRecordingBodyKey accepted a body that is not JSON")
	}
}

// A demo records every page of each example search's answer under the key of
// the request the page's form sends, the form's range choices, and the
// examples the page offers.
func TestStaticDemoRecordsExampleSearches(t *testing.T) {
	baseDir := t.TempDir()
	started := time.Now().Add(-2 * time.Hour)
	for index := range 51 {
		writeActivityRun(t, baseDir, "train", fmt.Sprintf("run-%02d", index), "", started, started.Add(time.Minute))
	}
	demo := staticDemoSite(t, baseDir)
	demo.StaticDemoSearches = writeStaticDemoSearches(t, `[
		{"label": "Every run", "project": "train", "target": "run",
		 "filters": [{"target": "run", "field": "run_id", "word": "run-"}]}
	]`)
	outputDir := filepath.Join(t.TempDir(), "site")
	if err := demo.generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	recordings, examples := readStaticRecordings(t, outputDir)
	if len(examples) != 1 || examples[0].Label != "Every run" {
		t.Fatalf("examples = %+v, want Every run", examples)
	}
	request := examples[0].Request
	if len(request.Scopes) != 1 || request.Scopes[0].BaseDirID == "" || request.Scopes[0].ProjectName != "train" || request.Limit != 50 || request.Offset != 0 {
		t.Errorf("the example's request = %+v, want the state directory's train project, 50 rows from 0", request)
	}
	for _, offset := range []int{0, 50} {
		request.Offset = offset
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		key, err := staticRecordingBodyKey(staticDemoSearchPath, body)
		if err != nil {
			t.Fatal(err)
		}
		recording, ok := recordings[key]
		if !ok {
			t.Errorf("the demo did not record the rows from %d", offset)
			continue
		}
		if !strings.Contains(recording.Body, `"total":51`) {
			t.Errorf("the rows from %d were recorded as %.200s", offset, recording.Body)
		}
	}
	basedirID := request.Scopes[0].BaseDirID
	for _, target := range []string{
		"/api/history-search-diagnoses",
		"/api/history-search-options?basedir_id=" + url.QueryEscape(basedirID),
		"/api/history-search-options?basedir_id=" + url.QueryEscape(basedirID) + "&project_name=train",
	} {
		key, err := staticRecordingKey(target)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := recordings[key]; !ok {
			t.Errorf("the demo did not record %s", target)
		}
	}
}

// An example search the form cannot express, or one that finds nothing,
// fails the demo rather than offer a button that shows nothing.
func TestStaticDemoRejectsExampleSearches(t *testing.T) {
	baseDir := t.TempDir()
	writeActivityRun(t, baseDir, "train", "run-1", "", time.Now().Add(-time.Hour), time.Now())
	for searches, want := range map[string]string{
		`[{"label": "Nothing", "target": "project", "filters": [{"target": "project", "field": "project_name", "word": "absent"}]}]`:                                                            `"Nothing" finds nothing`,
		`[{"label": "Joined", "target": "project", "filters": [{"target": "project", "field": "project_name", "word": "train", "join": "and"}]}]`:                                               "condition 1 has a join",
		`[{"label": "Spaced", "target": "project", "filters": [{"target": "project", "field": "project_name", "word": " train"}]}]`:                                                             "surrounding space",
		`[{"label": "Unknown", "target": "project", "filters": [{"target": "project", "field": "project_name", "word": "train"}], "limit": 5}]`:                                                 "unknown field",
		`[{"label": "", "target": "project", "filters": [{"target": "project", "field": "project_name", "word": "train"}]}]`:                                                                    "label is empty",
		`[{"label": "Target", "target": "attempt", "filters": [{"target": "project", "field": "project_name", "word": "train"}]}]`:                                                              "target",
		`[{"label": "Second", "target": "project", "filters": [{"target": "project", "field": "project_name", "word": "train"}, {"target": "project", "field": "project_name", "word": "x"}]}]`: "condition 2: join",
	} {
		demo := staticDemoSite(t, baseDir)
		demo.StaticDemoSearches = writeStaticDemoSearches(t, searches)
		err := demo.generateStaticWeb(filepath.Join(t.TempDir(), "site"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("searches %s: generateStaticWeb = %v, want an error with %q", searches, err, want)
		}
	}
}

// In a browser, a demo opens on Home, shows Usage, Host report, the stickies, and its
// example History searches, and
// answers every request its pages make on load from the recordings; a read
// it did not record fails with the reason, and a write is refused.
func TestStaticDemoPagesInBrowser(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	day := time.Now().Add(-2 * time.Hour)
	writeActivityRun(t, baseDir, "train", "run-1", "sweep <a&b>", day, day.Add(time.Hour))
	if _, err := stickies.Save(baseDir, "project/train", []stickies.Note{{ID: "n1", Text: "check the loss", Color: "yellow"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, probehosts.FileName), []byte("[[schedule]]\nname = \"gpu-nodes\"\npartition = \"gpu\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(t.TempDir(), "site")
	demo := staticDemoSite(t, baseDir)
	// The word holds < & >, which the page and the export must key alike.
	demo.StaticDemoSearches = writeStaticDemoSearches(t, `[
		{"label": "Named run", "project": "train", "target": "run",
		 "filters": [{"target": "run", "field": "run_name", "word": "<a&b>"},
		             {"target": "run", "field": "status", "word": "finished", "join": "and"}]}
	]`)
	if err := demo.generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const path = require('path');
const assert = require('node:assert/strict');
const { JSDOM } = require('jsdom');
const root = process.argv[1];
// open loads a page as a browser opening the file would, with the
// recordings its <script src> loads (jsdom loads no external scripts).
async function open(page, query) {
  const file = path.join(root, page);
  const failed = [];
  const dom = await JSDOM.fromFile(file, {
    runScripts: 'dangerously',
    url: 'http://localhost' + file + (query || ''),
    beforeParse(window) {
      Object.assign(window, { Response, Request, Headers });
      window.setInterval = () => 1;
      window.eval(fs.readFileSync(path.join(root, 'static-recorded.js'), 'utf8'));
      let shim;
      Object.defineProperty(window, 'fetch', {
        configurable: true,
        get: () => shim,
        set(value) {
          shim = async (input, init) => {
            const response = await value(input, init);
            if (!response.ok) failed.push(response.status + ' ' + input);
            return response;
          };
        },
      });
    },
  });
  await new Promise((resolve) => setTimeout(resolve, 1500));
  return { window: dom.window, document: dom.window.document, failed };
}
(async () => {
  const home = await open('index.html');
  assert.equal(home.document.title, 'Home · rotari');
  assert.match(home.document.querySelector('.home-server').textContent, /v9\.9\.9-demo/);
  assert.match(home.document.querySelector('.home-basedirs').textContent, /train|1/);
  assert.equal(home.document.querySelector('.sidebar-usage-link').hidden, false);
  assert.equal(home.document.querySelector('.sidebar-home-link').hidden, false);
  assert.deepEqual(home.failed, []);

  const overview = await open('projects/index.html');
  assert.equal(overview.document.title, 'All projects · rotari');
  assert.match(overview.document.querySelector('#app').textContent, /train/);
  assert.deepEqual(overview.failed, []);

  const usage = await open('usage/index.html');
  assert.match(usage.document.querySelector('#app').textContent, /Wall time by project/);
  assert.deepEqual(usage.failed, []);

  // Scheduled lists the recorded tasks, with nothing to change them.
  assert.equal(home.document.querySelector('.sidebar-scheduled-link').getAttribute('href').endsWith('/scheduled/'), true);
  const scheduled = await open('scheduled/index.html');
  const tasks = [...scheduled.document.querySelectorAll('.scheduled-tasks .scheduled-task')].map((task) => task.textContent);
  assert.deepEqual(tasks, ['Node probe: gpu-nodes', 'Cluster: university']);
  assert.equal(scheduled.document.querySelector('.scheduled-off').hidden, true);
  assert.match(scheduled.document.querySelector('.scheduled-looked').textContent, /^Last looked for due tasks /);
  assert.equal(scheduled.document.querySelectorAll('.scheduled-tasks button, .probe-hosts-add, .clusters-add').length, 0);
  assert.deepEqual(scheduled.failed, []);

  // Host report shows the recorded report for each window.
  assert.equal(home.document.querySelector('.sidebar-hosts-link').hidden, false);
  for (const query of ['', '?since=30d']) {
    const hosts = await open('hosts/index.html', query);
    assert.equal(hosts.document.getElementById('page-title').textContent, 'Host report');
    assert.match(hosts.document.querySelector('.hosts-computed').textContent, /^\d+ hosts? in \d+ runs?, attempts from /);
    assert.equal(hosts.document.querySelector('.hosts-error').textContent, '');
    assert.equal(hosts.document.querySelector('.probe-hosts'), null);
    assert.deepEqual(hosts.failed, []);
  }

  // Recent jobs, which the server writes whole, has the same Views.
  const jobs = await open('jobs/index.html');
  assert.equal(jobs.document.querySelector('.sidebar-home-link').getAttribute('href'), '../');
  assert.equal(jobs.document.querySelector('.sidebar-usage-link').hidden, false);
  assert.equal(jobs.document.querySelector('.sidebar-hosts-link').hidden, false);
  assert.equal(jobs.document.querySelector('.sidebar-hosts-link').getAttribute('href'), '../hosts/');
  assert.equal(jobs.document.querySelector('.sidebar-scheduled-link').getAttribute('href'), '../scheduled/');
  assert.equal(jobs.document.querySelector('.sidebar-search-link').hidden, false);
  assert.equal(jobs.document.querySelector('.sidebar-project-link').getAttribute('href'), '../projects/');

  const project = await open('project/train/index.html');
  const notes = [...project.document.querySelectorAll('.sticky-note textarea')].map((note) => note.value);
  assert.deepEqual(notes, ['check the loss']);
  assert.deepEqual(project.failed, []);

  // An example fills the form, searches through it, and shows the recorded
  // rows; another search says it was not recorded.
  const search = await open('search/index.html');
  assert.equal(search.document.querySelector('.sidebar-search-link').hidden, false);
  const example = search.document.querySelector('.history-search-examples button');
  assert.equal(example.textContent, 'Named run');
  example.click();
  await new Promise((resolve) => setTimeout(resolve, 1000));
  const message = () => search.document.getElementById('history-search-message').textContent;
  assert.equal(message(), '1 result');
  assert.match(search.document.getElementById('history-search-results').textContent, /sweep <a&b>/);
  assert.equal(search.document.querySelector('.history-search-scope-project').value, 'train');
  assert.equal(search.document.getElementById('history-search-time-range').value, 'all');
  assert.deepEqual(search.failed, []);
  search.document.querySelector('.history-search-word').value = 'other';
  search.document.getElementById('history-search-form').dispatchEvent(new search.window.Event('submit', { cancelable: true }));
  await new Promise((resolve) => setTimeout(resolve, 500));
  assert.match(message(), /Not recorded in this demo/);

  const other = await open('usage/index.html', '?by=stage');
  assert.match(other.document.querySelector('#app').textContent, /Not recorded in this demo/);

  const write = await project.window.fetch('/api/copy', { method: 'POST', body: '{}' });
  assert.equal(write.status, 403);
  process.exit(0);
})().catch((error) => { console.error(error); process.exit(1); });
`
	command := exec.Command("node", "-e", script, outputDir)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("demo pages in a browser: %v\n%s", err, output)
	}
}

// An export works below directories and with projects named like its own
// pages, and its links, a notification's included, stay in it.
func TestStaticDemoLinksStayInTheExport(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	day := time.Now().Add(-2 * time.Hour)
	for _, project := range []string{"usage", "project"} {
		writeActivityRun(t, baseDir, project, "run-1", "", day, day.Add(time.Hour))
	}
	demo := staticDemoSite(t, baseDir)
	event := notification.NewRunEvent("usage", model.RunSummary{RunID: "run-1", ExitCode: 1, Results: []model.JobResult{{ExitCode: 1}}}, day)
	if err := demo.NotificationLog.Append(baseDir, []notification.Event{event}); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(t.TempDir(), "site")
	if err := demo.generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const output = process.argv[1];
const open = async (base, page) => {
  const window = new JSDOM(fs.readFileSync(output + page + 'index.html', 'utf8'), {
    runScripts: 'dangerously', url: 'http://export.local' + base + page, virtualConsole: new VirtualConsole(),
    beforeParse(window) {
      Object.assign(window, { Response, Request, Headers });
      window.setInterval = () => 1;
      window.eval(fs.readFileSync(output + '/static-recorded.js', 'utf8'));
    },
  }).window;
  await new Promise((resolve) => setTimeout(resolve, 700));
  return window;
};
(async () => {
  for (const base of ['', '/project/site', '/usage']) {
    for (const page of ['/', '/usage/', '/project/usage/', '/project/project/run/run-1/']) {
      const window = await open(base, page);
      assert.equal(window.staticRootPath(), base, 'root of ' + base + page);
      const links = [...window.document.querySelectorAll('a[href^="/"]')].map((link) => link.getAttribute('href'));
      for (const href of links) {
        const file = decodeURI(href.split(/[?#]/)[0]);
        assert.ok(file.startsWith(base + '/') || file === base, base + page + ' links ' + href);
        assert.ok(fs.existsSync(output + file.slice(base.length)), base + page + ' links ' + href + ', which the export lacks');
      }
      const inbox = window.document.querySelector('.notification-inbox-list a');
      assert.ok(inbox, base + page + ' has no notification link');
      assert.equal(inbox.getAttribute('href').split('?')[0], base + '/project/usage/run/run-1');
    }
  }
  process.exit(0);
})().catch((error) => { console.error(error); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, outputDir).CombinedOutput(); err != nil {
		t.Fatalf("links of a demo: %v\n%s", err, output)
	}
}

var computedAtPattern = regexp.MustCompile(`"computed_at":"[^"]*"`)

func withoutComputedAt(body string) string {
	body = computedAtPattern.ReplaceAllString(body, `"computed_at":""`)
	// Host report's window ends at the time it was gathered.
	return windowEndsPattern.ReplaceAllString(body, `"$1":""`)
}

var windowEndsPattern = regexp.MustCompile(`"(since|until)":"[^"]*"`)

// A demo opens each exported table in the Table viewer, as a tab of its own page of tabs,
// wherever it is published. A plain export has neither.
func TestStaticDemoOpensTablesInTabs(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	f := newArtifactFixture(t)
	demo := staticDemoSite(t, f.baseDir)
	demo.StaticArtifactContents = true
	outputDir := filepath.Join(t.TempDir(), "site")
	if err := demo.generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	views, err := os.ReadFile(filepath.Join(outputDir, "_views", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(views), `="/`) || strings.Contains(string(views), "__ROTARI_") {
		t.Errorf("the page of tabs names files from the server's root, or has a slot left:\n%s", views)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const [output, runID] = process.argv.slice(1);
const open = (file, url, more) => new JSDOM(fs.readFileSync(output + file, 'utf8'), {
  runScripts: 'dangerously', url: 'http://export.local/site' + url, virtualConsole: new VirtualConsole(),
  beforeParse(window) { window.setInterval = () => 1; window.Response = Response; window.matchMedia = () => ({ matches: false, addEventListener() {} }); more?.(window); },
}).window;
(async () => {
  const run = '/project/default/run/' + runID + '/';
  const page = open(run + 'index.html', run, (window) => window.eval(fs.readFileSync(output + '/static-recorded.js', 'utf8')));
  await new Promise((resolve) => setTimeout(resolve, 300));
  assert.equal(page.opensViewTabs(), true);
  await page.showArtifacts('default', runID, 'job-1', '');
  await new Promise((resolve) => setTimeout(resolve, 300));
  const links = [...page.document.querySelectorAll('a.launch-viewer')];
  assert.deepEqual(links.map((link) => link.getAttribute('href')), ['/site/tableview/0/', '/site/tableview/1/'].slice(0, links.length));
  assert.ok(links.length > 0, 'no table has a Table viewer link');
  assert.ok(links.every((link) => link.dataset.view === 'Table viewer'));
  for (const link of links) assert.ok(fs.existsSync(output + link.getAttribute('href').slice('/site'.length) + 'index.html'));

  const hash = '#' + new URLSearchParams({ page: '..' + run, open: '../tableview/0/', name: 'Table viewer' });
  const tabs = open('/_views/index.html', '/_views/' + hash, (window) => { window.fetch = () => { throw new Error('a demo asked for its apps'); }; });
  tabs.eval(fs.readFileSync(output + '/_views/view_tabs.js', 'utf8'));
  assert.deepEqual([...tabs.document.querySelectorAll('iframe')].map((frame) => frame.src), ['http://export.local/site' + run, 'http://export.local/site/tableview/0/']);
  assert.equal(tabs.document.querySelectorAll('.views-tab')[1].querySelector('svg path').getAttribute('d').startsWith('M2 3h12v10H2zM2 6.5'), true);

  // The README's link offers the table behind Home, which loads when it is shown.
  const both = open('/_views/index.html', '/_views/#page=../&open=../tableview/0/&name=Table%20viewer&show=page');
  both.eval(fs.readFileSync(output + '/_views/view_tabs.js', 'utf8'));
  assert.deepEqual([...both.document.querySelectorAll('.views-tab [role=tab]')].map((tab) => [tab.textContent, tab.getAttribute('aria-selected')]), [['rotari', 'true'], ['Table viewer', 'false']]);
  assert.deepEqual([...both.document.querySelectorAll('iframe')].map((frame) => frame.src), ['http://export.local/site/']);
  both.document.querySelectorAll('.views-tab [role=tab]')[1].click();
  assert.equal(both.document.querySelectorAll('iframe')[1].src, 'http://export.local/site/tableview/0/');

  // It may offer several.
  const several = open('/_views/index.html', '/_views/#page=../&open=../tableview/0/&name=Table%20viewer&open=../apps/0/&name=TensorBoard&show=page');
  several.eval(fs.readFileSync(output + '/_views/view_tabs.js', 'utf8'));
  assert.deepEqual([...several.document.querySelectorAll('.views-tab [role=tab]')].map((tab) => [tab.textContent, tab.getAttribute('aria-selected')]), [['rotari', 'true'], ['Table viewer', 'false'], ['TensorBoard', 'false']]);
  several.document.querySelectorAll('.views-tab [role=tab]')[2].click();
  assert.equal(several.document.querySelectorAll('iframe')[1].src, 'http://export.local/site/apps/0/');
  process.exit(0);
})().catch((error) => { console.error(error); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, outputDir, f.runID).CombinedOutput(); err != nil {
		t.Fatalf("tabs of a demo: %v\n%s", err, output)
	}

	plain := siteFor(f.baseDir)
	plain.StaticArtifactContents = true
	plainDir := filepath.Join(t.TempDir(), "plain")
	if err := plain.generateStaticWeb(plainDir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"_views", staticTableViewDirectory} {
		if _, err := os.Stat(filepath.Join(plainDir, name)); !os.IsNotExist(err) {
			t.Errorf("a plain export has %s (%v)", name, err)
		}
	}
}
