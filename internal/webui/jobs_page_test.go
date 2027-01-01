package webui

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/jobstatus"
)

// A Recent jobs row shows the command under the job name, as the run page
// does, and the attempt ID by its end with the whole ID kept in its text,
// title, and copy button.
func TestJobsHTMLShowsCommandUnderJobAndAttemptByItsEnd(t *testing.T) {
	attempt := "att_20261010-205222-3185eff0-c18f6264e-1-0"
	page := jobsHTML("/", nil, []joblist.Row{{State: "success", Project: "p", RunID: "r", JobName: "decode[1]", Command: "sh -c echo…", FullCommand: "sh -c echo hi", AttemptID: attempt}}, jobsSelection{}, false, false)
	for _, want := range []string{
		`decode[1]</a><div class="jobs-command"><code title="sh -c echo hi">sh -c echo…</code>`,
		`data-copy-value="sh -c echo hi"`,
		`<td class="jobs-attempt" data-sort-value="` + attempt + `"><span class="id-tail" title="` + attempt + `"><bdi>` + attempt + `</bdi></span>`,
		`data-copy-value="` + attempt + `"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("jobs page lacks %q", want)
		}
	}
	if strings.Contains(page, `data-sort="command"`) {
		t.Error("jobs page still has a separate Command column")
	}
}

// The Recent jobs subtitle names what the page lists: the dragged range,
// or the window before now.
func TestJobsHTMLDescribesSelection(t *testing.T) {
	from := time.Date(2026, 10, 23, 14, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 25, 9, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		selection jobsSelection
		want      string
	}{
		{jobsSelection{}, "Unfinished jobs and jobs finished in the last 24 hours"},
		{jobsSelection{Window: 6 * time.Hour}, "Unfinished jobs and jobs finished in the last 6 hours"},
		{jobsSelection{Window: time.Hour}, "Unfinished jobs and jobs finished in the last hour"},
		{jobsSelection{From: from, To: to}, "Unfinished jobs and jobs finished from " + joblist.FormatTimestamp(from) + " to " + joblist.FormatTimestamp(to)},
	} {
		page := jobsHTML("/", nil, nil, test.selection, true, false)
		if !strings.Contains(page, `<div class="facts">`+test.want+`</div>`) {
			t.Errorf("selection %+v: jobs page lacks subtitle %q", test.selection, test.want)
		}
	}
}

// Only the live page has the range bar, given this basedir, the Activity
// API under its prefix, and the selection; the static export keeps the
// default window.
func TestJobsHTMLHasRangeBarOnlyWhenLive(t *testing.T) {
	basedirs := []webBaseDir{{ID: "b1", Path: "/data/one"}, {ID: "b2", Path: "/data/two"}}
	from := time.Date(2026, 10, 23, 14, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		selection jobsSelection
		want      string
	}{
		{jobsSelection{}, `<div class="jobs-range" data-activity-url="/_basedir/b2/api/activity" data-basedir-id="b2" data-window="24h"></div>`},
		{jobsSelection{Window: time.Hour}, `data-window="1h"></div>`},
		{jobsSelection{From: from, To: from.Add(time.Hour)}, `data-window="" data-from="2026-10-23T14:00:00Z" data-to="2026-10-23T15:00:00Z"></div>`},
	} {
		if page := jobsHTML("/_basedir/b2/", nil, nil, test.selection, true, false, basedirs); !strings.Contains(page, test.want) {
			t.Errorf("selection %+v: live jobs page lacks %q", test.selection, test.want)
		}
	}
	if page := jobsHTML("/", nil, nil, jobsSelection{}, false, false); strings.Contains(page, `class="jobs-range"`) {
		t.Error("static jobs page has a range bar it cannot use")
	}
}

func TestParseJobsSelection(t *testing.T) {
	now := time.Date(2026, 10, 29, 8, 30, 0, 0, time.UTC)
	selection, err := parseJobsSelection(url.Values{"view": {"1d"}}, now)
	if err != nil || !selection.Default || len(selection.Spans) != 0 {
		t.Fatalf("no choice = %#v, %v; want the default, left to resolveJobsDefault", selection, err)
	}
	for text, want := range map[string]time.Duration{"24h": 24 * time.Hour, "6h": 6 * time.Hour, "1h": time.Hour} {
		selection, err := parseJobsSelection(url.Values{"window": {text}, "view": {"30d"}, "end": {"2026-09-30T00:00:00Z"}}, now)
		if err != nil || selection.Window != want || len(selection.Spans) != 1 || !selection.Spans[0].Start.Equal(now.Add(-want)) {
			t.Fatalf("window %s = %#v, %v; want the open span of %s", text, selection, err, want)
		}
	}
	// A range may end after now, and lie long before the bar's first view.
	from := time.Date(2025, 1, 16, 9, 0, 0, 0, time.FixedZone("JST", 9*3600))
	selection, err = parseJobsSelection(url.Values{"from": {from.Format(time.RFC3339)}, "to": {"2025-01-17T00:00:00Z"}}, now)
	if err != nil || !selection.From.Equal(from) || len(selection.Spans) != 1 || !selection.Spans[0].Start.Equal(from) || !selection.Spans[0].End.Equal(time.Date(2025, 1, 17, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("range = %#v, %v; want the span from %v to 2025-01-17T00:00Z", selection, err, from)
	}
	if _, err := parseJobsSelection(url.Values{"from": {"2026-10-29T00:00:00Z"}, "to": {"2026-10-30T00:00:00Z"}}, now); err != nil {
		t.Fatalf("range ending after now: %v", err)
	}
	for _, query := range []url.Values{
		{"since": {"7d"}},
		{"window": {"2h"}},
		{"window": {"6h", "1h"}},
		{"window": {"6h"}, "from": {"2026-10-28T00:00:00Z"}, "to": {"2026-10-29T00:00:00Z"}},
		{"from": {"2026-10-28T00:00:00Z"}},
		{"to": {"2026-10-29T00:00:00Z"}},
		{"from": {"2026-10-28"}, "to": {"2026-10-29T00:00:00Z"}},
		{"from": {"2026-10-28T00:00:00Z"}, "to": {"tomorrow"}},
		{"from": {"2026-10-28T00:00:00Z"}, "to": {"2026-10-28T00:00:00Z"}},
		{"from": {"2026-10-29T00:00:00Z"}, "to": {"2026-10-28T00:00:00Z"}},
		{"from": {"2026-10-29T09:00:00Z"}, "to": {"2026-10-29T10:00:00Z"}},
		{"from": {"2026-09-28T00:00:00Z"}, "to": {"2026-10-28T00:00:01Z"}},
		{"view": {"14d"}},
		{"end": {"2026-10-29"}},
		{"end": {"2026-10-30T00:00:00Z"}},
	} {
		if selection, err := parseJobsSelection(query, now); err == nil {
			t.Errorf("parseJobsSelection(%v) = %#v, want an error", query, selection)
		}
	}
}

// With nothing chosen, the page lists the 24 hours before now unless the
// latest run ended before them; then it lists the 24 hours up to that end,
// rounded up to the minute, taking the latest end even when a run that
// started earlier ended later.
func TestResolveJobsDefaultFollowsLatestRun(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	runID := func(started time.Time, n int) string {
		return started.Format("20060102-150405") + fmt.Sprintf("-%08d", n)
	}
	recent := func(t *testing.T, selection jobsSelection) {
		t.Helper()
		if selection.Latest || selection.Window != 24*time.Hour || len(selection.Spans) != 1 || !selection.Spans[0].Start.Equal(now.Add(-24*time.Hour)) || !selection.Spans[0].End.IsZero() {
			t.Fatalf("selection = %#v, want the 24 hours before now", selection)
		}
	}

	empty := t.TempDir()
	selection, err := resolveJobsDefault(jobsSelection{Default: true}, []string{empty}, now)
	if err != nil {
		t.Fatal(err)
	}
	recent(t, selection)

	fresh := t.TempDir()
	started := now.Add(-30 * time.Hour)
	writeTestJobsRun(t, fresh, "demo", runID(started, 1), "job", started, now.Add(-20*time.Hour), 0)
	if selection, err = resolveJobsDefault(jobsSelection{Default: true}, []string{fresh}, now); err != nil {
		t.Fatal(err)
	}
	recent(t, selection)

	old := t.TempDir()
	// The earlier run ends last, 5 days ago at 18:03:20.
	longStart := now.Add(-8 * 24 * time.Hour)
	longEnd := time.Date(2026, 10, 24, 18, 3, 20, 0, time.UTC)
	writeTestJobsRun(t, old, "demo", runID(longStart, 1), "long-job", longStart, longEnd, 0)
	shortStart := now.Add(-6 * 24 * time.Hour)
	writeTestJobsRun(t, old, "other", runID(shortStart, 2), "short-job", shortStart, shortStart.Add(time.Hour), 0)
	if selection, err = resolveJobsDefault(jobsSelection{Default: true}, []string{old}, now); err != nil {
		t.Fatal(err)
	}
	to := time.Date(2026, 10, 24, 18, 4, 0, 0, time.UTC)
	if !selection.Latest || !selection.To.Equal(to) || !selection.From.Equal(to.Add(-24*time.Hour)) || len(selection.Spans) != 1 || !selection.Spans[0].End.Equal(to) {
		t.Fatalf("selection = %#v, want the 24 hours up to %v", selection, to)
	}
	if text := jobsScopeText(selection); text != "Unfinished jobs and jobs finished in the 24 hours up to "+joblist.FormatTimestamp(to)+", around the latest run" {
		t.Fatalf("subtitle = %q", text)
	}

	chosen := jobsSelection{Window: time.Hour, Spans: []joblist.Interval{{Start: now.Add(-time.Hour)}}}
	if selection, err = resolveJobsDefault(chosen, []string{old}, now); err != nil || selection.Latest || selection.Window != time.Hour {
		t.Fatalf("a chosen window = %#v, %v; want it kept", selection, err)
	}
}

// The bar draws every listed basedir's runs, or the chosen one's, ticks, and
// the selected window;
// dragging selects a range snapped to the hour in the default 7d view, a
// click selects the local day under it, dragging the selection moves it,
// presets go back to now while view buttons keep the bar's page, and ‹ and
// › page by the view's width, › disabled at now; each keeps the state
// directory and state choices.
func TestJobsRangeBarInBrowser(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	basedirs := []webBaseDir{{ID: "b1", Path: "/data/one", Current: true}, {ID: "b2", Path: "/data/two"}}
	if err := os.WriteFile(htmlPath, []byte(jobsHTML("/", nil, nil, jobsSelection{Window: 6 * time.Hour}, true, false, basedirs)), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM } = require('jsdom');
const hour = 3600e3, day = 24 * hour;
const fail = (...args) => { console.error(...args); process.exit(2); };
const now = Date.now();
const iso = time => new Date(time).toISOString().replace(/\.\d{3}Z$/, 'Z');
async function open(search) {
  const fetched = [];
  const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
    url: 'http://localhost/jobs/' + search,
    runScripts: 'dangerously',
    beforeParse(window) {
      // The page reads the same now, so its bar starts at now - 7d.
      window.Date.now = () => now;
      window.fetch = async url => {
        // The inbox's own polls are not the range bar's.
        if (String(url).startsWith('/api/notifications'))
          return { ok: true, json: async () => ({ entries: [], basedirs: {}, muted: { basedirs: [], projects: {} } }) };
        // Nor are the top bar's: launching, notes, and sticky notes.
        if (/^\/api\/(launchers|launches|notes|stickies)/.test(String(url)))
          return { ok: false, json: async () => ({}), text: async () => '' };
        fetched.push(url);
        return { ok: true, json: async () => ({ runs: [
          { basedir_id: 'b1', project_name: 'p', run_id: 'r1', lifecycle: 'finished', exit_code: 1, started_at: iso(now - 2 * day), ends_at: iso(now - 2 * day + hour) },
          { basedir_id: 'b2', project_name: 'q', run_id: 'r2', lifecycle: 'running', exit_code: null, started_at: iso(now - day), ends_at: iso(now) },
        ] }) };
      };
      window.HTMLElement.prototype.getBoundingClientRect = function () { return { left: 0, top: 0, width: 1000, height: 48 }; };
    },
  });
  await new Promise(resolve => setTimeout(resolve, 20));
  const { window } = dom;
  const visited = [];
  window.jobsNavigateTo = url => visited.push(decodeURIComponent(url));
  const document = window.document;
  const buttons = label => document.querySelector('.jobs-range-group[aria-label="' + label + '"]').querySelectorAll('button');
  const bar = document.querySelector('.jobs-range-bar');
  const pointer = (target, type, x) => target.dispatchEvent(new window.MouseEvent(type, { bubbles: true, button: 0, clientX: x }));
  return { window, document, visited, fetched, buttons, bar, pointer };
}
const param = (url, name) => new URL('http://localhost' + url).searchParams.get(name);
(async () => {
  let page = await open('');
  const presets = page.buttons('Window'), views = page.buttons('Bar width');
  if ([...presets].map(b => b.getAttribute('aria-pressed')).join() !== 'false,true,false') fail('presets', [...presets].map(b => b.textContent));
  if ([...views].map(b => b.getAttribute('aria-pressed')).join() !== 'false,true,false') fail('views');
  if (page.fetched.length !== 1 || param(page.fetched[0].replace(/^[^?]*/, '/x'), 'to') === null) fail('fetched', page.fetched);
  const runs = page.document.querySelectorAll('.jobs-range-run');
  if (runs.length !== 2 || !runs[0].classList.contains('tone-bad') || !runs[1].classList.contains('tone-run')) fail('runs', [...runs].map(r => r.outerHTML));
  if (page.document.querySelectorAll('.jobs-range-tick').length < 6) fail('ticks');
  const selection = page.document.querySelector('.jobs-range-selection');
  if (selection.hidden || Math.abs(parseFloat(selection.style.width) - 100 / 28) > 0.01) fail('window selection', selection.style.width);
  const later = page.document.querySelector('[aria-label="Later"]');
  if (!later.disabled) fail('later enabled at now');

  // Drag from 1/2 to 3/4 of the 7d bar: 3.5 to 5.25 days after its start.
  page.pointer(page.bar, 'pointerdown', 500);
  page.pointer(page.bar, 'pointermove', 750);
  page.pointer(page.bar, 'pointerup', 750);
  let url = page.visited.pop();
  let from = Date.parse(param(url, 'from')), to = Date.parse(param(url, 'to'));
  const start = now - 7 * day;
  if (from % hour || to % hour || Math.abs(from - (start + 3.5 * day)) > hour || Math.abs(to - (start + 5.25 * day)) > hour || param(url, 'window') !== null) fail('drag', url);
  // A click selects the local (here UTC) day under where it is released.
  page.pointer(page.bar, 'pointerdown', 500);
  page.pointer(page.bar, 'pointerup', 501);
  url = page.visited.pop();
  from = Date.parse(param(url, 'from'));
  to = Date.parse(param(url, 'to'));
  const clicked = start + 0.501 * 7 * day;
  if (from % day || to - from !== day || from > clicked || to <= clicked) fail('click', url);
  presets[0].click();
  views[2].click();
  page.document.querySelector('[aria-label="Earlier"]').click();
  const want = ['/jobs/?window=1h', '/jobs/?window=6h&view=30d'];
  if (JSON.stringify(page.visited.slice(0, 2)) !== JSON.stringify(want)) fail('buttons', page.visited, want);
  url = page.visited[2];
  if (param(url, 'window') !== '6h' || Math.abs(Date.parse(param(url, 'end')) - (now - 7 * day)) > 1000) fail('earlier', url);

  // One state directory chosen: its runs alone, and the choices are kept.
  const original = fs.readFileSync(process.argv[1], 'utf8');
  fs.writeFileSync(process.argv[1], original.replace('data-basedir-id=""', 'data-basedir-id="b2"'));
  page = await open('?basedir=b2&show=failed,running');
  const chosen = page.document.querySelectorAll('.jobs-range-run');
  if (chosen.length !== 1 || !chosen[0].classList.contains('tone-run')) fail('chosen runs', [...chosen].map(r => r.outerHTML));
  page.buttons('Window')[0].click();
  if (page.visited.pop() !== '/jobs/?basedir=b2&show=failed,running&window=1h') fail('choices kept', page.visited);
  fs.writeFileSync(process.argv[1], original);

  // A range opened from a link before the view is shown; moving it keeps its length.
  const linkFrom = now - 20 * day - (now % hour), linkTo = linkFrom + 2 * day;
  fs.writeFileSync(process.argv[1], fs.readFileSync(process.argv[1], 'utf8').replace('data-window="6h"', 'data-window="" data-from="' + iso(linkFrom) + '" data-to="' + iso(linkTo) + '"'));
  page = await open('?from=' + iso(linkFrom) + '&to=' + iso(linkTo));
  const shown = page.document.querySelector('.jobs-range-selection');
  if (shown.hidden || Math.abs(parseFloat(shown.style.left) - (5 / 7) * 100) > 0.01) fail('linked range', shown.hidden, shown.style.left);
  if (page.document.querySelector('[aria-label="Later"]').disabled) fail('later disabled before now');
  page.pointer(shown, 'pointerdown', 800);
  page.pointer(page.bar, 'pointermove', 700);
  page.pointer(page.bar, 'pointerup', 700);
  url = page.visited.pop();
  from = Date.parse(param(url, 'from'));
  to = Date.parse(param(url, 'to'));
  if (to - from !== 2 * day || Math.abs(from - (linkFrom - 0.7 * day)) > hour || Math.abs(Date.parse(param(url, 'end')) - linkTo) > 1000) fail('move', url);
  page.document.querySelector('[aria-label="Later"]').click();
  url = page.visited.pop();
  if (param(url, 'from') !== iso(linkFrom) || param(url, 'end') !== iso(linkTo + 7 * day)) fail('later', url);
  process.exit(0);
})().catch(error => fail(error));
`
	command := exec.Command("node", "-e", script, htmlPath)
	command.Env = append(os.Environ(), "TZ=UTC")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("range bar check failed: %v\n%s", err, output)
	}
}

// The page's state directory, state group, and grouping choices are read
// strictly: all or a registered ID, known groups, and cause; anything else,
// or a parameter given twice, is refused.
func TestParseJobsFilter(t *testing.T) {
	basedirs := []webBaseDir{{ID: "b1", Path: "/one"}, {ID: "b2", Path: "/two"}}
	parse := func(query, defaultID string) (jobsFilter, error) {
		values, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		return parseJobsFilter(values, basedirs, defaultID)
	}
	if filter, err := parse("", ""); err != nil || filter.BaseDirID != "" || filter.Groups != nil || filter.ByCause {
		t.Errorf("default filter = %+v, %v", filter, err)
	}
	if filter, err := parse("", "b2"); err != nil || filter.BaseDirID != "b2" {
		t.Errorf("mount default = %+v, %v", filter, err)
	}
	if filter, err := parse("basedir=all", "b2"); err != nil || filter.BaseDirID != "" {
		t.Errorf("basedir=all = %+v, %v", filter, err)
	}
	if filter, err := parse("basedir=b1&show=failed,running&group=cause", ""); err != nil || filter.BaseDirID != "b1" || strings.Join(filter.Groups, ",") != "failed,running" || !filter.ByCause {
		t.Errorf("full filter = %+v, %v", filter, err)
	}
	if filter, err := parse("show=running,failed,succeeded,other", ""); err != nil || filter.Groups != nil {
		t.Errorf("every group = %+v, %v, want all groups as none chosen", filter, err)
	}
	for _, query := range []string{"basedir=b9", "basedir=", "show=", "show=done", "show=failed&show=running", "group=host", "basedir=b1&basedir=b2"} {
		if _, err := parse(query, ""); err == nil {
			t.Errorf("parse(%q) succeeded, want an error", query)
		}
	}
}

// Across state directories the page names each row's, gives failed rows a
// Cause and a Since linking the newest run, groups them by cause when asked,
// names what could not be read, and shows the `rotari jobs` command for a
// window but none for a range.
func TestJobsPageAcrossBasedirsShowsCauseAndFollowup(t *testing.T) {
	basedirs := []webBaseDir{newWebBaseDir("b1", "/data/one/.rotari-state", true), newWebBaseDir("b2", "/data/two/.rotari-state", false)}
	rows := []joblist.Row{
		{State: "failed", BaseDir: "/data/two/.rotari-state", Project: "q", RunID: "r1", JobID: "j1", JobName: "train", AttemptID: "a1", Hosts: []string{"gpu12"},
			Failure: &joblist.Failure{Kind: "diagnosis", Cause: "CUDA OOM", Followup: joblist.Fixed, LatestRunID: "r2", LatestJobID: "j9"}},
		{State: "failed", BaseDir: "/data/one/.rotari-state", Project: "p", RunID: "r3", JobID: "j2", JobName: "eval", AttemptID: "a2", Hosts: []string{"gpu12"},
			Failure: &joblist.Failure{Kind: "error", Cause: "error", Followup: joblist.StillFailing, LatestRunID: "r3", LatestJobID: "j2"}},
		{State: "running", BaseDir: "/data/one/.rotari-state", Project: "p", RunID: "r4", JobID: "j3", JobName: "decode", AttemptID: "a3"},
	}
	view := jobsView{homePath: "/", rows: rows, selection: jobsSelection{Window: 6 * time.Hour}, live: true, basedirs: basedirs, problems: []string{"Jobs could not be listed for state directory /x: denied"}}
	page := jobsPage(livePage{}, view)
	for _, want := range []string{
		`<th data-sort="basedir">State directory</th>`,
		`<th data-sort="cause">Cause</th><th data-sort="since">Since</th>`,
		`href="/_basedir/b2/project/q/run/r1"`,
		`href="/project/p/run/r3"`,
		`<td class="jobs-cause-cell">CUDA OOM (rule)</td>`,
		`fixed in <a href="/_basedir/b2/project/q/run/r2">`,
		`>still failing</td>`,
		`Jobs could not be listed for state directory /x: denied`,
		`<input type="radio" name="basedir" value="all" checked><span class="jobs-basedir-all">All</span>`,
		`data-basedir-id=""`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not contain %q", want)
		}
	}
	if strings.Contains(page, `class="jobs-cause"`) {
		t.Error("rows are grouped by cause without being asked")
	}

	view.filter = jobsFilter{BaseDirID: "b2", Groups: []string{"failed"}, ByCause: true}
	view.selection = jobsSelection{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}
	page = jobsPage(livePage{}, view)
	if strings.Contains(page, `<th data-sort="basedir">`) {
		t.Error("one chosen state directory still has its column")
	}
	errorCause, ruleCause := strings.Index(page, `<h2 class="jobs-cause-title">error</h2>`), strings.Index(page, `<h2 class="jobs-cause-title">CUDA OOM (rule)</h2>`)
	if errorCause < 0 || ruleCause < 0 || errorCause > ruleCause {
		t.Errorf("cause groups missing or not still-failing first: error at %d, rule at %d", errorCause, ruleCause)
	}
	if !strings.Contains(page, `1 job, 1 fixed · on gpu12 ×1`) || !strings.Contains(page, `<h2 class="jobs-cause-title">Other jobs</h2>`) {
		t.Error("cause summary or the other jobs' section is missing")
	}
	if !strings.Contains(page, `data-basedir-id="b2"`) || !strings.Contains(page, `title="/data/two/.rotari-state"><input type="radio" name="basedir" value="b2" checked>`) {
		t.Error("the chosen state directory is not chosen on the bar and in the form")
	}

	view.rows = nil
	if page := jobsPage(livePage{}, view); !strings.Contains(page, "No failed jobs found.") {
		t.Error("an empty page does not name the chosen groups")
	}
}

// Changing a choice reloads the page with it, keeping the range: the shown
// groups as one show list (none when all are shown), grouping only while
// failed jobs are shown, and the last group checked cannot be cleared.
func TestJobsTableSortsElapsedByTimeInBrowser(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	var rows []joblist.Row
	for name, elapsed := range map[string]time.Duration{"hours": 2 * time.Hour, "minutes": 3 * time.Minute, "seconds": 42 * time.Second, "none": 0, "unknown": -1} {
		rows = append(rows, joblist.Row{State: "success", Project: "p", RunID: "r", JobName: name, RunTime: jobstatus.RunTime{Elapsed: elapsed}})
	}
	if err := os.WriteFile(htmlPath, []byte(jobsHTML("/", nil, rows, jobsSelection{}, false, false)), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM } = require('jsdom');
const { document } = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), { url: 'http://localhost/jobs/', runScripts: 'dangerously' }).window;
const header = document.querySelector('th[data-sort="elapsed"]');
const order = () => [...document.querySelectorAll('.jobs-table tbody tr')].map((row) => row.querySelector('a[href*="/run/"]').textContent);
header.click();
assert.deepEqual(order(), ['none', 'seconds', 'minutes', 'hours', 'unknown']);
header.click();
assert.deepEqual(order(), ['hours', 'minutes', 'seconds', 'none', 'unknown']);
process.exit(0);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("elapsed order: %v\n%s", err, output)
	}
}

func TestJobsFiltersInBrowser(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	basedirs := []webBaseDir{{ID: "b1", Path: "/data/one", Current: true}, {ID: "b2", Path: "/data/two"}}
	view := newJobsView("/", nil, nil, jobsSelection{From: time.Now().Add(-2 * time.Hour), To: time.Now().Add(-time.Hour)}, true, false, basedirs)
	view.filter = jobsFilter{Groups: []string{"failed"}, ByCause: true}
	if err := os.WriteFile(htmlPath, []byte(jobsPage(livePage{}, view)), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM } = require('jsdom');
const fail = (...args) => { console.error(...args); process.exit(2); };
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/jobs/?show=failed&group=cause&from=2026-12-01T00:00:00Z&to=2026-12-01T06:00:00Z',
  runScripts: 'dangerously',
  beforeParse(window) {
    window.fetch = async () => ({ ok: false, json: async () => ({ runs: [], entries: [] }), text: async () => '' });
  },
});
setTimeout(() => {
  const { window } = dom;
  const visited = [];
  window.jobsNavigateTo = url => visited.push(decodeURIComponent(url));
  const document = window.document;
  const box = value => document.querySelector('input[name="show"][value="' + value + '"]');
  const change = element => element.dispatchEvent(new window.Event('change', { bubbles: true }));
  // The last group checked stays checked and nothing reloads.
  box('failed').checked = false;
  change(box('failed'));
  if (!box('failed').checked || visited.length) fail('last group cleared', visited);
  box('running').checked = true;
  change(box('running'));
  const want = '/jobs/?from=2026-12-01T00:00:00Z&to=2026-12-01T06:00:00Z&basedir=all&show=running,failed&group=cause';
  if (visited.pop() !== want) fail('group added', visited, want);
  // The state directory menu shows each choice with its basedir icon, and
  // closed, the chosen one; a click outside or Escape closes it.
  const picker = document.querySelector('.jobs-basedir-picker');
  if (picker.querySelectorAll('.jobs-basedir-option svg.id-icon-basedir').length !== 2) fail('basedir choices have no icons', picker.innerHTML);
  if (picker.querySelector('summary').textContent !== 'All') fail('closed menu', picker.querySelector('summary').textContent);
  picker.open = true;
  document.body.dispatchEvent(new window.MouseEvent('click', { bubbles: true }));
  if (picker.open) fail('a click outside left the menu open');
  picker.open = true;
  picker.querySelector('input[value="b1"]').dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  if (picker.open) fail('Escape left the menu open');
  const radio = picker.querySelector('input[name="basedir"][value="b2"]');
  radio.checked = true;
  ['succeeded', 'other'].forEach(value => { box(value).checked = true; });
  change(radio);
  if (visited.pop() !== '/jobs/?from=2026-12-01T00:00:00Z&to=2026-12-01T06:00:00Z&basedir=b2&group=cause') fail('every group', visited);
  process.exit(0);
}, 30);
`
	command := exec.Command("node", "-e", script, htmlPath)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("filters check failed: %v\n%s", err, output)
	}
}

// The live page comes before its rows, with a loading mark where they go,
// and asks for them beside it: they arrive sortable and with the terminal's
// send buttons, and a failure to load them says why in their place.
func TestJobsPageLoadsItsRowsInBrowser(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	view := newJobsView("/", nil, nil, jobsSelection{}, true, false, []webBaseDir{{ID: "b1", Path: "/data/one", Current: true}})
	view.rowsURL = "rows?show=failed"
	page := filepath.Join(dir, "jobs.html")
	if err := os.WriteFile(page, []byte(jobsPage(livePage{terminal: true}, view)), 0o600); err != nil {
		t.Fatal(err)
	}
	view.rows = []joblist.Row{{State: "failed", Project: "p", RunID: "r", JobName: "decode", Command: "false", FullCommand: "false", AttemptID: "attempt-1"}}
	var rows strings.Builder
	writeJobsRows(&rows, view)
	fragment := filepath.Join(dir, "rows.html")
	if err := os.WriteFile(fragment, []byte(rows.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const fail = (...args) => { console.error(...args); process.exit(2); };
const load = (answer) => {
  const asked = [];
  let release;
  const held = new Promise(resolve => { release = resolve; });
  const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
    url: 'http://localhost/jobs/?show=failed',
    runScripts: 'dangerously',
    virtualConsole: new VirtualConsole(),
    beforeParse(window) {
      window.setInterval = () => 1;
      window.fetch = async url => {
        url = String(url);
        if (url.includes('rows?')) {
          const where = new window.URL(url, window.location.href);
          asked.push(where.pathname + where.search);
          await held;
          return answer();
        }
        return { ok: false, status: 404, json: async () => ({ runs: [], entries: [] }), text: async () => '' };
      };
    },
  });
  return { document: dom.window.document, asked, release };
};
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  const page = load(() => ({ ok: true, status: 200, text: async () => fs.readFileSync(process.argv[2], 'utf8') }));
  await wait(30);
  const rows = page.document.querySelector('.jobs-rows');
  if (!rows.querySelector('.page-loading') || rows.getAttribute('aria-busy') !== 'true') fail('no loading mark before the rows', rows.outerHTML);
  if (page.asked.length !== 1 || !page.asked[0].endsWith('/jobs/rows?show=failed')) fail('rows asked at', page.asked);
  page.release();
  await wait(30);
  if (rows.querySelector('.page-loading') || rows.hasAttribute('aria-busy') || !rows.textContent.includes('decode')) fail('rows not shown', rows.outerHTML);
  if (!rows.querySelector('th[data-sort]').textContent.endsWith(' ↕')) fail('rows cannot be sorted');
  if (!rows.querySelector('.jobs-copy.terminal-send')) fail('rows have no send buttons');
  const broken = load(() => ({ ok: false, status: 500, text: async () => 'listing failed\n' }));
  broken.release();
  await wait(30);
  const error = broken.document.querySelector('.jobs-rows .jobs-rows-error');
  if (!error || error.textContent !== 'Jobs could not be loaded: listing failed' || broken.document.querySelector('.jobs-rows .page-loading')) fail('failure not shown', broken.document.querySelector('.jobs-rows').outerHTML);
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, page, fragment).CombinedOutput(); err != nil {
		t.Fatalf("rows check failed: %v\n%s", err, output)
	}
}
