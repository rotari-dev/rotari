package web

import (
	"os/exec"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestTableViewerArrangesColumns runs the binary's page in jsdom, which lays
// nothing out: each header reports a box 100 px wide in the order shown, and
// the drag is pointer events at those places.
func TestTableViewerArrangesColumns(t *testing.T) {
	covers(t, "WEB-66")
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	e := support.NewEnv(t)
	address := e.StartTableView(writeRowsTable(t, e.Root, 3))
	script := `
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const fail = (...detail) => { console.error(...detail, errors.join('\n')); process.exit(1); };
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const open = async fragment => {
  const dom = await JSDOM.fromURL(process.argv[1] + fragment, {
    runScripts: 'dangerously', resources: 'usable', virtualConsole,
    beforeParse(window) {
      window.fetch = (input, init) => fetch(new URL(String(input), window.location.href), init);
    },
  });
  const window = dom.window, document = window.document;
  const until = async (what, check) => {
    for (const deadline = Date.now() + 15000; Date.now() < deadline; await wait(30)) {
      if (check()) return;
    }
    fail('timed out waiting for', what, document.getElementById('tv-table').outerHTML);
  };
  const cells = () => [...document.querySelectorAll('#tv-table thead tr:first-child th[data-column]')];
  const name = cell => cell.querySelector('.tv-sort').textContent.replace(/ [▲▼]$/, '');
  window.HTMLTableCellElement.prototype.getBoundingClientRect = function () {
    const at = cells().indexOf(this);
    return { left: at * 100, right: at * 100 + 100, width: 100, top: 0, bottom: 20, height: 20 };
  };
  await until('rows', () => document.querySelectorAll('#tv-table tbody tr').length === 3);
  return {
    window, document, until,
    headers: () => cells().map(name),
    header: wanted => cells().find(cell => name(cell) === wanted),
    fragment: () => new window.URLSearchParams(window.location.hash.slice(1)),
    press: key => document.body.dispatchEvent(new window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })),
    framed: () => (document.querySelector('#tv-table td.tv-cell-current') || { dataset: {} }).dataset.column,
    pointer: (target, type, clientX) => target.dispatchEvent(new window.MouseEvent(type, { bubbles: true, cancelable: true, button: 0, clientX })),
  };
};
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
(async () => {
  const page = await open('');
  const { window, document, headers, header, fragment, press, framed, pointer } = page;
  if (!same(headers(), ['id', 'ref', 'hyp'])) fail('headers', headers());

  // × hides a column, and the URL keeps the layout.
  header('id').querySelector('.tv-hide-column').click();
  if (!same(headers(), ['ref', 'hyp'])) fail('hidden', headers());
  if (fragment().get('cols') !== '1,2') fail('cols', window.location.hash);
  if (!document.querySelector('#tv-columns summary').textContent.includes('1 hidden')) fail('menu summary');

  // A dragged header moves its column; dropping it does not sort.
  pointer(header('hyp').querySelector('.tv-sort'), 'pointerdown', 150);
  pointer(window, 'pointermove', 10);
  pointer(window, 'pointerup', 10);
  header('hyp').querySelector('.tv-sort').click();
  if (!same(headers(), ['hyp', 'ref'])) fail('dragged', headers());
  if (fragment().get('cols') !== '2,1') fail('cols after the drag', window.location.hash);
  await wait(50);
  if (fragment().has('sort')) fail('the drop sorted', window.location.hash);

  // ← and → walk the shown columns in the order shown.
  press('ArrowDown');
  if (framed() !== '2') fail('frame starts on the first shown file', framed());
  press('ArrowRight');
  if (framed() !== '1') fail('ArrowRight', framed());
  press('ArrowRight');
  if (framed() !== '1') fail('past the last', framed());

  // Open row lays out the files in the order shown.
  document.querySelector('#tv-table tr[data-number="1"] .tv-open-row').click();
  const panes = () => [...document.querySelectorAll('.tv-pane .tv-tab-view strong')].map(strong => strong.textContent);
  await page.until('panes', () => same(panes(), ['hyp-1.wav', 'ref-1.wav']));

  // Describe follows the layout.
  document.querySelector('.tv-describe-toggle').click();
  await page.until('describe', () => document.querySelector('#tv-table tr.tv-describe'));
  const width = document.querySelector('#tv-table thead tr').children.length;
  for (const line of document.querySelectorAll('#tv-table tr.tv-describe:not(:first-child)'))
    if (line.children.length !== width) fail('describe width', line.outerHTML);

  // Export rows writes every column in the file's order.
  const exported = await (await fetch(new URL(document.querySelector('a.tv-export').href, window.location.href))).text();
  if (exported.split('\n')[0] !== 'id,ref,hyp') fail('export header', exported);

  // Show all brings the hidden column back in its place.
  document.querySelector('#tv-columns button[data-focus="show-all"]').click();
  if (!same(headers(), ['id', 'hyp', 'ref'])) fail('show all', headers());
  document.querySelector('#tv-columns button[data-focus="reset"]').click();
  if (!same(headers(), ['id', 'ref', 'hyp']) || fragment().has('cols')) fail('reset', headers(), window.location.hash);
  window.close();

  // A layout from the URL leaves out what does not fit, and keeps one column.
  const shared = await open('#cols=2,9,2');
  if (!same(shared.headers(), ['hyp'])) fail('shared layout', shared.headers());
  if (!shared.header('hyp').querySelector('.tv-hide-column').disabled) fail('last column can be hidden');
  if (errors.length) fail('page errors');
  shared.window.close();
})().catch(error => fail(error.stack));
`
	if output, err := exec.Command("node", "-e", script, address).CombinedOutput(); err != nil {
		t.Fatalf("browser check: %v\n%s", err, output)
	}
}
