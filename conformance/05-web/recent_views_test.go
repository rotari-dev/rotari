package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const recentViewsCheck = `
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const [base, token, otherID, alphaRun, betaRun] = process.argv.slice(1);
const key = 'rotari-recent-views';
const headers = { 'X-Rotari-Token': token };
let kept = null; // the browser's storage, carried from page to page
let betaIcon = '';
const errors = [];
const until = async (check, what) => {
  for (const deadline = Date.now() + 15000; Date.now() < deadline; ) {
    if (check()) return;
    await new Promise((resolve) => setTimeout(resolve, 30));
  }
  throw Error(what());
};
// visit opens a page as a browser would, waits for ready, and gives what check answers.
const visit = async (route, ready, check = () => {}) => {
  const response = await fetch(base + route, { headers });
  assert.equal(response.status, 200, route);
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', (error) => errors.push(route + ': ' + (error.stack || error)));
  const dom = new JSDOM(await response.text(), {
    url: base + route, runScripts: 'dangerously', virtualConsole,
    beforeParse(window) {
      window.Notification = undefined;
      window.fetch = (url, init = {}) =>
        fetch(new URL(String(url), base), { ...init, headers: { ...init.headers, ...headers } });
      if (kept !== null) window.localStorage.setItem(key, kept);
    },
  });
  const d = dom.window.document;
  await until(() => d.body.textContent.includes(ready) && (route.includes('jobs') || d.title !== 'rotari'),
    () => route + ' did not show ' + ready + ': ' + d.getElementById('app')?.textContent.slice(0, 300));
  await check(d, dom.window);
  kept = dom.window.localStorage.getItem(key);
  dom.window.close();
};
const links = (d) => [...d.querySelectorAll('.sidebar-recent')].map((link) => link.getAttribute('href'));
const crumb = (d, text) => until(() => d.querySelector('.crumb-here')?.textContent === text,
  () => 'page is ' + d.querySelector('.crumb-here')?.textContent + ', want ' + text);
const alpha = '/project/alpha';
const alphaRunPage = alpha + '/run/' + encodeURIComponent(alphaRun);
const betaRunPage = '/_basedir/' + otherID + '/project/beta/run/' + encodeURIComponent(betaRun);
(async () => {
  await visit('/search/', 'History search', (d) => {
    assert.equal(d.getElementById('sidebar-recent').hidden, true, 'shown with nothing to list');
  });
  await visit(alpha, 'alpha', async (d) => {
    await crumb(d, 'alpha');
    assert.deepEqual(links(d), [], 'the page shown is listed');
  });
  await visit(alphaRunPage, alphaRun, async (d) => {
    await crumb(d, alphaRun);
    assert.deepEqual(links(d), [alpha]);
  });
  await visit(betaRunPage, betaRun, async (d) => {
    await crumb(d, betaRun);
    assert.deepEqual(links(d), [alphaRunPage, alpha]);
    betaIcon = d.querySelector('.crumb-here .id-icon-run').outerHTML;
    assert.ok(d.querySelector('.sidebar-recent-basedir'), 'another basedir is not named');
  });
  // The run opened last is first on a page that is not listed itself, and on Recent jobs.
  for (const route of ['/search/', '/jobs/'])
    await visit(route, 'Recently viewed', (d) => {
      assert.deepEqual(links(d), [betaRunPage, alphaRunPage, alpha], route);
      assert.equal(d.getElementById('sidebar-recent').hidden, false);
      assert.equal(d.querySelector('.sidebar-recent-run').textContent, betaRun);
      assert.equal(d.querySelector('.sidebar-recent-age').textContent, 'now');
      assert.deepEqual([...d.querySelectorAll('.sidebar-recent')].map((link) => link.querySelectorAll('.id-icon-project').length + ',' + link.querySelectorAll('.id-icon-run').length),
        ['1,1', '1,1', '1,0'], route);
      // An icon is the one the page's breadcrumbs had.
      assert.equal(d.querySelector('.sidebar-recent .id-icon-run').outerHTML, betaIcon);
    });
  // Opened again, a page moves to the front and is listed once.
  await visit(alpha, 'alpha', (d) => crumb(d, 'alpha'));
  await visit('/usage/', 'Usage', (d) => assert.deepEqual(links(d), [alpha, betaRunPage, alphaRunPage]));

  // A page that does not exist is dropped, and so is not linked again.
  const [{ basedir }] = JSON.parse(kept);
  const entry = (project, at, id = basedir) => ({ basedir: id, project, run: '', name: '', at });
  kept = JSON.stringify([entry('gone', 5), ...JSON.parse(kept)]);
  await visit('/project/gone', 'Project not found', (d) => assert.deepEqual(links(d), [alpha, betaRunPage, alphaRunPage]));
  assert.ok(!kept.includes('gone'), kept);

  // Five are shown until all are, a basedir this server does not list has none, text is
  // not markup, and 30 are kept.
  const many = Array.from({ length: 40 }, (_, index) => entry(index ? 'p' + index : '<b>x</b>', 100 - index));
  kept = JSON.stringify([entry('elsewhere', 200, 'unlisted'), 7, { basedir }, ...many]);
  await visit('/search/', 'History search', (d) => {
    assert.equal(links(d).length, 5);
    assert.equal(links(d)[0], '/project/' + encodeURIComponent('<b>x</b>'));
    assert.equal(d.querySelector('.sidebar-recent b'), null);
    const more = d.querySelector('#sidebar-recent button');
    assert.equal(more.textContent, 'Show all (40)');
    more.click();
    assert.equal(links(d).length, 40);
    assert.equal(more.getAttribute('aria-expanded'), 'true');
    more.click();
    assert.equal(links(d).length, 5);
  });
  await visit(alphaRunPage, alphaRun, (d) => crumb(d, alphaRun));
  assert.equal(JSON.parse(kept).length, 30);
  assert.equal(JSON.parse(kept)[0].run, alphaRun);

  // Text that is not a list does not stop the page.
  kept = '{broken';
  await visit('/search/', 'History search', (d) => assert.deepEqual(links(d), []));
  assert.deepEqual(errors, []);
})().then(() => process.exit(0), (error) => { console.error(error); process.exit(1); });
`

const staticRecentViewsCheck = `
const assert = require('node:assert/strict');
const { JSDOM } = require('jsdom');
const kept = JSON.stringify([{ basedir: 'any', project: 'beta', run: '', name: '', at: 1 }]);
JSDOM.fromFile(process.argv[1], {
  // jsdom's window lacks the Response the export answers its own requests with.
  url: 'http://localhost' + process.argv[1], runScripts: 'dangerously',
  beforeParse(window) { Object.assign(window, { Response, Request, Headers }); window.localStorage.setItem('rotari-recent-views', kept); },
}).then(async (dom) => {
  const d = dom.window.document;
  for (const deadline = Date.now() + 15000; d.querySelector('.crumb-here')?.textContent !== 'alpha'; ) {
    assert.ok(Date.now() < deadline, d.body.textContent.slice(0, 300));
    await new Promise((resolve) => setTimeout(resolve, 30));
  }
  assert.equal(d.getElementById('sidebar-recent').hidden, true);
  assert.equal(dom.window.localStorage.getItem('rotari-recent-views'), kept);
}).then(() => process.exit(0), (error) => { console.error(error); process.exit(1); });
`

// The live sidebar lists the project and run pages last opened in the browser, on the
// application pages and Recent jobs, across basedirs.
func TestWebSidebarListsRecentlyViewedPages(t *testing.T) {
	covers(t, "WEB-99")
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	e := support.NewEnv(t)
	other := filepath.Join(e.Root, "other-state")
	e.MustRotari("add", "-p", "alpha", "--", "true")
	e.MustRotari("run", "-p", "alpha", "--quiet")
	e.MustRotari("add", "-b", other, "-p", "beta", "--", "true")
	e.MustRotari("run", "-b", other, "-p", "beta", "--quiet")
	// JSDOM has no ResizeObserver, which the terminal panel needs.
	base := e.StartWeb("--allow-terminal=false")
	var listed struct {
		Basedirs []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"basedirs"`
	}
	if err := json.Unmarshal([]byte(e.HTTPGet(base+"/api/basedirs").Body), &listed); err != nil {
		t.Fatal(err)
	}
	otherID := ""
	for _, entry := range listed.Basedirs {
		if !entry.Current {
			otherID = entry.ID
		}
	}
	latestRun := func(prefix, project string) string {
		t.Helper()
		var body struct {
			Runs []struct {
				RunID string `json:"run_id"`
			} `json:"runs"`
		}
		response := e.HTTPGet(base + prefix + "/api/project?project_name=" + project)
		if err := json.Unmarshal([]byte(response.Body), &body); err != nil || len(body.Runs) != 1 {
			t.Fatalf("runs of %s: %v, status %d: %s", project, err, response.Status, response.Body)
		}
		return body.Runs[0].RunID
	}
	output, err := exec.Command("node", "-e", recentViewsCheck, base, support.WebTokenFor(base), otherID,
		latestRun("", "alpha"), latestRun("/_basedir/"+otherID, "beta")).CombinedOutput()
	if err != nil {
		t.Fatalf("Recently viewed: %v\n%s", err, output)
	}

	export := filepath.Join(e.Root, "export")
	e.MustRotari("web", "--static-dir", export)
	jobs, err := os.ReadFile(filepath.Join(export, "jobs", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(jobs), "sidebar-recent-list") {
		t.Error("a static export's Recent jobs page has Recently viewed")
	}
	project := filepath.Join(export, "project", "alpha", "index.html")
	if output, err := exec.Command("node", "-e", staticRecentViewsCheck, project).CombinedOutput(); err != nil {
		t.Fatalf("static export: %v\n%s", err, output)
	}
}
