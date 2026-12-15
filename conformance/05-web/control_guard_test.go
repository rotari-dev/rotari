package web

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestWebRefusesCrossSiteStateChanges: with the default flags, a page on
// another site cannot set the notification command or change a queued job
// with a form or simple request (text/plain, no preflight), nor from a
// foreign Origin or a rebound Host, signed in or not; the checks come before
// the token, and a read-only server applies them too. The Web page's own
// requests, JSON from its origin, still work.
func TestWebRefusesCrossSiteStateChanges(t *testing.T) {
	covers(t, "WEB-83")
	e := support.NewEnv(t)
	if err := os.MkdirAll(e.Base, 0o700); err != nil {
		t.Fatal(err)
	}
	notifications := filepath.Join(e.Base, "notifications.toml")
	if err := os.WriteFile(notifications, []byte("[command]\nargv = [\"true\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	jobID := support.AddedJobID(t, e.MustRotari("add", "-p", "p1", "--job-name", "queued", "--", "true"))
	base := e.StartWeb()
	token := support.WebTokenFor(base)
	if token == "" {
		t.Fatal("StartWeb gave the default server no token")
	}
	serverURL, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	own := "http://" + serverURL.Host
	owned := filepath.Join(e.Root, "owned")
	setCommand := `{"settings":{},"change_command_argv":true,"command_argv":["touch",` + jsonString(owned) + `]}`
	change := `{"project_name":"p1","job_id":"` + jobID + `","set_job_name":"hijacked","command":["touch",` + jsonString(owned) + `]}`
	none := map[string]string{"X-Rotari-Token": ""}
	with := func(headers map[string]string, extra ...string) map[string]string {
		merged := map[string]string{}
		for name, value := range headers {
			merged[name] = value
		}
		for index := 0; index+1 < len(extra); index += 2 {
			merged[extra[index]] = extra[index+1]
		}
		return merged
	}
	for _, test := range []struct {
		name    string
		path    string
		headers map[string]string
		body    string
		want    int
	}{
		{"cross-site text/plain form sets the command", "/api/save-notification-config", with(none, "Origin", "http://attacker.example", "Content-Type", "text/plain"), setCommand, http.StatusForbidden},
		{"cross-site text/plain form changes a job", "/api/change", with(none, "Origin", "http://attacker.example", "Content-Type", "text/plain"), change, http.StatusForbidden},
		{"cross-site JSON with the token", "/api/save-notification-config", with(nil, "X-Rotari-Token", token, "Origin", "http://attacker.example", "Content-Type", "application/json"), setCommand, http.StatusForbidden},
		{"same-origin text/plain with the token", "/api/save-notification-config", with(nil, "X-Rotari-Token", token, "Origin", own, "Content-Type", "text/plain"), setCommand, http.StatusUnsupportedMediaType},
		{"same-origin form with the token", "/api/change", with(nil, "X-Rotari-Token", token, "Origin", own, "Content-Type", "application/x-www-form-urlencoded"), change, http.StatusUnsupportedMediaType},
		{"no Origin and no token", "/api/change", with(none, "Content-Type", "application/json"), change, http.StatusForbidden},
		{"rebound Host", "/api/change", with(nil, "X-Rotari-Token", token, "Host", "attacker.example:"+serverURL.Port(), "Origin", "http://attacker.example:"+serverURL.Port(), "Content-Type", "application/json"), change, http.StatusMisdirectedRequest},
		{"same-origin JSON without the token", "/api/change", with(none, "Origin", own, "Content-Type", "application/json"), change, http.StatusUnauthorized},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := e.HTTPDo(http.MethodPost, base+test.path, test.headers, test.body)
			if got.Status != test.want {
				t.Fatalf("POST %s = %d %s, want %d", test.path, got.Status, got.Body, test.want)
			}
		})
	}
	if data, err := os.ReadFile(notifications); err != nil || strings.Contains(string(data), "touch") {
		t.Fatalf("notifications.toml after refused requests = %q, %v", data, err)
	}
	if listed := e.MustRotari("show", "-p", "p1"); strings.Contains(listed.Stdout, "hijacked") {
		t.Fatalf("a refused request changed the queued job:\n%s", listed.Stdout)
	}

	// The page's own requests: JSON from its origin, signed in.
	page := map[string]string{"X-Rotari-Token": token, "Origin": own}
	if got := e.HTTPDo(http.MethodPost, base+"/api/change", page, `{"project_name":"p1","job_id":"`+jobID+`","set_job_name":"renamed","command":["true"]}`); got.Status != http.StatusOK {
		t.Fatalf("same-origin JSON change = %d %s", got.Status, got.Body)
	}
	if listed := e.MustRotari("show", "-p", "p1"); !strings.Contains(listed.Stdout, "renamed") {
		t.Fatalf("the page's change did not apply:\n%s", listed.Stdout)
	}

	// A read-only server has no token, but the same checks.
	readOnly := e.StartWeb("--allow-control=false", "--auth-token=")
	if got := e.HTTPDo(http.MethodPost, readOnly+"/api/history-search", map[string]string{"Origin": "http://attacker.example", "Content-Type": "text/plain"}, `{}`); got.Status != http.StatusForbidden {
		t.Fatalf("cross-site POST to a read-only server = %d %s, want 403", got.Status, got.Body)
	}
}

// TestWebControlRequiresATokenAndPrintsASignInURL: job control, on by
// default, requires a token on a loopback listener too; without one set,
// rotari web generates one and prints a URL that signs a browser in with it,
// and the redirect leaves the token behind. A configured token is never
// printed, and only a read-only server serves without one. rotari web
// --detach prints the URL once and keeps the token out of its log.
func TestWebControlRequiresATokenAndPrintsASignInURL(t *testing.T) {
	covers(t, "WEB-84")
	e := support.NewEnv(t).Without("ROTARI_WEB_AUTH_TOKEN")
	base, printed := startWebPrintingSignIn(t, e)
	signIn := regexp.MustCompile(`(?m)^  (http://\S+/_auth/login\?token=([0-9a-f]{32,}))$`).FindStringSubmatch(printed)
	if signIn == nil || !strings.HasPrefix(signIn[1], base+"/") || !strings.Contains(printed, "  "+signIn[2]+"\n") {
		t.Fatalf("no sign-in URL for %s with the generated token in:\n%s", base, printed)
	}
	if got := e.HTTPGet(base + "/api/state"); got.Status != http.StatusUnauthorized {
		t.Fatalf("GET /api/state without the token = %d, want 401", got.Status)
	}
	browser := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := browser.Get(signIn[1] + "&next=/api/state")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	cookies := response.Cookies()
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/api/state" || len(cookies) != 1 {
		t.Fatalf("opening the sign-in URL = %d to %q with cookies %v", response.StatusCode, response.Header.Get("Location"), cookies)
	}
	request, _ := http.NewRequest(http.MethodGet, base+"/api/state", nil)
	request.AddCookie(cookies[0])
	if response, err := browser.Do(request); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/state signed in = %v, %v", response, err)
	} else {
		_ = response.Body.Close()
	}
	if response, err := browser.Get(base + "/_auth/login?token=wrong"); err != nil || response.StatusCode != http.StatusUnauthorized || len(response.Cookies()) != 0 {
		t.Fatalf("a wrong token in the sign-in URL = %v, %v", response, err)
	} else {
		_ = response.Body.Close()
	}

	configured := e.WithVar("ROTARI_WEB_AUTH_TOKEN", "configured-secret-token")
	_, printed = startWebPrintingSignIn(t, configured)
	if strings.Contains(printed, "configured-secret-token") || !strings.Contains(printed, "configured token as the password") || !strings.Contains(printed, "/_auth/login?token=TOKEN") {
		t.Fatalf("configured-token notice:\n%s", printed)
	}

	readOnlyBase := e.StartWeb("--allow-control=false", "--auth-token=")
	if got := e.HTTPDo(http.MethodGet, readOnlyBase+"/api/state", map[string]string{"X-Rotari-Token": ""}, ""); got.Status != http.StatusOK {
		t.Fatalf("GET /api/state on a read-only server without a token = %d", got.Status)
	}

	detached := support.NewEnv(t).Without("ROTARI_WEB_AUTH_TOKEN")
	server, result := startDetached(t, detached)
	match := regexp.MustCompile(`(?m)^  (http://\S+/_auth/login\?token=([0-9a-f]{32,}))$`).FindStringSubmatch(result.Stderr)
	if match == nil || !strings.HasPrefix(match[1], server.url+"/") {
		t.Fatalf("--detach printed no sign-in URL for %s:\n%s", server.url, result)
	}
	if got := e.HTTPDo(http.MethodGet, server.url+"/api/state", map[string]string{"X-Rotari-Token": match[2]}, ""); got.Status != http.StatusOK {
		t.Fatalf("the detached server refused its printed token: %d", got.Status)
	}
	_, log := detachedFiles(t, detached)
	if data, err := os.ReadFile(log); err != nil || strings.Contains(string(data), match[2]) {
		t.Fatalf("the detached server's log holds the token or cannot be read: %v", err)
	}
}

// startWebPrintingSignIn starts rotari web and returns its URL and what it
// printed on stderr before listening.
func startWebPrintingSignIn(t *testing.T, e *support.Env) (string, string) {
	t.Helper()
	cmd := e.Command("web", "--port", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	printed := make(chan string, 1)
	go func() {
		var text strings.Builder
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			text.WriteString(scanner.Text() + "\n")
			if strings.Contains(scanner.Text(), "requires authentication") && !strings.HasSuffix(scanner.Text(), ":") {
				break
			}
			if strings.HasPrefix(scanner.Text(), "Set ROTARI_WEB_AUTH_TOKEN") {
				break
			}
		}
		printed <- text.String()
		_, _ = io.Copy(io.Discard, stderr)
	}()
	found := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if match := regexp.MustCompile(`listening at (http://\S+)`).FindStringSubmatch(scanner.Text()); match != nil {
				found <- match[1]
				return
			}
		}
	}()
	select {
	case address := <-found:
		select {
		case text := <-printed:
			return address, text
		case <-time.After(10 * time.Second):
			t.Fatal("rotari web printed no sign-in notice")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("rotari web did not report its address")
	}
	return "", ""
}

func jsonString(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}
