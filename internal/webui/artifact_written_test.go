package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
)

// writeWrittenFiles gives the fixture's job-1 attempt a listing of the files
// it wrote, data.csv and run.log, and a final result naming another job that
// also wrote data.csv.
func writeWrittenFiles(t *testing.T, f artifactFixture) {
	t.Helper()
	paths, err := stateinternal.ResolveProjectPaths(f.baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	attemptDir := filepath.Join(paths.RunsDir, f.runID, "job-1", "attempts", stateinternal.MakeAttemptID(f.runID, "job-1", 0))
	listing := filepath.Join(f.work, "run.log") + "\n" + filepath.Join(f.work, "data.csv") + "\n"
	if err := os.WriteFile(filepath.Join(attemptDir, stateinternal.WrittenFileName), []byte(listing), 0o644); err != nil {
		t.Fatal(err)
	}
	result := model.JobResult{ID: "job-1", MissingWritten: []string{"missing-<output>.csv"}, RequiredWrittenMissing: []string{"required-<output>.csv"}, WrittenOverlaps: []model.WrittenOverlap{{
		Kind: model.WrittenOverwrote, Project: "older", RunID: "20260901-000000-aaaaaaaa", JobID: "e72-id", JobName: "e72",
		AttemptID: "att_20260901-000000-aaaaaaaa-e72-id-0", Paths: []string{filepath.Join(f.work, "data.csv")}, PathCount: 1,
	}}, WrittenOverlapsOmitted: 4}
	if err := stateinternal.WriteJSON(filepath.Join(attemptDir, stateinternal.FinalResultFileName), result); err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(filepath.Join(attemptDir, model.OutputCheckFileName), model.OutputCheck{
		MissingExpected: []string{"missing-<output>.csv"}, MissingRequired: []string{"required-<output>.csv"},
	}); err != nil {
		t.Fatal(err)
	}
}

// TestArtifactListingServesWrittenFiles checks the files an attempt wrote:
// listed with their overlaps, previewable under the same roots as the
// candidates, and served as entries w0, w1.
func TestArtifactListingServesWrittenFiles(t *testing.T) {
	f := newArtifactFixture(t)
	writeWrittenFiles(t, f)
	options := testOptions(f.baseDir, false)
	recorder := httptest.NewRecorder()
	Handler(options).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/artifacts?project_name=default&run_id="+f.runID+"&job_id=job-1", nil))
	var listing webArtifactListing
	if err := json.Unmarshal(recorder.Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	written := listing.Written
	if written == nil || len(written.Entries) != 2 || written.Entries[0].DisplayPath != "data.csv" || len(written.Entries[0].Overlaps) != 1 ||
		len(written.Entries[1].Overlaps) != 0 || len(written.Overlaps) != 1 || written.Overlaps[0].JobName != "e72" || written.OverlapsOmitted != 4 ||
		len(written.MissingWritten) != 1 || written.MissingWritten[0] != "missing-<output>.csv" ||
		len(written.RequiredWrittenMissing) != 1 || written.RequiredWrittenMissing[0] != "required-<output>.csv" {
		t.Fatalf("written = %+v", written)
	}
	if len(listing.WrittenPreviewable) != 2 || !listing.WrittenPreviewable[0] || !listing.WrittenPreviewable[1] {
		t.Fatalf("written previewable = %v", listing.WrittenPreviewable)
	}
	served := f.get(t, options, "/api/artifact-file", "", url.Values{"entry": {"w0"}})
	if served.Code != http.StatusOK || served.Body.String() != "a,b\n1,2\n" {
		t.Fatalf("entry w0: %d %q", served.Code, served.Body.String())
	}
	if missing := f.get(t, options, "/api/artifact-file", "", url.Values{"entry": {"w2"}}); missing.Code == http.StatusOK {
		t.Fatalf("entry w2 served: %d", missing.Code)
	}
}

// TestWrittenFilesInBrowser loads the page in jsdom and checks the
// Artifacts list's "Written by this attempt" rows: the marked file names
// and links to the other job, and a written file opens like a candidate.
func TestWrittenFilesInBrowser(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	f := newArtifactFixture(t)
	writeWrittenFiles(t, f)
	server := httptest.NewServer(Handler(testOptions(f.baseDir, false)))
	defer server.Close()
	script := `
const { JSDOM, VirtualConsole } = require('jsdom');
const base = process.argv[1];
const runID = process.argv[2];
const fail = (code, detail) => { console.error(code, detail || ''); process.exit(1); };
const wait = (ms) => new Promise(resolve => setTimeout(resolve, ms));
const settle = async (check) => {
  const passes = () => { try { return !!check(); } catch { return false; } };
  for (let tries = 0; tries < 300 && !passes(); tries++) await wait(30);
};
(async () => {
  const html = await (await fetch(base + '/')).text();
  const dom = new JSDOM(html, {
    runScripts: 'dangerously', url: base + '/', virtualConsole: new VirtualConsole(),
    beforeParse(window) {
      window.fetch = (input, init) => fetch(new URL(String(input), base), init);
      window.setInterval = () => 1;
    },
  });
  const window = dom.window;
  const document = window.document;
  await settle(() => window.eval('state') !== undefined);
  const cells = window.runJobCells({project_name: 'default'}, {}, runID, {id: 'job-1', status: 'failed', result: {exit_code: 1, written_overlaps_omitted: 2, missing_written: ['missing-<output>.csv'], required_written_missing: ['required-<output>.csv']}});
  const exitCell = document.createElement('div');
  exitCell.innerHTML = cells.exit.html;
  if (!exitCell.textContent.includes('wrote nothing matching: missing-<output>.csv') || !exitCell.textContent.includes('required output missing: required-<output>.csv') || exitCell.querySelector('output')) fail('job table warning', cells.exit.html);
  if (!exitCell.textContent.includes("and 2 more jobs' attempts wrote files this attempt wrote")) fail('job table omitted overlaps', cells.exit.html);
  if (!cells.status.html.includes('failed')) fail('required output did not change status', cells.status.html);
  await window.showArtifacts('default', runID, 'job-1', '');
  const view = document.getElementById('artifact-view');
  const group = view.querySelector('.artifact-group');
  if (!group || !group.textContent.startsWith('Written by this attempt (2')) fail('group', group && group.textContent);
  const rows = [...view.querySelectorAll('.artifact-written')];
  if (rows.length !== 2) fail('written rows', rows.length);
  const marked = rows.filter(row => row.classList.contains('artifact-overwritten'));
  if (marked.length !== 1 || !marked[0].textContent.includes('data.csv') || !marked[0].textContent.includes('⚠ also by e72')) fail('marked row', marked.map(row => row.textContent));
  const link = marked[0].querySelector('a.written-overlap-link');
  if (!link || link.getAttribute('href') !== '/project/older/run/20260901-000000-aaaaaaaa?job_id=e72-id') fail('link', link && link.getAttribute('href'));
  const note = view.querySelector('.written-overlaps');
  if (!note || !note.textContent.includes('overwrote 1 file written by job e72 (project older') ||
      !note.textContent.includes('required output missing: required-<output>.csv')) fail('note', note && note.textContent);
  if (!note.textContent.includes('wrote nothing matching: missing-<output>.csv') || note.querySelector('output')) fail('missing expected output', note.innerHTML);
  if (!note.textContent.includes("and 4 more jobs' attempts wrote files this attempt wrote")) fail('omitted overlaps', note.textContent);
  if (!window.eval('selectedOutput').includes("! and 4 more jobs' attempts")) fail('copied omitted overlaps', window.eval('selectedOutput'));
  if (!window.eval('selectedOutput').includes('wrote nothing matching: missing-<output>.csv')) fail('copied missing output', window.eval('selectedOutput'));
  if (!window.eval('selectedOutput').includes('Written by this attempt: 2')) fail('copied text', window.eval('selectedOutput'));
  window.HTMLElement.prototype.scrollIntoView = () => {};
  await window.openArtifact('w0', '', 'file');
  await settle(() => document.querySelector('.artifact-preview-title'));
  const title = document.querySelector('.artifact-preview-title');
  if (!title || !title.textContent.startsWith('data.csv')) fail('preview', title && title.textContent);
})().catch(error => fail('error', error.stack));
`
	command := exec.Command("node", "-e", script, server.URL, f.runID)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("written files in browser: %v\n%s", err, output)
	}
}
