package webui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeStaticDemoApps(t *testing.T, apps ...staticDemoApp) string {
	t.Helper()
	data, err := json.Marshal(apps)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "apps.json")
	write(t, path, string(data))
	return path
}

// A demo copies a recorded app and opens it from the row of the artifact it is for,
// and from no other.
func TestStaticDemoOpensRecordedApps(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	f := newArtifactFixture(t)
	recorded := t.TempDir()
	write(t, filepath.Join(recorded, "index.html"), "<title>TensorBoard</title>")
	write(t, filepath.Join(recorded, "data", "runs"), "[]")
	demo := staticDemoSite(t, f.baseDir)
	demo.StaticArtifactContents = true
	demo.StaticDemoApps = writeStaticDemoApps(t, staticDemoApp{Name: "TensorBoard", Artifact: filepath.Join(f.work, "many"), Directory: recorded})
	outputDir := filepath.Join(t.TempDir(), "site")
	if err := demo.generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(outputDir, "apps", "0", "data", "runs")); err != nil || string(data) != "[]" {
		t.Errorf("the app's copy has data/runs %q, %v", data, err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const [output, runID] = process.argv.slice(1);
const run = '/project/default/run/' + runID + '/';
(async () => {
  const page = new JSDOM(fs.readFileSync(output + run + 'index.html', 'utf8'), {
    runScripts: 'dangerously', url: 'http://export.local/site' + run, virtualConsole: new VirtualConsole(),
    beforeParse(window) { window.setInterval = () => 1; window.Response = Response; window.matchMedia = () => ({ matches: false, addEventListener() {} }); window.eval(fs.readFileSync(output + '/static-recorded.js', 'utf8')); },
  }).window;
  await new Promise((resolve) => setTimeout(resolve, 300));
  await page.showArtifacts('default', runID, 'job-1', '');
  await new Promise((resolve) => setTimeout(resolve, 300));
  const links = [...page.document.querySelectorAll('a.launch-viewer')].filter((link) => link.dataset.view === 'TensorBoard');
  assert.deepEqual(links.map((link) => [link.textContent, link.getAttribute('href'), link.closest('.artifact-launchers').dataset.name]), [['TensorBoard', '/site/apps/0/', 'many']]);
  process.exit(0);
})().catch((error) => { console.error(error); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, outputDir, f.runID).CombinedOutput(); err != nil {
		t.Fatalf("the app's row: %v\n%s", err, output)
	}
}

// An app the demo could not open fails the export, and leaves the previous one.
func TestStaticDemoRejectsApps(t *testing.T) {
	f := newArtifactFixture(t)
	recorded := t.TempDir()
	write(t, filepath.Join(recorded, "index.html"), "")
	many := filepath.Join(f.work, "many")
	for name, test := range map[string]struct {
		app  staticDemoApp
		want string
	}{
		"no name":     {staticDemoApp{Artifact: many, Directory: recorded}, "has no name"},
		"no artifact": {staticDemoApp{Name: "A", Artifact: filepath.Join(f.work, "absent"), Directory: recorded}, "absent"},
		"no page":     {staticDemoApp{Name: "A", Artifact: many, Directory: t.TempDir()}, "index.html"},
		"not listed":  {staticDemoApp{Name: "A", Artifact: f.outside, Directory: recorded}, "no exported job lists"},
	} {
		t.Run(name, func(t *testing.T) {
			demo := staticDemoSite(t, f.baseDir)
			demo.StaticArtifactContents = true
			demo.StaticDemoApps = writeStaticDemoApps(t, test.app)
			outputDir := t.TempDir()
			write(t, filepath.Join(outputDir, "previous"), "")
			if err := demo.generateStaticWeb(outputDir); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %v, want one with %q", err, test.want)
			}
			if _, err := os.Stat(filepath.Join(outputDir, "previous")); err != nil {
				t.Errorf("the previous export is gone: %v", err)
			}
		})
	}
}
