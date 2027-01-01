package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Notes button counts the page's notes, asked for by its decoded key, and
// its dialog shows them as Markdown without running what they hold, sends each
// change with only what it changes, and keeps a form being filled in through
// a refresh. A refused change says why and keeps what was typed.
func TestNotesDialog(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "page.html")
	page := jobsPage(livePage{}, newJobsView("/", []string{"alpha"}, nil, jobsSelection{}, true, false))
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const at = '2026-10-10T09:00:00Z';
const note = { id: 'n1', title: 'LR sweep', text: '**best** is 0.1\n\n<img src=x onerror="window.hit=1">\n\n[x](javascript:window.hit=1)', created_at: at, updated_at: at, revision: 2 };
let notes = [note];
const changes = [], reads = [];
let refuse = '';
const ok = value => ({ ok: true, json: async () => value, text: async () => '' });
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/project/%E8%A9%95%E4%BE%A1/run/r1',
  runScripts: 'dangerously',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.confirm = () => true;
    window.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
    window.HTMLDialogElement.prototype.close = function () { this.open = false; this.dispatchEvent(new window.Event('close')); };
    window.fetch = async (url, options) => {
      url = String(url);
      if (!url.startsWith('/api/notes')) return { ok: false, json: async () => ({}), text: async () => '' };
      if (options && options.method && options.method !== 'GET') {
        changes.push([options.method, JSON.parse(options.body)]);
        if (refuse) return { ok: false, json: async () => ({}), text: async () => refuse };
        if (options.method === 'DELETE') notes = [];
        return ok({});
      }
      const query = new URL(url, 'http://localhost').searchParams;
      reads.push(url);
      if (query.get('id')) return ok({ note, revisions: [{ revision: 1, at, text: 'was <b>this</b>' }, { revision: 2, at, text: note.text }] });
      if (query.get('page')) return ok({ page: query.get('page'), notes });
      return ok({ pages: [{ page: 'project/評価/run/r1', notes }, { page: 'project/a b', notes: [{ ...note, id: 'n2', title: '', text: 'other' }] }] });
    };
  },
});
const fail = (...message) => { console.error(...message); process.exit(1); };
const wait = () => new Promise(resolve => setTimeout(resolve, 30));
(async () => {
  await wait();
  const { window } = dom, document = window.document;
  const dialog = document.getElementById('notes-dialog'), button = document.getElementById('notes-button');
  if (button.hidden || button.textContent !== 'Notes (1)') fail('button', button.outerHTML);
  if (reads.length !== 1 || new URL(reads[0], 'http://localhost').searchParams.get('page') !== 'project/評価/run/r1') fail('reads before the dialog opens', reads);
  button.click();
  const control = name => [...dialog.querySelectorAll('button')].find(item => item.textContent === name);
  const body = dialog.querySelector('.note-body');
  if (!dialog.open || !body.querySelector('strong') || body.querySelector('img') || body.querySelector('a[href^="javascript"]') || window.hit) fail('note', body.outerHTML);
  control('History').click();
  await wait();
  const history = dialog.querySelector('.note-revisions');
  if (history.querySelectorAll('details').length !== 1 || !history.textContent.includes('was <b>this</b>')) fail('history', history.outerHTML);

  control('Edit').click();
  const field = () => dialog.querySelector('textarea');
  if (field().value !== note.text) fail('form', field().value);
  field().value = 'typed';
  await window.eval('loadPageNotes()');
  if (!field() || field().value !== 'typed') fail('a refresh dropped what was typed');
  refuse = 'not now';
  dialog.querySelector('form').dispatchEvent(new window.Event('submit', { cancelable: true }));
  await wait();
  const problem = document.getElementById('notes-problem');
  if (problem.hidden || problem.textContent !== 'not now' || field().value !== 'typed') fail('refused', problem.outerHTML);
  refuse = '';
  dialog.querySelector('form').dispatchEvent(new window.Event('submit', { cancelable: true }));
  await wait();
  if (field() || !problem.hidden) fail('saved form stays');
  const sent = JSON.stringify(changes.at(-1));
  if (sent !== JSON.stringify(['PUT', { page: 'project/評価/run/r1', id: 'n1', title: 'LR sweep', text: 'typed' }])) fail('sent', sent);

  const others = document.getElementById('notes-others');
  others.open = true;
  others.dispatchEvent(new window.Event('toggle'));
  await wait();
  const links = [...others.querySelectorAll('a')];
  if (links.length !== 1 || !links[0].getAttribute('href').endsWith('/project/a%20b') || !links[0].textContent.includes('other')) fail('other pages', others.outerHTML);

  control('Remove').click();
  await wait();
  if (changes.at(-1)[0] !== 'DELETE' || button.textContent !== 'Notes (0)' || !dialog.textContent.includes('No notes on this page yet.')) fail('remove', button.textContent);
  if (errors.length) fail(errors.join('\n'));
  process.exit(0);
})().catch(fail);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("Notes dialog check failed: %v\n%s", err, output)
	}
}
