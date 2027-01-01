package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

type runLinkAnswer struct {
	JobID     string `json:"job_id"`
	AttemptID string `json:"attempt_id"`
	Stream    string `json:"stream"`
	Line      int    `json:"line"`
	Jobs      int    `json:"jobs"`
	Context   string `json:"context"`
	logAddressAnswer
}

// runLinksOf asks for a run's links until its logs are searched.
func runLinksOf(t *testing.T, e *support.Env, base, project, run string) []runLinkAnswer {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; {
		got := api(e, http.MethodGet, base+"/api/run-links?"+url.Values{"project_name": {project}, "run_id": {run}}.Encode(), "")
		var answer struct {
			Links    []runLinkAnswer `json:"links"`
			Complete bool            `json:"complete"`
			Problem  string          `json:"problem"`
		}
		if err := json.Unmarshal([]byte(got.Body), &answer); got.Status != http.StatusOK || err != nil || answer.Problem != "" {
			t.Fatalf("run-links = %d %s", got.Status, got.Body)
		}
		if answer.Complete {
			return answer.Links
		}
		if time.Now().After(deadline) {
			t.Fatal("the logs were not searched in time")
		}
	}
}

// A run's links are the addresses in its jobs' logs: of either stream, of array tasks, of
// a carried job, and each with its line; one that several jobs print is there once.
func TestWebRunLinks(t *testing.T) {
	covers(t, "WEB-110")
	e := terminalEnv(t)
	_, port := portApp(t)
	local := fmt.Sprintf("http://127.0.0.1:%d/hello?token=x", port)
	id := func(arguments ...string) string {
		return support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", "p"}, arguments...)...))
	}
	first := id("--job-name", "first", "--", "sh", "-c", `printf 'start\nsee https://docs.example/a.\nsee https://docs.example/a\n'; echo "at $0"`, local)
	separate := id("--job-name", "separate", "--log-mode", "separate", "--", "sh", "-c", `echo https://docs.example/a; echo; echo "(https://wandb.ai/me/p/runs/abc)" >&2`)
	id("--job-name", "silent", "--", "true")
	failing := id("--job-name", "failing", "--", "sh", "-c", `echo http://localhost:1/; exit 1`)
	array := id("--job-name", "array", "--array", "1-2", "--", "sh", "-c", `echo "https://docs.example/task/$ROTARI_ARRAY_TASK_ID https://docs.example/a"`)
	e.Rotari("run", "-p", "p", "--quiet")
	run := e.LastRunID("p")
	base := e.StartWeb("--allow-terminal")
	type link struct {
		job, stream, address, kind string
		line, jobs                 int
		context                    string
	}
	want := []link{
		{first, "stdout", local, "port", 4, 1, "at …"},
		{first, "stdout", "https://docs.example/a", "web", 2, 4, "see …."},
		{separate, "stderr", "https://wandb.ai/me/p/runs/abc", "web", 1, 1, ""},
		{array + "-1", "stdout", "https://docs.example/task/1", "web", 1, 1, "… https://docs.example/a"},
		{array + "-2", "stdout", "https://docs.example/task/2", "web", 1, 1, "… https://docs.example/a"},
		{failing, "stdout", "http://localhost:1/", "closed", 1, 1, ""},
	}
	check := func(name, run string, want []link) []runLinkAnswer {
		t.Helper()
		answer := runLinksOf(t, e, base, "p", run)
		var got []link
		for _, item := range answer {
			got = append(got, link{item.JobID, item.Stream, item.Address, item.Kind, item.Line, item.Jobs, item.Context})
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s:\n got %v\nwant %v", name, got, want)
		}
		return answer
	}
	answer := check("the run", run, want)
	check("asked again", run, want)
	for _, item := range answer {
		// What the page shows is where the log has it.
		query := url.Values{"project_name": {"p"}, "run_id": {run}, "job_id": {item.JobID}, "attempt_id": {item.AttemptID}, "stream": {item.Stream}, "tail": {"1"}, "line": {fmt.Sprint(item.Line)}}
		if got := api(e, http.MethodGet, base+"/api/log?"+query.Encode(), ""); got.Status != http.StatusOK || !strings.Contains(got.Body, item.Address) {
			t.Errorf("line %d of %s = %d %q, want %s", item.Line, item.JobID, got.Status, got.Body, item.Address)
		}
	}

	// A retry runs the failed job alone; the others' logs are found through what it carries.
	e.Rotari("retry", "-p", "p", "--quiet")
	retried := e.LastRunID("p")
	if retried == run {
		t.Fatal("the retry made no run")
	}
	check("carried", retried, want)

	for name, query := range map[string]string{
		"no run":         "project_name=p",
		"an unknown run": "project_name=p&run_id=nope",
		"a path":         "project_name=p&run_id=..%2Fx",
	} {
		if got := api(e, http.MethodGet, base+"/api/run-links?"+query, ""); got.Status != http.StatusBadRequest {
			t.Errorf("%s = %d %s", name, got.Status, got.Body)
		}
	}
}

// The links of a running job appear as it prints them, never half of an address.
func TestWebRunLinksFollowARunningJob(t *testing.T) {
	covers(t, "WEB-110")
	e := terminalEnv(t)
	gate := t.TempDir() + "/go"
	e.MustRotari("add", "-p", "p", "--", "sh", "-c", `printf 'https://a.example/\nhttps://b.exam'; while [ ! -e "$0" ]; do sleep 0.05; done; echo ple/`, gate)
	e.MustRotari("run", "-p", "p", "--async", "--quiet")
	run := e.LastRunID("p")
	base := e.StartWeb()
	wait := func(want string) {
		t.Helper()
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			got := []string{}
			for _, link := range runLinksOf(t, e, base, "p", run) {
				got = append(got, fmt.Sprintf("%d %s", link.Line, link.Address))
			}
			if strings.Join(got, ", ") == want {
				return
			}
			if len(got) > 0 && !strings.HasPrefix(want, strings.Join(got, ", ")) || time.Now().After(deadline) {
				t.Fatalf("links = %q, want %q", got, want)
			}
		}
	}
	wait("1 https://a.example/")
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wait("1 https://a.example/, 2 https://b.example/")
}

// A log opens at a line, with what is before and after it, and says what it left out.
func TestWebLogAtALine(t *testing.T) {
	covers(t, "WEB-110")
	e := terminalEnv(t)
	job := support.AddedJobID(t, e.MustRotari("add", "-p", "p", "--", "sh", "-c", `i=1; while [ $i -le 1000 ]; do echo "n$i"; i=$((i+1)); done`))
	e.MustRotari("run", "-p", "p", "--quiet")
	base := e.StartWeb()
	query := url.Values{"project_name": {"p"}, "run_id": {e.LastRunID("p")}, "job_id": {job}, "tail": {"200"}}.Encode()
	for _, test := range []struct {
		line, index, before, first string
	}{
		{"1", "0", "801", "n1"}, {"40", "39", "801", "n1"}, {"500", "50", "352", "n450"}, {"1000", "198", "0", "n802"},
	} {
		request, err := http.NewRequest(http.MethodGet, base+"/api/log?"+query+"&line="+test.line, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Rotari-Token", launchToken)
		got, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(got.Body)
		_ = got.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(body), "\n")
		if got.StatusCode != http.StatusOK || len(lines) != 200 || lines[0] != test.first || got.Header.Get("X-Rotari-Log-Line") != test.index || got.Header.Get("X-Rotari-Log-Before") != test.before {
			t.Errorf("line %s = %d, %d lines from %q, index %s, before %s", test.line, got.StatusCode, len(lines), lines[0], got.Header.Get("X-Rotari-Log-Line"), got.Header.Get("X-Rotari-Log-Before"))
		}
	}
	// Parts end without a newline, so the page puts one between two of them.
	parts := strings.Split(query, "&tail=200")
	for before, want := range map[string]string{"1": "n999\nn1000", "3": "n997\nn998"} {
		if got := api(e, http.MethodGet, base+"/api/log?"+strings.Join(parts, "&tail=2")+"&before="+before, ""); got.Body != want {
			t.Errorf("before %s = %q, want %q", before, got.Body, want)
		}
	}
	for _, wrong := range []string{"&line=0", "&line=x", "&line=1002", "&line=5&before=0"} {
		if got := api(e, http.MethodGet, base+"/api/log?"+query+wrong, ""); got.Status != http.StatusBadRequest {
			t.Errorf("%s = %d", wrong, got.Status)
		}
	}
}

const runLinksBrowserCheck = `
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, port, run, picture } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
await withPage(cdp, base + '/_auth/login?next=' + encodeURIComponent('/project/p/run/' + run), { width: 1280, height: 900, settleMs: 200 }, async (page) => {
  const shoot = async (name) => {
    if (picture) writeFileSync(picture + name + '.png', Buffer.from((await page.send('Page.captureScreenshot')).data, 'base64'));
  };
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 15000; Date.now() < deadline; await sleep(100)) {
      try { if (await page.evaluate(expression)) return; } catch {}
    }
    await shoot('failed');
    throw new Error('timed out waiting for ' + what + ' at ' + await page.evaluate('location.href'));
  };
  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  const rows = '[...document.querySelectorAll(".run-links-list tbody tr")]';
  await until('the links', rows + '.length === 4 && document.querySelector(".run-links").offsetHeight > 0');
  await page.evaluate('document.querySelector(".run-links").scrollIntoView({ block: "center" })');
  await shoot('links');
  // The line opens the log there, marked and in view, with a way to the end.
  await page.evaluate(rows + '.find((row) => row.textContent.includes("docs.example")).cells[1].querySelector("button").click()');
  await until('the line', '(() => { const line = document.querySelector("#modal-log .log-line-shown"); const box = line?.getBoundingClientRect(); const log = document.querySelector("#modal-log").getBoundingClientRect(); return line?.textContent === "see https://docs.example/a" && box.top > log.top && box.bottom < log.bottom; })()');
  await shoot('line');
  await page.evaluate('document.querySelector("#modal-log .log-latest").click()');
  await until('the end of the log', 'document.querySelector("#modal-log").textContent.trimEnd().endsWith("line 1000") && !document.querySelector("#modal-log .log-latest")');
  await page.evaluate('closeOutputModal()');
  await until('the closed dialog', '!document.querySelector("#output-modal")?.open');
  // A port opens as from the log.
  await page.evaluate(rows + '[0].querySelector(".log-address").click()');
  await until('the tab', 'location.pathname === "/_views/" && document.querySelectorAll(".views-tab")[1]?.textContent.includes("Port ' + port + '")');
  await shoot('tab');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestRunLinksInBrowser opens, from a run page in a real browser, a link's line in the log
// and a link.
func TestRunLinksInBrowser(t *testing.T) {
	covers(t, "WEB-110")
	chrome, node, helper := browserCheckTools(t)
	e := terminalEnv(t)
	_, port := portApp(t)
	e.MustRotari("add", "-p", "p", "--job-name", "prepare", "--", "sh", "-c", `i=1; while [ $i -le 1000 ]; do if [ $i = 300 ]; then echo "see https://docs.example/a"; else echo "line $i"; fi; i=$((i+1)); done`)
	e.MustRotari("add", "-p", "p", "--job-name", "train", "--", "sh", "-c", `echo "View run at https://wandb.ai/me/p/runs/abc"; echo "see https://docs.example/a"`)
	e.MustRotari("add", "-p", "p", "--job-name", "serve", "--", "echo", fmt.Sprintf("Jupyter Server is running at: http://127.0.0.1:%d/hello?token=x", port))
	e.MustRotari("add", "-p", "p", "--job-name", "eval", "--", "sh", "-c", "echo 'TensorBoard 2.19.0 at http://localhost:1/ (Press CTRL+C to quit)'; exit 1")
	e.Rotari("run", "-p", "p", "--quiet")
	input, err := json.Marshal(map[string]any{"chrome": chrome, "base": e.StartWeb("--allow-terminal"), "token": launchToken, "port": port, "run": e.LastRunID("p"), "picture": os.Getenv("ROTARI_TEST_PORTS_PICTURE")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", runLinksBrowserCheck, helper, path).CombinedOutput()
	if err != nil {
		t.Fatalf("browser check: %v\n%s", err, output)
	}
	var result struct {
		Failures []string `json:"failures"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("browser check output: %v\n%s", err, output)
	}
	for _, failure := range result.Failures {
		t.Error(failure)
	}
}
