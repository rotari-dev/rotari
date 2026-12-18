package interfaces

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestBugReportNeverIncludesSecrets runs a failing job with a secret in its
// environment, a webhook URL in notifications.toml, and a Web auth token in
// the caller's environment, then checks the Markdown summary and every file
// of the bundle, with and without --no-redact.
func TestBugReportNeverIncludesSecrets(t *testing.T) {
	covers(t, "CLI-26", "WEB-35")
	const (
		webhook    = "https://hooks.example.com/services/conformance-webhook"
		token      = "conformance-web-token"
		jobSecret  = "conformance-job-secret"
		wrong      = "conformance-wrong-password"
		nextMarker = "/conformance-private-next"
		bearer     = "conformance-wrong-bearer"
	)
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "secrets", "--env", "API_TOKEN_VALUE="+jobSecret, "--", "sh", "-c", "echo failing-output; exit 3")
	if run := e.RotariRun("run", "-p", "secrets"); run.Code != 1 {
		t.Fatalf("run of a failing job: %s", run)
	}
	if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte("[webhook]\nurl = \""+webhook+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Setenv("ROTARI_WEB_AUTH_TOKEN", token)
	webAddress := e.StartWeb()
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"username": {token}, "password": {wrong}, "next": {nextMarker}}
	request, err := http.NewRequest(http.MethodPost, webAddress+"/_auth/login?query-secret", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", webAddress)
	request.Header.Set("User-Agent", "conformance-browser")
	if response, err := client.Do(request); err != nil {
		t.Fatal(err)
	} else {
		_ = response.Body.Close()
	}
	form = url.Values{"username": {"rotari"}, "password": {token}, "next": {nextMarker}}
	request, _ = http.NewRequest(http.MethodPost, webAddress+"/_auth/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", webAddress)
	request.Header.Set("User-Agent", "conformance-browser")
	if response, err := client.Do(request); err != nil {
		t.Fatal(err)
	} else {
		_ = response.Body.Close()
	}
	request, _ = http.NewRequest(http.MethodGet, webAddress+"/api/state", nil)
	request.Header.Set("Authorization", "Bearer "+bearer)
	if response, err := client.Do(request); err != nil {
		t.Fatal(err)
	} else {
		_ = response.Body.Close()
	}
	tablePath := filepath.Join(e.Root, "evidence.csv")
	if err := os.WriteFile(tablePath, []byte("value\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tableAddress := e.StartTableView(tablePath)
	form = url.Values{"username": {token}, "password": {wrong}, "next": {nextMarker}}
	request, _ = http.NewRequest(http.MethodPost, tableAddress+"/_auth/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", tableAddress)
	request.Header.Set("User-Agent", "conformance-browser")
	if response, err := client.Do(request); err != nil {
		t.Fatal(err)
	} else {
		_ = response.Body.Close()
	}
	webLog := filepath.Join(e.Master, "web-events.jsonl")
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, readErr := os.ReadFile(webLog)
		if readErr == nil && strings.Contains(string(data), `"event":"credential_rejected"`) && strings.Contains(string(data), `"command":"tableview"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Web evidence not written to %s: %v, %s", webLog, readErr, data)
		}
		time.Sleep(20 * time.Millisecond)
	}
	secrets := []string{webhook, token, jobSecret, wrong, nextMarker, bearer, "query-secret"}
	assertNoSecrets(t, "web event log", string(mustReadFile(t, webLog)), secrets)

	for _, variant := range []struct {
		name  string
		extra []string
	}{{name: "redacted"}, {name: "no-redact", extra: []string{"--no-redact"}}} {
		t.Run(variant.name, func(t *testing.T) {
			summary := e.MustRotari(append([]string{"bug-report", "-p", "secrets"}, variant.extra...)...).Stdout
			assertNoSecrets(t, "summary", summary, secrets)
			for _, want := range []string{"## Run ", "failing-output", "ROTARI_WEB_AUTH_TOKEN=[REDACTED]", "not checked for secrets", "## Web events", "sign_in", "Executable SHA-256:", "## Registered basedirs"} {
				if !strings.Contains(summary, want) {
					t.Fatalf("summary lacks %q:\n%s", want, summary)
				}
			}
			if keeps := strings.Contains(summary, e.Base); keeps != (variant.name == "no-redact") {
				t.Fatalf("summary contains the basedir: %v, want %v", keeps, variant.name == "no-redact")
			}

			bundle := filepath.Join(e.Root, variant.name+".tar.gz")
			e.MustRotari(append([]string{"bug-report", "-p", "secrets", "--output", bundle}, variant.extra...)...)
			files := readBugReportBundle(t, bundle)
			commandFound := false
			for name, data := range files {
				assertNoSecrets(t, name, data, secrets)
				if strings.HasSuffix(name, "/command.json") && strings.Contains(data, "API_TOKEN_VALUE=[REDACTED]") {
					commandFound = true
				}
			}
			if !commandFound {
				t.Fatalf("no command.json with the job's environment name kept and value replaced in %v", bundleNames(files))
			}
			if again := e.Rotari("bug-report", "-p", "secrets", "--output", bundle); again.Code == 0 {
				t.Fatalf("bug-report replaced an existing bundle: %s", again)
			}
		})
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertNoSecrets(t *testing.T, name, text string, secrets []string) {
	t.Helper()
	for _, secret := range secrets {
		if strings.Contains(text, secret) {
			t.Fatalf("%s contains %q", name, secret)
		}
	}
}

func readBugReportBundle(t *testing.T, path string) map[string]string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	archive := tar.NewReader(compressed)
	files := make(map[string]string)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(archive)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = string(data)
	}
}

func bundleNames(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	return names
}

// TestBugReportRedactsOnlyPaths runs a failing job and checks that its run's
// progress messages, which hold no paths, come through the bundle's path
// redaction unchanged: an escaped newline after "running:" or "Show:" in
// JSON is not a Windows drive path.
func TestBugReportRedactsOnlyPaths(t *testing.T) {
	covers(t, "CLI-26")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "paths", "--job-name", "bad", "--", "sh", "-c", "echo failing; exit 3")
	if run := e.RotariRun("run", "-p", "paths", "--quiet"); run.Code != 1 {
		t.Fatalf("run of a failing job: %s", run)
	}
	messages := func(data string) []string {
		var found []string
		for _, line := range strings.Split(strings.TrimSpace(data), "\n") {
			var event struct {
				Message string `json:"message"`
			}
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatalf("progress line %q: %v", line, err)
			}
			if event.Message != "" {
				found = append(found, event.Message)
			}
		}
		return found
	}
	recorded, err := filepath.Glob(filepath.Join(e.Base, "projects", "paths", "runs", "*", "progress.jsonl"))
	if err != nil || len(recorded) != 1 {
		t.Fatalf("progress.jsonl: %q, %v", recorded, err)
	}
	want := messages(string(mustReadFile(t, recorded[0])))
	if len(want) == 0 || !strings.Contains(strings.Join(want, "\n"), "Show") {
		t.Fatalf("recorded progress messages = %q, want ones with Show:", want)
	}
	bundle := filepath.Join(e.Root, "paths.tar.gz")
	e.MustRotari("bug-report", "-p", "paths", "--output", bundle)
	for name, data := range readBugReportBundle(t, bundle) {
		if strings.HasSuffix(name, "progress.jsonl") {
			if got := messages(data); !slices.Equal(got, want) {
				t.Fatalf("bundled progress messages = %q, want %q", got, want)
			}
			return
		}
	}
	t.Fatal("the bundle has no progress.jsonl")
}

// TestBugReportCollectsTheActiveRunAndItsCancels cancels one job of an active
// run, after an earlier run finished, and checks that the run's cancels.jsonl
// records the request and that bug-report without --run-id collects the
// active run, as show would show it, with that file.
func TestBugReportCollectsTheActiveRunAndItsCancels(t *testing.T) {
	covers(t, "CLI-26", "CAN-9")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "busy", "--", "true")
	if run := e.RotariRun("run", "-p", "busy", "--quiet"); run.Code != 0 {
		t.Fatalf("first run: %s", run)
	}
	active := e.StartRun("busy", 2, true)
	cancelled := active.Jobs[0]
	e.MustRotari("cancel", "-p", "busy", cancelled)

	data := mustReadFile(t, filepath.Join(e.Base, "projects", "busy", "runs", active.RunID, "cancels.jsonl"))
	var record struct {
		Source    string   `json:"source"`
		RunWide   bool     `json:"run_wide"`
		Requested []string `json:"requested"`
		Targets   []struct {
			JobID              string `json:"job_id"`
			LatestAttemptID    string `json:"latest_attempt_id"`
			LatestAttemptState string `json:"latest_attempt_state"`
			Action             string `json:"action"`
		} `json:"targets"`
		Error string `json:"error"`
	}
	if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) != 1 || json.Unmarshal([]byte(lines[0]), &record) != nil {
		t.Fatalf("cancels.jsonl = %s, want one record", data)
	}
	if record.Source != "cli" || record.RunWide || !slices.Equal(record.Requested, []string{cancelled}) ||
		len(record.Targets) != 1 || record.Targets[0].JobID != cancelled ||
		record.Targets[0].LatestAttemptID == "" || record.Targets[0].LatestAttemptState != "unfinished" ||
		record.Targets[0].Action != "executor" || record.Error != "" {
		t.Fatalf("cancel record = %+v, want the cli cancel of %s through its executor", record, cancelled)
	}

	bundle := filepath.Join(e.Root, "busy.tar.gz")
	e.MustRotari("bug-report", "-p", "busy", "--output", bundle)
	files := readBugReportBundle(t, bundle)
	summary := ""
	for name, content := range files {
		if strings.HasSuffix(name, "/README.md") || name == "README.md" {
			summary = content
		}
	}
	if !strings.Contains(summary, "## Run "+active.RunID) {
		t.Fatalf("summary does not collect the active run %s (files %v):\n%s", active.RunID, bundleNames(files), summary)
	}
	for name, content := range files {
		if strings.HasSuffix(name, "cancels.jsonl") {
			if !strings.Contains(content, cancelled) || !strings.Contains(content, `"latest_attempt_state":"unfinished"`) {
				t.Fatalf("bundled %s = %s, want the cancel of %s and its latest-attempt state", name, content, cancelled)
			}
			return
		}
	}
	t.Fatalf("the bundle has no cancels.jsonl: %v", bundleNames(files))
}
