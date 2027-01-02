package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Commit IDs open the commit, with a link to its website beside them where a
// remote has it and the website is known, but not in the Runs table. The
// viewer is asked about another website, and the answer stays in the browser
// and can be changed in the Settings menu.
func TestWebCommitLinksInPage(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const id = c => c.repeat(40);
const run = (n, source) => ({ run_id: 'run-' + n, lifecycle: 'finished', exit_code: 0, client_status: {}, started_at: '2027-01-01', sources: [{ root: '/w', vcs: 'git', commit_id: id(String(n)), ...source }], source_labels: ['git ' + String(n).repeat(12) + ' (clean) in /git ' + String(n).repeat(12)] });
const runs = [run(1, { dirty: true }), run(2), run(3, { vcs: 'jj', change_id: 'x'.repeat(32) }), run(4), run(5, { root: '/broken' })];
const project = { project_name: 'demo', _loaded: true, runs, run_order: [], queue: { commands: [] } };
const state = { base_dir: '/state', projects: [project] };
const github = 'https://github.com/o/r', own = 'https://gitlab.example.org/a/b/c';
const pages = { [id('1')]: { host: 'github.com', repository: github }, [id('2')]: null, [id('3')]: { host: 'github.com', repository: github, commit_id: id('a') }, [id('4')]: { host: 'gitlab.example.org', repository: own } };
const page_errors = [{ root: '/broken', error: 'no <b>git' }];
const graph = { repositories: [{ root: '/w', vcs: 'git', lanes: 1, rows: [
  { commit_id: id('4'), title: 'Tip', lane: 0, versions: [{ commit_id: id('4'), runs: [{ run_id: 'run-4' }] }] },
  { commit_id: id('b'), title: 'Between', lane: 0 },
  { commit_id: id('3'), title: 'Rewritten', lane: 0 },
], edges: [{ from: 0, to: 1, lane: 0 }] }], pages: { [id('4')]: pages[id('4')], [id('b')]: { host: 'github.com', repository: github } }, page_errors };
const asked = [], errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/project/demo', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async url => {
      asked.push(String(url));
      if (String(url).startsWith('/api/source-links')) return { ok: true, json: async () => ({ pages, page_errors }) };
      if (String(url).startsWith('/api/source-graph')) return { ok: true, json: async () => graph };
      return { ok: true, json: async () => state, text: async () => '{}' };
    };
  },
});
const settle = () => new Promise(resolve => setTimeout(resolve, 50));
setTimeout(async () => {
  try {
    const { window } = dom, { document } = window;
    await settle();
    const ref = (c, within = '.project-runs') => document.querySelector('#app ' + within + ' .commit-ref[data-commit="' + id(c) + '"]');
    const href = (...args) => ref(...args).querySelector('a')?.getAttribute('href');
    const links = () => asked.filter(url => url.startsWith('/api/source-links'));
    assert.deepEqual(links(), ['/api/source-links?project_name=demo']);
    const title = (...args) => ref(...args).querySelector('button').title;
    assert(!document.querySelector('.project-runs .commit-site'));
    assert.equal(ref('1').textContent, '1'.repeat(12));
    assert(title('1').includes('Show what the commit changed') && title('1').includes('The record does not show'));
    assert(title('2').includes('no remote of the repository has this commit'));
    assert(title('5').includes('could not be read: no <b>git'));

    document.querySelector('.source-graph .graphic-toggle').click();
    await settle();
    assert.equal(href('b', '.source-graph'), github + '/commit/' + id('b'));
    const site = ref('b', '.source-graph').querySelector('a');
    assert(site.textContent === '↗' && site.rel === 'noopener noreferrer' && site.target === '_blank');
    assert.equal(ref('3', '.source-graph').querySelector('a').getAttribute('href'), github + '/commit/' + id('a'));
    assert(ref('3', '.source-graph').querySelector('a').title.includes('opens aaaaaaaaaaaa'));
    assert(!ref('4', '.source-graph').querySelector('a'));
    assert(document.querySelector('.source-graph').textContent.includes('/broken could not be read: no <b>git'));
    const buttons = () => [...document.querySelectorAll('.commit-host-question button')];
    assert.deepEqual(buttons().map(button => button.textContent), ['GitLab', 'GitHub', 'No links']);
    buttons()[0].click();
    assert.equal(buttons().length, 0);
    assert.equal(href('4', '.source-graph'), own + '/-/commit/' + id('4'));
    assert.equal(window.localStorage.getItem('rotari-commit-hosts'), '{"gitlab.example.org":"gitlab"}');

    const choose = form => {
      const select = document.querySelector('#commit-hosts select');
      select.value = form;
      select.dispatchEvent(new window.Event('change'));
    };
    choose('github');
    assert.equal(href('4', '.source-graph'), own + '/commit/' + id('4'));
    choose('none');
    assert(!ref('4', '.source-graph').querySelector('a') && ref('4').querySelector('button') && buttons().length === 0);
    choose('');
    assert.equal(buttons().length, 3);
    assert.equal(document.querySelector('#commit-hosts').children.length, 0);

    // Drawing again keeps the links and asks nothing; a new run asks.
    window.render();
    assert.equal(href('b', '.source-graph'), github + '/commit/' + id('b'));
    await settle();
    assert.equal(links().length, 1);
    window.eval('state.projects[0]').runs.push(run(6));
    window.render();
    await settle();
    assert.equal(links().length, 2);

    // A run's page links the commit in its Source, and not the same digits in the path.
    window.history.pushState({}, '', '/project/demo/run/run-1');
    window.render();
    await settle();
    const refs = [...document.querySelectorAll('#summary .commit-ref')];
    assert.equal(refs.length, 1);
    assert.equal(refs[0].querySelector('a').href, github + '/commit/' + id('1'));
    assert.equal(refs[0].parentElement.textContent, runs[0].source_labels[0].replace(' (', '↗ ('));
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("commit links check failed: %v\n%s", err, output)
	}
}
