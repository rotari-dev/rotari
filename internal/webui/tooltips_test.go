package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each explanation is for something the pages have: a class, ID, or column renamed
// elsewhere would otherwise lose its explanation without a word.
func TestTooltipHelpNamesElementsThePagesHave(t *testing.T) {
	var sources strings.Builder
	for _, pattern := range []string{"assets/*.js", "assets/*.html", "*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v, %d files", pattern, err, len(files))
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") || strings.HasSuffix(file, "web_app_tooltips.js") {
				continue
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			sources.Write(data)
		}
	}
	pages := sources.String()
	_, catalogue, found := strings.Cut(webAppTooltipsJS, "const tooltipHelp = [")
	catalogue, _, ended := strings.Cut(catalogue, "\n];")
	if !found || !ended {
		t.Fatal("tooltipHelp not found")
	}
	selectors := regexp.MustCompile(`(?m)\[\s*(?:"([.#][^"]+)"|'(th\[data-sort="[^']+)'),`).FindAllStringSubmatch(catalogue, -1)
	if len(selectors) < 50 {
		t.Fatalf("found %d selectors, want the whole catalogue", len(selectors))
	}
	for _, match := range selectors {
		selector := match[1] + match[2]
		for _, name := range regexp.MustCompile(`[.#]([\w-]+)|data-sort="(\w+)"`).FindAllStringSubmatch(selector, -1) {
			has := regexp.MustCompile(`["' ]` + regexp.QuoteMeta(name[1]) + `["' ]`)
			if name[2] != "" {
				has = regexp.MustCompile(`data-sort="` + name[2] + `"|key: "` + name[2] + `"`)
			}
			if !has.MatchString(pages) {
				t.Errorf("no page has %s", selector)
			}
		}
	}
}

// A title is shown by the tooltip in place of the browser, and is back once the pointer
// leaves, also when the page changed it meanwhile; a disabled button gives its reason; and
// turning tooltips off leaves the titles alone.
func TestTooltipsShowTitlesAndExplanations(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	script := `
const { JSDOM } = require('jsdom');
const dom = new JSDOM('<input type="checkbox" id="tooltips-choice"><div title="row"><button id="plain" title="Copy <b>it</b>"></button><button id="untitled" class="cancel-run">Cancel run</button></div>' +
  '<button id="off" class="delete-run" disabled title="Running runs cannot be deleted">Delete run</button>' +
  '<span id="carried" class="status-pill">success (carried)</span><span id="verdict" class="status-pill">PASS</span><p id="bare">text</p>' +
  '<div class="terminal-viewport" title="link"><i id="screen"></i></div>', { url: 'http://localhost/', runScripts: 'outside-only' });
const { window } = dom;
const { document } = window;
window.Element.prototype.getClientRects = () => [{}];
window.eval(process.argv[1] + '\ninitTooltips();');
const at = (id) => document.getElementById(id);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const over = (id) => at(id).dispatchEvent(new window.MouseEvent('pointerover', { bubbles: true }));
const failures = [];
const check = (what, got, want) => { if (got !== want) failures.push(what + ': got ' + JSON.stringify(got) + ', want ' + JSON.stringify(want)); };
const shown = () => at('tooltip').hidden ? null : [...at('tooltip').children].map((line) => line.textContent).join(' | ');
(async () => {
  over('plain');
  check('title while held', at('plain').getAttribute('title'), '');
  check('name while held', at('plain').getAttribute('aria-label'), 'Copy <b>it</b>');
  check('at once', shown(), null);
  await sleep(500);
  check('title', shown(), 'Copy <b>it</b>');
  check('described', at('plain').getAttribute('aria-describedby'), 'tooltip');
  at('plain').title = 'Copied!';
  await sleep(0);
  check('changed title', shown(), 'Copied!');
  at('plain').title = 'Again';
  over('bare');
  check('hidden on leaving', shown(), null);
  check('title given back', at('plain').getAttribute('title'), 'Again');
  check('name given back', at('plain').hasAttribute('aria-label'), false);
  check('description taken back', at('plain').hasAttribute('aria-describedby'), false);
  over('untitled');
  await sleep(900);
  check('explanation', shown(), 'Cancel run | Stop the whole run and all of its unfinished jobs.');
  document.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  check('after Escape', shown(), null);
  over('off');
  check('no title left behind', at('untitled').hasAttribute('title'), false);
  await sleep(900);
  check('disabled', shown(), "Delete run | Delete this run's records and logs from the state directory. | Running runs cannot be deleted");
  over('carried');
  await sleep(900);
  check('carried', shown(), 'success (carried) | It finished with exit code 0. Carried: the result is from an earlier run, and the job did not run again.');
  over('verdict');
  await sleep(900);
  check('not a status', shown(), null);
  over('screen');
  check('terminal screen', document.querySelector('.terminal-viewport').title, 'link');
  at('tooltips-choice').checked = false;
  at('tooltips-choice').dispatchEvent(new window.Event('change'));
  over('plain');
  check('title when off', at('plain').title, 'Again');
  check('stored', window.localStorage.getItem('rotari-tooltips'), 'off');
  process.stdout.write(failures.join('\n'));
  process.exit(0);
})();
`
	output, err := exec.Command("node", "-e", script, `function statusBase(status) { return status.replace(/ \(.*\)$/, ""); }`+"\n"+webAppTooltipsJS).CombinedOutput()
	if err != nil || len(output) > 0 {
		t.Fatalf("%v\n%s", err, output)
	}
}
