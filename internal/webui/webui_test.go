package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobcontrol"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/queueops"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

func testStore() stateinternal.Store {
	return stateinternal.NewStore(0o755, 0o644)
}

// envRunID is the variable testOptions documents.
const envRunID = "ROTARI_RUN_ID"

// testOptions serves baseDir with the built-in executors and no CLI
// metadata.
func testOptions(baseDir string, allowControl bool) Options {
	store := testStore()
	executors := executor.NewRegistry(store, func(string, ...any) {})
	return Options{
		BaseDir: baseDir, RootBaseDir: baseDir, AllowControl: allowControl, Notifications: true,
		Store:      store,
		Editor:     queueops.Editor{Store: store, Executors: executors, NewJobID: func() string { return "new-job" }, UnregisterRun: func(string) error { return nil }},
		Controller: jobcontrol.Controller{Store: store, Executors: executors},
		Executors:  executors.Names(),
		Environments: []webprojection.EnvironmentDefinition{
			{Name: envRunID, CLIDefault: true, Job: true, Array: true, Description: "Current run ID; --run-id default."},
		},
		// A stand-in for the CLI's TOML template.
		ConfigTemplate: func() ([]byte, error) { return []byte("[run]\n"), nil },
	}
}

// testRunner is a run lifecycle wired as the CLI wires it for config files.
func testRunner() projectrun.Runner {
	store := testStore()
	return projectrun.Runner{
		Store: store, Executors: executor.NewRegistry(store, nil),
		ConfigPaths: func(paths stateinternal.ProjectPaths, _ string) []string {
			return config.PathsForRun(paths.BaseDir, paths.ProjectName)
		},
	}
}

func writeRunContext(paths stateinternal.ProjectPaths, runID, cwd string) error {
	return testRunner().WriteContext(paths, projectrun.Start{RunID: runID, CWD: cwd})
}

func finishRunContext(paths stateinternal.ProjectPaths, runID string) error {
	return testRunner().FinishContext(paths, runID)
}

func writeSchedulerStatus(jobDir, state string) {
	executor.WriteSchedulerStatus(testStore(), jobDir, state, time.Now())
}

func siteFor(baseDir string) site {
	return site{Options: testOptions(baseDir, true)}
}

func testSite() site {
	return siteFor("")
}

func compactWebHTML(value string) string {
	value = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, value)
	value = strings.ReplaceAll(value, `"`, `'`)
	// Prettier adds trailing commas before closing brackets when it wraps a
	// call/array/object onto multiple lines; strip them so marker literals
	// don't depend on incidental line-wrapping.
	for _, closer := range []string{")", "]", "}"} {
		value = strings.ReplaceAll(value, ","+closer, closer)
	}
	return value
}

func webContains(html, marker string) bool {
	return strings.Contains(compactWebHTML(html), compactWebHTML(marker))
}

func TestWebHTMLJavaScriptSyntax(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	scripts := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllStringSubmatch(testSite().webHTML(), -1)
	if len(scripts) < 2 {
		t.Fatalf("web HTML has %d scripts, want the theme script and the app", len(scripts))
	}
	for index, script := range scripts {
		path := filepath.Join(t.TempDir(), "web"+strconv.Itoa(index)+".js")
		if err := os.WriteFile(path, []byte(script[1]), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command("node", "--check", path).CombinedOutput(); err != nil {
			t.Fatalf("web JavaScript syntax check of script %d failed: %v\n%s", index, err, output)
		}
	}
}

// The theme choice applies a stored choice before the page is drawn, falls
// back to following the OS, and stores a new choice, on both page kinds.
func TestWebThemeChoice(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	pages := map[string]string{
		"web":  testSite().webHTML(),
		"jobs": jobsHTML("/", []string{"demo"}, nil, jobsSelection{}, true, true),
	}
	script := `
const { JSDOM } = require('jsdom');
const fs = require('fs');
const html = fs.readFileSync(process.argv[1], 'utf8');
const theme = html.match(/<script>([\s\S]*?)<\/script>/)[1];
function load(stored) {
  // Only the theme script runs: it is what sets the theme before drawing.
  const page = html.replace(/<script>[\s\S]*?<\/script>/g, '');
  const dom = new JSDOM(page, { url: 'http://localhost/', runScripts: 'outside-only' });
  if (stored !== null) dom.window.localStorage.setItem('rotari-theme', stored);
  dom.window.eval(theme);
  return dom;
}
let dom = load('dark');
if (dom.window.document.documentElement.dataset.theme !== 'dark') process.exit(1);
dom.window.document.dispatchEvent(new dom.window.Event('DOMContentLoaded'));
const select = dom.window.document.getElementById('theme-choice');
if (!select || select.value !== 'dark') process.exit(2);
if ([...select.options].map(option => option.value).join() !== 'system,light,dark') process.exit(3);
select.value = 'system';
select.dispatchEvent(new dom.window.Event('change'));
if ('theme' in dom.window.document.documentElement.dataset) process.exit(4);
if (dom.window.localStorage.getItem('rotari-theme') !== 'system') process.exit(5);
select.value = 'light';
select.dispatchEvent(new dom.window.Event('change'));
if (dom.window.document.documentElement.dataset.theme !== 'light') process.exit(6);
dom = load('purple');
if ('theme' in dom.window.document.documentElement.dataset) process.exit(7);
dom = load(null);
if ('theme' in dom.window.document.documentElement.dataset) process.exit(8);
`
	for name, page := range pages {
		if !strings.Contains(page, `<select id="theme-choice">`) {
			t.Fatalf("%s page has no theme choice", name)
		}
		if head := page[:strings.Index(page, "</head>")]; !strings.Contains(head, `const key = "rotari-theme";`) {
			t.Fatalf("%s page does not apply the theme in <head>", name)
		}
		path := filepath.Join(t.TempDir(), name+".html")
		if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command("node", "-e", script, path).CombinedOutput(); err != nil {
			t.Fatalf("%s page theme choice failed: %v\n%s", name, err, output)
		}
	}
}

func TestWebHistorySearchPageRenders(t *testing.T) {
	html := testSite().webHTML()
	for _, marker := range []string{
		"href=\"/search/\"",
		"history-search-form",
		"Search range",
		"history-search-conditions",
		"history-search-scopes",
		"history-search-target",
		"history-search-ignore-case",
		"history-search-fuzzy",
		"Ignore case",
		"Fuzzy search",
		"Search for",
		"Choose basedir",
		"All projects",
		"All runs",
		"Last 24 hours",
		"All history",
		"/api/history-search",
		"/api/history-search-options",
	} {
		if !strings.Contains(html, marker) {
			t.Errorf("Web HTML is missing history search marker %q", marker)
		}
	}
	if strings.Contains(html, "history-search-basedirs input[type=\"checkbox\"]") {
		t.Fatal("history search still uses a basedir checkbox list")
	}
	if strings.Contains(html, `class="history-search-condition"><select class="history-search-target"`) {
		t.Fatal("search target is still repeated on each condition row")
	}
	if !strings.Contains(html, `id="history-search-ignore-case" type="checkbox" checked`) {
		t.Fatal("Ignore case is not enabled by default")
	}
	if !strings.Contains(html, `id="history-search-fuzzy" type="checkbox" />`) {
		t.Fatal("Fuzzy search is not disabled by default")
	}
}

func TestHistorySearchScopeSelectorsLoadHierarchically(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	code, err := json.Marshal(webAppSearchJS)
	if err != nil {
		t.Fatal(err)
	}
	script := `
const vm = require('vm');
const code = ` + string(code) + `;
const project = { value: '', disabled: true, innerHTML: '', optionsHTML: '', insertAdjacentHTML(_where, html) { this.optionsHTML += html; }, closest() { return row; } };
const run = { value: '', disabled: true, innerHTML: '', optionsHTML: '', insertAdjacentHTML(_where, html) { this.optionsHTML += html; } };
const row = { querySelector(selector) { return selector === '.history-search-scope-project' ? project : run; } };
const basedir = { value: 'base-a', closest() { return row; } };
const scopeRun = run;
row.querySelector = selector => selector === '.history-search-scope-project'
	? project
	: selector === '.history-search-scope-basedir'
		? basedir
		: scopeRun;
const requests = [];
const location = { textContent: 'loading...' };
const app = { className: '', innerHTML: '' };
const pageTitle = { textContent: '' };
const summary = { textContent: '' };
const pageHeadingSection = { hidden: false };
pageTitle.closest = () => pageHeadingSection;
const headerHome = { innerHTML: '' };
const headerTitle = { textContent: 'rotari Web' };
const form = { addEventListener() {} };
const resultContainer = { innerHTML: '' };
const makeRemoveButton = () => ({ removed: false, remove() { this.removed = true; } });
const firstScope = {
	removeButton: makeRemoveButton(),
	querySelector(selector) {
		if (selector === '.history-search-scope-remove') return this.removeButton && !this.removeButton.removed ? this.removeButton : null;
		if (selector === '.history-search-scope-basedir') return basedir;
		if (selector === '.history-search-scope-project') return project;
		if (selector === '.history-search-scope-run') return scopeRun;
		return null;
	},
};
const secondScope = {
	removeButton: makeRemoveButton(),
	querySelector(selector) {
		if (selector === '.history-search-scope-remove') return this.removeButton && !this.removeButton.removed ? this.removeButton : null;
		if (selector === '.history-search-scope-basedir') return basedir;
		if (selector === '.history-search-scope-project') return project;
		if (selector === '.history-search-scope-run') return scopeRun;
		return null;
	},
	insertAdjacentHTML() { this.removeButton = makeRemoveButton(); },
};
const scopeContainer = { children: [firstScope, secondScope] };
const diagnosisField = { value: 'job:diagnosis', closest() { return diagnosisCondition; } };
const diagnosisValue = {
	value: 'Old diagnosis', dataset: {}, disabled: false, isConnected: true, innerHTML: '',
	set outerHTML(html) { this.innerHTML = html; this.value = ''; },
	closest() { return diagnosisCondition; },
};
const diagnosisCondition = {
	querySelector(selector) {
		return selector === '.history-search-field' ? diagnosisField : diagnosisValue;
	},
};
let scrolledJob = '';
const runRows = Array.from({ length: 25 }, (_, index) => ({
	dataset: { jobId: 'job-' + index },
	classList: { add(name) { this.added = name; } },
	scrollIntoView() { scrolledJob = this.dataset.jobId; },
}));
const runTable = {
	closest: () => null,
	querySelectorAll: () => runRows,
};
let formLookups = 0;
let diagnosisRequestMethod = "";
const context = {
	executorNames: ['local', 'ssh', 'slurm'],
	registeredBasedirs: [
		{ id: 'base-a', path: '/state/a', current: true },
		{ id: 'base-b', path: '/state/b' },
	],
	mountedBasedirID: 'base-b',
	location: { ...location, pathname: '/project/demo/run/run-1', search: '?job_id=job-21' },
	pageParts: () => ['project', 'demo', 'run', 'run-1'],
	paginationState: { job: { page: 0 } },
	paginationPageSize: 20,
	paginateTable: (table, key) => { context.paginatedTable = table; context.paginatedKey = key; },
	esc: value => String(value),
	basedirURL: (_id, path) => path,
	basedirLabelText: entry => entry.path,
	statusPill: status => status,
	idIconHTML: () => '',
	idIconData: () => '',
	basedirIconKey: () => '',
	basedirIconKeyByID: () => '',
	pageBasedirIconKey: () => '',
	idIconSelectHTML: (_kind, selectHTML) => selectHTML,
	syncIdIconSelect: () => {},
	syncIdIconSelects: () => {},
	setCrumbs: (trail, copyPath) => { context.crumbs = trail; context.crumbsCopyPath = copyPath; },
	document: {
		querySelector(selector) {
			if (selector === '.header-home') return headerHome;
			if (selector === '.header-title-text') return headerTitle;
			return null;
		},
		getElementById(id) {
			if (id === 'app') return app;
			if (id === 'location') return location;
			if (id === 'page-title') return pageTitle;
			if (id === 'summary') return summary;
			if (id === 'history-search-results') return resultContainer;
			if (id === 'history-search-scopes') return scopeContainer;
			if (id === 'history-search-form') return ++formLookups === 1 ? null : form;
			return null;
		},
		querySelectorAll(selector) {
			if (selector === '#app table.runs') return [runTable];
			if (selector === '.history-search-scope-row') return [firstScope, secondScope];
			if (selector === '.history-search-scope-basedir') return [basedir];
			if (selector === '.history-search-condition .history-search-field') return [diagnosisField];
			return [];
		},
	},
	fetch: async (url, init = {}) => {
		requests.push(url);
		if (String(url).includes('/api/history-search-diagnoses')) diagnosisRequestMethod = init.method || 'GET';
		return { ok: true, json: async () => String(url).includes('project_name=')
			? { runs: [{ id: 'run-1', name: 'nightly', status: 'success' }] }
			: String(url).includes('/api/history-search-diagnoses')
				? { diagnoses: ['Permission denied'] }
				: { projects: ['project-a'] } };
	},
	URLSearchParams,
		decodeURIComponent,
};
vm.createContext(context);
vm.runInContext(code, context);
(async () => {
	if (!context.historySearchValueControl('run', 'status').startsWith('<select')) throw new Error('run status is not a dropdown');
	if (!context.historySearchValueControl('job', 'status').startsWith('<select')) throw new Error('job status is not a dropdown');
	const executorDropdown = context.historySearchValueControl('job', 'executor');
	if (!executorDropdown.startsWith('<select') || !executorDropdown.includes('slurm')) throw new Error('executor is not a dropdown with executor options');
	if (!context.historySearchValueControl('job', 'command').startsWith('<input')) throw new Error('free-text attributes lost their input');
	const projectFields = context.historySearchOptionsHTML('project');
	const runFields = context.historySearchOptionsHTML('run');
	const jobFields = context.historySearchOptionsHTML('job');
	if (!projectFields.includes('project:project_name')) throw new Error('project target is missing its attribute');
	if (!runFields.includes('project:project_name') || !runFields.includes('run:run_name') || !runFields.includes('run:host') || !runFields.includes('run:working_directory')) throw new Error('run target is missing project/run attributes');
	if (!jobFields.includes('project:project_name') || !jobFields.includes('run:run_name') || !jobFields.includes('run:host') || !jobFields.includes('run:working_directory') || !jobFields.includes('job:command') || !jobFields.includes('job:host') || !jobFields.includes('job:working_directory') || !jobFields.includes('job:diagnosis')) throw new Error('job target is missing project/run/job attributes');
	if (!context.historySearchValueControl('run', 'host').startsWith('<input') || !context.historySearchValueControl('run', 'working_directory').startsWith('<input') || !context.historySearchValueControl('job', 'host').startsWith('<input') || !context.historySearchValueControl('job', 'working_directory').startsWith('<input')) throw new Error('host and working directory values should use text inputs');
	if (!context.historySearchValueControl('job', 'diagnosis').startsWith('<select')) throw new Error('diagnosis is not a selectable job attribute');
	const runStatus = context.historySearchValueControl('run', 'status');
	const jobStatus = context.historySearchValueControl('job', 'status');
	const executor = context.historySearchValueControl('job', 'executor');
	if (!runStatus.startsWith('<select') || !runStatus.includes('Choose status') || !runStatus.includes('failed')) throw new Error('run status is not a dropdown');
	if (!jobStatus.startsWith('<select') || !jobStatus.includes('Choose status') || !jobStatus.includes('blocked') || !jobStatus.includes('running (recorded)') || !jobStatus.includes('waiting (recorded)') || !jobStatus.includes('suspended (recorded)') || !jobStatus.includes('pending') || !jobStatus.includes('unknown')) throw new Error('job status dropdown is missing recorded or unknown states');
	if (!executor.startsWith('<select') || !executor.includes('Choose executor') || !executor.includes('slurm')) throw new Error('executor is not a dropdown');
	const pendingDiagnosis = context.historySearchValueControl('job', 'diagnosis');
	if (!pendingDiagnosis.includes('disabled')) throw new Error('diagnosis dropdown should wait for candidates');
	if (!context.historySearchValueControl('job', 'command').startsWith('<input')) throw new Error('free-text attribute does not use text input');
	context.historySearchRenderResults([{
		target: 'job', basedir_id: 'base-a', project_name: 'demo', run_id: 'run-1',
		job_id: 'job-21', job_name: 'compile', run_name: 'nightly', command: 'make build',
	}]);
	if (!resultContainer.innerHTML.includes('?job_id=job-21')) throw new Error('job result link does not identify the selected job');
	context.focusHistorySearchJob();
	if (context.paginationState.job.page !== 1 || scrolledJob !== 'job-21' || !context.paginatedKey) throw new Error('run page did not scroll to the matching job row');
	const scopeHTML = context.historySearchScopeHTML();
	if (!scopeHTML.includes('value="base-b" selected>')) throw new Error('mounted basedir was not selected by default');
	context.mountedBasedirID = '';
	if (!context.historySearchScopeHTML().includes('value="base-a" selected>')) throw new Error('current basedir was not selected by default');
	if (!scopeHTML.includes('<option value="*">All basedirs</option>')) throw new Error('all basedirs is not a choice');
	const requestsBeforeAll = requests.length;
	basedir.value = '*';
	await context.historySearchBasedirChanged(basedir);
	if (!project.disabled || !run.disabled || requests.length !== requestsBeforeAll) throw new Error('all basedirs should not offer projects or runs');
	const allScopes = context.historySearchSelectedScopes();
	if (JSON.stringify(allScopes[0]) !== '{"all_basedirs":true}') throw new Error('all basedirs request is wrong: ' + JSON.stringify(allScopes));
	if (!context.historySearchSpansBasedirs(allScopes) || context.historySearchSpansBasedirs([{ basedir_id: 'base-a' }, { basedir_id: 'base-a', project_name: 'demo' }])) throw new Error('searches over several basedirs were not told apart');
	if (!context.historySearchResultMessage({ total: 1, unsearched: [{ basedir_id: 'base-b', basedir_path: '/state/b', error: 'basedir does not exist' }] }).includes('Not searched: /state/b (basedir does not exist)')) throw new Error('unsearched basedir is not reported');
	const unread = ['r1', 'r2', 'r3', 'r4', 'r5'].map(id => ({ project_name: 'demo', run_id: id, error: 'broken' }));
	const unreadMessage = context.historySearchResultMessage({ total: 0, unread });
	if (!unreadMessage.includes('demo / r1 (broken)') || unreadMessage.includes('r4') || !unreadMessage.includes('and 2 more')) throw new Error('unread runs are not reported: ' + unreadMessage);
	const kinds = context.historySearchValueControl('job', 'failure_kind');
	if (!kinds.startsWith('<select') || !kinds.includes('Choose failure kind') || !kinds.includes('unmet_requirement')) throw new Error('failure kind is not a dropdown');
	if (!context.historySearchOptionsHTML('job').includes('job:log')) throw new Error('log is not a job attribute');
	if (!context.historySearchValueControl('job', 'tag').includes('KEY=VALUE')) throw new Error('tag does not say what to type');
	basedir.value = 'base-a';
	context.renderHistorySearchPage();
	if (!context.crumbs || context.crumbs.at(-1)[0] !== 'History search') throw new Error('history search page is not named in the breadcrumbs');
	if (pageTitle.textContent !== 'History search') throw new Error('history search page title is not set');
	if (summary.textContent !== 'Search project, run, and job history in the ranges you choose.') throw new Error('history search description is not shown under the page title');
	if (app.innerHTML.includes('history-search-intro')) throw new Error('history search intro box is still rendered');
	context.historySearchUpdateScopeControls(scopeContainer);
	if (firstScope.querySelector('.history-search-scope-remove')) throw new Error('first search range unexpectedly has a remove button');
	if (!secondScope.querySelector('.history-search-scope-remove')) throw new Error('additional search range is missing its remove button');
	await context.historySearchInitializeScopes();
	if (project.disabled || !project.optionsHTML.includes('project-a')) throw new Error('basedir did not load project options');
	project.value = 'project-a';
	await context.historySearchProjectChanged(project);
	if (run.disabled || !run.optionsHTML.includes('run-1') || !run.optionsHTML.includes('nightly')) throw new Error('project did not load run options');
	diagnosisValue.value = 'Old diagnosis';
	await context.historySearchUpdateValueControl(diagnosisField);
	if (!requests.some(url => String(url).includes('/api/history-search-diagnoses'))) throw new Error('diagnosis candidate API was not called');
	if (diagnosisRequestMethod !== 'GET') throw new Error('diagnosis candidates should be loaded from the fixed rule list without scanning search ranges');
	if (requests.filter(url => String(url).includes('/api/history-search-options')).length !== 2) throw new Error('expected one basedir/project options request per hierarchy level');
	if (!diagnosisValue.innerHTML.includes('Permission denied') || diagnosisValue.innerHTML.includes('Old diagnosis')) throw new Error('diagnosis options did not use the known rule names: ' + diagnosisValue.innerHTML);
	if (diagnosisValue.disabled) throw new Error('diagnosis dropdown stayed disabled after receiving candidates');
})().catch(error => { console.error(error); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("history search dropdowns did not load hierarchically: %v\n%s", err, output)
	}
}

func TestGenerateStaticWebIncludesHistorySearchPage(t *testing.T) {
	baseDir := t.TempDir()
	outputDir := filepath.Join(t.TempDir(), "site")
	if err := siteFor(baseDir).generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(outputDir, "search", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "History search runs on the rotari web server, so this static export cannot search.") {
		t.Fatal("static history search page does not explain that search requires the live Web UI")
	}
	if _, err := os.Stat(filepath.Join(outputDir, "search", "web_styles.css")); err != nil {
		t.Fatalf("static history search stylesheet missing: %v", err)
	}
}

func TestWebHistorySearchScopesAcrossSelectedBasedirs(t *testing.T) {
	baseA, baseB := t.TempDir(), t.TempDir()
	for _, item := range []struct {
		baseDir string
		project string
		runID   string
	}{
		{baseDir: baseA, project: "project-a", runID: "run-a"},
		{baseDir: baseB, project: "project-b", runID: "run-b"},
	} {
		paths, err := stateinternal.ResolveProjectPaths(item.baseDir, item.project)
		if err != nil {
			t.Fatal(err)
		}
		runDir := filepath.Join(paths.RunsDir, item.runID)
		if err := os.MkdirAll(runDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Name: "build", Command: []string{"make", "build"}}}}); err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{
			RunID: item.runID, RunName: "nightly", Status: "success",
			StartedAt: "2026-10-01T10:00:00Z", FinishedAt: "2026-10-01T10:01:00Z",
			Results: []model.JobResult{{ID: "job-1", ExitCode: 1, Diagnoses: []model.RuleDiagnosis{{Name: "Out of memory", Evidence: "allocation failed"}}}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	options := testOptions(baseA, false)
	options.BaseDirs = []string{baseA, baseB}
	diagnosisRecorder := httptest.NewRecorder()
	Handler(options).ServeHTTP(diagnosisRecorder, httptest.NewRequest(http.MethodGet, "/api/history-search-diagnoses", nil))
	if diagnosisRecorder.Code != http.StatusOK {
		t.Fatalf("diagnosis options status = %d, body = %s", diagnosisRecorder.Code, diagnosisRecorder.Body.String())
	}
	var diagnosisOptions struct {
		Diagnoses []string `json:"diagnoses"`
	}
	if err := json.Unmarshal(diagnosisRecorder.Body.Bytes(), &diagnosisOptions); err != nil {
		t.Fatal(err)
	}
	containsKnownDiagnosis := false
	containsLegacyDiagnosis := false
	for _, diagnosis := range diagnosisOptions.Diagnoses {
		containsKnownDiagnosis = containsKnownDiagnosis || diagnosis == "Permission denied"
		containsLegacyDiagnosis = containsLegacyDiagnosis || diagnosis == "Out of memory"
	}
	if !containsKnownDiagnosis || containsLegacyDiagnosis {
		t.Fatalf("diagnosis options = %#v, want standard names only", diagnosisOptions.Diagnoses)
	}
	for _, test := range []struct {
		query string
		check func(*testing.T, []byte)
	}{
		{
			query: "basedir_id=" + url.QueryEscape(basedirID(baseA)),
			check: func(t *testing.T, data []byte) {
				var got historySearchOptionsResponse
				if err := json.Unmarshal(data, &got); err != nil {
					t.Fatal(err)
				}
				if len(got.Projects) != 1 || got.Projects[0] != "project-a" {
					t.Fatalf("basedir project options = %#v", got.Projects)
				}
			},
		},
		{
			query: "basedir_id=" + url.QueryEscape(basedirID(baseA)) + "&project_name=project-a",
			check: func(t *testing.T, data []byte) {
				var got historySearchOptionsResponse
				if err := json.Unmarshal(data, &got); err != nil {
					t.Fatal(err)
				}
				if len(got.Runs) != 1 || got.Runs[0].ID != "run-a" {
					t.Fatalf("project run options = %#v", got.Runs)
				}
			},
		},
	} {
		request := httptest.NewRequest(http.MethodGet, "/api/history-search-options?"+test.query, nil)
		recorder := httptest.NewRecorder()
		Handler(options).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("history search options status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		test.check(t, recorder.Body.Bytes())
	}
	input := historySearchAPIRequest{
		HistorySearchRequest: webprojection.HistorySearchRequest{Filters: []webprojection.HistorySearchFilter{{Target: webprojection.HistorySearchJob, Field: "command", Word: "BUILD"}}},
		Scopes: []webprojection.HistorySearchScope{
			{BaseDirID: basedirID(baseA)},
			{BaseDirID: basedirID(baseB)},
		},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/history-search", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	Handler(options).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("cross-basedir search status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result webprojection.HistorySearchResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.Rows) != 2 || result.Rows[0].BaseDirID == result.Rows[1].BaseDirID {
		t.Fatalf("cross-basedir search result = %#v, want one matching job from each basedir", result)
	}
	input.Scopes = []webprojection.HistorySearchScope{{
		BaseDirID: basedirID(baseB), ProjectName: "project-b", RunID: "run-b",
	}}
	body, err = json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request = httptest.NewRequest(http.MethodPost, "/api/history-search", bytes.NewReader(body))
	recorder = httptest.NewRecorder()
	Handler(options).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("scoped search status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || result.Rows[0].BaseDirID != basedirID(baseB) {
		t.Fatalf("basedir-scoped search = %#v, want only baseB", result)
	}
}

func TestWebHistorySearchRejectsUnknownBasedir(t *testing.T) {
	baseDir := t.TempDir()
	options := testOptions(baseDir, false)
	input := historySearchAPIRequest{
		HistorySearchRequest: webprojection.HistorySearchRequest{Filters: []webprojection.HistorySearchFilter{{Target: webprojection.HistorySearchProject, Field: "project_name", Word: "demo"}}},
		Scopes:               []webprojection.HistorySearchScope{{BaseDirID: "not-registered"}},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/history-search", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	Handler(options).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unknown basedir status = %d, want 400; body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestWebHTMLRendersState(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/projects/',
  virtualConsole,
  beforeParse(window) {
    window.fetch = async () => ({ok: true, json: async () => state});
    window.setInterval = () => 1;
  },
});
setTimeout(() => {
  const app = dom.window.document.getElementById('app');
  if (errors.length) {
    console.error(errors.join('\n'));
    process.exit(1);
  }
  if (!app || app.querySelector('.page-loading')) process.exit(2);
	const viewConfig = dom.window.document.querySelector('.config-button');
	const generateConfig = dom.window.document.querySelector('.generate-config-button');
	if (!viewConfig || !viewConfig.disabled || !generateConfig || generateConfig.textContent !== 'Generate config') process.exit(3);
	for (let i = 0; i < 3; i++) dom.window.addConfigButton();
	const notificationConfigButtons = dom.window.document.querySelectorAll('.notification-config-button');
	const generateNotificationConfigButton = dom.window.document.querySelector('.notification-generate-config-button');
	if (notificationConfigButtons.length !== 1 || notificationConfigButtons[0].textContent !== 'Notification config') process.exit(11);
	if (!generateNotificationConfigButton || generateNotificationConfigButton.textContent !== 'Generate notification config') process.exit(29);
	if (!generateNotificationConfigButton.onclick.toString().includes('showGenerateNotificationConfig')) process.exit(30);
	const viewsHeading = [...dom.window.document.querySelectorAll('.sidebar-section-heading')].find(heading => heading.textContent.trim() === 'Views');
	const homeLink = viewsHeading?.nextElementSibling;
	if (!homeLink || !homeLink.classList.contains('sidebar-home-link') || homeLink.textContent.trim() !== 'Home' || homeLink.getAttribute('href') !== '/' || homeLink.hidden) process.exit(36);
	const jobsLink = homeLink.nextElementSibling;
	if (!jobsLink || !jobsLink.classList.contains('sidebar-jobs-link') || jobsLink.textContent.trim() !== 'Recent jobs' || jobsLink.getAttribute('href') !== '/jobs/') process.exit(36);
	const activityLink = jobsLink.nextElementSibling;
	const historySearchLink = activityLink?.nextElementSibling;
	const usageLink = historySearchLink?.nextElementSibling;
	const hostsLink = usageLink?.nextElementSibling;
	const scheduledLink = hostsLink?.nextElementSibling;
	if (!activityLink || !activityLink.classList.contains('sidebar-activity-link') || activityLink.textContent.trim() !== 'Activity' || !historySearchLink || !historySearchLink.classList.contains('sidebar-search-link') || historySearchLink.textContent.trim() !== 'History search' || !usageLink || !usageLink.classList.contains('sidebar-usage-link') || usageLink.textContent.trim() !== 'Usage' || usageLink.hidden || !hostsLink || !hostsLink.classList.contains('sidebar-hosts-link') || hostsLink.textContent.trim() !== 'Host report' || hostsLink.getAttribute('href') !== '/hosts/' || hostsLink.hidden || !scheduledLink || scheduledLink.textContent.trim() !== 'Scheduled' || scheduledLink.getAttribute('href') !== '/scheduled/' || scheduledLink.hidden || scheduledLink.nextElementSibling.id !== 'sidebar-recent' || scheduledLink.nextElementSibling.nextElementSibling.textContent.trim() !== 'Registered basedirs') process.exit(36);
	const settingsActions = dom.window.document.getElementById('settings-actions');
	if (notificationConfigButtons[0].parentElement !== settingsActions || generateNotificationConfigButton.parentElement !== settingsActions) process.exit(37);
	const toolbar = dom.window.document.querySelector('.topbar .toolbar');
	const toolbarNames = [...toolbar.children].map(item => item.className || item.id);
	if (JSON.stringify(toolbarNames) !== JSON.stringify(['notification-inbox', 'notify-toggle', 'notes-button', 'notes-dialog', 'stickies-menu', 'launches-button', 'refresh-button', 'settings-menu'])) process.exit(38);
	const settingsNames = [...settingsActions.children].map(button => button.className || button.id);
	if (JSON.stringify(settingsNames) !== JSON.stringify(['config-button', 'generate-config-button', 'notification-config-button', 'notification-generate-config-button', 'launcher-config-button', 'launcher-generate-config-button'])) process.exit(39);
	const channelSettings = { job_failure: true, job_success: false, run_failure: true, run_success: true, max_jobs: 10, fields: [] };
	const fields = ['project', 'attempt_id', 'command'];
	const webhookEditor = dom.window.notificationChannelEditor('webhook', channelSettings, fields);
	const browserEditor = dom.window.notificationChannelEditor('browser', channelSettings, fields);
	if (webhookEditor.querySelector('legend').textContent !== 'External notifications (webhook)') process.exit(12);
	if (!webhookEditor.querySelector('.notification-channel-description').textContent.includes('Slack or Discord')) process.exit(13);
	if (browserEditor.querySelector('legend').textContent !== 'Desktop notifications (this browser)') process.exit(14);
	if (!browserEditor.querySelector('.notification-channel-description').textContent.includes('from this browser')) process.exit(15);
	const webhookExtras = dom.window.document.createElement('div');
	webhookExtras.className = 'notification-webhook-settings';
	webhookExtras.append('Format ');
	const webhookWithExtras = dom.window.notificationChannelEditor('webhook', channelSettings, fields, webhookExtras);
	webhookWithExtras.append(webhookExtras);
	for (const editor of [webhookWithExtras, browserEditor]) {
		const headings = [...editor.querySelectorAll('.notification-setting-group h3')].map(node => node.textContent);
		if (JSON.stringify(headings) !== JSON.stringify(['When to notify', 'Information to send'])) process.exit(16);
		const groups = editor.querySelectorAll('.notification-setting-group');
		if (groups[0].querySelectorAll('input[type="checkbox"]').length !== 4) process.exit(17);
		if (groups[1].querySelectorAll('.notification-field-grid input[type="checkbox"]').length !== fields.length) process.exit(18);
		const maxJobs = editor === webhookWithExtras
			? webhookExtras.querySelector('.notification-max-jobs')
			: groups[1].querySelector('.notification-max-jobs');
		if (!maxJobs || maxJobs.firstElementChild.textContent !== 'Maximum jobs' || maxJobs.lastElementChild !== maxJobs.querySelector('input[type="number"]')) process.exit(19);
	}
	const webhookMaxJobs = webhookExtras.querySelector('.notification-max-jobs');
	if (!webhookMaxJobs || webhookMaxJobs.parentElement !== webhookExtras || webhookExtras.firstElementChild !== webhookMaxJobs || webhookMaxJobs.nextSibling.textContent !== 'Format ') process.exit(27);
	const browserInformation = browserEditor.querySelectorAll('.notification-setting-group')[1];
	if (browserInformation.lastElementChild !== browserInformation.querySelector('.notification-max-jobs')) process.exit(28);
	const modal = dom.window.document.getElementById('output-modal');
	dom.window.document.getElementById('notification-config-editor').dataset.editable = 'true';
	modal.querySelector('strong').textContent = 'Notification config';
	modal.dataset.view = 'notification-config';
	dom.window.openOutputModal(false);
	dom.window.render();
	if (modal.querySelector('strong').textContent !== 'Notification config') process.exit(20);
	if (!dom.window.document.getElementById('modal-log').hidden) process.exit(21);
	if (dom.window.document.getElementById('notification-config-editor').hidden) process.exit(22);
	if (!dom.window.document.querySelector('.output-box').classList.contains('notification-config-output')) process.exit(24);
	if (!dom.window.document.getElementById('copy-modal').hidden) process.exit(23);
	const modalActions = [...modal.querySelector('.modal-actions').children].filter(button => !button.hidden).map(button => button.textContent.trim());
	if (JSON.stringify(modalActions.slice(-3)) !== JSON.stringify(['Save', 'Reload config', 'Close'])) process.exit(26);
	modal.dataset.view = 'generate-config';
	modal.querySelector('strong').textContent = 'Generate config';
	dom.window.render();
	if (modal.querySelector('strong').textContent !== 'Generate config') process.exit(4);
	modal.dataset.view = 'config';
	modal.dataset.editing = 'true';
	dom.window.openOutputModal(false);
	if (!dom.window.document.getElementById('copy-modal').hidden) process.exit(5);
	const editor = dom.window.document.getElementById('config-editor');
	const textarea = editor.querySelector('textarea');
	const save = editor.querySelector('button');
	textarea.dataset.initial = 'original';
	textarea.value = 'original';
	dom.window.updateConfigSaveState(editor);
	if (!save.disabled || textarea.classList.contains('dirty')) process.exit(6);
	textarea.value = 'changed';
	dom.window.updateConfigSaveState(editor);
	if (save.disabled || !textarea.classList.contains('dirty')) process.exit(7);
	dom.window.showPath('/work/job');
	if (!editor.hidden || !dom.window.document.getElementById('config-generator').hidden) process.exit(8);
	if (dom.window.document.getElementById('modal-log').hidden) process.exit(9);
	if (modal.querySelector('strong').textContent !== 'Job path') process.exit(10);
	dom.window.history.pushState({}, '', '/project/default/run/run-1');
	dom.window.eval("state.projects = [{project_name: 'default', config_path: '/state/projects/default/config.toml', runs: [{run_id: 'run-1', context: {config_snapshot_paths: ['/state/projects/default/runs/run-1/configs/config.yaml', '/state/projects/default/runs/run-1/configs/notifications.toml']}}]}];");
	if (JSON.stringify(dom.window.pageConfigPaths()) !== JSON.stringify(['/state/projects/default/config.toml'])) process.exit(58);
	dom.window.addConfigButton();
	if (!dom.window.document.querySelector('.generate-config-button') || !dom.window.document.querySelector('.notification-generate-config-button')) { console.error('run Settings must offer project config generation'); process.exit(43); }
	const currentConfigButton = dom.window.document.querySelector('.config-button');
	if (!currentConfigButton || currentConfigButton.disabled) process.exit(60);
	const runSettingsNames = [...dom.window.document.querySelectorAll('#settings-actions > button')].map(button => button.className);
	dom.window.history.pushState({}, '', '/project/default');
	dom.window.addConfigButton();
	if (JSON.stringify([...dom.window.document.querySelectorAll('#settings-actions > button')].map(button => button.className)) !== JSON.stringify(runSettingsNames)) process.exit(69);
	dom.window.history.pushState({}, '', '/project/default/run/run-1');
	dom.window.addConfigButton();
	let notificationConfigReads = 0;
	let notificationCommandSet = true;
	let generatedNotificationRequest = null;
	const notificationSaveRequests = [];
	dom.window.confirm = () => true;
	dom.window.fetch = async (url, options = {}) => {
		if (String(url).startsWith('/api/config?')) {
			if (!String(url).includes('project_name=default')) throw new Error('wrong project config request: ' + url);
			if (!String(url).includes('run_id=')) return {ok: true, text: async () => JSON.stringify({configs: [
				{scope: 'project', path: '/state/projects/default/config.toml', content: 'quiet = true\n'},
			]})};
			return {ok: true, text: async () => JSON.stringify({configs: [
				{path: '/state/projects/demo/runs/run-1/configs/config.yaml', content: 'run: {}\n'},
				{path: '/state/projects/demo/runs/run-1/configs/notifications.toml', content: '[webhook]\nrun_failure = true\n'},
			]})};
		}
		if (url === '/api/save-config') {
			const saved = JSON.parse(options.body);
			if (saved.project_name !== 'default' || saved.path !== '/state/projects/default/config.toml' || saved.scope !== 'project') throw new Error('wrong config save target');
			return {ok: true, text: async () => JSON.stringify({path: saved.path})};
		}
		if (String(url).startsWith('/api/notification-config')) {
			if (!String(url).includes('project_name=default')) throw new Error('wrong notification project: ' + url);
			notificationConfigReads++;
			const payload = notificationConfigReads === 1
				? { path: '', targets: [{ location: 'basedir', path: '/state/notifications.toml' }] }
				: { path: '/state/notifications.toml', url_set: true, command_set: notificationCommandSet, fields: [], command: { job_failure: false, job_success: false, run_failure: true, run_success: true, max_jobs: 20, fields: [], timeout: '5m0s' }, settings: {
					webhook: { format: 'json', web_url: 'https://rotari.example.test', job_failure: true, job_success: false, run_failure: true, run_success: true, max_jobs: 20, fields: [] },
					browser: { job_failure: true, job_success: false, run_failure: true, run_success: true, max_jobs: 10, fields: [] },
					terminal: { command_failure: true, command_success: false, min_seconds: 45 },
				} };
			return { ok: true, text: async () => JSON.stringify(payload) };
		}
		if (url === '/api/generate-notification-config') {
			generatedNotificationRequest = JSON.parse(options.body);
			return { ok: true, text: async () => '{"path":"/state/notifications.toml"}' };
		}
		if (url === '/api/save-notification-config') {
			notificationSaveRequests.push(JSON.parse(options.body));
			return { ok: true, text: async () => '{"path":"/state/notifications.toml"}' };
		}
		throw new Error('unexpected request: ' + url);
	};
	(async () => {
		await dom.window.showConfig(true);
		const configPath = dom.window.document.getElementById('modal-config-paths');
		const readOnlyNote = dom.window.document.getElementById('config-readonly-note');
		if (readOnlyNote.hidden || !readOnlyNote.textContent.includes('Read only') || !readOnlyNote.textContent.includes('saved with this run')) process.exit(66);
		if (configPath.hidden || !configPath.textContent.includes('/state/projects/demo/runs/run-1/configs/config.yaml') || !configPath.textContent.includes('notifications.toml')) process.exit(52);
		if (configPath.querySelector('[data-copy-value="/state/projects/demo/runs/run-1/configs/config.yaml"]') === null) process.exit(53);
		if (!dom.window.document.querySelector('.output-box').textContent.includes('notifications.toml')) process.exit(59);
		if (modal.querySelector('strong').textContent !== 'Run config snapshot' || !dom.window.document.getElementById('modal-log').textContent.includes('[webhook]')) process.exit(61);
		if (!editor.hidden || !dom.window.document.getElementById('notification-config-editor').hidden || dom.window.document.getElementById('copy-modal').hidden) process.exit(62);
		if (!dom.window.document.getElementById('notification-config-save').hidden || !dom.window.document.getElementById('notification-config-reload').hidden) process.exit(63);
		let copiedSnapshot = '';
		dom.window.copyText = async text => { copiedSnapshot = text; };
		await dom.window.copyModalOutput(dom.window.document.getElementById('copy-modal'));
		if (!copiedSnapshot.includes('[webhook]') || !copiedSnapshot.includes('config.yaml')) process.exit(65);
		await currentConfigButton.onclick();
		if (!readOnlyNote.hidden || editor.hidden || textarea.value !== 'quiet = true\n' || !configPath.textContent.includes('/state/projects/default/config.toml')) process.exit(67);
		if (dom.window.document.getElementById('config-current-note').hidden) process.exit(68);
		textarea.value = 'quiet = false\n';
		textarea.oninput();
		const originalRefresh = dom.window.refresh;
		dom.window.refresh = async () => {};
		await save.onclick();
		dom.window.refresh = originalRefresh;
		dom.window.eval("state.projects[0].runs[0].context.config_snapshot_paths = []");
		dom.window.addConfigButton();
		if (dom.window.document.querySelector('.notification-config-button').disabled) process.exit(64);
		await dom.window.showGenerateNotificationConfig();
		if (modal.querySelector('strong').textContent !== 'Generate notification config') process.exit(31);
		if (!dom.window.document.getElementById('notification-config-editor').hidden || dom.window.document.getElementById('config-generator').hidden) process.exit(41);
		const generator = dom.window.document.getElementById('config-generator');
		if (generator.querySelector('p')?.textContent !== 'Choose where to generate notifications.toml.') process.exit(42);
		const targets = generator.querySelectorAll('.config-target-options button');
		if (targets.length !== 1 || targets[0].textContent !== '/state/notifications.toml' || targets[0].title !== 'Generate notifications.toml in basedir') process.exit(32);
		await targets[0].onclick();
		if (!generatedNotificationRequest || generatedNotificationRequest.project_name !== 'default' || generatedNotificationRequest.location !== 'basedir') process.exit(33);
		if (notificationConfigReads !== 2 || modal.querySelector('strong').textContent !== 'Notification config') process.exit(34);
		const notificationPath = dom.window.document.getElementById('modal-config-paths');
		if (notificationPath.hidden || !notificationPath.textContent.includes('/state/notifications.toml')) process.exit(54);
		if (notificationPath.querySelector('[data-copy-value="/state/notifications.toml"]') === null) process.exit(55);
		const channelTitles = [...dom.window.document.querySelectorAll('#notification-config-editor > fieldset > legend')].map(legend => legend.textContent);
		if (JSON.stringify(channelTitles) !== JSON.stringify(['Desktop notifications (this browser)', 'External notifications (webhook)', 'Terminal commands (this browser)', "Command notifications (the run's coordinator)"])) process.exit(40);
		const notificationForm = dom.window.document.getElementById('notification-config-editor');
		const webhookURL = notificationForm.elements['webhook-url'];
		const savedURLMessage = 'Webhook URL is set — edit to replace or clear';
		if (webhookURL.value !== savedURLMessage || notificationForm.elements['clear-webhook-url']) process.exit(48);
		const webhookURLLabel = webhookURL.closest('.notification-webhook-url-label');
		if (!webhookURLLabel || webhookURLLabel.lastElementChild !== webhookURL || !webhookURLLabel.classList.contains('notification-webhook-url-label')) process.exit(56);
		if (notificationForm.querySelector('.notification-webhook-format-label').textContent.trim() !== 'Webhook format jsonslackteamsdiscord') process.exit(57);
		const webURL = notificationForm.elements['webhook-web-url'];
		if (!webURL || webURL.value !== 'https://rotari.example.test') process.exit(70);
		const webURLHint = dom.window.document.getElementById(webURL.getAttribute('aria-describedby'));
		if (!webURLHint || !webURLHint.textContent.startsWith('Optional.') || !webURLHint.textContent.includes('without that link')) process.exit(79);
		const useCurrentWebURL = notificationForm.querySelector('.notification-web-base-url-control button');
		if (!useCurrentWebURL || useCurrentWebURL.type !== 'button') process.exit(72);
		const eventCheckbox = notificationForm.querySelector('input[type="checkbox"]');
		if (notificationForm.classList.contains('dirty') || [...notificationForm.querySelectorAll('fieldset')].some(fieldset => fieldset.classList.contains('dirty'))) process.exit(45);
		const initialChecked = eventCheckbox.checked;
		eventCheckbox.checked = !initialChecked;
		eventCheckbox.dispatchEvent(new dom.window.Event('change', { bubbles: true }));
		if (!notificationForm.classList.contains('dirty') || [...notificationForm.querySelectorAll('fieldset')].some(fieldset => !fieldset.classList.contains('dirty'))) process.exit(46);
		eventCheckbox.checked = initialChecked;
		eventCheckbox.dispatchEvent(new dom.window.Event('change', { bubbles: true }));
		if (notificationForm.classList.contains('dirty') || [...notificationForm.querySelectorAll('fieldset')].some(fieldset => fieldset.classList.contains('dirty'))) process.exit(47);
		webURL.value = '';
		useCurrentWebURL.click();
		if (webURL.value !== 'http://127.0.0.1/') process.exit(73);
		dom.window.history.pushState({}, '', '/_basedir/basedir-id/project/default');
		useCurrentWebURL.click();
		if (webURL.value !== 'http://127.0.0.1/') process.exit(74);
		dom.window.history.pushState({}, '', '/project/default/run/run-1');
		useCurrentWebURL.click();
		if (webURL.value !== 'http://127.0.0.1/') process.exit(76);
		webURL.value = 'https://rotari.example.test';
		webURL.dispatchEvent(new dom.window.Event('input', { bubbles: true }));
		if (notificationForm.classList.contains('dirty')) process.exit(75);
		const submitNotificationForm = async () => notificationForm.onsubmit({ preventDefault() {} });
		await submitNotificationForm();
		if (notificationSaveRequests.at(-1).change_webhook_url !== false) process.exit(49);
		if (notificationSaveRequests.at(-1).settings.webhook.web_url !== 'https://rotari.example.test') process.exit(71);
		// The terminal's group shows what the config says, and saves what the form says.
		const terminalForm = notificationForm.elements;
		if (!terminalForm['terminal-command_failure'].checked || terminalForm['terminal-command_success'].checked || terminalForm['terminal-min-seconds'].value !== '45') process.exit(77);
		terminalForm['terminal-command_success'].checked = true;
		terminalForm['terminal-min-seconds'].value = '120';
		await submitNotificationForm();
		if (JSON.stringify(notificationSaveRequests.at(-1).settings.terminal) !== JSON.stringify({ command_failure: true, command_success: true, min_seconds: 120 })) process.exit(78);
		const urlToClear = notificationForm.elements['webhook-url'];
		urlToClear.value = '';
		urlToClear.dispatchEvent(new dom.window.Event('input', { bubbles: true }));
		await submitNotificationForm();
		if (notificationSaveRequests.at(-1).change_webhook_url !== true || notificationSaveRequests.at(-1).webhook_url !== '') process.exit(50);
		const updatedURL = dom.window.document.getElementById('notification-config-editor').elements['webhook-url'];
		updatedURL.value = 'https://hooks.example.test/new';
		updatedURL.dispatchEvent(new dom.window.Event('input', { bubbles: true }));
		await dom.window.document.getElementById('notification-config-editor').onsubmit({ preventDefault() {} });
		if (notificationSaveRequests.at(-1).change_webhook_url !== true || notificationSaveRequests.at(-1).webhook_url !== 'https://hooks.example.test/new') process.exit(51);
		// The command's program is never shown: a typed JSON array replaces it, and Remove takes it out.
		const commandEditor = () => dom.window.document.getElementById('notification-config-editor');
		const submitCommandEditor = async () => commandEditor().onsubmit({ preventDefault() {} });
		let commandForm = commandEditor();
		const commandArgv = commandForm.elements['command-argv'];
		const commandSettings = commandForm.querySelector('.notification-command-settings');
		if (!commandArgv || commandArgv.value !== '' || commandArgv.disabled || commandSettings.disabled || commandForm.elements['command-timeout'].value !== '5m0s') process.exit(80);
		const commandArgvHint = dom.window.document.getElementById(commandArgv.getAttribute('aria-describedby'));
		if (!commandArgvHint || !commandArgvHint.textContent.includes('not shown')) process.exit(81);
		commandForm.elements['command-timeout'].value = '90s';
		await submitCommandEditor();
		const keptCommand = notificationSaveRequests.at(-1);
		if ('change_command_argv' in keptCommand || 'command_argv' in keptCommand || keptCommand.command?.timeout !== '90s' || keptCommand.command.run_success !== true) process.exit(82);
		let commandAlert = '';
		dom.window.alert = text => { commandAlert = String(text); };
		const savesBeforeBadArgv = notificationSaveRequests.length;
		commandForm = commandEditor();
		for (const typed of ['["sh", 1]', '[]', '[""]', '"sh"', '[sh']) {
			commandAlert = '';
			commandForm.elements['command-argv'].value = typed;
			await submitCommandEditor();
			if (notificationSaveRequests.length !== savesBeforeBadArgv || !commandAlert.startsWith('Command: ')) { console.error('typed ' + typed + ' alerted ' + commandAlert); process.exit(83); }
		}
		commandForm.elements['command-argv'].value = ' ["/bin/notify", "--token", "x"] ';
		await submitCommandEditor();
		const replacedCommand = notificationSaveRequests.at(-1);
		if (replacedCommand.change_command_argv !== true || JSON.stringify(replacedCommand.command_argv) !== '["/bin/notify","--token","x"]' || replacedCommand.command?.timeout !== '5m0s') process.exit(84);
		commandForm = commandEditor();
		const removeCommand = commandForm.elements['command-remove'];
		removeCommand.checked = true;
		removeCommand.dispatchEvent(new dom.window.Event('change', { bubbles: true }));
		if (!commandForm.elements['command-argv'].disabled || !commandForm.querySelector('.notification-command-settings').disabled) process.exit(85);
		await submitCommandEditor();
		const removedCommand = notificationSaveRequests.at(-1);
		if (removedCommand.change_command_argv !== true || JSON.stringify(removedCommand.command_argv) !== '[]' || 'command' in removedCommand) process.exit(86);
		// Without a command, its settings wait for a program, and a save leaves the section alone.
		notificationCommandSet = false;
		await dom.window.showNotificationConfig();
		commandForm = commandEditor();
		const unsetSettings = commandForm.querySelector('.notification-command-settings');
		if (commandForm.elements['command-remove'] || !unsetSettings.disabled || !dom.window.document.getElementById('notification-command-argv-hint').textContent.startsWith('No command is set')) process.exit(87);
		await submitCommandEditor();
		const untouchedCommand = notificationSaveRequests.at(-1);
		if ('change_command_argv' in untouchedCommand || 'command' in untouchedCommand) process.exit(88);
		commandForm = commandEditor();
		commandForm.elements['command-argv'].value = '["/bin/notify"]';
		commandForm.elements['command-argv'].dispatchEvent(new dom.window.Event('input', { bubbles: true }));
		if (commandForm.querySelector('.notification-command-settings').disabled || !commandForm.classList.contains('dirty')) process.exit(89);
		await submitCommandEditor();
		const setCommand = notificationSaveRequests.at(-1);
		if (setCommand.change_command_argv !== true || JSON.stringify(setCommand.command_argv) !== '["/bin/notify"]' || setCommand.command?.run_failure !== true || setCommand.command.timeout !== '5m0s') process.exit(90);
	})().catch(error => { console.error(error); process.exit(35); });
}, 50);
`
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	state.ConfigPath = ""
	state.ConfigSources = nil
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("node", "-e", script, htmlPath, statePath).CombinedOutput(); err != nil {
		t.Fatalf("web runtime check failed: %v\n%s", err, output)
	}
}

func TestWebHTMLRendersUnreadableRun(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "20260927-000000-00000000")
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "job", Command: []string{"true"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "summary.json"), []byte(`{"state_version": 99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
for (const [path, want] of [['/project/default', 'unreadable'], ['/project/default/run/20260927-000000-00000000', 'upgrade rotari']]) {
  const dom = new JSDOM(html, {
    runScripts: 'dangerously',
    url: 'http://127.0.0.1' + path,
    virtualConsole,
    beforeParse(window) {
      window.fetch = async () => ({ok: true, json: async () => state});
      window.setInterval = () => 1;
    },
  });
  setTimeout(() => {
    if (errors.length) {
      console.error(errors.join('\n'));
      process.exit(1);
    }
    const app = dom.window.document.getElementById('app').textContent;
    if (!app.includes(want)) {
      console.error(path + ' does not show ' + want + ': ' + app);
      process.exit(2);
    }
  }, 50);
}
`
	if output, err := exec.Command("node", "-e", script, htmlPath, statePath).CombinedOutput(); err != nil {
		t.Fatalf("web runtime check failed: %v\n%s", err, output)
	}
}

// A run page counts its failures by cause in the Failure causes card and
// lists each cause in the Failure causes section: its count, exit codes,
// evidence, fix, and jobs, a Select button that checks exactly its jobs, and,
// for the project's latest finished run only, the retry preview that selects
// it. After the causes it shows each host's node suggestion, and nothing for
// a host without one.
func TestWebRunPageShowsFailureCauses(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	runID := "20260927-000000-00000000"
	runDir := filepath.Join(paths.RunsDir, runID)
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{
		{ID: "tr", Name: "train", Command: []string{"./train.sh"}, Array: &model.ArraySpec{First: 1, Last: 3}},
		{ID: "ev", Name: "eval", Command: []string{"./eval.sh"}},
		{ID: "ok", Name: "report", Command: []string{"./report.sh"}},
	}}); err != nil {
		t.Fatal(err)
	}
	oom := []model.RuleDiagnosis{{Name: "CUDA/GPU memory exhausted", Evidence: "CUDA out of memory", Suggestion: "Reduce batch size."}}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: runID, Status: "failed", ExitCode: 1, StartedAt: "2026-09-27T00:00:00Z", FinishedAt: "2026-09-27T00:01:00Z", Results: []model.JobResult{
		{ID: "tr-1", ExitCode: 1, Diagnoses: oom},
		{ID: "tr-2", ExitCode: 124, Error: "timed out after 5s"},
		{ID: "tr-3", ExitCode: 2, Diagnoses: oom},
		{ID: "ev", ExitCode: 3},
		{ID: "ok", ExitCode: 0},
	}}); err != nil {
		t.Fatal(err)
	}
	olderID := "20260926-000000-00000000"
	olderDir := filepath.Join(paths.RunsDir, olderID)
	if err := stateinternal.WriteJSON(filepath.Join(olderDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{
		{ID: "old", Command: []string{"./old.sh"}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(olderDir, "summary.json"), model.RunSummary{RunID: olderID, Status: "failed", ExitCode: 1, StartedAt: "2026-09-26T00:00:00Z", FinishedAt: "2026-09-26T00:01:00Z", Results: []model.JobResult{
		{ID: "old", ExitCode: 5},
	}}); err != nil {
		t.Fatal(err)
	}
	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(htmlPath, []byte(siteFor(baseDir).webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const [runID, olderID] = [process.argv[3], process.argv[4]];
function open(id) {
  const errors = [];
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
  const dom = new JSDOM(html, {
    runScripts: 'dangerously',
    url: 'http://127.0.0.1/project/default/run/' + id,
    virtualConsole,
    beforeParse(window) {
      window.fetch = async () => ({ok: true, json: async () => state});
      window.setInterval = () => 1;
    },
  });
  return new Promise(resolve => setTimeout(() => resolve({ dom, errors }), 50));
}
const nodeHint = 'Possible node issue: 2 jobs failed within 60s on gpu12.';
state.projects.flatMap(project => project.runs).find(run => run.run_id === runID).lineage_summary.nodes = [
  {host: 'gpu12', failed: 2, quick_failed: 2, succeeded: 0, suggestion: nodeHint, probe_target: {executor: 'slurm', host: 'gpu12'}, gpu_fault: {job_id: 'j1', evidence: '<b>GPU is lost'},
   highest_load: {load: {one: 182.44, five: 1, fifteen: 1}, cpus: 32, memory_available_bytes: 3 * 2 ** 30, memory_total_bytes: 251 * 2 ** 30}},
  {host: 'gpu07', failed: 1, quick_failed: 0, succeeded: 1},
];
(async () => {
  try {
    let { dom, errors } = await open(runID);
    let document = dom.window.document;
    // The run's Failure causes card counts them and lists each cause.
    const card = [...document.querySelectorAll('.run-card')].find(item => item.querySelector('.run-card-label').textContent === 'Failure causes');
    assert((card ? card.textContent : '').includes('Failure causes4 CUDA/GPU memory exhausted 2 · '), card && card.textContent);
    const graphics = [...document.querySelectorAll('#app section.run-graphic')];
    const section = graphics[0];
    assert(section.classList.contains('failure-causes'), 'Failure causes is not the first section');
    assert(!section.classList.contains('collapsed'), 'Failure causes does not start open');
    assert.equal(section.querySelector('.graphic-heading .graphic-note').textContent, '4 jobs · 3 causes');
    const items = [...section.querySelectorAll('.failure-cause')];
    const item = cause => items.find(entry => entry.querySelector('.failure-cause-name').textContent === cause);
    assert.deepEqual(items.map(entry => entry.querySelector('.failure-cause-count').textContent), ['2', '1', '1']);
    const oom = items[0];
    assert.equal(oom.querySelector('.failure-cause-name').textContent, 'CUDA/GPU memory exhausted');
    assert.equal(oom.querySelector('.failure-cause-head .graphic-note').textContent, 'exit 1,2');
    assert.equal(oom.querySelector('.failure-cause-evidence').textContent, 'CUDA out of memory');
    assert.equal(oom.querySelector('.failure-cause-fix').textContent, 'Fix: Reduce batch size.');
    const jobs = [...oom.querySelectorAll('.failure-cause-jobs button')];
    assert.deepEqual(jobs.map(button => button.textContent), ['train[1]', 'train[3]']);
    const retry = entry => entry.querySelector('.command-guide').dataset.copyText;
    assert(retry(oom).endsWith("rotari retry -r '" + runID + "' --filter-failure-cause 'CUDA/GPU memory exhausted' --dry-run"), retry(oom));
    assert(retry(item('timeout')).endsWith(" --filter-failure-cause 'timeout' --dry-run"), retry(item('timeout')));
    assert(retry(item('error')).endsWith(" --filter-failure-cause 'error' --dry-run"), retry(item('error')));
    assert.deepEqual([...section.querySelectorAll('.failure-node .probe-round-executor')].map(select => select.value), ['slurm']);
    const withoutChoices = node => { const copy = node.cloneNode(true); copy.querySelectorAll('select').forEach(select => select.remove()); return copy.textContent.trimEnd(); };
    assert.deepEqual([...section.querySelectorAll('.failure-node')].map(withoutChoices), ['Node gpu12: ' + nodeHint + 'At its busiest failure: load 182.4 (32 CPUs), memory 3.0 of 251.0 GiB availableGPU fault in the log of job j1: <b>GPU is lostProbe now']);
    let focused = '';
    dom.window.focusMatrixJob = id => { focused = id; };
    jobs[1].click();
    assert.equal(focused, 'tr-3');
    const checked = () => [...document.querySelectorAll('tr[data-job-id]')].filter(row => row.querySelector('.job-selection').checked).map(row => row.dataset.jobId);
    oom.querySelector('.failure-cause-select').click();
    assert.deepEqual(checked(), ['tr-1', 'tr-3']);
    assert.equal(document.querySelector('.selection-count').textContent, '2 selected');
    item('error').querySelector('.failure-cause-select').click();
    assert.deepEqual(checked(), ['ev'], 'Select does not replace the earlier selection');
    if (errors.length) throw new Error(errors.join('\n'));
    // An older run lists its causes but no retry, which acts on the latest run.
    ({ dom, errors } = await open(olderID));
    document = dom.window.document;
    const older = document.querySelector('#app section.run-graphic.failure-causes');
    assert(older && older.querySelector('.failure-cause'), 'the older run has no failure causes');
    assert(!older.querySelector('.command-guide'), 'the older run offers a retry');
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, htmlPath, statePath, runID, olderID).CombinedOutput(); err != nil {
		t.Fatalf("web runtime check failed: %v\n%s", err, output)
	}
}

// TestWebRunPageShowsJobNotesButton gives one task two notes, one of them on
// an earlier attempt, another task none, and the run a note of its own. The
// noted task's Notes button opens that task's notes, naming the earlier
// attempt, without the run's note; the other task's button is disabled.
func TestWebRunPageShowsJobNotesButton(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	runID := "20260927-000000-00000000"
	runDir := filepath.Join(paths.RunsDir, runID)
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{
		{ID: "tr", Name: "train", Command: []string{"./train.sh"}, Array: &model.ArraySpec{First: 1, Last: 2}},
	}}); err != nil {
		t.Fatal(err)
	}
	latest := stateinternal.MakeAttemptID(runID, "tr-1", 1)
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: runID, Status: "failed", ExitCode: 1, Results: []model.JobResult{
		{ID: "tr-1", AttemptID: latest, ExitCode: 1},
		{ID: "tr-2", AttemptID: stateinternal.MakeAttemptID(runID, "tr-2", 0), ExitCode: 0},
	}}); err != nil {
		t.Fatal(err)
	}
	earlier := stateinternal.MakeAttemptID(runID, "tr-1", 0)
	for _, note := range []model.NoteRecord{
		{At: "2026-09-27T00:00:00Z", Text: "the run's own note"},
		{At: "2026-09-27T00:01:00Z", JobID: "tr-1", AttemptID: earlier, Text: "first try ran out of memory"},
		{At: "2026-09-27T00:02:00Z", JobID: "tr-1", AttemptID: latest, Text: "**NaN** is the learning rate\n\n[docs](https://example.test/guide) <img src=x onerror=alert(1)> [bad](javascript:alert(1))"},
	} {
		if err := stateinternal.AppendNoteRecord(runDir, note); err != nil {
			t.Fatal(err)
		}
	}
	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/project/default/run/' + process.argv[3],
  virtualConsole,
  beforeParse(window) {
    window.fetch = async () => ({ok: true, json: async () => state});
    window.setInterval = () => 1;
  },
});
setTimeout(() => {
  if (errors.length) { console.error(errors.join('\n')); process.exit(1); }
  const document = dom.window.document;
  const button = id => document.querySelector('tr[data-job-id="' + id + '"] .view-notes');
  const empty = button('tr-2');
  if (!empty || !empty.disabled || empty.textContent !== 'Notes') { console.error('task 2 Notes button is missing or enabled: ' + (empty && empty.outerHTML)); process.exit(2); }
  const notes = button('tr-1');
  if (!notes || notes.textContent !== 'Notes (2)') { console.error('task 1 Notes button: ' + (notes && notes.textContent)); process.exit(3); }
  notes.click();
  const modal = document.getElementById('output-modal');
  const text = modal.textContent;
  for (const want of ['Notes', 'first try ran out of memory (attempt ' + process.argv[4] + ')', 'NaN is the learning rate']) {
    if (!text.includes(want)) { console.error('notes modal lacks ' + want + ': ' + text); process.exit(4); }
  }
  if (text.includes("the run's own note") || text.includes('NaN is the learning rate (attempt')) { console.error('notes modal shows another note or names the latest attempt: ' + text); process.exit(5); }
  const markdown = document.getElementById('modal-markdown');
  if (!markdown.querySelector('strong') || markdown.querySelector('strong').textContent !== 'NaN') { console.error('job note Markdown was not rendered: ' + markdown.innerHTML); process.exit(6); }
  if (!markdown.querySelector('a[href="https://example.test/guide"]')) { console.error('safe note link is missing: ' + markdown.innerHTML); process.exit(7); }
  if (markdown.querySelector('img, script, a[href^="javascript:"]')) { console.error('unsafe note markup was rendered: ' + markdown.innerHTML); process.exit(8); }
}, 50);
`
	if output, err := exec.Command("node", "-e", script, htmlPath, statePath, runID, earlier).CombinedOutput(); err != nil {
		t.Fatalf("web runtime check failed: %v\n%s", err, output)
	}
}

func TestWebShowDiagnosisRendersAnalysisStatus(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/',
  virtualConsole,
  beforeParse(window) {
    window.fetch = async () => ({ok: true, json: async () => ({project_name: 'demo', queue: {commands: []}, runs: []})});
    window.setInterval = () => 1;
  },
});
setTimeout(() => {
  const render = analysis => {
    const trigger = dom.window.document.createElement('button');
    trigger.dataset.diagnoses = JSON.stringify(analysis);
    dom.window.showDiagnosis(trigger);
    return dom.window.document.getElementById('output-modal').textContent;
  };
  const checks = [
    [{status: 'matched', diagnoses: [{name: 'Rule', evidence: 'line', suggestion: 'fix'}]}, ['Rule', 'Evidence: line', 'Next: fix'], ['earlier diagnosis rules']],
    [{status: 'no_match', outdated: true, diagnoses: []}, ['No known rule matched.', 'Next: ' + process.argv[2], 'Note: ' + process.argv[4]], ['Evidence:']],
    [{status: 'unavailable', note: 'read failed', diagnoses: []}, ['Unavailable: read failed', 'Next: ' + process.argv[3]], ['earlier diagnosis rules']],
  ];
  for (const [analysis, wanted, unwanted] of checks) {
    const text = render(analysis);
    for (const want of wanted) if (!text.includes(want)) { console.error(JSON.stringify(analysis), 'missing', want, text); process.exit(2); }
    for (const want of unwanted) if (text.includes(want)) { console.error(JSON.stringify(analysis), 'unexpected', want, text); process.exit(3); }
  }
  if (errors.length) {
    console.error(errors.join('\n'));
    process.exit(1);
  }
}, 50);
`
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("node", "-e", script, htmlPath, diagnose.NoMatchNext, diagnose.UnavailableNext, diagnose.OutdatedNote).CombinedOutput(); err != nil {
		t.Fatalf("web diagnosis check failed: %v\n%s", err, output)
	}
}

func TestStaticWebUsesGenerateConfigReadOnlyFlow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, "config.toml"), []byte("name = \"static demo\"\n"), stateinternal.FileMode()); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(t.TempDir(), "web")
	if err := siteFor(baseDir).generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
	runScripts: 'dangerously',
	url: 'https://example.test/',
	virtualConsole,
	beforeParse(window) {
		window.Response = class Response {
			constructor(body, init = {}) {
				this.body = body;
				this.status = init.status || 200;
				this.ok = this.status >= 200 && this.status < 300;
			}
			json() { return Promise.resolve(JSON.parse(this.body)); }
			text() { return Promise.resolve(this.body); }
		};
		window.Notification = {
			permission: 'default',
			requestPermission: async () => 'default',
		};
		window.setInterval = () => 1;
	},
});
setTimeout(() => {
	const readOnlyMessage = 'the web UI is read-only; restart with --allow-control to enable job control';
	if (errors.length) {
		console.error(errors.join('\n'));
		process.exit(1);
	}
	const button = dom.window.document.querySelector('.generate-config-button');
	if (!button) process.exit(2);
	const notify = dom.window.document.getElementById('notify-toggle');
	if (!notify || notify.textContent !== 'Notification off' || notify.disabled) process.exit(8);
	dom.window.Notification.permission = 'granted';
	dom.window.localStorage.setItem('rotari-notifications-enabled', 'true');
	dom.window.updateNotifyToggleLabel();
	if (notify.textContent !== 'Notification on' || !notify.classList.contains('notifications-on') || notify.getAttribute('aria-pressed') !== 'true') process.exit(9);
	const view = dom.window.document.querySelector('.config-button');
	if (!view || view.disabled) process.exit(3);
	dom.window.confirm = () => true;
	let alertText = '';
	dom.window.alert = text => { alertText = String(text); };
	view.click();
	setTimeout(() => {
		const editor = dom.window.document.getElementById('config-editor');
		const textarea = editor.querySelector('textarea');
		if (editor.hidden || textarea.value !== 'name = "static demo"\n') process.exit(4);
		textarea.value = 'name = "changed"\n';
		textarea.dispatchEvent(new dom.window.Event('input'));
		editor.querySelector('button').click();
		setTimeout(() => {
			if (alertText !== readOnlyMessage + '\n') process.exit(5);
			alertText = '';
			button.click();
			setTimeout(() => {
				const target = dom.window.document.querySelector('.config-target-options button');
				if (!target) process.exit(6);
				target.click();
				setTimeout(() => {
					if (alertText !== readOnlyMessage + '\n') process.exit(7);
					if (errors.length) {
						console.error(errors.join('\n'));
						process.exit(1);
					}
					(async () => {
						dom.window.history.pushState({}, '', '/project/default/run/run-1/');
						await dom.window.showConfig();
						if (editor.hidden || textarea.value !== 'name = "static demo"\n') throw Error('static run Settings did not load current project config');
						if (!dom.window.document.getElementById('config-readonly-note').hidden) throw Error('current settings labeled as snapshot');
						const snapshot = '# saved run settings\n';
						dom.window.__ROTARI_STATIC_CONFIGS__[dom.window.staticConfigKey('default', 'run-1')] = [
							{path: '/saved/config.toml', content: snapshot},
							{path: '/saved/notifications.toml', content: '[browser]\nrun_success = true\n'},
						];
						await dom.window.showConfig(true);
						const output = dom.window.document.getElementById('modal-log');
						if (!editor.hidden || output.hidden || !output.textContent.includes(snapshot) || !output.textContent.includes('[browser]')) throw Error('static snapshot content or read-only mode');
						if (dom.window.document.getElementById('config-readonly-note').hidden) throw Error('static snapshot missing read-only note');
						if (!dom.window.document.getElementById('config-current-note').hidden) throw Error('snapshot labeled as current settings');
					})().catch(error => { console.error(error); process.exit(10); });
				}, 0);
			}, 0);
		}, 0);
	}, 0);
}, 50);
`
	if output, err := exec.Command("node", "-e", script, filepath.Join(outputDir, "index.html")).CombinedOutput(); err != nil {
		t.Fatalf("static web config flow check failed: %v\n%s", err, output)
	}
}

func TestStaticWebReportRedactionToggle(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	writeTestJobsRun(t, baseDir, "default", "run-1", "job-1", now.Add(-time.Minute), now, 1)
	if err := writeTestFile(filepath.Join(paths.RunsDir, "run-1", "context.json"), []byte(`{"cwd":"/work/demo","hostname":"worker-1"}`)); err != nil {
		t.Fatal(err)
	}
	if err := writeTestFile(filepath.Join(paths.RunsDir, "run-1", "job-1", stateinternal.StderrFileName), []byte("failed at /home/alice/private.txt on node-1.example.com\n")); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(t.TempDir(), "web")
	if err := siteFor(baseDir).generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
	runScripts: 'dangerously',
	url: 'https://example.test/',
	virtualConsole,
	beforeParse(window) {
		window.Response = class Response {
			constructor(body, init = {}) { this.body = body; this.status = init.status || 200; this.ok = this.status >= 200 && this.status < 300; }
			text() { return Promise.resolve(this.body); }
		};
		window.Notification = { permission: 'default', requestPermission: async () => 'default' };
		window.setInterval = () => 1;
	},
});
setTimeout(async () => {
	try {
		const project = { project_name: 'default' };
		const run = { run_id: 'run-1' };
		await dom.window.showAIReport(project, run, { id: 'job-1' });
		const toggle = dom.window.document.getElementById('report-redact-toggle');
		const output = dom.window.document.getElementById('modal-log');
		if (toggle.hidden || toggle.textContent.trim() !== 'Redact: On' || !output.textContent.includes('[REDACTED_HOST]') || output.textContent.includes('node-1.example.com')) process.exit(1);
		// The modal renders the report and shows its Markdown on request.
		const rendered = dom.window.document.getElementById('modal-markdown');
		const sourceToggle = dom.window.document.getElementById('report-source-toggle');
		if (rendered.hidden || !output.hidden || !rendered.querySelector('h1') || sourceToggle.hidden || sourceToggle.textContent.trim() !== 'Show Markdown') {
			console.error('report is not rendered:', rendered.hidden, output.hidden, rendered.innerHTML.slice(0, 200));
			process.exit(6);
		}
		dom.window.toggleReportSource();
		if (!rendered.hidden || output.hidden || sourceToggle.textContent.trim() !== 'Show rendered') process.exit(7);
		dom.window.toggleReportSource();
		await dom.window.toggleReportRedaction();
		if (toggle.textContent.trim() !== 'Redact: Off' || !output.textContent.includes('worker-1')) {
			console.error('single-job unredacted report mismatch:', toggle.textContent, output.textContent);
			process.exit(2);
		}
		await dom.window.showAIReport(project, run, null, ['job-1']);
		if (toggle.textContent.trim() !== 'Redact: On' || !output.textContent.includes('[REDACTED_HOST]')) {
			console.error('selected-job redacted report mismatch:', toggle.textContent, output.textContent);
			process.exit(3);
		}
		await dom.window.toggleReportRedaction();
		if (toggle.textContent.trim() !== 'Redact: Off' || !output.textContent.includes('worker-1')) process.exit(4);
		if (errors.length) throw new Error(errors.join('\\n'));
	} catch (error) {
		console.error(error.stack || error);
		process.exit(5);
	}
}, 50);
`
	if output, err := exec.Command("node", "-e", script, filepath.Join(outputDir, "index.html")).CombinedOutput(); err != nil {
		t.Fatalf("static report redaction toggle failed: %v\n%s", err, output)
	}
}

func TestWebRunAttemptSelectionUpdatesDisplayedJob(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/project/default/run/run-1',
  virtualConsole,
  beforeParse(window) {
    window.fetch = async (url) => {
      if (url === '/api/state') return {ok: true, json: async () => state};
			if (url.startsWith('/api/log?')) return {ok: true, text: async () => 'old-attempt-log'};
      throw new Error('unexpected fetch: ' + url);
    };
    window.setInterval = () => 1;
  },
});
setTimeout(async () => {
  const row = () => dom.window.document.querySelector('tr[data-job-id="job-1"]');
  const assert = (condition, message) => { if (!condition) throw new Error(message); };
  try {
    assert(row(), 'job row was not rendered');
	const headers = [...row().closest('table').querySelectorAll('thead th')];
	const identityIndexes = ['name', 'id', 'attempt'].map(key => headers.findIndex(header => header.dataset.sort === key));
	assert(identityIndexes.every(index => index >= 0) && new Set(identityIndexes).size === 3, 'job identity columns are not separated');
	assert(row().children.length === headers.length, 'job row does not match separated identity columns');
	assert(row().querySelector('[title="Copy job name"]'), 'job name copy button is missing');
	assert(row().querySelector('[title="Copy job ID"]'), 'job ID copy button is missing');
	assert(row().querySelector('[title="Copy attempt ID"]'), 'attempt ID copy button is missing');
	assert(row().querySelector('[title="Copy command"]'), 'command copy button is missing');
	assert(row().querySelectorAll('.table-copy').length >= 4, 'table copy buttons are not styled as table controls');
    assert(row().textContent.includes('attempt-1'), 'latest attempt is not displayed');
    const statusPill = () => row().querySelector('.status-pill');
    assert(statusPill().tagName === 'SPAN' && statusPill().classList.contains('tone-bad'), 'failed job status is not rendered as a pill');
    dom.window.setAttemptMenuOpen('default', 'run-1', 'job-1', true);
    dom.window.render();
    assert(row().querySelector('.attempt-menu').open, 'attempt menu did not stay open after render');
	dom.window.document.body.dispatchEvent(new dom.window.PointerEvent('pointerdown', {bubbles: true}));
	assert(row().querySelector('.attempt-menu').open === false, 'attempt menu did not close on outside click');
	dom.window.setAttemptMenuOpen('default', 'run-1', 'job-1', true);
	dom.window.render();
    dom.window.selectJobAttempt('default', 'run-1', 'job-1', 'attempt-0');
    assert(row().textContent.includes('attempt-0'), 'selected attempt is not displayed');
    assert(row().textContent.includes('0'), 'selected attempt result is not displayed');
    assert(row().textContent.includes('old-start'), 'selected attempt timestamp is not displayed');
    assert(statusPill().classList.contains('tone-ok'), 'successful job status is not rendered as a pill');
    assert(row().querySelector('.attempt-menu').open === false, 'attempt menu did not close after selection');
	const logButton = row().querySelector('button.view-log[data-attempt="attempt-0"]');
	assert(logButton, 'log button does not target selected attempt');
	logButton.click();
	await new Promise(resolve => setTimeout(resolve, 0));
	assert(dom.window.document.getElementById('modal-log').textContent === 'old-attempt-log', 'selected attempt log was not loaded');
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
}, 50);
`
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	state := webprojection.State{Queues: []webprojection.QueueState{{
		QueueName: "default",
		Runs: []webprojection.Run{{
			RunSummary: model.RunSummary{RunID: "run-1", Status: "finished"},
			Jobs: []webprojection.Job{{
				ID: "job-1", Name: "train", Command: []string{"true"}, AttemptID: "attempt-1",
				Result: &model.JobResult{ID: "job-1", AttemptID: "attempt-1", ExitCode: 1},
				Attempts: []webprojection.Attempt{
					{ID: "attempt-1", Result: &model.JobResult{ID: "job-1", AttemptID: "attempt-1", ExitCode: 1}, SubmittedAt: "latest-start"},
					{ID: "attempt-0", Result: &model.JobResult{ID: "job-1", AttemptID: "attempt-0", ExitCode: 0}, SubmittedAt: "old-start"},
				},
			}},
		}},
	}}}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("node", "-e", script, htmlPath, statePath).CombinedOutput(); err != nil {
		t.Fatalf("attempt selection runtime check failed: %v\n%s", err, output)
	}
}

func TestWebLogLoadErrorIsShownAsError(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
let logAvailable = false;
let followOutput = null;
let copiedText = null;
let alertText = null;
const dom = new JSDOM(html, {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/project/default/run/run-1',
  virtualConsole,
  beforeParse(window) {
    window.fetch = async (url) => {
      if (url === '/api/state') return {ok: true, json: async () => ({queues: []})};
      if (url.startsWith('/api/log?')) {
        if (logAvailable) return {ok: true, status: 200, text: async () => 'job output'};
        return {ok: false, status: 400, text: async () => 'open /state/attempt/stdout: no such file or directory\n'};
      }
      throw new Error('unexpected fetch: ' + url);
    };
    window.setInterval = (callback) => { followOutput = callback; return 1; };
    window.alert = (text) => { alertText = text; };
    Object.defineProperty(window.navigator, 'clipboard', {value: {writeText: async (text) => { copiedText = text; }}});
  },
});
setTimeout(async () => {
  const assert = (condition, message) => { if (!condition) throw new Error(message); };
  const settle = () => new Promise(resolve => setTimeout(resolve, 0));
  try {
    const output = () => dom.window.document.getElementById('modal-log');
    await dom.window.showLog('default', 'run-1', 'job-1', 'attempt-0', 'stdout', 'merge');
    assert(output().classList.contains('log-error'), 'log load error is not marked as an error');
    assert(output().textContent === 'Failed to load log: open /state/attempt/stdout: no such file or directory', 'unexpected error text: ' + output().textContent);
    dom.window.copyModalOutput(dom.window.document.getElementById('copy-modal'));
    await settle();
    assert(alertText === null, 'copy alerted: ' + alertText);
    assert(copiedText === output().textContent, 'copy did not copy the displayed error: ' + copiedText);
    copiedText = null;
    dom.window.copyLogTail(dom.window.document.getElementById('copy-tail'));
    await settle();
    assert(alertText === null, 'copy tail alerted: ' + alertText);
    assert(copiedText === output().textContent, 'copy tail did not copy the displayed error: ' + copiedText);
    logAvailable = true;
    await followOutput();
    assert(!output().classList.contains('log-error'), 'error mark stayed after the log appeared');
    assert(output().textContent === 'job output', 'log did not replace the error: ' + output().textContent);
    dom.window.copyModalOutput(dom.window.document.getElementById('copy-modal'));
    await settle();
    assert(copiedText === 'job output', 'copy did not copy the log after it appeared: ' + copiedText);
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
}, 50);
`
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("log load error check failed: %v\n%s", err, output)
	}
}

func TestRunBulkControlsOperateOnSelectedJobs(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	pagePath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(pagePath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	state := webprojection.State{Queues: []webprojection.QueueState{{
		QueueName: "demo",
		Runs: []webprojection.Run{{
			RunSummary: model.RunSummary{RunID: "run-1", Status: "running"},
			Running:    true,
			Jobs: []webprojection.Job{
				{ID: "running-1", Name: "active", SchedulerState: "running"},
				{ID: "suspended-1", Name: "paused", SchedulerState: "suspended"},
				{ID: "pending-1", Name: "waiting", SchedulerState: "pending"},
			},
		}},
	}}}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const rootID = process.argv[4];
const requests = [];
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
	runScripts: 'dangerously',
	url: 'http://127.0.0.1/project/demo/run/run-1',
	virtualConsole,
	beforeParse(window) {
		window.fetch = async (url, options = {}) => {
			if (url === '/api/state') return {ok: true, json: async () => state};
			requests.push({url, body: JSON.parse(options.body)});
			return {ok: true, text: async () => '{"message":"ok"}'};
		};
		window.confirm = () => true;
		window.alert = message => { throw new Error(String(message)); };
		window.setInterval = () => 1;
	},
});
setTimeout(async () => {
	const assert = (condition, message) => { if (!condition) throw new Error(message); };
	const button = selector => dom.window.document.querySelector(selector);
	const select = id => {
		const input = dom.window.document.querySelector('tr[data-job-id="' + id + '"] .job-selection');
		input.checked = true;
		input.dispatchEvent(new dom.window.Event('change', {bubbles: true}));
	};
	try {
		const controls = [...dom.window.document.querySelectorAll('.web-copy-controls button')];
		const labels = controls.map(control => control.textContent.trim());
		const positions = ['Report', 'Cancel selected', 'Suspend selected', 'Delete run'].map(label => labels.indexOf(label));
		assert(positions.every(index => index >= 0) && positions.every((index, i) => i === 0 || positions[i - 1] < index), 'bulk job actions are not between Report and Delete run: ' + labels.join(' | '));
		assert(button('.cancel-selected-jobs').disabled && button('.suspend-resume-selected-jobs').disabled, 'control buttons should start disabled');
		select('suspended-1');
		assert(!button('.cancel-selected-jobs').disabled, 'Cancel should be offered for a selected suspended job');
		assert(!button('.suspend-resume-selected-jobs').disabled && button('.suspend-resume-selected-jobs').textContent === 'Resume selected', 'toggle should switch to Resume for a selected suspended job');
		await dom.window.controlSelectedRunJobs('suspend-resume');
		assert(requests[0].url === '/api/resume-job' && requests[0].body.job_ids.join() === 'suspended-1', 'Resume did not target the checked suspended job');
		select('running-1');
		assert(!button('.cancel-selected-jobs').disabled && !button('.suspend-resume-selected-jobs').disabled && button('.suspend-resume-selected-jobs').textContent === 'Suspend selected', 'toggle should switch to Suspend when any checked job is running');
		await dom.window.controlSelectedRunJobs('suspend-resume');
		assert(requests[1].url === '/api/suspend-job' && requests[1].body.job_ids.join() === 'running-1', 'Suspend did not target only the checked running job');
		await dom.window.controlSelectedRunJobs('cancel');
		assert(requests[2].url === '/api/cancel-job' && requests[2].body.job_ids.join() === 'running-1,suspended-1', 'Cancel did not target checked unfinished jobs');
		assert(!dom.window.document.querySelector('tr[data-job-id="running-1"] .cancel-job'), 'per-row Cancel action should be removed');
		if (errors.length) throw new Error(errors.join('\n'));
	} catch (error) {
		console.error(error.stack || String(error));
		process.exit(1);
	}
}, 50);
`
	if output, err := exec.Command("node", "-e", script, pagePath, statePath).CombinedOutput(); err != nil {
		t.Fatalf("bulk run controls check failed: %v\n%s", err, output)
	}
}

// The resubmit dialog previews which selected jobs it will resubmit, which
// not submitted yet take typed executor options in place, and which it
// skips; it stops running jobs only when asked, and sends the executor
// options one per line.
func TestRunResubmitDialogSendsTheSelectedJobs(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	pagePath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(pagePath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	state := webprojection.State{Queues: []webprojection.QueueState{{
		QueueName: "demo",
		Runs: []webprojection.Run{{
			RunSummary: model.RunSummary{RunID: "run-1", Status: "running"},
			Running:    true,
			Jobs: []webprojection.Job{
				{ID: "running-1", Name: "active", SchedulerState: "running"},
				{ID: "failed-1", Name: "broken", Result: &model.JobResult{ExitCode: 1}, ResubmitExecutorOptions: []string{"--mem=8G"}},
				{ID: "done-1", Name: "done", Result: &model.JobResult{ExitCode: 0}},
				{ID: "later-1", Name: "later", ExecutionStatus: "pending"},
			},
		}},
	}}}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const requests = [];
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
	runScripts: 'dangerously',
	url: 'http://127.0.0.1/project/demo/run/run-1',
	virtualConsole,
	beforeParse(window) {
		window.HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', ''); };
		window.HTMLDialogElement.prototype.close = function () { this.removeAttribute('open'); };
		window.fetch = async (url, options = {}) => {
			if (url === '/api/state') return {ok: true, json: async () => state};
			requests.push({url, body: JSON.parse(options.body)});
			if (url === '/api/resubmit-preview') {
				return {ok: true, text: async () => JSON.stringify({targets: [
					{job_id: 'failed-1', action: 'resubmitted', executor: 'slurm', executor_options: ['--mem=8G', '--exclude=node12', '--mem=16G'], command: ['echo', '<test>']},
				]})};
			}
			return {ok: true, text: async () => JSON.stringify({message: 'ok', targets: [
				{job_id: 'running-1', action: 'stopping'},
				{job_id: 'failed-1', action: 'resubmitted'},
				{job_id: 'done-1', action: 'skipped', reason: 'it succeeded'},
				{job_id: 'later-1', action: 'updated'},
			]})};
		};
		window.alert = message => { throw new Error(String(message)); };
		window.setInterval = () => 1;
	},
});
setTimeout(async () => {
	const assert = (condition, message) => { if (!condition) throw new Error(message); };
	const document = dom.window.document;
	const select = id => {
		const input = document.querySelector('tr[data-job-id="' + id + '"] .job-selection');
		input.checked = true;
		input.dispatchEvent(new dom.window.Event('change', {bubbles: true}));
	};
	try {
		const bulk = document.querySelector('.resubmit-selected-jobs');
		assert(bulk && bulk.disabled, 'Resubmit selected should start disabled');
		assert(document.querySelector('tr[data-job-id="failed-1"] .resubmit-job'), 'a failed job of a running run lacks its Resubmit button');
		assert(!document.querySelector('tr[data-job-id="done-1"] .resubmit-job'), 'a succeeded job has a Resubmit button');
		assert(document.querySelector('tr[data-job-id="failed-1"]').textContent.includes('(resubmit: --mem=8G)'), 'the options a resubmit added are not shown');
		['running-1', 'failed-1', 'done-1', 'later-1'].forEach(select);
		assert(!bulk.disabled, 'Resubmit selected stays disabled with selected jobs of a running run');
		bulk.click();
		const dialog = document.getElementById('resubmit-dialog');
		assert(dialog && dialog.hasAttribute('open'), 'the resubmit dialog did not open');
		const preview = () => dialog.querySelector('.resubmit-preview').textContent;
		const confirmButton = dialog.querySelector('.resubmit-confirm');
		assert(/Will resubmit:\s*failed-1/.test(preview()) && preview().includes('done-1 \u2014 it succeeded') && preview().includes('running-1 \u2014 it is running') && preview().includes('later-1 \u2014 it is pending'), 'unexpected preview: ' + preview());
		assert(confirmButton.textContent === 'Resubmit', 'confirm label without stopping: ' + confirmButton.textContent);
		const options = dialog.querySelector('.resubmit-options textarea');
		options.value = '--partition=long';
		options.dispatchEvent(new dom.window.Event('input', {bubbles: true}));
		assert(preview().includes('later-1 \u2014 not submitted yet; its next attempt takes the new options') && preview().includes('running-1 \u2014 it is running'), 'preview with options: ' + preview());
		const stop = dialog.querySelector('.resubmit-stop input');
		stop.checked = true;
		stop.dispatchEvent(new dom.window.Event('change', {bubbles: true}));
		assert(confirmButton.textContent === 'Stop and resubmit', 'confirm label with stopping: ' + confirmButton.textContent);
		assert(preview().includes('running-1 \u2014 stopped, then resubmitted'), 'stopping preview: ' + preview());
		dialog.querySelector('.resubmit-options textarea').value = ' --exclude=node12 \n\n--mem=16G';
		dialog.querySelector('.resubmit-dry-run').click();
		await new Promise(resolve => setTimeout(resolve, 20));
		assert(requests.length === 1 && requests[0].url === '/api/resubmit-preview' && requests[0].body.cancel, 'preview should only ask for a dry run');
		assert(preview().includes('slurm --mem=8G --exclude=node12 --mem=16G') && preview().includes('echo <test>'), 'effective preview: ' + preview());
		assert(dialog.hasAttribute('open') && !confirmButton.disabled, 'preview should leave confirmation available');
		confirmButton.click();
		await new Promise(resolve => setTimeout(resolve, 20));
		assert(requests.length === 2 && requests[1].url === '/api/resubmit', 'requests: ' + JSON.stringify(requests));
		const body = requests[1].body;
		assert(!body.dry_run, 'confirm should apply');
		assert(body.project_name === 'demo' && body.run_id === 'run-1' && body.cancel === true, 'request: ' + JSON.stringify(body));
		assert(body.job_ids.join() === 'running-1,failed-1,done-1,later-1', 'job IDs: ' + body.job_ids);
		assert(body.executor_options.join('|') === '--exclude=node12|--mem=16G', 'options: ' + body.executor_options);
		assert(dialog.hasAttribute('open') && dialog.querySelector('.resubmit-error').textContent.includes('skipped'), 'a partly skipped resubmit should keep the dialog open with the answer');
		assert(dialog.querySelector('.resubmit-confirm').hidden, 'the confirm button stays after the request was sent');
		assert(preview().includes('later-1 \u2014 not submitted yet; its next attempt takes the new options'), 'answer with an updated job: ' + preview());
		if (errors.length) throw new Error(errors.join('\n'));
	} catch (error) {
		console.error(error.stack || String(error));
		process.exit(1);
	}
	process.exit(0);
}, 50);
`
	if output, err := exec.Command("node", "-e", script, pagePath, statePath).CombinedOutput(); err != nil {
		t.Fatalf("resubmit dialog check failed: %v\n%s", err, output)
	}
}

func TestWebRunGuidanceUsesRunIDOnly(t *testing.T) {
	html := testSite().webHTML()
	if !webContains(html, `" --project-name " + shellQuote(queue.project_name)`) {
		t.Fatal("web queue guidance does not use the project-name option")
	}
	if !webContains(html, "rotari retry -r '+shellQuote(runID)") {
		t.Fatal("web run guidance does not contain a run-id-only retry command")
	}
	if webContains(html, "rotari retry'+basedir+' --queue-name '+shellQuote(queueName)") {
		t.Fatal("web run guidance still contains basedir and project name")
	}
	if !webContains(html, "Cancel run") || !webContains(html, "/api/cancel-run") {
		t.Fatal("web run page does not contain run cancellation controls")
	}
	for _, marker := range []string{"command-guide-copy", "command-guide-copied", "copyCommandGuide", "Copy command", "Copied!"} {
		if !webContains(html, marker) {
			t.Fatalf("web command guidance is missing copy control %q", marker)
		}
	}
	for _, marker := range []string{"select-all-jobs", "job-selection", "copySelectedJobs", "Select failed", "selectFailedJobs", "Select failed + unfinished", "Unselect all", `querySelectorAll(".unselect-all")`, `class="unselect-all" disabled`, ">Create queue</button>", ">Append to queue</button>", "Cancel selected", "Suspend selected", "Resume selected", "suspend-resume-selected-jobs", "controlSelectedRunJobs", "job_ids:targets.map"} {
		if !webContains(html, marker) {
			t.Fatalf("web run page is missing job queue selection control %q", marker)
		}
	}
	for _, marker := range []string{"selectedRunJobsByRun", "function restoreSelectedRunJobs()", "restoreSelectedRunJobs();"} {
		if !webContains(html, marker) {
			t.Fatalf("web run page does not preserve job selection across refreshes: %q", marker)
		}
	}
}

// TestRunJobControlsReadRecordedStatuses: the live server reports unfinished
// jobs as "running (recorded)", "waiting (recorded)", and "suspended
// (recorded)". The run page's job controls read them as running, waiting in
// the executor's queue, and suspended: Cancel and Suspend are offered for a
// running job, Resume for a suspended one, Select failed/unfinished picks
// all three, and the resubmit preview asks to stop each first, as the
// coordinator would skip it otherwise.
func TestRunJobControlsReadRecordedStatuses(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	pagePath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(pagePath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	state := webprojection.State{Queues: []webprojection.QueueState{{
		QueueName: "demo",
		Runs: []webprojection.Run{{
			RunSummary: model.RunSummary{RunID: "run-1", Status: "running"},
			Running:    true,
			Jobs: []webprojection.Job{
				{ID: "running-1", Name: "active", ExecutionStatus: "running (recorded)"},
				{ID: "queued-1", Name: "queued", ExecutionStatus: "waiting (recorded)"},
				{ID: "paused-1", Name: "paused", ExecutionStatus: "suspended (recorded)"},
				{ID: "done-1", Name: "done", Result: &model.JobResult{ExitCode: 0}, ExecutionStatus: "success"},
			},
		}},
	}}}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const errors = [];
const cancels = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
	runScripts: 'dangerously',
	url: 'http://127.0.0.1/project/demo/run/run-1',
	virtualConsole,
	beforeParse(window) {
		window.HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', ''); };
		window.HTMLDialogElement.prototype.close = function () { this.removeAttribute('open'); };
		window.fetch = async (url, options = {}) => {
			if (url === '/api/state') return {ok: true, json: async () => state};
			if (url === '/api/cancel-job') {
				cancels.push(JSON.parse(options.body).job_ids);
				return {ok: true, text: async () => '{"message":"ok"}'};
			}
			throw new Error('unexpected request ' + url);
		};
		window.confirm = () => true;
		window.alert = message => { throw new Error(String(message)); };
		window.setInterval = () => 1;
	},
});
setTimeout(async () => {
	const assert = (condition, message) => { if (!condition) throw new Error(message); };
	const document = dom.window.document;
	const row = id => document.querySelector('tr[data-job-id="' + id + '"] .job-selection');
	const only = ids => {
		document.querySelectorAll('.job-selection').forEach(input => { input.checked = false; });
		ids.forEach(id => { row(id).checked = true; });
		row(ids[0]).dispatchEvent(new dom.window.Event('change', {bubbles: true}));
	};
	try {
		const cancel = document.querySelector('.cancel-selected-jobs');
		const suspendResume = document.querySelector('.suspend-resume-selected-jobs');
		only(['running-1']);
		assert(!cancel.disabled, 'Cancel selected is disabled for a running (recorded) job');
		assert(!suspendResume.disabled && suspendResume.dataset.operation === 'suspend', 'Suspend is not offered for a running (recorded) job');
		only(['paused-1']);
		assert(!suspendResume.disabled && suspendResume.dataset.operation === 'resume', 'Resume is not offered for a suspended (recorded) job');
		// A job waiting in its executor's queue is cancelled like a running
		// one, as rotari cancel does, alone or beside others.
		only(['queued-1']);
		assert(!cancel.disabled, 'Cancel selected is disabled for a waiting (recorded) job');
		await dom.window.controlSelectedRunJobs('cancel');
		only(['queued-1', 'running-1']);
		await dom.window.controlSelectedRunJobs('cancel');
		assert(cancels.length === 2 && cancels[0].join() === 'queued-1' && cancels[1].slice().sort().join() === 'queued-1,running-1', 'Cancel selected targeted ' + JSON.stringify(cancels));
		dom.window.selectFailedUnfinishedJobs();
		const picked = [...document.querySelectorAll('.job-selection')].filter(input => input.checked).map(input => input.closest('tr').dataset.jobId).sort();
		assert(picked.join() === 'paused-1,queued-1,running-1', 'Select failed/unfinished picked ' + picked);
		document.querySelector('.resubmit-selected-jobs').click();
		const dialog = document.getElementById('resubmit-dialog');
		const preview = () => dialog.querySelector('.resubmit-preview').textContent;
		assert(!/Will resubmit/.test(preview()), 'unexpected preview without stopping: ' + preview());
		assert(preview().includes('running-1 \u2014 it is running; check') && preview().includes('queued-1 \u2014 it is waiting in its executor\u2019s queue; check') && preview().includes('paused-1 \u2014 it is suspended; check'), 'preview without stopping: ' + preview());
		const options = dialog.querySelector('.resubmit-options textarea');
		options.value = '--partition=long';
		options.dispatchEvent(new dom.window.Event('input', {bubbles: true}));
		assert(preview().includes('queued-1 \u2014 it is waiting in its executor\u2019s queue; check'), 'a submitted job does not take new options in place: ' + preview());
		const stop = dialog.querySelector('.resubmit-stop input');
		stop.checked = true;
		stop.dispatchEvent(new dom.window.Event('change', {bubbles: true}));
		assert(preview().includes('running-1 \u2014 stopped, then resubmitted') && preview().includes('queued-1 \u2014 stopped, then resubmitted') && preview().includes('paused-1 \u2014 stopped, then resubmitted'), 'preview with stopping: ' + preview());
		if (errors.length) throw new Error(errors.join('\n'));
	} catch (error) {
		console.error(error.stack || String(error));
		process.exit(1);
	}
	process.exit(0);
}, 50);
`
	if output, err := exec.Command("node", "-e", script, pagePath, statePath).CombinedOutput(); err != nil {
		t.Fatalf("job controls check failed: %v\n%s", err, output)
	}
}

func TestRunSelectionCheckboxesUseCompactDimensions(t *testing.T) {
	for _, marker := range []string{
		".job-selection,\n#select-all-jobs {",
		"width: 16px;",
		"height: 16px;",
		"min-width: 0;",
		"min-height: 0;",
		"padding: 0;",
	} {
		if !strings.Contains(webStylesCSS, marker) {
			t.Fatalf("run selection checkbox styling is missing %q", marker)
		}
	}
}

func TestNotificationConfigCheckboxesUseCompactDimensions(t *testing.T) {
	for _, marker := range []string{
		`.notification-config-editor input[type="checkbox"] {`,
		"width: 16px;",
		"height: 16px;",
		"min-width: 0;",
		"min-height: 0;",
		"padding: 0;",
	} {
		if !strings.Contains(webStylesCSS, marker) {
			t.Fatalf("notification config checkbox styling is missing %q", marker)
		}
	}
}

func TestNotificationConfigEditorCanScrollWithinModal(t *testing.T) {
	for _, marker := range []string{
		".output-box.notification-config-output {",
		"display: flex;",
		"overflow: hidden;",
		".notification-config-editor {",
		"flex: 1;",
		"min-height: 0;",
		"overflow: auto;",
	} {
		if !strings.Contains(webStylesCSS, marker) {
			t.Fatalf("notification config editor scrolling is missing %q", marker)
		}
	}
}

func TestNotificationWebURLLabelWrapsAboveItsInput(t *testing.T) {
	for _, marker := range []string{
		".notification-web-base-url-label {",
		"flex-direction: column;",
		"align-items: stretch;",
		"white-space: normal;",
		".notification-web-base-url-label input[name=\"webhook-web-url\"] {",
		"width: 100%;",
		"min-width: 0;",
	} {
		if !strings.Contains(webStylesCSS, marker) {
			t.Fatalf("notification Web URL layout is missing %q", marker)
		}
	}
}

func TestNotificationMaxJobsLabelDoesNotWrap(t *testing.T) {
	for _, marker := range []string{
		".notification-max-jobs {",
		"display: flex;",
		"align-items: center;",
		"white-space: nowrap;",
		".notification-max-jobs input[type=\"number\"] {",
	} {
		if !strings.Contains(webStylesCSS, marker) {
			t.Fatalf("notification maximum-jobs layout is missing %q", marker)
		}
	}
}

func TestRunToolbarButtonsShareOneSize(t *testing.T) {
	if !strings.Contains(webStylesCSS, ".run-selection button,\n.run-toolbar button {\n  min-height: 30px;") {
		t.Fatal("run toolbar buttons do not share one size")
	}
}

func TestWebRunPageCopiesConfigPathsAndRunID(t *testing.T) {
	html := testSite().webHTML()
	for _, marker := range []string{"function setCrumbs(trail, copyPath)", `copyIconForValue(copyPath, "state path")`, `webStatePath(state.base_dir, "projects", q.project_name, "runs", runID))`, `copyIconForValue(run.run_id, "run ID")`} {
		if !webContains(html, marker) {
			t.Fatalf("web run page is missing identity copy control %q", marker)
		}
	}
	if strings.Count(html, `copyIconForValue(run.run_id, "run ID")`) != 1 {
		t.Fatal("web run page has duplicate run ID copy controls")
	}
	if webContains(html, "run.context.config_paths") {
		t.Fatal("web run page displays source config paths instead of snapshots")
	}
}

func TestWebProjectAndOverviewPagesCopyConfigPaths(t *testing.T) {
	html := testSite().webHTML()
	for _, marker := range []string{
		`setCrumbs([["All projects"]], webStatePath(state.base_dir, "projects"))`,
		`[q.project_name, "", idIconHTML("project", pageBasedirIconKey(), q.project_name)]], webStatePath(state.base_dir, "projects", q.project_name))`,
		`[run.run_name || runID, "", idIconHTML("run", pageBasedirIconKey(), q.project_name, runID)]], webStatePath(state.base_dir, "projects", q.project_name, "runs", runID))`,
	} {
		if !webContains(html, marker) {
			t.Fatalf("web page is missing state path display setup %q", marker)
		}
	}
	if webContains(html, `location.append("\nConfig: ")`) {
		t.Fatal("config file path is still displayed in the page header")
	}
}

func TestWebHTMLContainsFinalProjectHooks(t *testing.T) {
	html := testSite().webHTML()
	for _, marker := range []string{"function renderQueueCommands(queue)", "function copySelectedJobs(queue,run,append)", "function runActionsHTML(q,run,runID)", "function outputWordCloudSection(queue,runID)", "renderRunGraphics();"} {
		if !webContains(html, marker) {
			t.Fatalf("web HTML is missing required generated hook %q", marker)
		}
	}
	for _, obsolete := range []string{"queue_name", "/queue/", "state.queues"} {
		if webContains(html, obsolete) {
			t.Fatalf("web HTML contains obsolete project identifier %q", obsolete)
		}
	}
}

func TestWebIndexTemplateUsesProjectVocabulary(t *testing.T) {
	template := webTemplateHTML + strings.Join([]string{webAppCoreJS, webAppActionsJS, webAppLogsJS, webAppTablesJS, webAppChartsJS, webAppBootstrapJS}, "\n")
	for _, obsolete := range []string{"queue_name", "/queue/", "state.queues"} {
		if strings.Contains(template, obsolete) {
			t.Fatalf("project web template contains obsolete identifier %q", obsolete)
		}
	}
	for _, required := range []string{"project_name", "/project/", "state.projects"} {
		if !strings.Contains(template, required) {
			t.Fatalf("project web template is missing %q", required)
		}
	}
	if !strings.Contains(webTemplateHTML, `href="/web_styles.css"`) {
		t.Fatal("web template does not load the stylesheet from the server root")
	}
	if !strings.Contains(webTemplateHTML, `href="/web_shell.css"`) {
		t.Fatal("web template does not load the shared sidebar stylesheet")
	}
}

// Colours are defined once, in web_tokens.css, with a light and a dark value;
// a literal in a stylesheet or script would show one theme's colour in the
// other.
func TestStylesAndScriptsTakeColoursFromTokens(t *testing.T) {
	literal := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(`)
	for name, stylesheet := range map[string]string{
		"web_styles.css":           webStylesCSS,
		"web_shell.css":            webShellCSS,
		"web_info_styles.css":      webInfoStylesCSS,
		"web_app_core.js":          webAppCoreJS,
		"web_app_actions.js":       webAppActionsJS,
		"web_app_logs.js":          webAppLogsJS,
		"web_app_markdown.js":      webAppMarkdownJS,
		"web_app_artifacts.js":     webAppArtifactsJS,
		"web_app_launches.js":      webAppLaunchesJS,
		"web_app_tables.js":        webAppTablesJS,
		"web_app_charts.js":        webAppChartsJS,
		"web_app_matrix.js":        webAppMatrixJS,
		"web_app_graph.js":         webAppGraphJS,
		"web_app_source_graph.js":  webAppSourceGraphJS,
		"web_app_commit_links.js":  webAppCommitLinksJS,
		"web_app_commit_view.js":   webAppCommitViewJS,
		"web_app_run_links.js":     webAppRunLinksJS,
		"web_app_notifications.js": webAppNotificationsJS,
		"web_app_search.js":        webAppSearchJS,
		"web_app_stickies.js":      webAppStickiesJS,
		"web_app_recent_views.js":  webAppRecentViewsJS,
		"web_app_bootstrap.js":     webAppBootstrapJS,
	} {
		for number, line := range strings.Split(stylesheet, "\n") {
			if literal.MatchString(line) {
				t.Errorf("%s:%d sets a colour literal instead of a token: %s", name, number+1, strings.TrimSpace(line))
			}
		}
	}
	for _, theme := range []string{"@media (prefers-color-scheme: dark)", `:root:not([data-theme="light"])`, `:root[data-theme="dark"]`} {
		if !strings.Contains(webTokensCSS, theme) {
			t.Errorf("web_tokens.css has no dark values under %s", theme)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/web_tokens.css", nil)
	response := httptest.NewRecorder()
	Handler(testOptions(t.TempDir(), false)).ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "text/css; charset=utf-8" || response.Body.String() != webTokensCSS {
		t.Fatalf("GET /web_tokens.css = %d (%q), want the token stylesheet", response.Code, response.Header().Get("Content-Type"))
	}
	if !strings.Contains(composeWebHTML(nil, true, ""), `<link rel="stylesheet" href="/web_tokens.css" />`) {
		t.Error("web page does not link the token stylesheet")
	}
	if jobs := jobsHTML("/", nil, nil, jobsSelection{}, true, true); !strings.Contains(jobs, "--bg:") {
		t.Error("Recent jobs page does not include the tokens")
	}
}

func TestWebSidebarStylesAreSharedWithJobsPage(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/web_shell.css", nil)
	response := httptest.NewRecorder()
	Handler(testOptions(t.TempDir(), false)).ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("GET /web_shell.css = %d (%q), want CSS response", response.Code, response.Header().Get("Content-Type"))
	}
	if response.Body.String() != webShellCSS {
		t.Fatal("sidebar stylesheet route does not serve the shared stylesheet")
	}
	for _, selector := range []string{".sidebar {", ".sidebar-brand {", ".sidebar-project-row {"} {
		if strings.Contains(webStylesCSS, selector) || strings.Contains(webInfoStylesCSS, selector) {
			t.Fatalf("page-specific stylesheets duplicate shared sidebar selector %q", selector)
		}
	}
	jobsHTML := jobsHTML("/", []string{"demo"}, nil, jobsSelection{}, true, true)
	if !strings.Contains(jobsHTML, `sidebar-search-link"`) || !strings.Contains(jobsHTML, `href="/search/"`) || !strings.Contains(jobsHTML, `History search`) {
		t.Fatal("Recent jobs sidebar does not link to history search")
	}
	if !strings.Contains(jobsHTML, `sidebar-usage-link"`) || !strings.Contains(jobsHTML, `href="/usage/"`) {
		t.Fatal("Recent jobs sidebar does not link to Usage")
	}
	for _, marker := range []string{".sidebar-brand {", ".sidebar-project-row {", ".sidebar-link.active,", ".content > .topbar {", ".settings-panel {", ".page-head {"} {
		if !strings.Contains(jobsHTML, marker) || !strings.Contains(webShellCSS, marker) {
			t.Fatalf("Recent jobs page is missing shared sidebar style %q", marker)
		}
	}
	if !strings.Contains(jobsHTML, `class="sidebar-project-row"><span class="sidebar-toggle-placeholder"`) {
		t.Fatal("Recent jobs project links do not use the shared sidebar row layout")
	}
	for _, marker := range []string{".sidebar-section-heading {", ".sidebar-section-note {", ".sidebar-link {", ".sidebar-resizer {", ".basedir-bell {", ".basedir-bell:has(input:checked) {", ".basedir-parent {", ".sidebar-run-dot.tone-ok {", "overflow-y: auto;", "overflow-x: hidden;", "overscroll-behavior: contain;", "overflow-anchor: none;", "text-overflow: ellipsis;", ".crumb-basedir {", "@media (max-width: 760px)", "body.drawer-open .sidebar {"} {
		if !strings.Contains(webShellCSS, marker) {
			t.Fatalf("shared sidebar style is missing %q", marker)
		}
	}
}

func TestWebSidebarLazilyListsProjectsInOtherBasedirs(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	rootBaseDir, otherBaseDir := t.TempDir(), t.TempDir()
	options := testOptions(rootBaseDir, false)
	options.BaseDirs = []string{otherBaseDir}
	pagePath := filepath.Join(t.TempDir(), "index.html")
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(pagePath, []byte((site{Options: options}).webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(webprojection.State{BaseDir: rootBaseDir, Queues: []webprojection.QueueState{{QueueName: "root-project", Runs: []webprojection.Run{}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	otherID := basedirID(otherBaseDir)
	rootID := basedirID(rootBaseDir)
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const rootID = process.argv[4];
const muted = {basedirs: [], projects: {}};
const settle = () => new Promise(resolve => setTimeout(resolve, 10));
const requests = [];
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
	runScripts: 'dangerously',
	url: 'http://127.0.0.1/project/root-project',
	virtualConsole,
	beforeParse(window) {
		window.CanvasRenderingContext2D = function () {};
		window.HTMLCanvasElement.prototype.getContext = () => ({font: "", measureText: text => ({width: text.length * 8})});
		window.fetch = async (url, init) => {
			requests.push(String(url));
			if (url === '/api/state') return {ok: true, json: async () => state};
			if (url === '/api/projects?basedir_id=' + process.argv[3]) return {ok: true, json: async () => ({projects: ['other-project']})};
			if (url === '/api/notifications') return {ok: true, json: async () => ({entries: [], basedirs: {}, muted: structuredClone(muted), can_switch: true})};
			if (url === '/api/notifications/bells') {
				for (const {basedir, project, off} of JSON.parse(init.body).bells) {
					const names = project === undefined ? muted.basedirs : (muted.projects[basedir] ??= []);
					if (names.includes(project ?? basedir)) names.splice(names.indexOf(project ?? basedir), 1);
					if (off) names.push(project ?? basedir);
				}
				return {ok: true, json: async () => ({muted: structuredClone(muted)})};
			}
			throw new Error('unexpected fetch: ' + url);
		};
		window.setInterval = () => 1;
	},
});
setTimeout(async () => {
	const assert = (condition, message) => { if (!condition) throw new Error(message); };
	try {
		const bases = [...dom.window.document.querySelectorAll('#sidebar-basedirs > .basedir-entry')];
		assert(bases.length === 2, 'sidebar does not show both registered basedirs');
		assert([...dom.window.document.querySelectorAll('.sidebar-section-heading')].some(heading => heading.textContent.trim() === 'Registered basedirs'), 'sidebar does not explain what the basedir list contains');
		assert(rootID && dom.window.document.querySelector('.basedir-notification-toggle'), 'basedir notification checkbox is missing');
		const rootSelector = '#sidebar-basedirs > [data-basedir-id="' + rootID + '"]';
		let root = dom.window.document.querySelector(rootSelector);
		assert(root && !root.querySelector(':scope > .basedir-contents').hidden, 'startup basedir should start expanded');
		assert(dom.window.document.querySelectorAll('.basedir-notification-toggle:not(:checked)').length === 0, 'every basedir should be monitored by default');
		assert(root.querySelector('.basedir-bell')?.title.includes('turn them off'), 'enabled basedir bell should explain how to disable notifications');
		const activeNotificationToggle = root.querySelector('.basedir-notification-toggle');
		activeNotificationToggle.click();
		assert(!activeNotificationToggle.checked, 'active basedir notification monitor should be switchable off');
		dom.window.renderSidebar(state.projects);
		root = dom.window.document.querySelector(rootSelector);
		assert(!root.querySelector('.basedir-notification-toggle').checked, 'active basedir notification monitor unexpectedly turned back on after rerender');
		root.querySelector('.basedir-notification-toggle').click();
		assert(root.querySelector('.basedir-notification-toggle').checked, 'active basedir notification monitor cannot be switched back on');
		// Each project has a bell of its own.
		const projectBell = () => dom.window.document.querySelector(rootSelector + ' .project-notification-toggle[data-project-name="root-project"]');
		assert(projectBell()?.checked && !projectBell().closest('.basedir-bell').hidden, 'project bell is missing or off');
		projectBell().click();
		await settle();
		dom.window.renderSidebar(state.projects);
		assert(!projectBell().checked && muted.projects[rootID].join() === 'root-project', 'project bell was not saved');
		projectBell().click();
		await settle();
		// The heading bell turns every basedir bell on or off at once.
		const allToggle = () => dom.window.document.querySelector('.basedir-notification-all');
		const basedirToggles = () => [...dom.window.document.querySelectorAll('.basedir-notification-toggle')];
		assert(allToggle() && !allToggle().closest('.basedir-bell').hidden, 'all-basedirs notification bell is missing');
		dom.window.document.querySelector('#sidebar-basedirs > [data-basedir-id="' + process.argv[3] + '"] .basedir-notification-toggle').click();
		assert(allToggle().indeterminate && !allToggle().checked, 'all-basedirs bell should be mixed while only some basedirs are monitored');
		allToggle().click();
		assert(basedirToggles().every(toggle => toggle.checked), 'all-basedirs bell did not turn on every basedir bell');
		assert(allToggle().checked && !allToggle().indeterminate, 'all-basedirs bell is not on after turning every basedir on');
		assert(allToggle().closest('.basedir-bell').title.includes('all state directories are on'), 'all-basedirs bell does not explain how to disable');
		await settle();
		assert(muted.basedirs.length === 0, 'all-basedirs selection was not saved');
		dom.window.renderSidebar(state.projects);
		assert(basedirToggles().every(toggle => toggle.checked) && allToggle().checked, 'all-basedirs selection was lost after rerender');
		allToggle().click();
		assert(basedirToggles().every(toggle => !toggle.checked) && !allToggle().checked && !allToggle().indeterminate, 'all-basedirs bell did not turn off every basedir bell');
		await settle();
		assert([...muted.basedirs].sort().join() === [rootID, process.argv[3]].sort().join(), 'all-basedirs deselection was not saved');
		dom.window.document.querySelector(rootSelector + ' .basedir-notification-toggle').click();
		assert(allToggle().indeterminate, 'all-basedirs bell does not follow a single basedir bell');
		root = dom.window.document.querySelector(rootSelector);
		assert(root.querySelector('.sidebar-project:not(.basedir-entry) .sidebar-project-link.active')?.textContent.trim() === 'root-project', 'selected project is not active in the sidebar');
		root.querySelector(':scope > .basedir-row .sidebar-toggle').click();
		root = dom.window.document.querySelector(rootSelector);
		assert(root.querySelector(':scope > .basedir-contents').hidden, 'expanded basedir cannot be collapsed');
		root.querySelector(':scope > .basedir-row .sidebar-toggle').click();
		root = dom.window.document.querySelector(rootSelector);
		assert(!root.querySelector(':scope > .basedir-contents').hidden, 'collapsed basedir cannot be reopened');
		assert(root.querySelector('.sidebar-project-link.basedir-path').title.startsWith('/'), 'basedir path tooltip is not absolute');
		// Recent jobs is one page across basedirs, under Views, not in each basedir.
		assert(!root.querySelector('a[href*="/jobs/"]'), 'a basedir still links its own Recent jobs');
		assert(dom.window.document.querySelector('.sidebar-jobs-link')?.getAttribute('href') === '/jobs/', 'Views do not link Recent jobs');
		// The basedir's own link leads to its All projects page; its projects follow it directly.
		assert(![...root.querySelectorAll('.sidebar-project-link')].some(link => link.textContent.trim() === 'All projects'), 'a basedir still has an All projects row');
		assert(root.querySelector(':scope > .basedir-contents.project-list > .sidebar-project .sidebar-project-link'), 'projects are not listed directly under their basedir');
		const sidebar = dom.window.document.querySelector('.sidebar');
		sidebar.scrollTop = 87;
		sidebar.dispatchEvent(new dom.window.Event('scroll'));
		assert(dom.window.sessionStorage.getItem('rotari-sidebar-scroll:' + rootID) === '87', 'sidebar scroll position was not saved');
		sidebar.scrollTop = 0;
		dom.window.renderSidebar(state.projects);
		assert(dom.window.document.querySelector('.sidebar').scrollTop === 87, 'sidebar scroll position was not restored after rerender');
		// A basedir is labelled by its parent directory and its own name, with
		// its full path in the tooltip.
		const pathLink = root.querySelector('.basedir-path');
		const pathParts = pathLink.title.split('/').filter(Boolean);
		assert(pathParts.length >= 2, 'basedir link does not carry its full path');
		assert(pathLink.querySelector('.basedir-parent')?.textContent === pathParts.at(-2) && pathLink.querySelector('.basedir-name')?.textContent === '/' + pathParts.at(-1), 'basedir link is not labelled by its parent and name');
		const other = [...dom.window.document.querySelectorAll('#sidebar-basedirs > .basedir-entry')].find(base => base.dataset.basedirId === process.argv[3]);
		assert(other && other.querySelector(':scope > .sidebar-projects').hidden, 'other basedir should start collapsed');
		other.querySelector('.sidebar-toggle').click();
		await new Promise(resolve => setTimeout(resolve, 0));
		const link = [...dom.window.document.querySelectorAll('#sidebar-basedirs a')].find(anchor => anchor.textContent.trim() === 'other-project');
		assert(link && link.getAttribute('href') === '/_basedir/' + process.argv[3] + '/project/other-project', 'other project link does not target its basedir');
		assert(requests.filter(url => url === '/api/state').length === 1, 'opening another basedir scanned its full Web state');
		assert(requests.includes('/api/projects?basedir_id=' + process.argv[3]), 'opening the basedir did not request its lightweight project list');
		if (errors.length) throw new Error(errors.join('\n'));
	} catch (error) {
		console.error(error.stack || String(error));
		process.exit(1);
	}
}, 50);
`
	if output, err := exec.Command("node", "-e", script, pagePath, statePath, otherID, rootID).CombinedOutput(); err != nil {
		t.Fatalf("basedir sidebar check failed: %v\n%s", err, output)
	}
}

// The Recent jobs page's heading bell turns every basedir bell on or off at
// once, as on the application page.
func TestWebJobsPageTogglesAllBasedirNotifications(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	rootBaseDir, otherBaseDir := t.TempDir(), t.TempDir()
	options := testOptions(rootBaseDir, false)
	options.BaseDirs = []string{otherBaseDir}
	request := httptest.NewRequest(http.MethodGet, "/jobs/", nil)
	response := httptest.NewRecorder()
	Handler(options).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GET /jobs/ status = %d: %s", response.Code, response.Body.String())
	}
	pagePath := filepath.Join(t.TempDir(), "jobs.html")
	if err := os.WriteFile(pagePath, response.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const muted = {basedirs: [], projects: {}};
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(html, {
	runScripts: 'dangerously',
	url: 'http://127.0.0.1/jobs/',
	virtualConsole,
	beforeParse(window) {
		window.fetch = async (url, init) => {
			if (String(url).startsWith('/api/notifications')) {
				for (const {basedir, off} of init?.body ? JSON.parse(init.body).bells : []) {
					muted.basedirs = muted.basedirs.filter(id => id !== basedir);
					if (off) muted.basedirs.push(basedir);
				}
				return {ok: true, json: async () => ({entries: [], basedirs: {}, muted: structuredClone(muted), can_switch: true})};
			}
			return {ok: true, text: async () => '<table></table>'};
		};
		window.setInterval = () => 1;
	},
});
setTimeout(async () => {
	const assert = (condition, message) => { if (!condition) throw new Error(message); };
	try {
		const document = dom.window.document;
		const all = document.querySelector('.sidebar-section-heading .basedir-notification-all');
		const toggles = [...document.querySelectorAll('.basedir-notification-toggle')];
		assert(toggles.length === 2, 'Recent jobs does not show both basedir bells');
		assert(all && !all.closest('.basedir-bell').hidden, 'all-basedirs bell is missing');
		assert(toggles.every(toggle => toggle.checked) && all.checked && !all.indeterminate, 'every basedir should be monitored by default');
		const other = toggles.find(toggle => !toggle.closest('.basedir-entry').classList.contains('expanded'));
		other.click();
		assert(all.indeterminate, 'all-basedirs bell should be mixed while only the current basedir is monitored');
		all.click();
		await new Promise(resolve => setTimeout(resolve, 0));
		assert(toggles.every(toggle => toggle.checked) && all.checked && !all.indeterminate, 'all-basedirs bell did not turn on every basedir bell');
		assert(muted.basedirs.length === 0, 'all-basedirs selection was not saved');
		all.click();
		assert(toggles.every(toggle => !toggle.checked) && !all.checked, 'all-basedirs bell did not turn off every basedir bell');
		await new Promise(resolve => setTimeout(resolve, 0));
		assert(muted.basedirs.length === 2, 'all-basedirs deselection was not saved');
		other.click();
		assert(all.indeterminate, 'all-basedirs bell does not follow a single basedir bell');
		if (errors.length) throw new Error(errors.join('\n'));
	} catch (error) {
		console.error(error.stack || String(error));
		process.exit(1);
	}
}, 50);
`
	if output, err := exec.Command("node", "-e", script, pagePath).CombinedOutput(); err != nil {
		t.Fatalf("Recent jobs all-basedirs bell check failed: %v\n%s", err, output)
	}
}

func TestWebAuthTokenAcceptsBearerAndHeaderToken(t *testing.T) {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := WithAuthToken(next, "secret", AuthOptions{})

	for _, test := range []struct {
		name       string
		header     string
		value      string
		wantStatus int
	}{
		{name: "missing", wantStatus: http.StatusUnauthorized},
		{name: "wrong", header: "Authorization", value: "Bearer wrong", wantStatus: http.StatusUnauthorized},
		{name: "bearer", header: "Authorization", value: "Bearer secret", wantStatus: http.StatusNoContent},
		{name: "token header", header: "X-Rotari-Token", value: "secret", wantStatus: http.StatusNoContent},
		{name: "basic", header: "Authorization", value: "Basic cm90YXJpOnNlY3JldA==", wantStatus: http.StatusUnauthorized},
		{name: "basic wrong user", header: "Authorization", value: "Basic b3RoZXI6c2VjcmV0", wantStatus: http.StatusUnauthorized},
		{name: "basic wrong password", header: "Authorization", value: "Basic cm90YXJpOndyb25n", wantStatus: http.StatusUnauthorized},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if test.header != "" {
				request.Header.Set(test.header, test.value)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantStatus)
			}
			if test.wantStatus == http.StatusUnauthorized && recorder.Header().Get("WWW-Authenticate") != "" {
				t.Fatal("unexpected browser authentication challenge")
			}
		})
	}
}

func TestWebLoginFormCreatesAndRevokesSession(t *testing.T) {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := WithAuthToken(next, "secret", AuthOptions{})

	apiRequest := httptest.NewRequest(http.MethodGet, "http://localhost/api/state", nil)
	apiRecorder := httptest.NewRecorder()
	handler.ServeHTTP(apiRecorder, apiRequest)
	if apiRecorder.Code != http.StatusUnauthorized || apiRecorder.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("unauthenticated API request = %d, WWW-Authenticate = %q", apiRecorder.Code, apiRecorder.Header().Get("WWW-Authenticate"))
	}

	pageRequest := httptest.NewRequest(http.MethodGet, "http://localhost/activity/?range=7d", nil)
	pageRequest.Header.Set("Accept", "text/html")
	pageRecorder := httptest.NewRecorder()
	handler.ServeHTTP(pageRecorder, pageRequest)
	if pageRecorder.Code != http.StatusSeeOther || !strings.HasPrefix(pageRecorder.Header().Get("Location"), webLoginPath+"?next=") {
		t.Fatalf("unauthenticated page request = %d, location = %q", pageRecorder.Code, pageRecorder.Header().Get("Location"))
	}

	insecureLoginPage := httptest.NewRecorder()
	handler.ServeHTTP(insecureLoginPage, httptest.NewRequest(http.MethodGet, "http://localhost"+webLoginPath, nil))
	if insecureLoginPage.Code != http.StatusForbidden {
		t.Fatalf("insecure login page = %d, want 403", insecureLoginPage.Code)
	}
	insecureLoginPost := httptest.NewRequest(http.MethodPost, "http://localhost"+webLoginPath, strings.NewReader(url.Values{
		"username": {"rotari"}, "password": {"secret"},
	}.Encode()))
	insecureLoginPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	insecureLoginPost.Header.Set("Origin", "http://localhost")
	insecureLoginRecorder := httptest.NewRecorder()
	handler.ServeHTTP(insecureLoginRecorder, insecureLoginPost)
	if insecureLoginRecorder.Code != http.StatusForbidden ||
		!strings.Contains(insecureLoginRecorder.Body.String(), "browser login requires HTTPS") {
		t.Fatalf("insecure login POST = %d, %s", insecureLoginRecorder.Code, insecureLoginRecorder.Body.String())
	}
	loginPage := httptest.NewRecorder()
	handler.ServeHTTP(loginPage, httptest.NewRequest(http.MethodGet, "https://localhost"+webLoginPath, nil))
	if loginPage.Code != http.StatusOK || !strings.Contains(loginPage.Body.String(), `name="username" value="rotari"`) ||
		!strings.Contains(loginPage.Body.String(), `name="password" autocomplete="current-password"`) {
		t.Fatalf("login page = %d, %s", loginPage.Code, loginPage.Body.String())
	}

	post := func(username, password, nextPath, origin string) *httptest.ResponseRecorder {
		values := url.Values{"username": {username}, "password": {password}, "next": {nextPath}}
		request := httptest.NewRequest(http.MethodPost, "https://localhost"+webLoginPath, strings.NewReader(values.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	for _, origin := range []string{"https://attacker.example", "http://localhost"} {
		if got := post("rotari", "secret", "/", origin); got.Code != http.StatusForbidden {
			t.Errorf("login from origin %q = %d, want 403", origin, got.Code)
		}
	}
	if got := post("rotari", "wrong", "/", "https://localhost"); got.Code != http.StatusUnauthorized ||
		!strings.Contains(got.Body.String(), "Sign-in failed") {
		t.Fatalf("wrong token login = %d, %s", got.Code, got.Body.String())
	}
	loggedIn := post("rotari", "secret", "/activity/?range=7d", "https://localhost")
	if loggedIn.Code != http.StatusSeeOther || loggedIn.Header().Get("Location") != "/activity/?range=7d" {
		t.Fatalf("valid login = %d, location = %q", loggedIn.Code, loggedIn.Header().Get("Location"))
	}
	cookies := loggedIn.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("login set %d cookies, want one", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != webSessionCookie || cookie.Path != "/" || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != int(webSessionLifetime.Seconds()) {
		t.Fatalf("unsafe login cookie: %+v", cookie)
	}

	authenticated := httptest.NewRequest(http.MethodGet, "https://localhost/api/state", nil)
	authenticated.AddCookie(cookie)
	authenticatedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(authenticatedRecorder, authenticated)
	if authenticatedRecorder.Code != http.StatusNoContent {
		t.Fatalf("session request = %d, want 204", authenticatedRecorder.Code)
	}

	proxyLoginValues := url.Values{"username": {"rotari"}, "password": {"secret"}}
	proxyLogin := httptest.NewRequest(http.MethodPost, "http://localhost"+webLoginPath, strings.NewReader(proxyLoginValues.Encode()))
	proxyLogin.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	proxyLogin.Header.Set("Origin", "https://localhost")
	proxyLogin.Header.Set("X-Forwarded-Proto", "https")
	proxyLoginRecorder := httptest.NewRecorder()
	handler.ServeHTTP(proxyLoginRecorder, proxyLogin)
	proxyCookies := proxyLoginRecorder.Result().Cookies()
	if proxyLoginRecorder.Code != http.StatusSeeOther || len(proxyCookies) != 1 || !proxyCookies[0].Secure {
		t.Fatalf("TLS-proxy login = %d, cookies = %v", proxyLoginRecorder.Code, proxyCookies)
	}
	proxySession := httptest.NewRequest(http.MethodGet, "http://localhost/api/state", nil)
	proxySession.Header.Set("X-Forwarded-Proto", "https")
	proxySession.AddCookie(proxyCookies[0])
	proxySessionRecorder := httptest.NewRecorder()
	handler.ServeHTTP(proxySessionRecorder, proxySession)
	if proxySessionRecorder.Code != http.StatusNoContent {
		t.Fatalf("TLS-proxy session request = %d, want 204", proxySessionRecorder.Code)
	}

	insecureAuthenticated := httptest.NewRequest(http.MethodGet, "http://localhost/api/state", nil)
	insecureAuthenticated.AddCookie(cookie)
	insecureAuthenticatedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(insecureAuthenticatedRecorder, insecureAuthenticated)
	if insecureAuthenticatedRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("insecure session request = %d, want 401", insecureAuthenticatedRecorder.Code)
	}

	crossOriginMutation := httptest.NewRequest(http.MethodPost, "https://localhost/api/change", nil)
	crossOriginMutation.AddCookie(cookie)
	crossOriginMutation.Header.Set("Origin", "https://attacker.example")
	crossOriginRecorder := httptest.NewRecorder()
	handler.ServeHTTP(crossOriginRecorder, crossOriginMutation)
	if crossOriginRecorder.Code != http.StatusForbidden {
		t.Fatalf("cross-origin cookie mutation = %d, want 403", crossOriginRecorder.Code)
	}
	wrongSchemeMutation := httptest.NewRequest(http.MethodPost, "https://localhost/api/change", nil)
	wrongSchemeMutation.AddCookie(cookie)
	wrongSchemeMutation.Header.Set("Origin", "http://localhost")
	wrongSchemeRecorder := httptest.NewRecorder()
	handler.ServeHTTP(wrongSchemeRecorder, wrongSchemeMutation)
	if wrongSchemeRecorder.Code != http.StatusForbidden {
		t.Fatalf("wrong-scheme cookie mutation = %d, want 403", wrongSchemeRecorder.Code)
	}

	logout := httptest.NewRequest(http.MethodPost, "https://localhost"+webLogoutPath, nil)
	logout.AddCookie(cookie)
	logout.Header.Set("Origin", "https://localhost")
	logoutRecorder := httptest.NewRecorder()
	handler.ServeHTTP(logoutRecorder, logout)
	if logoutRecorder.Code != http.StatusSeeOther || logoutRecorder.Header().Get("Location") != webLoginPath {
		t.Fatalf("logout = %d, location = %q", logoutRecorder.Code, logoutRecorder.Header().Get("Location"))
	}
	logoutCookies := logoutRecorder.Result().Cookies()
	if len(logoutCookies) != 2 {
		t.Fatalf("logout cleared %d cookies, want both Web sessions", len(logoutCookies))
	}
	cleared := map[string]bool{}
	for _, cookie := range logoutCookies {
		cleared[cookie.Name] = cookie.MaxAge < 0
	}
	if !cleared[webSessionCookie] || !cleared[launchAuthCookie] {
		t.Fatalf("logout did not expire both session cookies: %v", logoutCookies)
	}
	revoked := httptest.NewRequest(http.MethodGet, "https://localhost/api/state", nil)
	revoked.AddCookie(cookie)
	revokedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(revokedRecorder, revoked)
	if revokedRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session request = %d, want 401", revokedRecorder.Code)
	}
}

// The session cookie has Secure wherever it can cross a network. Over plain HTTP,
// which only a direct loopback connection may sign in on, Safari would discard a
// Secure cookie and leave its user at the login form. See docs/SECURITY.md.
func TestWebSessionCookieIsSecureExceptOnDirectLoopback(t *testing.T) {
	for _, test := range []struct {
		name, target, forwardedProto string
		secure                       bool
	}{
		{"direct loopback HTTP", "http://localhost/", "", false},
		{"TLS", "https://localhost/", "", true},
		{"TLS proxy", "http://localhost/", "https", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, test.target, nil)
			request.Header.Set("X-Forwarded-Proto", test.forwardedProto)
			recorder := httptest.NewRecorder()
			if !new(webSessions).issue(recorder, request) {
				t.Fatal("session cookie was not created")
			}
			cookies := recorder.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Secure != test.secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
				t.Fatalf("session cookie = %+v, want Secure %t, HttpOnly, and SameSite=Strict", cookies, test.secure)
			}
		})
	}
}

// A browser may sign in and use its session over plain HTTP only on a direct
// connection from this host to a loopback name; anything that may have
// crossed a network still needs HTTPS.
func TestWebLoginOverHTTPOnlyOnDirectLoopback(t *testing.T) {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := WithAuthToken(next, "secret", AuthOptions{})
	for _, tc := range []struct {
		name    string
		remote  string
		host    string
		header  string
		allowed bool
	}{
		{name: "localhost", remote: "127.0.0.1:40000", host: "localhost:8787", allowed: true},
		{name: "127.0.0.1", remote: "127.0.0.1:40000", host: "127.0.0.1:8787", allowed: true},
		{name: "IPv6 loopback", remote: "[::1]:40000", host: "[::1]:8787", allowed: true},
		{name: "other loopback address", remote: "127.0.0.2:40000", host: "127.0.0.1:8787", allowed: true},
		{name: "remote client", remote: "192.0.2.10:40000", host: "localhost:8787"},
		{name: "remote client naming the server", remote: "192.0.2.10:40000", host: "gpu01:8787"},
		{name: "local client naming a public host", remote: "127.0.0.1:40000", host: "gpu01:8787"},
		{name: "relayed by a proxy", remote: "127.0.0.1:40000", host: "localhost:8787", header: "X-Forwarded-For"},
		{name: "relayed over plain HTTP", remote: "127.0.0.1:40000", host: "localhost:8787", header: "X-Forwarded-Proto"},
		{name: "standard forwarding header", remote: "127.0.0.1:40000", host: "localhost:8787", header: "Forwarded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := func(method, target, origin string, body io.Reader) *http.Request {
				request := httptest.NewRequest(method, "http://"+tc.host+target, body)
				request.RemoteAddr = tc.remote
				if tc.header == "X-Forwarded-Proto" {
					request.Header.Set(tc.header, "http")
				} else if tc.header != "" {
					request.Header.Set(tc.header, "for=192.0.2.10")
				}
				if origin != "" {
					request.Header.Set("Origin", origin)
				}
				return request
			}

			page := httptest.NewRecorder()
			handler.ServeHTTP(page, request(http.MethodGet, webLoginPath, "", nil))
			login := request(http.MethodPost, webLoginPath, "http://"+tc.host, strings.NewReader(url.Values{
				"username": {"rotari"}, "password": {"secret"}, "next": {"/"},
			}.Encode()))
			login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			loggedIn := httptest.NewRecorder()
			handler.ServeHTTP(loggedIn, login)

			if !tc.allowed {
				if page.Code != http.StatusForbidden || loggedIn.Code != http.StatusForbidden ||
					!strings.Contains(loggedIn.Body.String(), "requires HTTPS") {
					t.Fatalf("login page = %d, POST = %d %s; want 403", page.Code, loggedIn.Code, loggedIn.Body.String())
				}
				return
			}
			cookies := loggedIn.Result().Cookies()
			if page.Code != http.StatusOK || loggedIn.Code != http.StatusSeeOther || len(cookies) != 1 ||
				cookies[0].Secure || cookies[0].Name != webSessionCookie {
				t.Fatalf("login page = %d, POST = %d %s, cookies = %v", page.Code, loggedIn.Code, loggedIn.Body.String(), cookies)
			}
			session := request(http.MethodGet, "/api/state", "", nil)
			session.AddCookie(cookies[0])
			used := httptest.NewRecorder()
			handler.ServeHTTP(used, session)
			if used.Code != http.StatusNoContent {
				t.Fatalf("session request = %d, want 204", used.Code)
			}
		})
	}
}

// A session issued over direct loopback HTTP is not accepted from another host.
func TestWebLoopbackSessionRejectedFromRemoteClient(t *testing.T) {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := WithAuthToken(next, "secret", AuthOptions{})
	login := httptest.NewRequest(http.MethodPost, "http://localhost:8787"+webLoginPath, strings.NewReader(url.Values{
		"username": {"rotari"}, "password": {"secret"},
	}.Encode()))
	login.RemoteAddr = "127.0.0.1:40000"
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	login.Header.Set("Origin", "http://localhost:8787")
	loggedIn := httptest.NewRecorder()
	handler.ServeHTTP(loggedIn, login)
	cookies := loggedIn.Result().Cookies()
	if loggedIn.Code != http.StatusSeeOther || len(cookies) != 1 {
		t.Fatalf("loopback login = %d, cookies = %v", loggedIn.Code, cookies)
	}
	remote := httptest.NewRequest(http.MethodGet, "http://localhost:8787/api/state", nil)
	remote.RemoteAddr = "192.0.2.10:40000"
	remote.AddCookie(cookies[0])
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, remote)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("remote session request = %d, want 401", recorder.Code)
	}
}

func TestWebLoginRejectsUnsafeReturnPaths(t *testing.T) {
	for _, test := range []struct {
		value string
		want  string
	}{
		{"/project/demo?tab=run", "/project/demo?tab=run"},
		{"https://attacker.example/", "/"},
		{"//attacker.example/", "/"},
		{"/\\attacker.example/", "/"},
	} {
		if got := safeWebReturnPath(test.value); got != test.want {
			t.Errorf("safeWebReturnPath(%q) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestWebHTMLIncludesEmbeddedThemeFavicons(t *testing.T) {
	site := testSite()
	html := site.webHTML()
	for _, want := range []string{
		`media="(prefers-color-scheme: dark)"`,
		`media="(prefers-color-scheme: light)"`,
		`data:image/svg+xml;base64,`,
		`<span class="brand-mark" aria-hidden="true"><img class="brand-icon" alt="" src="data:image/svg+xml;base64,`,
		`<span class="page-loading-mark" aria-hidden="true"><img class="brand-icon" alt="" src="data:image/svg+xml;base64,`,
	} {
		if !webContains(html, want) {
			t.Fatalf("web HTML does not contain %q", want)
		}
	}
	if strings.Contains(html, "__ROTARI_AUTH_LOGOUT__") {
		t.Fatal("Web HTML contains an unresolved auth control placeholder")
	}
	site.AuthEnabled = true
	if !strings.Contains(site.webHTML(), `action="/_auth/logout"`) {
		t.Fatal("authenticated Web HTML lacks the sign-out control")
	}
}

func TestWebReadOnlyControlEndpointsRejectMutations(t *testing.T) {
	baseDir := t.TempDir()
	for _, endpoint := range []struct {
		name string
		body string
		path string
	}{
		{name: "cancel-job", path: "/api/cancel-job", body: `{"project_name":"demo","run_id":"run-1","job_id":"job-1"}`},
		{name: "resubmit", path: "/api/resubmit", body: `{"project_name":"demo","run_id":"run-1","job_ids":["job-1"]}`},
		{name: "resubmit-preview", path: "/api/resubmit-preview", body: `{"project_name":"demo","run_id":"run-1","job_ids":["job-1"]}`},
		{name: "remove", path: "/api/remove", body: `{"project_name":"demo","job_id":"job-1"}`},
		{name: "clear-run", path: "/api/clear-run", body: `{"project_name":"demo","run_id":"run-1"}`},
		{name: "delete-project", path: "/api/delete-project", body: `{"project_name":"demo"}`},
		{name: "create-basedir", path: "/api/create-basedir", body: `{"path":"/tmp/new-state"}`},
	} {
		t.Run(endpoint.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, endpoint.path, strings.NewReader(endpoint.body))
			recorder := httptest.NewRecorder()
			Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("endpoint %s status = %d, want %d; body=%s", endpoint.path, recorder.Code, http.StatusForbidden, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), "read-only") {
				t.Fatalf("endpoint %s body = %q, want read-only message", endpoint.path, recorder.Body.String())
			}
		})
	}
}

func TestLoadWebConfigFilesRejectsUnsafeInputs(t *testing.T) {
	baseDir := t.TempDir()
	if _, err := testSite().loadWebConfigFiles(baseDir, "", "run-1"); err == nil || !strings.Contains(err.Error(), "project_name is required with run_id") {
		t.Fatalf("testSite().loadWebConfigFiles(baseDir, \"\", \"run-1\") error = %v, want project_name requirement", err)
	}
	if _, err := testSite().loadWebConfigFiles(baseDir, "../outside", ""); err == nil || !strings.Contains(err.Error(), "invalid project_name") {
		t.Fatalf("testSite().loadWebConfigFiles(baseDir, \"../outside\", \"\") error = %v, want invalid project_name", err)
	}
	if _, err := testSite().loadWebConfigFiles(baseDir, "demo", "../outside"); err == nil || !strings.Contains(err.Error(), "invalid run_id") {
		t.Fatalf("testSite().loadWebConfigFiles(baseDir, \"demo\", \"../outside\") error = %v, want invalid run_id", err)
	}
}

func TestWebHTMLIncludesProjectRuntime(t *testing.T) {
	html := testSite().webHTML()
	for _, want := range []string{"let projectRuntimeDetailsOpen=false", "runtimeDetails.open", "projectRuntimeDetailsOpen?' open'", "function projectRuntimeHTML(queue)", "projectRuntimeHTML(q)", "Project runtime", "Internal state", "State lock: advisory and intentionally not probed"} {
		if !webContains(html, want) {
			t.Fatalf("web HTML does not contain %q", want)
		}
	}
}

func TestWebHTMLIncludesConfigPaths(t *testing.T) {
	html := testSite().webHTML()
	for _, want := range []string{"function setCrumbs(trail, copyPath)", "function setModalConfigPaths(paths)", "function addConfigButton()", "function showGenerateConfig()", "generate-config-button", "config-editor", "/api/save-config", "/api/config-targets", "config-target-options", "state.config_path", "project.config_path", "run.context?.config_snapshot_paths"} {
		if !webContains(html, want) {
			t.Fatalf("web HTML does not contain %q", want)
		}
	}
	if !strings.Contains(webStylesCSS, ".config-editor[hidden],\n.config-generator[hidden]") {
		t.Fatal("web stylesheet does not hide inactive config controls")
	}
}

func TestWebCancelRunRejectsStaleRunID(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.LockFile, model.LockInfo{RunID: "run-current", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/cancel-run", strings.NewReader(`{"project_name":"default","run_id":"run-old"}`))
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK {
		t.Fatalf("status = %d, want stale run rejection", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `run "run-old" is not running; the active run of project "default" is "run-current"`) {
		t.Fatalf("body = %q, want stale run error", recorder.Body.String())
	}
}

// TestWebJobControlRejectsStaleRunID checks that job actions from a page
// showing a finished run do not reach the same job in the active run.
func TestWebJobControlRejectsStaleRunID(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.LockFile, model.LockInfo{RunID: "run-current", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/cancel-job", "/api/suspend-job", "/api/resume-job"} {
		t.Run(path, func(t *testing.T) {
			for _, body := range []string{
				`{"project_name":"default","run_id":"run-old","job_id":"job-1"}`,
				`{"project_name":"default","run_id":"run-old","job_ids":["job-1","job-2"]}`,
			} {
				request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
				recorder := httptest.NewRecorder()
				Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
				if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), `run "run-old" is not running; the active run of project "default" is "run-current"`) {
					t.Fatalf("body %s: status = %d, body = %q; want stale run rejection", body, recorder.Code, recorder.Body.String())
				}
			}

			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"project_name":"default","job_id":"job-1"}`))
			recorder := httptest.NewRecorder()
			Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
			if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "run_id") {
				t.Fatalf("status = %d, body = %q; want run_id to be required", recorder.Code, recorder.Body.String())
			}
		})
	}
}

// The resubmit endpoint checks the request before asking the run: it needs
// the active run's ID, job IDs, and executor options without control
// characters or excessive length.
func TestWebResubmitValidatesRequest(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.LockFile, model.LockInfo{RunID: "run-current", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		body, want string
	}{
		{`{"project_name":"default","run_id":"run-old","job_ids":["job-1"]}`, "is not running; the active run"},
		{`{"project_name":"default","job_ids":["job-1"]}`, "run_id"},
		{`{"project_name":"default","run_id":"run-current"}`, "job"},
		{`{"project_name":"default","run_id":"run-current","job_ids":["job-1"],"executor_options":["--exclude=a\nb"]}`, "control character"},
		{`{"project_name":"default","run_id":"run-current","job_ids":["job-1"],"executor_options":["` + strings.Repeat("x", 1025) + `"]}`, "longer than"},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/resubmit", strings.NewReader(check.body))
		recorder := httptest.NewRecorder()
		Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
		if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), check.want) {
			t.Fatalf("body %.80s: status = %d, body = %q; want rejection naming %q", check.body, recorder.Code, recorder.Body.String(), check.want)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/api/resubmit", nil)
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
}

func TestLoadWebStateIncludesAllQueues(t *testing.T) {
	baseDir := t.TempDir()
	for _, queueName := range []string{"build", "test"} {
		paths, err := stateinternal.ResolveProjectPaths(baseDir, queueName)
		if err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(filepath.Join(paths.RunsDir, "run-1", "summary.json"), model.RunSummary{RunID: "run-1", Status: "finished"}); err != nil {
			t.Fatal(err)
		}
	}

	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Queues) != 2 || state.Queues[0].QueueName != "build" || state.Queues[1].QueueName != "test" {
		t.Fatalf("queues = %#v, want build and test", state.Queues)
	}
	t.Setenv(envRunID, "web-run")
	state, err = siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	var foundRunID bool
	for _, definition := range state.Environments {
		if definition.Name == envRunID {
			foundRunID = definition.Set && definition.Value == "" && definition.Job && definition.Array
			break
		}
	}
	if !foundRunID {
		t.Fatalf("web environments missing current run ID: %#v", state.Environments)
	}

}

func TestLoadWebStateIncludesConfigPaths(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	if err := os.MkdirAll(filepath.Join(configHome, "rotari"), 0o755); err != nil {
		t.Fatal(err)
	}
	globalPath := filepath.Join(configHome, "rotari", "config.yaml")
	if err := os.WriteFile(globalPath, []byte("run:\n  retry: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(baseDir, "config.yaml"), []byte("run:\n  retry: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(paths.ProjectDir, "config.yaml")
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectPath, []byte("run:\n  retry: 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}

	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	basePath := filepath.Join(baseDir, "config.yaml")
	if state.ConfigPath != basePath || state.Queues[0].ConfigPath != projectPath {
		t.Fatalf("config paths = base %q, project %q; want %q, %q", state.ConfigPath, state.Queues[0].ConfigPath, basePath, projectPath)
	}
}

func TestWebConfigAPIReadsResolvedFiles(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	globalDir := filepath.Join(configHome, "rotari")
	if err := os.MkdirAll(globalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	globalPath := filepath.Join(globalDir, "config.yaml")
	if err := os.WriteFile(globalPath, []byte("global: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ProjectDir, "config.yaml"), []byte("project: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "context.json"), model.RunContext{ConfigPaths: config.PathsForRun(baseDir, "demo")}); err != nil {
		t.Fatal(err)
	}
	handler := Handler(testOptions(baseDir, false))
	for _, test := range []struct {
		query string
		want  []string
	}{
		{query: "", want: []string{globalPath, "global: true"}},
		{query: "?project_name=demo", want: []string{"config.yaml", "project: true"}},
		{query: "?project_name=demo&run_id=run-1", want: []string{"project: true"}},
	} {
		request := httptest.NewRequest(http.MethodGet, "/api/config"+test.query, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("config request %s status = %d, body = %q", test.query, recorder.Code, recorder.Body.String())
		}
		for _, want := range test.want {
			if !strings.Contains(recorder.Body.String(), want) {
				t.Fatalf("config request %s body does not contain %q: %s", test.query, want, recorder.Body.String())
			}
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/api/config?project_name=../outside", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK {
		t.Fatal("config API accepted a traversal project name")
	}
}

func TestWebConfigAPIReadsRunConfigSnapshots(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	globalDir := filepath.Join(configHome, "rotari")
	if err := os.MkdirAll(globalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(globalDir, "config.yaml"), []byte("global: original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(baseDir, "config.yaml"), []byte("base: original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(paths.ProjectDir, "config.yaml")
	if err := os.WriteFile(projectPath, []byte("project: original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeRunContext(paths, "run-1", "/work/project"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(globalDir, "config.yaml"), filepath.Join(baseDir, "config.yaml"), projectPath} {
		if err := os.WriteFile(path, []byte("changed: true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	request := httptest.NewRequest(http.MethodGet, "/api/config?project_name=demo&run_id=run-1", nil)
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("config snapshot status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
	for _, want := range []string{
		"project: original",
		filepath.Join(paths.RunsDir, "run-1", "configs", "config.yaml"),
	} {
		if !strings.Contains(recorder.Body.String(), want) {
			t.Fatalf("config snapshot body does not contain %q: %s", want, recorder.Body.String())
		}
	}
	for _, unwanted := range []string{"global: original", "base: original"} {
		if strings.Contains(recorder.Body.String(), unwanted) {
			t.Fatalf("config snapshot body contains ignored lower-priority config %q: %s", unwanted, recorder.Body.String())
		}
	}
	if strings.Contains(recorder.Body.String(), "changed: true") {
		t.Fatalf("config snapshot body contains updated source config: %s", recorder.Body.String())
	}
}

func TestWebSaveConfigWritesOnlyTheResolvedCurrentConfig(t *testing.T) {
	baseDir := t.TempDir()
	basePath := filepath.Join(baseDir, "config.toml")
	if err := os.WriteFile(basePath, []byte("base = true\n"), stateinternal.FileMode()); err != nil {
		t.Fatal(err)
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, stateinternal.DirectoryMode()); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(paths.ProjectDir, "config.toml")
	if err := os.WriteFile(projectPath, []byte("project = true\n"), stateinternal.FileMode()); err != nil {
		t.Fatal(err)
	}
	handler := Handler(testOptions(baseDir, true))
	request := httptest.NewRequest(http.MethodPost, "/api/save-config", strings.NewReader(`{"project_name":"demo","scope":"project","path":`+strconv.Quote(projectPath)+`,"content":"project = false\n"}`))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("save config status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
	projectData, err := os.ReadFile(projectPath)
	if err != nil || string(projectData) != "project = false\n" {
		t.Fatalf("project config = %q, err = %v", projectData, err)
	}
	baseData, err := os.ReadFile(basePath)
	if err != nil || string(baseData) != "base = true\n" {
		t.Fatalf("base config = %q, err = %v", baseData, err)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/save-config", strings.NewReader(`{"project_name":"../outside","content":"bad = true\n"}`))
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "invalid project_name") {
		t.Fatalf("unsafe save status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
}

func TestWebSaveConfigRejectsReadOnlyMode(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/save-config", strings.NewReader(`{"content":"value = true\n"}`))
	recorder := httptest.NewRecorder()
	Handler(testOptions(t.TempDir(), false)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("read-only save status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestWebSaveConfigRejectsInvalidFormatWithoutWriting(t *testing.T) {
	for _, test := range []struct {
		name      string
		extension string
		original  string
		invalid   string
	}{
		{name: "json", extension: ".json", original: `{"run":{"retry":1}}`, invalid: `{"run":`},
		{name: "toml", extension: ".toml", original: "[run]\nretry = 1\n", invalid: "[run\n"},
		{name: "yaml", extension: ".yaml", original: "run:\n  retry: 1\n", invalid: "run: [invalid\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			baseDir := t.TempDir()
			path := filepath.Join(baseDir, "config"+test.extension)
			if err := os.WriteFile(path, []byte(test.original), stateinternal.FileMode()); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/api/save-config", strings.NewReader(`{"scope":"basedir","path":`+strconv.Quote(path)+`,"content":`+strconv.Quote(test.invalid)+`}`))
			recorder := httptest.NewRecorder()
			Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
			if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "invalid "+test.name+" config") {
				t.Fatalf("save status = %d, body = %q", recorder.Code, recorder.Body.String())
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != test.original {
				t.Fatalf("config after rejected save = %q, err = %v", data, err)
			}
		})
	}
}

func TestWebGenerateConfigCreatesAndOverwritesTOMLAtSelectedLocation(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	baseDir := t.TempDir()
	handler := Handler(testOptions(baseDir, true))

	request := httptest.NewRequest(http.MethodPost, "/api/generate-config", strings.NewReader(`{"location":"basedir"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("generate config status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
	path := filepath.Join(baseDir, "config.toml")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "[run]") {
		t.Fatalf("generated config = %q, err = %v", data, err)
	}
	if err := os.WriteFile(path, []byte("custom: true\n"), stateinternal.FileMode()); err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/generate-config", strings.NewReader(`{"location":"basedir"}`))
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	data, err = os.ReadFile(path)
	if recorder.Code != http.StatusOK || err != nil || strings.Contains(string(data), "custom: true") {
		t.Fatalf("overwrite status = %d, config = %q, err = %v", recorder.Code, data, err)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/generate-config", strings.NewReader(`{"location":"invalid"}`))
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "invalid config location") {
		t.Fatalf("invalid location status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
}

func TestWebNotificationConfigGenerateReadAndSave(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	baseDir := t.TempDir()
	handler := Handler(testOptions(baseDir, true))

	generate := httptest.NewRequest(http.MethodPost, "/api/generate-notification-config", strings.NewReader(`{"location":"basedir"}`))
	generate.Header.Set("Content-Type", "application/json")
	generated := httptest.NewRecorder()
	handler.ServeHTTP(generated, generate)
	if generated.Code != http.StatusOK {
		t.Fatalf("generate status = %d, body = %q", generated.Code, generated.Body.String())
	}
	path := filepath.Join(baseDir, notification.FileName)
	settings := notification.Defaults()
	settings.Webhook.URL = "https://example.invalid/secret"
	settings.Webhook.WebURL = "https://rotari.example.invalid/prefix"
	data, err := notification.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, stateinternal.FileMode()); err != nil {
		t.Fatal(err)
	}

	loaded := httptest.NewRecorder()
	handler.ServeHTTP(loaded, httptest.NewRequest(http.MethodGet, "/api/notification-config", nil))
	if loaded.Code != http.StatusOK || strings.Contains(loaded.Body.String(), "secret") || !strings.Contains(loaded.Body.String(), `"url_set":true`) {
		t.Fatalf("load status = %d, body = %q", loaded.Code, loaded.Body.String())
	}

	settings.Browser.JobSuccess = true
	settings.Webhook.URL = ""
	body, err := json.Marshal(webSaveNotificationConfigRequest{Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	save := httptest.NewRequest(http.MethodPost, "/api/save-notification-config", bytes.NewReader(body))
	save.Header.Set("Content-Type", "application/json")
	saved := httptest.NewRecorder()
	handler.ServeHTTP(saved, save)
	if saved.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %q", saved.Code, saved.Body.String())
	}
	updated, err := notification.Load(baseDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Settings.Webhook.URL != "https://example.invalid/secret" || updated.Settings.Webhook.WebURL != "https://rotari.example.invalid/prefix" || !updated.Settings.Browser.JobSuccess {
		t.Fatalf("updated settings = %#v", updated.Settings)
	}

	settings.Webhook.URL = ""
	clearBody, err := json.Marshal(webSaveNotificationConfigRequest{
		Settings:         settings,
		ChangeWebhookURL: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	clearRequest := httptest.NewRequest(http.MethodPost, "/api/save-notification-config", bytes.NewReader(clearBody))
	clearRequest.Header.Set("Content-Type", "application/json")
	clearResponse := httptest.NewRecorder()
	handler.ServeHTTP(clearResponse, clearRequest)
	if clearResponse.Code != http.StatusOK {
		t.Fatalf("clear webhook URL status = %d, body = %q", clearResponse.Code, clearResponse.Body.String())
	}
	cleared, err := notification.Load(baseDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Settings.Webhook.URL != "" {
		t.Fatalf("cleared webhook URL = %q, want empty", cleared.Settings.Webhook.URL)
	}
}

func TestWebNotificationConfigWriteRequiresControl(t *testing.T) {
	handler := Handler(testOptions(t.TempDir(), false))
	request := httptest.NewRequest(http.MethodPost, "/api/generate-notification-config", strings.NewReader(`{"location":"basedir"}`))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
}

func TestWebGenerateConfigRejectsReadOnlyAndUnsafeProject(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/generate-config", strings.NewReader(`{"location":"basedir"}`))
	recorder := httptest.NewRecorder()
	Handler(testOptions(t.TempDir(), false)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("read-only generate status = %d, want %d", recorder.Code, http.StatusForbidden)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/generate-config", strings.NewReader(`{"project_name":"../outside","location":"project"}`))
	recorder = httptest.NewRecorder()
	Handler(testOptions(t.TempDir(), true)).ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "invalid project_name") {
		t.Fatalf("unsafe project status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
}

func TestWebConfigTargetsListResolvedTOMLLocations(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	targets, err := webConfigTargets(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	want := []webConfigTarget{
		{Location: "global", Path: filepath.Join(configHome, "rotari", "config.toml")},
		{Location: "basedir", Path: filepath.Join(baseDir, "config.toml")},
		{Location: "project", Path: filepath.Join(paths.ProjectDir, "config.toml")},
	}
	if len(targets) != len(want) {
		t.Fatalf("targets = %#v, want %#v", targets, want)
	}
	for index := range want {
		if targets[index] != want[index] {
			t.Fatalf("target %d = %#v, want %#v", index, targets[index], want[index])
		}
	}
}

func TestLoadWebStateIncludesRuntimeRecords(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	lock := model.LockInfo{RunID: "run-active", PID: 1234, Host: "worker-a", StartedAt: "2026-09-16T00:00:00Z"}
	if err := stateinternal.WriteJSON(paths.LockFile, lock); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(serverinternal.PIDPath(paths.ProjectDir), []byte("5678\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	project := state.Queues[0]
	if project.RunningRunID != lock.RunID || project.RunnerPID != lock.PID || project.RunnerHost != lock.Host {
		t.Fatalf("project runtime = %#v, want lock %#v", project, lock)
	}
	if project.RunnerStartedAt != model.FormatDisplayTimestamp(lock.StartedAt) {
		t.Fatalf("runner started at = %q, want formatted lock timestamp", project.RunnerStartedAt)
	}
	if !project.Server.PIDFileExists || project.Server.PID != 5678 {
		t.Fatalf("server runtime = %#v, want the project's PID record", project.Server)
	}
}

func TestGenerateStaticWebWritesProjectPages(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(paths.RunsDir, "run-1", "summary.json"), model.RunSummary{RunID: "run-1", Status: "finished"}); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(t.TempDir(), "web")
	if err := siteFor(baseDir).generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"function rewriteStaticLinks()",
		"path === root || path.startsWith(root + \"/\")",
		"new MutationObserver(rewriteStaticLinks)",
	} {
		if !strings.Contains(string(index), want) {
			t.Fatalf("static web page does not contain %q", want)
		}
	}
	if !strings.Contains(string(index), "rewriteStaticLinks();") {
		t.Fatal("static web page does not rewrite links before rendering")
	}
	if !strings.Contains(string(index), "data:image/svg+xml;base64,") {
		t.Fatal("static web page does not contain embedded favicon data")
	}
	for _, page := range []string{
		filepath.Join(outputDir, "index.html"),
		filepath.Join(outputDir, "project", "default", "index.html"),
		filepath.Join(outputDir, "project", "default", "run", "run-1", "index.html"),
	} {
		pageData, readErr := os.ReadFile(page)
		if readErr != nil {
			t.Fatalf("static web page is missing: %v", readErr)
		}
		if !strings.Contains(string(pageData), `href="web_tokens.css"`) || strings.Contains(string(pageData), `href="/web_tokens.css"`) {
			t.Fatalf("static web page %s does not use the relative design token stylesheet path", page)
		}
		if _, statErr := os.Stat(filepath.Join(filepath.Dir(page), "web_tokens.css")); statErr != nil {
			t.Fatalf("static design token stylesheet beside %s is missing: %v", page, statErr)
		}
		if !strings.Contains(string(pageData), `href="web_styles.css"`) || strings.Contains(string(pageData), `href="/web_styles.css"`) {
			t.Fatalf("static web page %s does not use a relative stylesheet path", page)
		}
		if !strings.Contains(string(pageData), `href="web_shell.css"`) || strings.Contains(string(pageData), `href="/web_shell.css"`) {
			t.Fatalf("static web page %s does not use the relative shared sidebar stylesheet path", page)
		}
		if _, statErr := os.Stat(filepath.Join(filepath.Dir(page), "web_styles.css")); statErr != nil {
			t.Fatalf("static web stylesheet beside %s is missing: %v", page, statErr)
		}
		if _, statErr := os.Stat(filepath.Join(filepath.Dir(page), "web_shell.css")); statErr != nil {
			t.Fatalf("static sidebar stylesheet beside %s is missing: %v", page, statErr)
		}
	}
	if stylesheet, readErr := os.ReadFile(filepath.Join(outputDir, "web_tokens.css")); readErr != nil || !strings.Contains(string(stylesheet), "--bg:") {
		t.Fatalf("static design token stylesheet is missing or invalid: %v", readErr)
	}
	if stylesheet, readErr := os.ReadFile(filepath.Join(outputDir, "web_styles.css")); readErr != nil || !strings.Contains(string(stylesheet), "var(--bg)") {
		t.Fatalf("static web stylesheet is missing or invalid: %v", readErr)
	}
	if stylesheet, readErr := os.ReadFile(filepath.Join(outputDir, "web_shell.css")); readErr != nil || !strings.Contains(string(stylesheet), ".sidebar-brand {") {
		t.Fatalf("static shared sidebar stylesheet is missing or invalid: %v", readErr)
	}
	for _, obsolete := range []string{"queue_name", "/queue/", "state.queues", "All queues", "No queues found."} {
		if strings.Contains(string(index), obsolete) {
			t.Fatalf("static web page contains obsolete project identifier %q", obsolete)
		}
	}
	for _, want := range []string{"project_name", "/project/", "state.projects", "All projects", "No projects found.", "__ROTARI_STATIC_REPORTS__", "__ROTARI_STATIC_CONFIG_TARGETS__", "__ROTARI_STATIC_CONFIGS__", "/api/report", "/api/config-targets", "/api/config", "staticReportKey", "staticConfigKey", "the web UI is read-only"} {
		if !strings.Contains(string(index), want) {
			t.Fatalf("static web page does not contain %q", want)
		}
	}
	for _, want := range []string{"request.searchParams.getAll(\"job_ids\")", "selectedReports", "join(\"\\n\\n\")"} {
		if !strings.Contains(string(index), want) {
			t.Fatalf("static web page does not handle selected report jobs with %q", want)
		}
	}
}

func TestWebJobsPageShowsRecentJobs(t *testing.T) {
	baseDir := t.TempDir()
	runID := "20260922-090000-00000001"
	now := time.Now().UTC()
	writeTestJobsRun(t, baseDir, "demo", runID, "job-1", now.Add(-time.Minute), now, 0)

	request := httptest.NewRequest(http.MethodGet, "/jobs/", nil)
	response := httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("GET /jobs/ status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	// The template is formatted by prettier, so tags may span lines.
	if !regexp.MustCompile(`<a\s+class="sidebar-brand"\s+href="/"`).MatchString(response.Body.String()) {
		t.Fatalf("GET /jobs/ sidebar brand does not link home: %s", response.Body.String())
	}
	if !regexp.MustCompile(`<h1 id="page-title">Recent jobs</h1>`).MatchString(response.Body.String()) {
		t.Fatalf("GET /jobs/ is not titled Recent jobs: %s", response.Body.String())
	}
	for _, want := range []string{
		"Recent jobs",
		"Registered basedirs",
		"State directories known to rotari",
		`aria-label="Toggle projects"`,
		`data-action="toggleJobsSidebar"`,
		`class="basedir-notification-toggle"`,
		`data-change-action="toggleNotificationBell"`,
		`class="sidebar-project-link basedir-path"`,
		`href="/project/demo"`,
		`class="brand-icon"`,
		`class="jobs-range" data-activity-url="/api/activity"`,
		`class="sidebar-link sidebar-jobs-link active"`,
		`<div class="jobs-rows" aria-busy="true" data-jobs-rows-url="rows?">`,
		`<span class="page-loading-text">Loading jobs…</span>`,
		`id="notify-toggle"`,
		`data-action="toggleJobsNotifications"`,
		`data-action="reloadPage">Refresh</button>`,
		`const jobsPageIsLive = true`,
		"if (jobsPageIsLive)\n        window.initializeNotificationInbox({",
	} {
		if !strings.Contains(response.Body.String(), want) {
			t.Fatalf("GET /jobs/ response does not contain %q: %s", want, response.Body.String())
		}
	}
	// The page comes before its rows, which it asks for beside it.
	if strings.Contains(response.Body.String(), "job-1") {
		t.Fatal("GET /jobs/ waited for its rows")
	}
	rows := serveWebGet(t, Handler(testOptions(baseDir, false)), "/jobs/rows?")
	for _, want := range []string{"job-1", `href="/project/demo"`, `href="/project/demo/run/` + runID + `"`, `title="Copy command"`, `title="Copy attempt ID"`, `data-copy-value="true"`} {
		if rows.Code != http.StatusOK || !strings.Contains(rows.Body.String(), want) {
			t.Fatalf("GET /jobs/rows = %d without %q: %s", rows.Code, want, rows.Body.String())
		}
	}
	if strings.Contains(rows.Body.String(), "<html") || strings.Contains(rows.Body.String(), `class="sidebar`) {
		t.Fatalf("GET /jobs/rows is more than the rows: %s", rows.Body.String())
	}
	body := response.Body.String()
	// The notification toggle is in the top bar, as on the application page.
	topbar := regexp.MustCompile(`(?s)<header class="topbar">.*?</header>`).FindString(body)
	if !strings.Contains(topbar, `<button id="notify-toggle"`) || !strings.Contains(topbar, `id="settings-button"`) {
		t.Fatal("Recent jobs top bar lacks the notification toggle or the Settings menu")
	}
	if strings.Contains(body, `sidebar-config-controls`) {
		t.Fatal("Recent jobs sidebar still holds the notification controls")
	}
	// Recent jobs is one page across basedirs: a View, before the basedirs,
	// none of which links a Recent jobs of its own.
	recentJobsIndex := strings.Index(body, `sidebar-jobs-link`)
	basedirsIndex := strings.Index(body, `class="sidebar-project basedir-entry`)
	if recentJobsIndex < 0 || basedirsIndex <= recentJobsIndex || strings.Contains(body[basedirsIndex:], `jobs/">Recent jobs`) {
		t.Fatalf("Recent jobs sidebar order is invalid: Recent jobs=%d basedirs=%d", recentJobsIndex, basedirsIndex)
	}
	// A basedir's projects follow its own link, with no All projects row.
	if strings.Contains(body, `>All projects</a>`) || !strings.Contains(body, `basedir-contents project-list`) {
		t.Fatal("the Recent jobs sidebar still lists All projects in a basedir")
	}
}

func TestWebSwitchesBetweenRegisteredBasedirs(t *testing.T) {
	rootBaseDir := t.TempDir()
	otherBaseDir := t.TempDir()
	for baseDir, projectName := range map[string]string{rootBaseDir: "root-project", otherBaseDir: "other-project"} {
		paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
		if err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
			t.Fatal(err)
		}
	}
	options := testOptions(rootBaseDir, false)
	options.BaseDirs = []string{otherBaseDir}
	handler := Handler(options)
	otherID := basedirID(otherBaseDir)
	assertWebStateBasedir(t, handler, "/api/state", rootBaseDir)
	assertWebStateBasedir(t, handler, "/_basedir/"+otherID+"/api/state", otherBaseDir)
	response := serveWebGet(t, handler, "/api/projects?basedir_id="+otherID)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "other-project") {
		t.Fatalf("GET /api/projects for registered basedir = (%d, %q)", response.Code, response.Body.String())
	}
	response = serveWebGet(t, handler, "/_basedir/not-registered/api/state")
	if response.Code != http.StatusNotFound {
		t.Fatalf("GET unregistered basedir status = %d, want 404", response.Code)
	}
	// A basedir's own Recent jobs address opens the one page with it chosen.
	response = serveWebGet(t, handler, "/_basedir/"+otherID+"/jobs/?window=6h")
	if location := response.Header().Get("Location"); response.Code != http.StatusFound || location != "/jobs/?basedir="+otherID+"&window=6h" {
		t.Fatalf("GET basedir Recent jobs page = (%d, %q), want a redirect to /jobs/ with it chosen", response.Code, location)
	}
	response = serveWebGet(t, handler, "/jobs/?basedir="+otherID)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `href="/_basedir/`+otherID+`/project/other-project"`) {
		t.Fatalf("GET Recent jobs of a basedir = (%d, %q), want links scoped to selected basedir", response.Code, response.Body.String())
	}
	response = serveWebGet(t, handler, "/_basedir/"+otherID+"/jobs")
	if response.Code != http.StatusMovedPermanently || response.Header().Get("Location") != "/_basedir/"+otherID+"/jobs/" {
		t.Fatalf("GET basedir /jobs redirect = (%d, %q), want selected basedir path", response.Code, response.Header().Get("Location"))
	}
	response = serveWebGet(t, handler, "/")
	for _, marker := range []string{`id="sidebar-basedirs"`, otherID, rootBaseDir, `"current":true`} {
		if !strings.Contains(response.Body.String(), marker) {
			t.Fatalf("Web app HTML is missing basedir navigation data %q", marker)
		}
	}
}

func serveWebGet(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

func assertWebStateBasedir(t *testing.T, handler http.Handler, path, basedir string) {
	t.Helper()
	response := serveWebGet(t, handler, path)
	if response.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, body %q", path, response.Code, response.Body.String())
	}
	var state webprojection.State
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.BaseDir != basedir || len(state.Queues) != 1 {
		t.Fatalf("GET %s state = %#v, want basedir %q and one project", path, state, basedir)
	}
}

func TestWebStateLoadsProjectAndRunDetailsOnDemand(t *testing.T) {
	baseDir := t.TempDir()
	started := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	writeTestJobsRun(t, baseDir, "demo", "run-1", "job-1", started, started.Add(time.Minute), 0)
	writeTestJobsRun(t, baseDir, "demo", "run-2", "job-2", started.Add(time.Hour), started.Add(time.Hour+time.Minute), 0)
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	handler := Handler(testOptions(baseDir, false))

	indexResponse := serveWebGet(t, handler, "/api/state")
	var index webprojection.State
	if indexResponse.Code != http.StatusOK || json.Unmarshal(indexResponse.Body.Bytes(), &index) != nil {
		t.Fatalf("GET /api/state = (%d, %q)", indexResponse.Code, indexResponse.Body.String())
	}
	if len(index.Queues) != 1 || index.Queues[0].RunCount != 2 || len(index.Queues[0].Runs) != 2 || index.Queues[0].Runs[0].RunID != "run-2" || index.Queues[0].Runs[0].Jobs != nil || index.Queues[0].Runs[1].Jobs != nil {
		t.Fatalf("lightweight index = %#v, want recent summaries without job details", index.Queues)
	}

	projectResponse := serveWebGet(t, handler, "/api/project?project_name=demo")
	var project webprojection.QueueState
	if projectResponse.Code != http.StatusOK || json.Unmarshal(projectResponse.Body.Bytes(), &project) != nil {
		t.Fatalf("GET /api/project = (%d, %q)", projectResponse.Code, projectResponse.Body.String())
	}
	if project.RunCount != 2 || len(project.Runs) != 2 || project.Runs[0].Jobs != nil {
		t.Fatalf("project overview = %#v, want two summaries without jobs", project)
	}

	runResponse := serveWebGet(t, handler, "/api/run?project_name=demo&run_id=run-1")
	var run webprojection.Run
	if runResponse.Code != http.StatusOK || json.Unmarshal(runResponse.Body.Bytes(), &run) != nil {
		t.Fatalf("GET /api/run = (%d, %q)", runResponse.Code, runResponse.Body.String())
	}
	if run.RunID != "run-1" || len(run.Jobs) != 1 || run.Jobs[0].ID != "job-1" {
		t.Fatalf("run detail = %#v, want only run-1 with job-1", run)
	}

	activePaths, err := stateinternal.ResolveProjectPaths(baseDir, "live")
	if err != nil {
		t.Fatal(err)
	}
	activeQueue := model.Queue{Commands: []model.QueuedCommand{{ID: "active-job", Command: []string{"true"}}}}
	if err := stateinternal.WriteJSON(activePaths.QueueFile, activeQueue); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(activePaths.RunsDir, "run-live", "commands.json"), activeQueue); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(activePaths.LockFile, model.LockInfo{RunID: "run-live", PID: 1234}); err != nil {
		t.Fatal(err)
	}
	liveIndexResponse := serveWebGet(t, handler, "/api/state")
	var liveIndex webprojection.State
	if liveIndexResponse.Code != http.StatusOK || json.Unmarshal(liveIndexResponse.Body.Bytes(), &liveIndex) != nil {
		t.Fatalf("GET /api/state with active run = (%d, %q)", liveIndexResponse.Code, liveIndexResponse.Body.String())
	}
	var foundInIndex bool
	for _, project := range liveIndex.Queues {
		for _, run := range project.Runs {
			if run.RunID == "run-live" {
				foundInIndex = run.Running && len(run.Jobs) == 1 && run.Jobs[0].ID == "active-job"
			}
		}
	}
	if !foundInIndex {
		t.Fatalf("active run details missing from main index: %#v", liveIndex.Queues)
	}
	// A path that names no API route is an error, not the Web page.
	for _, path := range []string{"/api/active-runs", "/api/notification-settings", "/api/no-such-route"} {
		if response := serveWebGet(t, handler, path); response.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, response.Code)
		}
	}

	for _, path := range []string{
		"/api/project?project_name=../outside",
		"/api/run?project_name=demo&run_id=../outside",
	} {
		if response := serveWebGet(t, handler, path); response.Code == http.StatusOK {
			t.Errorf("GET %s unexpectedly succeeded", path)
		}
	}
}

// The live page lists jobs that finished inside the dragged range and
// leaves out those before and after it.
func TestWebJobsPageFiltersByRange(t *testing.T) {
	baseDir := t.TempDir()
	now := time.Now().UTC().Truncate(time.Hour)
	writeTestJobsRun(t, baseDir, "demo", "20260901-090000-00000001", "before-job", now.Add(-50*time.Hour), now.Add(-49*time.Hour), 0)
	writeTestJobsRun(t, baseDir, "demo", "20260901-090000-00000002", "inside-job", now.Add(-40*time.Hour), now.Add(-39*time.Hour), 1)
	writeTestJobsRun(t, baseDir, "demo", "20260901-090000-00000003", "after-job", now.Add(-30*time.Hour), now.Add(-29*time.Hour), 0)
	from, to := now.Add(-48*time.Hour).Format(time.RFC3339), now.Add(-32*time.Hour).Format(time.RFC3339)
	path := "/jobs/?from=" + from + "&to=" + to

	response := serveWebGet(t, Handler(testOptions(baseDir, false)), path)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want %d: %s", path, response.Code, http.StatusOK, body)
	}
	rowsPath := strings.Replace(path, "/jobs/?", "/jobs/rows?", 1)
	if rows := serveWebGet(t, Handler(testOptions(baseDir, false)), rowsPath).Body.String(); !strings.Contains(rows, "inside-job") || strings.Contains(rows, "before-job") || strings.Contains(rows, "after-job") {
		t.Fatalf("GET %s does not list exactly the range's job: %s", rowsPath, rows)
	}
	if !strings.Contains(body, `data-from="`+from+`" data-to="`+to+`"`) {
		t.Fatalf("GET %s does not hand the range to the bar: %s", path, body)
	}
}

// With nothing chosen and only an old run, the page opens on the 24 hours
// up to that run's end and lists its job.
func TestWebJobsPageDefaultsToLatestRun(t *testing.T) {
	baseDir := t.TempDir()
	started := time.Now().UTC().Add(-5 * 24 * time.Hour).Truncate(time.Second)
	writeTestJobsRun(t, baseDir, "demo", started.Format("20060102-150405")+"-00000001", "old-job", started, started.Add(time.Hour), 0)

	response := serveWebGet(t, Handler(testOptions(baseDir, false)), "/jobs/")
	body := response.Body.String()
	to := started.Add(time.Hour).Truncate(time.Minute).Add(time.Minute)
	rows := serveWebGet(t, Handler(testOptions(baseDir, false)), "/jobs/rows?").Body.String()
	if response.Code != http.StatusOK || !strings.Contains(rows, "old-job") || !strings.Contains(body, "around the latest run") || !strings.Contains(body, `data-to="`+to.Format(time.RFC3339)+`"`) {
		t.Fatalf("GET /jobs/ = %d, want the old run's job in the 24 hours up to %v: %s\n%s", response.Code, to, body, rows)
	}
	if response := serveWebGet(t, Handler(testOptions(baseDir, false)), "/jobs/rows?window=24h"); strings.Contains(response.Body.String(), "old-job") {
		t.Fatal("GET /jobs/?window=24h lists a job that finished 5 days ago")
	}
}

func TestWebJobsPageRejectsInvalidSelection(t *testing.T) {
	handler := Handler(testOptions(t.TempDir(), false))
	for _, path := range []string{"/jobs/?since=7d", "/jobs/?window=2h", "/jobs/?from=2026-10-28T00:00:00Z", "/jobs/?from=2999-01-01T00:00:00Z&to=2999-01-02T00:00:00Z", "/jobs/?view=14d"} {
		if response := serveWebGet(t, handler, path); response.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want %d: %s", path, response.Code, http.StatusBadRequest, response.Body.String())
		}
	}
}

func TestJobsHTMLStylesStates(t *testing.T) {
	html := jobsHTML("/", nil, []joblist.Row{{State: "success"}, {State: "failed"}, {State: "running"}, {State: "running (recorded)"}}, jobsSelection{}, true, true)
	for _, want := range []string{
		`<td class="jobs-state"><span class="status-pill tone-ok">success</span></td>`,
		`<td class="jobs-state"><span class="status-pill tone-bad">failed</span></td>`,
		`<td class="jobs-state"><span class="status-pill tone-run">running</span></td>`,
		`<td class="jobs-state"><span class="status-pill tone-run">running (recorded)</span></td>`,
		`.status-pill.tone-ok`,
		`.status-pill.tone-bad`,
		`.status-pill.tone-run`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("jobs HTML does not contain %q", want)
		}
	}
}

func TestJobsHTMLSupportsSortingAndTimezoneTimestamps(t *testing.T) {
	started := time.Date(2026, 9, 29, 1, 2, 3, 0, time.UTC)
	finished := started.Add(time.Minute)
	html := jobsHTML("/", nil, []joblist.Row{{State: "success", Project: "p", RunID: "r", JobName: "j", Command: "echo hi", FullCommand: "echo hi", AttemptID: "att_1", StartedAt: started, FinishedAt: finished}}, jobsSelection{}, false, false)
	for _, want := range []string{
		`class="jobs-table"`,
		`data-sort="started"`,
		`data-sort="finished"`,
		`data-sort-value="2026-09-29T01:02:03Z"`,
		`data-sort-value="` + finished.Format(time.RFC3339) + `"`,
		"function sortJobsTable(table, key, direction)",
		`header.textContent = header.dataset.label + " ↕"`,
		`header.dataset.label + " ↕"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("jobs HTML does not contain %q", want)
		}
	}
}

func TestGenerateStaticWebIncludesJobsPage(t *testing.T) {
	baseDir := t.TempDir()
	runID := "20260922-090000-00000001"
	now := time.Now().UTC()
	writeTestJobsRun(t, baseDir, "demo", runID, "job-1", now.Add(-time.Minute), now, 0)
	for _, notifications := range []bool{true, false} {
		t.Run(strconv.FormatBool(notifications), func(t *testing.T) {
			outputDir := filepath.Join(t.TempDir(), "web")
			site := siteFor(baseDir)
			site.Notifications = notifications
			if err := site.generateStaticWeb(outputDir); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(outputDir, "jobs", "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			body := string(data)
			for _, want := range []string{"Recent jobs", `aria-label="Toggle projects"`, `href="../project/demo"`, `class="brand-icon"`, "job-1", `href="../project/demo/run/` + runID + `"`, `id="notify-toggle"`, `data-action="toggleJobsNotifications"`, `const jobsPageIsLive = false`, "if (jobsPageIsLive)\n        window.initializeNotificationInbox({", "const jobsNotificationsDefaultOn = " + strconv.FormatBool(notifications)} {
				if !strings.Contains(body, want) {
					t.Fatalf("static jobs page does not contain %q: %s", want, body)
				}
			}
		})
	}
}

func TestWebSeparatesLogsFromActions(t *testing.T) {
	html := testSite().webHTML()
	for _, want := range []string{"function actionsCell(buttons)", "view-log", "show-path", "delete-run", "Job log", "Job log — merged", `logMode === "separate"`, "changeLogStream", `id="log-stream"`, "View log", `data-action="showDiagnosis"`, "data-diagnoses", "function showDiagnosis(trigger)", "const diagnosisControl=!failed", "disabled title=\"Available after a finalized failed result with saved analysis\"", "function showPath(path)", "textContent='Job path'", `<td class="actions"><div class="action-buttons">`} {
		if !webContains(html, want) {
			t.Fatalf("web page does not contain %q", want)
		}
	}
	// The actions cell lays its buttons out in two columns from the stylesheet.
	for _, want := range []string{".runs td.actions {", "width: max-content;", ".action-buttons {\n  display: grid;\n  grid-template-columns: repeat(2, max-content);"} {
		if !strings.Contains(webStylesCSS, want) {
			t.Fatalf("web stylesheet does not contain %q", want)
		}
	}
}

func TestWebRunGraphicsShowLoadSummary(t *testing.T) {
	html := testSite().webHTML()
	for _, want := range []string{
		"function runLoadSummary(run)",
		"context.load_samples",
		"context.started_load",
		"load \" +",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("run graphics are missing load summary support %q", want)
		}
	}
}

func TestWebProvidesAttemptSelector(t *testing.T) {
	html := testSite().webHTML()
	for _, want := range []string{"selectedAttemptByJob", "openPopupMenus", "function selectJobAttempt", "function setAttemptMenuOpen", "function closePopupMenus", "document.addEventListener(\"pointerdown\"", "attempt-menu", "attempt-options", "Select attempt", "attempt_id="} {
		if !webContains(html, want) {
			t.Fatalf("web page does not contain %q", want)
		}
	}
}

func TestWebProvidesCopyAndAIReports(t *testing.T) {
	html := testSite().webHTML()
	for _, want := range []string{
		`id="copy-modal"`,
		`id="copy-tail"`,
		`class="output-box"`,
		`class="modal-copy-status"`,
		`Copy last 100 lines</button`,
		`class="command-guide-copy modal-copy"`,
		`title="Copy last 100 lines"`,
		`<path d="M9 9H5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-4"></path><rect x="9" y="4" width="11" height="11" rx="1"></rect>`,
		`id="report-note"`,
		`Copy gives the Markdown, which an AI assistant can read too. Nothing is sent to external services automatically.`,
		`fetch('/api/report?'+params)`,
		`function showRunReport(button)`,
		`data-action="showJobReport">Report</button>`,
		`function showJobReport(button)`,
		`data-action="showRunReport">Report</button>`,
		`Prepare run report`,
		`Prepare job report`,
		`redactToggle.hidden=view!=='ai'`,
	} {
		if !webContains(html, want) {
			t.Fatalf("web page does not contain %q", want)
		}
	}
	for _, removed := range []string{`Open ChatGPT`, `Open Gemini`, `Open Claude`, `openAI(`, `chatgpt.com`, `gemini.google.com`, `claude.ai`} {
		if strings.Contains(html, removed) {
			t.Fatalf("removed AI button content is still present: %q", removed)
		}
	}
}

func TestWebReportModalOutputScrollsWithinPanel(t *testing.T) {
	for _, want := range []string{
		".output-panel {\n  display: flex;\n  flex-direction: column;",
		".output-box {\n  position: relative;\n  flex: 1;\n  min-height: 0;",
		".output-panel .log {\n  height: 100%;",
	} {
		if !strings.Contains(webStylesCSS, want) {
			t.Fatalf("web stylesheet does not constrain report output with %q", want)
		}
	}
}

func TestWebHostsColumnIsSortable(t *testing.T) {
	if !webContains(testSite().webHTML(), `{ key: "hosts", label: "Hosts", show: "shown" }`) {
		t.Fatal("web page Hosts column is not sortable")
	}
}

func TestWebQueueWorkingDirectoryUsesSeparateEditableColumn(t *testing.T) {
	html := testSite().webHTML()
	for _, want := range []string{
		"function renderQueueCommands(queue)",
		`input("working-directory-input",j.working_directory||"","working directory")`,
		`input("command-input",JSON.stringify(j.command))`,
		`{ key: "working_directory", label: "Working directory", show: "auto" },{ key: "command", label: "Command", show: "fixed" }`,
	} {
		if !webContains(html, want) {
			t.Fatalf("web queue table does not contain %q", want)
		}
	}
}

func TestLoadWebJobsIncludesCommandMetadata(t *testing.T) {
	runDir := t.TempDir()
	queue := model.Queue{Commands: []model.QueuedCommand{{
		ID: "job-1", Name: "train", Command: []string{"python", "train.py"},
		Executor: "slurm", ExecutorOptions: []string{"-p", "gpu"}, DependsOn: []string{"prepare"},
	}}}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{Results: []model.JobResult{{ID: "job-1", ExitCode: 0}}}); err != nil {
		t.Fatal(err)
	}
	jobs, err := webprojection.LoadRunJobs(testStore(), runDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("jobs = %#v, want one job", jobs)
	}
	job := jobs[0]
	if job.Name != "train" || job.Executor != "slurm" || len(job.ExecutorOptions) != 2 || len(job.DependsOn) != 1 || job.Result == nil {
		t.Fatalf("job = %#v, want command metadata and result", job)
	}
}

func TestLoadWebJobsIncludesAttemptsNewestFirst(t *testing.T) {
	runID := "20260922-070308-0d83bd39"
	runDir := t.TempDir()
	job := model.QueuedCommand{ID: "job-1", Command: []string{"true"}}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{job}}); err != nil {
		t.Fatal(err)
	}
	for number, exitCode := range []int{1, 0} {
		attemptID := stateinternal.MakeAttemptID(runID, job.ID, number)
		attemptDir := filepath.Join(runDir, job.ID, "attempts", attemptID)
		if err := os.MkdirAll(attemptDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(attemptDir, "status"), []byte(strconv.Itoa(exitCode)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(attemptDir, "finished_at"), []byte("2026-09-22T00:00:0"+strconv.Itoa(number)+"Z\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	jobs, err := webprojection.LoadRunJobs(testStore(), runDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || len(jobs[0].Attempts) != 2 {
		t.Fatalf("jobs = %#v, want two attempts", jobs)
	}
	latest := stateinternal.MakeAttemptID(runID, job.ID, 1)
	if jobs[0].Attempts[0].ID != latest || jobs[0].Attempts[0].Result == nil || jobs[0].Attempts[0].Result.ExitCode != 0 {
		t.Fatalf("attempts = %#v, want latest successful attempt first", jobs[0].Attempts)
	}
}

func TestFormatWebQueueDisplayTimesFormatsAttemptTimes(t *testing.T) {
	state := webprojection.QueueState{Runs: []webprojection.Run{{Jobs: []webprojection.Job{{Attempts: []webprojection.Attempt{{
		SubmittedAt: "2026-09-22T08:47:59Z",
		FinishedAt:  "2026-09-22T08:48:00Z",
	}}}}}}}

	formatWebQueueDisplayTimes(&state)
	attempt := state.Runs[0].Jobs[0].Attempts[0]
	if attempt.SubmittedAt != model.FormatDisplayTimestamp("2026-09-22T08:47:59Z") || attempt.FinishedAt != model.FormatDisplayTimestamp("2026-09-22T08:48:00Z") {
		t.Fatalf("attempt timestamps = %#v, want display timestamps", attempt)
	}
}

func TestWebLogReadsSelectedAttempt(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	runID := "20260922-070308-0d83bd39"
	attemptID := stateinternal.MakeAttemptID(runID, "job-1", 0)
	attemptDir := filepath.Join(paths.RunsDir, runID, "job-1", "attempts", attemptID)
	if err := os.MkdirAll(attemptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attemptDir, "stdout"), []byte("selected stdout\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attemptDir, "stderr"), []byte("selected stderr\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/log?project_name=default&run_id="+runID+"&job_id=job-1&attempt_id="+attemptID+"&stream=stdout", nil)
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "selected stdout\n" {
		t.Fatalf("selected stdout log = (%d, %q)", recorder.Code, recorder.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/api/log?project_name=default&run_id="+runID+"&job_id=job-1&attempt_id="+attemptID+"&stream=stderr", nil)
	recorder = httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "selected stderr\n" {
		t.Fatalf("selected stderr log = (%d, %q)", recorder.Code, recorder.Body.String())
	}
}

func TestWebOutputWordCloudCachesAndRefreshes(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	runID := "20260922-070308-0d83bd39"
	runDir := filepath.Join(paths.RunsDir, runID)
	jobDir := filepath.Join(runDir, "job-1")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"echo"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: runID, Results: []model.JobResult{{ID: "job-1", ExitCode: 0}}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "output"), []byte("alpha alpha beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/output-word-cloud?project_name=default&run_id="+runID, nil)
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("initial word cloud status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
	var cloud outputWordCloud
	if err := json.Unmarshal(recorder.Body.Bytes(), &cloud); err != nil {
		t.Fatal(err)
	}
	if len(cloud.Terms) < 2 || cloud.Terms[0].Word != "alpha" || cloud.Terms[0].Count != 2 {
		t.Fatalf("initial word cloud = %#v", cloud)
	}
	cachePath := filepath.Join(runDir, outputWordCloudCacheFile)
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("word cloud cache was not written: %v", err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "output"), []byte("gamma gamma gamma\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/output-word-cloud?project_name=default&run_id="+runID, nil)
	recorder = httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
	var cached outputWordCloud
	if err := json.Unmarshal(recorder.Body.Bytes(), &cached); err != nil {
		t.Fatal(err)
	}
	if len(cached.Terms) == 0 || cached.Terms[0].Word != "alpha" {
		t.Fatalf("cached word cloud was not reused: %#v", cached)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/output-word-cloud?project_name=default&run_id="+runID+"&refresh=1", nil)
	recorder = httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
	var refreshed outputWordCloud
	if err := json.Unmarshal(recorder.Body.Bytes(), &refreshed); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || len(refreshed.Terms) == 0 || refreshed.Terms[0].Word != "gamma" {
		t.Fatalf("refreshed word cloud = (%d, %#v)", recorder.Code, refreshed)
	}
}

func TestWebLogRejectsAttemptForAnotherJobOrRun(t *testing.T) {
	baseDir := t.TempDir()
	runID := "20260922-070308-0d83bd39"
	for _, attemptID := range []string{
		stateinternal.MakeAttemptID(runID, "other-job", 0),
		stateinternal.MakeAttemptID("20260922-070309-0d83bd40", "job-1", 0),
		stateinternal.MakeAttemptID(runID, "job-1", 99),
		"not-an-attempt",
	} {
		t.Run(attemptID, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/log?project_name=default&run_id="+runID+"&job_id=job-1&attempt_id="+attemptID, nil)
			recorder := httptest.NewRecorder()
			Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
			if recorder.Code == http.StatusOK {
				t.Fatalf("mismatched attempt %q was accepted", attemptID)
			}
		})
	}
}

func TestLoadWebJobsRejectsUnsafeJobID(t *testing.T) {
	runDir := t.TempDir()
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "../outside", Command: []string{"true"}}}}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}

	if _, err := webprojection.LoadRunJobs(testStore(), runDir, ""); err == nil {
		t.Fatal("LoadRunJobs accepted an unsafe job ID")
	}
}

func TestLoadWebJobsIncludesSchedulerState(t *testing.T) {
	runDir := t.TempDir()
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"sleep", "10"}, Executor: "slurm"}}}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}
	writeSchedulerStatus(filepath.Join(runDir, "job-1"), "PENDING")

	jobs, err := webprojection.LoadRunJobs(testStore(), runDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].SchedulerState != "pending" {
		t.Fatalf("jobs = %#v, want pending scheduler state", jobs)
	}
}

func TestLoadWebJobsIncludesFinishedLocalJobBeforeRunSummary(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run-1")
	jobDir := filepath.Join(runDir, "job-1")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"sh", "-c", "exit 0"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "status"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "finished_at"), []byte("2026-09-19T00:00:01Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	jobs, err := webprojection.LoadRunJobs(testStore(), runDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Result == nil || jobs[0].Result.ExitCode != 0 {
		t.Fatalf("jobs = %#v, want finished local result", jobs)
	}
}

func TestLoadWebJobsProjectsFinishedSchedulerStatus(t *testing.T) {
	runDir := t.TempDir()
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "array-1", Command: []string{"true"}, Executor: "slurm"}}}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "array-1", "status.json"), executor.WrapperStatus{Phase: "running", ExitCode: 0, FinishedAt: "2026-09-18T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	jobs, err := webprojection.LoadRunJobs(testStore(), runDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Result == nil || jobs[0].Result.ExitCode != 0 || jobs[0].FinishedAt == "" {
		t.Fatalf("jobs = %#v, want finished result from status.json", jobs)
	}
}

func TestLoadWebJobsUsesCarriedOriginTimestamps(t *testing.T) {
	runsDir := t.TempDir()
	sourceRunDir := filepath.Join(runsDir, "run-1")
	currentRunDir := filepath.Join(runsDir, "run-2")
	queue := model.Queue{Commands: []model.QueuedCommand{{
		ID: "job-1", Command: []string{"true"},
		Origin: &model.JobOrigin{RunID: "run-1", JobID: "job-1", Status: "success"},
	}}}
	if err := stateinternal.WriteJSON(filepath.Join(currentRunDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}
	jobDir := filepath.Join(sourceRunDir, "job-1")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "submitted_at"), []byte("2026-09-16T00:00:01Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "finished_at"), []byte("2026-09-16T00:00:02Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := stateinternal.WriteJSON(filepath.Join(currentRunDir, "summary.json"), model.RunSummary{Results: []model.JobResult{{ID: "job-1", ExitCode: 0}}}); err != nil {
		t.Fatal(err)
	}
	jobs, err := webprojection.LoadRunJobs(testStore(), currentRunDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if jobs[0].SubmittedAt != "2026-09-16T00:00:01Z" || jobs[0].FinishedAt != "2026-09-16T00:00:02Z" {
		t.Fatalf("job timestamps = %#v, want carried origin timestamps", jobs[0])
	}
}

func TestReadJobTimestampRejectsUnsafePathElements(t *testing.T) {
	runDir := t.TempDir()
	if got := stateinternal.ReadJobTimestamp(runDir, "../outside", "submitted_at"); got != "" {
		t.Fatalf("unsafe job ID timestamp = %q, want empty", got)
	}
	if got := stateinternal.ReadJobTimestamp(runDir, "job-1", "../submitted_at"); got != "" {
		t.Fatalf("unsafe timestamp name = %q, want empty", got)
	}
}

func TestLoadWebStateIncludesRunContextAndTimeline(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"true"}}}}
	if err := stateinternal.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "context.json"), model.RunContext{CWD: "/work/project", Hostname: "node-a", StartedLoad: &model.LoadAverage{One: 1.25, Five: 1.5, Fifteen: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.AppendLoadSample(loadSamplesPath(paths, "run-1"), model.LoadSample{At: "2026-09-16T00:00:01Z", LoadAverage: model.LoadAverage{One: 1.25, Five: 1.5, Fifteen: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: "run-1", Status: "finished", StartedAt: "2026-09-16T00:00:00Z", FinishedAt: "2026-09-16T00:00:03Z", Results: []model.JobResult{{ID: "job-1", ExitCode: 0}}}); err != nil {
		t.Fatal(err)
	}
	jobDir := filepath.Join(runDir, "job-1")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "submitted_at"), []byte("2026-09-16T00:00:01Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jobDir, "finished_at"), []byte("2026-09-16T00:00:02Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	state, err := siteFor(baseDir).loadWebState(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	run := state.Queues[0].Runs[0]
	if run.Context.Hostname != "node-a" || run.Context.StartedLoad == nil || run.CWD != "/work/project" {
		t.Fatalf("context = %#v, cwd = %q, want host/load/cwd", run.Context, run.CWD)
	}
	if run.StartedAt != model.FormatDisplayTimestamp("2026-09-16T00:00:00Z") || run.FinishedAt != model.FormatDisplayTimestamp("2026-09-16T00:00:03Z") {
		t.Fatalf("run timestamps = %#v, want display timestamps", run.RunSummary)
	}
	if run.Jobs[0].SubmittedAt != model.FormatDisplayTimestamp("2026-09-16T00:00:01Z") || run.Jobs[0].FinishedAt != model.FormatDisplayTimestamp("2026-09-16T00:00:02Z") {
		t.Fatalf("job timestamps = %#v, want submitted and finished timestamps", run.Jobs[0])
	}
	if len(run.Timeline) != 3 || run.Timeline[1].Running != 1 || run.Timeline[2].Finished != 1 || run.Timeline[2].Success != 1 {
		t.Fatalf("timeline = %#v, want pending, submitted, and successful finished transitions", run.Timeline)
	}
	if run.Timeline[1].At != "2026-09-16T00:00:01Z" {
		t.Fatalf("timeline timestamp = %q, want RFC3339 timestamp for browser parsing", run.Timeline[1].At)
	}
	if run.Context.LoadSamples[0].At != "2026-09-16T00:00:01Z" {
		t.Fatalf("load sample timestamp = %q, want RFC3339 timestamp for browser parsing", run.Context.LoadSamples[0].At)
	}
}

func TestBuildWebTimelineCountsCarriedResultsAtStart(t *testing.T) {
	summary := model.RunSummary{StartedAt: "2026-09-16T00:00:00Z"}
	jobs := []webprojection.Job{
		{ID: "carried-success", Origin: &model.JobOrigin{RunID: "previous", JobID: "carried-success"}, Carried: true, SubmittedAt: "2026-09-15T00:00:01Z", FinishedAt: "2026-09-15T00:00:02Z", Result: &model.JobResult{ID: "carried-success", ExitCode: 0}},
		{ID: "rerun-failed", SubmittedAt: "2026-09-16T00:00:01Z", FinishedAt: "2026-09-16T00:00:02Z", Result: &model.JobResult{ID: "rerun-failed", ExitCode: 1}},
	}

	inputs := make([]webprojection.JobTimelineInput, 0, len(jobs))
	for _, job := range jobs {
		inputs = append(inputs, webprojection.JobTimelineInput{Finished: job.Result != nil, Carried: job.Carried, SubmittedAt: job.SubmittedAt, FinishedAt: job.FinishedAt, Success: job.Result != nil && job.Result.ExitCode == 0})
	}
	timeline := webprojection.BuildTimeline(summary.StartedAt, summary.FinishedAt, inputs)
	if len(timeline) != 3 {
		t.Fatalf("timeline = %#v, want start, submitted, and finished points", timeline)
	}
	if timeline[0].Pending != 1 || timeline[0].Finished != 1 || timeline[0].Success != 1 {
		t.Fatalf("timeline start = %#v, want carried success counted as finished at start", timeline[0])
	}
	if timeline[2].Pending != 0 || timeline[2].Finished != 2 || timeline[2].Success != 1 || timeline[2].Failed != 1 {
		t.Fatalf("timeline end = %#v, want one carried success and one executed failure", timeline[2])
	}
}

func TestWriteRunContext(t *testing.T) {
	baseDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(baseDir, "config.yaml"), []byte("run:\n  retry: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	runner := testRunner()
	if err := runner.WriteContext(paths, projectrun.Start{RunID: "run-1", CWD: "/work/project"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(paths.RunsDir, "run-1", "context.json"))
	if err != nil {
		t.Fatal(err)
	}
	var context model.RunContext
	if err := json.Unmarshal(data, &context); err != nil {
		t.Fatal(err)
	}
	if context.CWD != "/work/project" {
		t.Fatalf("cwd = %q, want /work/project", context.CWD)
	}
	if len(context.ConfigPaths) == 0 || context.ConfigPaths[len(context.ConfigPaths)-1] != filepath.Join(baseDir, "config.yaml") {
		t.Fatalf("config paths = %#v, want basedir config", context.ConfigPaths)
	}
	if len(context.ConfigSnapshotFiles) != 1 {
		t.Fatalf("config snapshot files = %#v, want one snapshot", context.ConfigSnapshotFiles)
	}
	if context.ConfigSnapshotFiles[0] != "config.yaml" {
		t.Fatalf("config snapshot file = %q, want config.yaml", context.ConfigSnapshotFiles[0])
	}
	if len(context.ConfigSnapshotPaths) != 1 || context.ConfigSnapshotPaths[0] != filepath.Join(paths.RunsDir, "run-1", "configs", context.ConfigSnapshotFiles[0]) {
		t.Fatalf("config snapshot paths = %#v, want run-local config path", context.ConfigSnapshotPaths)
	}
	snapshot, err := os.ReadFile(filepath.Join(paths.RunsDir, "run-1", "configs", context.ConfigSnapshotFiles[0]))
	if err != nil || string(snapshot) != "run:\n  retry: 1\n" {
		t.Fatalf("config snapshot = %q, err = %v", snapshot, err)
	}
	samples := stateinternal.ReadLoadSamples(loadSamplesPath(paths, "run-1"))
	if context.StartedLoad != nil && len(samples) != 1 {
		t.Fatalf("load samples = %#v, want initial load sample", samples)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	owner := model.RunCoordinatorOwnership{
		Version: model.RunCoordinatorOwnershipVersion, RunID: "run-1", Host: host,
		PID: os.Getpid(), PIDNamespace: stateinternal.PIDNamespace(), ProcessStart: stateinternal.ProcessStart(os.Getpid()),
	}
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	lockPath, err := stateinternal.RunLockPath(paths, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.AcquireRunLock(lockPath, model.LockInfo{
		PID: os.Getpid(), RunID: "run-1", Generation: 0, Host: host, PIDNamespace: stateinternal.PIDNamespace(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := runner.FinishContext(paths, "run-1"); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(paths.RunsDir, "run-1", "context.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &context); err != nil {
		t.Fatal(err)
	}
	samples = stateinternal.ReadLoadSamples(loadSamplesPath(paths, "run-1"))
	if context.FinishedLoad != nil && len(samples) != 2 {
		t.Fatalf("load samples = %#v, want initial and final load samples", samples)
	}
}

func TestWebControlEndpointsRejectedWhenControlDisabled(t *testing.T) {
	baseDir := t.TempDir()
	if _, err := stateinternal.ResolveProjectPaths(baseDir, "default"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/copy", "/api/change", "/api/remove", "/api/clear-run", "/api/delete-project", "/api/cancel-job", "/api/cancel-run", "/api/resubmit", "/api/create-basedir"} {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"project_name":"default"}`))
		recorder := httptest.NewRecorder()
		Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("%s status = %d, want %d (rejected with --allow-control=false)", path, recorder.Code, http.StatusForbidden)
		}
	}
}

func TestWebDeleteProjectEndpoint(t *testing.T) {
	baseDir := t.TempDir()
	var unregistered []string
	options := testOptions(baseDir, true)
	options.Editor.UnregisterRun = func(runID string) error {
		unregistered = append(unregistered, runID)
		return nil
	}
	for _, name := range []string{"demo", "other", "busy"} {
		paths, err := stateinternal.ResolveProjectPaths(baseDir, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(paths.MetaFile, model.Meta{Phase: "finished", LastRunID: "run-" + name}); err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(filepath.Join(paths.RunsDir, "run-"+name, "context.json"), model.RunContext{}); err != nil {
			t.Fatal(err)
		}
		if err := stateinternal.WriteJSON(filepath.Join(paths.RunsDir, "run-"+name, "commands.json"), model.Queue{}); err != nil {
			t.Fatal(err)
		}
	}
	busy, _ := stateinternal.ResolveProjectPaths(baseDir, "busy")
	if err := stateinternal.WriteJSON(busy.MetaFile, model.Meta{Phase: "running", LastRunID: "run-busy"}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(busy.LockFile, model.LockInfo{RunID: "run-busy", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	post := func(body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		Handler(options).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/delete-project", strings.NewReader(body)))
		return recorder
	}

	if got := post(`{"project_name":"demo"}`); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "deleted project=demo runs=1") {
		t.Fatalf("delete demo: status %d, body %s", got.Code, got.Body.String())
	}
	if _, err := os.Stat(filepath.Join(baseDir, "projects", "demo")); !os.IsNotExist(err) {
		t.Fatalf("demo still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(baseDir, "projects", "other", "meta.json")); err != nil {
		t.Fatalf("other project was removed: %v", err)
	}
	if len(unregistered) != 1 || unregistered[0] != "run-demo" {
		t.Fatalf("unregistered = %v, want [run-demo]", unregistered)
	}
	for _, test := range []struct{ body, want string }{
		{`{"project_name":"busy"}`, `project "busy" is running; delete is not allowed`},
		{`{"project_name":"demo"}`, `project "demo" does not exist`},
		{`{"project_name":""}`, "project_name is required"},
		{`{"project_name":"other/runs"}`, "project_name is required"},
		{`{"project_name":"other\\runs"}`, "project_name is required"},
	} {
		if got := post(test.body); got.Code == http.StatusOK || !strings.Contains(got.Body.String(), test.want) {
			t.Fatalf("%s: status %d, body %s; want %q", test.body, got.Code, got.Body.String(), test.want)
		}
	}
	if _, err := os.Stat(busy.MetaFile); err != nil {
		t.Fatalf("running project was removed: %v", err)
	}
}

func TestWebCopyEndpointCopiesWithoutRunner(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Name: "failed", Command: []string{"false"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{Results: []model.JobResult{{ID: "job-1", ExitCode: 1}}}); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/copy", strings.NewReader(`{"project_name":"default","run_id":"run-1","selection":"failed"}`))
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	queue, err := stateinternal.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 1 || queue.Commands[0].ID != "job-1" {
		t.Fatalf("queue = %#v, want one copied job with the source ID preserved", queue)
	}
	if _, err := os.Stat(serverinternal.LockPath(paths.ProjectDir)); !os.IsNotExist(err) {
		t.Fatalf("web copy started a supervisor: %v", err)
	}
}

func TestWebCopyEndpointQueuesOneJobWithoutRunner(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "existing", Command: []string{"true"}}}}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Name: "failed", Command: []string{"false"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{Results: []model.JobResult{{ID: "job-1", ExitCode: 1}}}); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/copy", strings.NewReader(`{"project_name":"default","run_id":"run-1","job_id":"job-1"}`))
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	queue, err := stateinternal.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 2 || queue.Commands[1].ID != "job-1" {
		t.Fatalf("queue = %#v, want existing job plus queued retry", queue)
	}
}

func TestWebChangeEndpointUpdatesQueueJob(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{
		{ID: "job-1", Command: []string{"old"}},
		{ID: "job-2", Command: []string{"other"}, RequireWritten: []string{"out/result.csv"}},
	}}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/change", strings.NewReader(`{"project_name":"default","job_id":"job-1","command":["new","arg"],"executor_options":["-p","gpu"],"expect_written":["out/result.csv"]}`))
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Warnings) == 0 || !strings.Contains(response.Warnings[0], "out/result.csv") {
		t.Fatalf("warnings = %q, want declared-output collision", response.Warnings)
	}
	queue, err := stateinternal.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	job := queue.Commands[0]
	if len(job.Command) != 2 || job.Command[0] != "new" || len(job.ExecutorOptions) != 2 || job.ExecutorOptions[1] != "gpu" ||
		len(job.ExpectWritten) != 1 || job.ExpectWritten[0] != "out/result.csv" {
		t.Fatalf("job = %#v, want updated command and executor options", job)
	}
}

func TestWebChangeEndpointSetsEnvironmentWithoutReplacingIt(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{
		{ID: "job-1", Command: []string{"old"}, Environment: []string{"EXP_ID=E1", "SEED=7"}},
	}}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/change", strings.NewReader(
		`{"project_name":"default","job_id":"job-1","set_environment":["MODE=eval","SEED=42"]}`,
	))
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	queue, err := stateinternal.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := queue.Commands[0].Environment; !reflect.DeepEqual(got, []string{"EXP_ID=E1", "SEED=42", "MODE=eval"}) {
		t.Fatalf("environment = %v, want the merged assignments", got)
	}
}

func TestWebChangeEndpointRejectsUnknownExecutor(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"old"}}}}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/change", strings.NewReader(`{"project_name":"default","job_id":"job-1","command":["old"],"executor":"nosuch"}`))
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, true)).ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "unsupported executor") {
		t.Fatalf("status = %d, body = %s, want unsupported executor error", recorder.Code, recorder.Body.String())
	}
	queue, err := stateinternal.LoadQueue(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if queue.Commands[0].Executor != "" {
		t.Fatalf("executor = %q, want unchanged", queue.Commands[0].Executor)
	}
}

func TestMethodNotAllowedRejectsNonGetOnAPIState(t *testing.T) {
	baseDir := t.TempDir()
	request := httptest.NewRequest(http.MethodPost, "/api/state", nil)
	recorder := httptest.NewRecorder()
	Handler(testOptions(baseDir, false)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
}

func TestListenWebFallsBackToNextPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	occupiedPort := occupied.Addr().(*net.TCPAddr).Port

	listener, err := Listen("127.0.0.1", occupiedPort, true)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if listener.Addr().(*net.TCPAddr).Port <= occupiedPort {
		t.Fatalf("listener port = %d, want a port greater than %d", listener.Addr().(*net.TCPAddr).Port, occupiedPort)
	}
}

func TestListenWebDoesNotFallbackForExplicitPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	occupiedPort := occupied.Addr().(*net.TCPAddr).Port

	listener, err := Listen("127.0.0.1", occupiedPort, false)
	if err == nil {
		listener.Close()
		t.Fatal("listenWeb succeeded on an occupied explicit port")
	}
}

func TestJobsPageCopyButtonShowsFeedback(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	page := jobsHTML("/", nil, []joblist.Row{{State: "success", Project: "p", RunID: "r", JobName: "j", Command: "echo hi", FullCommand: "echo hi", AttemptID: "att_1"}}, jobsSelection{}, false, false)
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM } = require('jsdom');
const copied = [];
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  beforeParse(window) {
    Object.defineProperty(window.navigator, 'clipboard', {value: {writeText: async value => copied.push(value)}});
  },
});
const button = dom.window.document.querySelectorAll('button.jobs-copy')[1];
button.click();
setTimeout(() => {
  if (copied[0] !== 'att_1') { console.error('copied', copied); process.exit(2); }
  if (!button.classList.contains('copied') || button.title !== 'Copied!' || !button.innerHTML.includes('path')) { console.error(button.outerHTML); process.exit(3); }
  process.exit(0);
}, 50);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("jobs page copy check failed: %v\n%s", err, output)
	}
}

// Both pages' Settings menus say which rotari serves them, as text; a page with nothing to
// say, such as a static export, says nothing.
func TestSettingsSayWhichRotariServes(t *testing.T) {
	about := About{Version: "rotari v9 <b>", Executable: "/opt/r <x>/rotari"}
	pages := map[string]func(About) string{
		"application": func(about About) string {
			return composeWebPage(livePage{nonce: "n", about: about}, nil, false, "")
		},
		"recent jobs": func(about About) string {
			return jobsPage(livePage{nonce: "n", about: about}, newJobsView("/", nil, nil, jobsSelection{}, true, false))
		},
	}
	for name, page := range pages {
		got := page(about)
		for _, want := range []string{
			`<div class="settings-about"><div class="settings-about-version">rotari v9 &lt;b&gt;</div>`,
			`<code title="/opt/r &lt;x&gt;/rotari"><bdi>/opt/r &lt;x&gt;/rotari</bdi></code>`,
			`aria-label="Copy path of this rotari" data-copy-value="/opt/r &lt;x&gt;/rotari" data-action="copyJobsValue"`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: no %s", name, want)
			}
		}
		if index := strings.Index(got, `class="settings-about"`); index < strings.Index(got, `id="settings-panel"`) {
			t.Errorf("%s: the section is not in the Settings menu", name)
		}
		if got := page(About{Version: "rotari dev", ExecutableError: "no /proc"}); !strings.Contains(got, `<span class="settings-about-unknown">Its path is not known: no /proc</span>`) || strings.Contains(got, "Copy path of this rotari") {
			t.Errorf("%s: an unknown path is not said, or has a copy button", name)
		}
		if got := page(About{}); strings.Contains(got, `class="settings-about"`) || strings.Contains(got, "__ROTARI_ABOUT__") {
			t.Errorf("%s: a page with nothing to say has the section or its placeholder", name)
		}
		if strings.Contains(got, "settings-about-notes") {
			t.Errorf("%s: a build without release notes links to them", name)
		}
		if strings.Contains(got, "settings-about-source") {
			t.Errorf("%s: a build without an install source names one", name)
		}
		if got, want := page(About{Version: "rotari v0.1.37", InstallSource: "pip <b>"}), `<div class="settings-about-source">Installed from: pip &lt;b&gt;</div>`; !strings.Contains(got, want) {
			t.Errorf("%s: no install source %s", name, want)
		}
		release := page(About{Version: "rotari v0.1.37", ReleaseNotesURL: "https://example.test/tag/v0.1.37?a=1&b=<2>", Executable: "/r"})
		if want := `<div class="settings-about-version">rotari v0.1.37</div><div class="settings-about-notes"><a href="https://example.test/tag/v0.1.37?a=1&amp;b=&lt;2&gt;" target="_blank" rel="noopener noreferrer">Release notes</a></div>`; !strings.Contains(release, want) {
			t.Errorf("%s: no release notes link %s", name, want)
		}
	}
	server := httptest.NewServer(Handler(Options{BaseDir: t.TempDir(), About: about}))
	defer server.Close()
	for _, path := range []string{"/", "/jobs"} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "rotari v9 &lt;b&gt;") {
			t.Errorf("%s: the served page does not say which rotari serves it", path)
		}
	}
}

func writeTestJobsRun(t *testing.T, baseDir, project, runID, jobID string, started, finished time.Time, exitCode int) {
	t.Helper()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, project)
	if err != nil {
		t.Fatal(err)
	}
	attemptID := stateinternal.MakeAttemptID(runID, jobID, 0)
	runDir := filepath.Join(paths.RunsDir, runID)
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: jobID, Command: []string{"true"}}}}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "commands.json"), queue); err != nil {
		t.Fatal(err)
	}
	jobDir := filepath.Join(runDir, jobID, "attempts", attemptID)
	if err := stateinternal.WriteJSON(filepath.Join(jobDir, "command.json"), model.JobSpec{ID: jobID, AttemptID: attemptID, Command: []string{"true"}}); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: runID, Status: model.RunStatus(exitCode), StartedAt: started.Format(time.RFC3339), FinishedAt: finished.Format(time.RFC3339), Results: []model.JobResult{{ID: jobID, AttemptID: attemptID, ExitCode: exitCode}}}); err != nil {
		t.Fatal(err)
	}
	if err := writeTestTimestamp(filepath.Join(jobDir, "submitted_at"), started); err != nil {
		t.Fatal(err)
	}
	if err := writeTestTimestamp(filepath.Join(jobDir, "finished_at"), finished); err != nil {
		t.Fatal(err)
	}
	if err := writeTestFile(filepath.Join(jobDir, "status"), []byte(formatInt(exitCode)+"\n")); err != nil {
		t.Fatal(err)
	}
}

func writeTestTimestamp(path string, value time.Time) error {
	return writeTestFile(path, []byte(value.Format(time.RFC3339)+"\n"))
}

func writeTestFile(path string, data []byte) error {
	if err := ensureTestDir(filepath.Dir(path)); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func ensureTestDir(path string) error {
	return os.MkdirAll(path, 0o755)
}

func formatInt(value int) string {
	if value == 0 {
		return "0"
	}
	return "1"
}

func TestWebSaveConfigCannotChangeAuthToken(t *testing.T) {
	baseDir := t.TempDir()
	basePath := filepath.Join(baseDir, "config.toml")
	original := "auth-token = \"mine\"\n[web]\nport = 8000\n"
	if err := os.WriteFile(basePath, []byte(original), stateinternal.FileMode()); err != nil {
		t.Fatal(err)
	}
	handler := Handler(testOptions(baseDir, true))
	save := func(content string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"scope": "basedir", "path": basePath, "content": content})
		if err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/save-config", bytes.NewReader(body)))
		return recorder
	}
	for _, content := range []string{
		"auth-token = \"theirs\"\n[web]\nport = 8000\n",
		"[web]\nport = 8000\n",
		"auth-token = \"mine\"\n[web]\nauth-token = \"theirs\"\n",
	} {
		if recorder := save(content); recorder.Code == http.StatusOK || !strings.Contains(recorder.Body.String(), "auth-token cannot be changed from the Web UI") {
			t.Errorf("save %q: status %d, body %q", content, recorder.Code, recorder.Body.String())
		}
		if data, err := os.ReadFile(basePath); err != nil || string(data) != original {
			t.Fatalf("config after refused save = %q, err = %v", data, err)
		}
	}
	kept := "auth-token = \"mine\"\n[web]\nport = 9000\n"
	if recorder := save(kept); recorder.Code != http.StatusOK {
		t.Fatalf("save keeping the token: status %d, body %q", recorder.Code, recorder.Body.String())
	}
	if data, err := os.ReadFile(basePath); err != nil || string(data) != kept {
		t.Fatalf("config = %q, err = %v", data, err)
	}
}

func TestWebNotificationConfigSetsButNeverRevealsTheCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	baseDir := t.TempDir()
	handler := Handler(testOptions(baseDir, true))
	path := filepath.Join(baseDir, notification.FileName)
	if err := os.WriteFile(path, []byte("[command]\nargv = [\"notify\", \"--token\", \"hunter2\"]\n"), stateinternal.FileMode()); err != nil {
		t.Fatal(err)
	}
	get := func() map[string]any {
		t.Helper()
		loaded := httptest.NewRecorder()
		handler.ServeHTTP(loaded, httptest.NewRequest(http.MethodGet, "/api/notification-config", nil))
		if loaded.Code != http.StatusOK || strings.Contains(loaded.Body.String(), "hunter2") || strings.Contains(loaded.Body.String(), "s3cret") {
			t.Fatalf("load status = %d, body = %q", loaded.Code, loaded.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(loaded.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	save := func(request map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		saved := httptest.NewRecorder()
		handler.ServeHTTP(saved, httptest.NewRequest(http.MethodPost, "/api/save-notification-config", bytes.NewReader(body)))
		return saved
	}
	command := func() notification.CommandSettings {
		t.Helper()
		loaded, err := notification.Load(baseDir, "")
		if err != nil {
			t.Fatal(err)
		}
		return loaded.Settings.Command
	}

	payload := get()
	shown, _ := payload["command"].(map[string]any)
	if payload["command_set"] != true || shown["timeout"] != "5m0s" || shown["run_success"] != true || shown["argv"] != nil {
		t.Fatalf("GET command_set = %v, command = %v", payload["command_set"], shown)
	}
	// A command inside settings, as a client from before the command could be set might send, changes nothing.
	settings := payload["settings"].(map[string]any)
	settings["command"] = map[string]any{"Argv": []string{"rm", "-rf", "/"}, "argv": []string{"rm", "-rf", "/"}}
	if saved := save(map[string]any{"settings": settings}); saved.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %q", saved.Code, saved.Body.String())
	}
	if got := command(); strings.Join(got.Argv, " ") != "notify --token hunter2" || got.Timeout != 5*time.Minute {
		t.Fatalf("command after a save without one = %+v, want the file's", got)
	}

	// The section's events and timeout change without its argv.
	shown["job_failure"] = true
	shown["timeout"] = "90s"
	if saved := save(map[string]any{"settings": settings, "command": shown}); saved.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %q", saved.Code, saved.Body.String())
	}
	if got := command(); strings.Join(got.Argv, " ") != "notify --token hunter2" || got.Timeout != 90*time.Second || !got.JobFailure {
		t.Fatalf("command after changing its settings = %+v", got)
	}

	// A new argv replaces the old one and is not shown either.
	if saved := save(map[string]any{"settings": settings, "command": shown, "change_command_argv": true, "command_argv": []string{"notify", "--token", "s3cret"}}); saved.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %q", saved.Code, saved.Body.String())
	}
	if got := command(); strings.Join(got.Argv, " ") != "notify --token s3cret" || got.Timeout != 90*time.Second {
		t.Fatalf("command after replacing it = %+v", got)
	}
	if get()["command_set"] != true {
		t.Fatal("command_set is false after replacing the command")
	}

	// Mistakes are refused and leave the file as it was.
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, request := range map[string]map[string]any{
		"empty program":     {"settings": settings, "change_command_argv": true, "command_argv": []string{"", "x"}},
		"bad timeout":       {"settings": settings, "command": map[string]any{"run_success": true, "max_jobs": 20, "timeout": "soon"}},
		"zero timeout":      {"settings": settings, "command": map[string]any{"run_success": true, "max_jobs": 20, "timeout": "0s"}},
		"settings, no argv": {"settings": settings, "command": shown, "change_command_argv": true},
	} {
		if saved := save(request); saved.Code != http.StatusBadRequest {
			t.Errorf("%s: save status = %d, body = %q, want 400", name, saved.Code, saved.Body.String())
		}
		if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
			t.Fatalf("%s: file changed to %q, err = %v", name, after, err)
		}
	}

	// An empty argv removes the section.
	if saved := save(map[string]any{"settings": settings, "change_command_argv": true, "command_argv": []string{}}); saved.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %q", saved.Code, saved.Body.String())
	}
	if got := command(); len(got.Argv) != 0 || get()["command_set"] != false {
		t.Fatalf("command after removing it = %+v", got)
	}
}
