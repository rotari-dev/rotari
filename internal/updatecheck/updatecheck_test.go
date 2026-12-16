package updatecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func releaseServer(t *testing.T, status int, body string, requests *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if requests != nil {
			requests.Add(1)
		}
		if got := request.Header.Get("User-Agent"); !strings.HasPrefix(got, "rotari/") {
			t.Errorf("User-Agent = %q, want rotari/...", got)
		}
		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func newChecker(t *testing.T, current, releaseURL string) *Checker {
	t.Helper()
	checker, err := New(current, releaseURL)
	if err != nil {
		t.Fatal(err)
	}
	return checker
}

const latestRelease = `{"tag_name":"v0.1.34","html_url":"https://github.com/rotari-dev/rotari/releases/tag/v0.1.34","body":"ignored"}`

func TestCheckComparesWithTheLatestRelease(t *testing.T) {
	server := releaseServer(t, http.StatusOK, latestRelease, nil)
	for _, test := range []struct {
		current string
		want    Outcome
	}{
		{"v0.1.33", UpdateAvailable},
		{"v0.0.99", UpdateAvailable},
		{"v0.1.34-rc1", UpdateAvailable},
		{"v0.1.34", UpToDate},
		{"0.1.34", UpToDate},
		{"v0.1.35", UpToDate},
		{"v0.2.0", UpToDate},
		{"v1.0.0", UpToDate},
		{"dev", UnknownCurrent},
		{"", UnknownCurrent},
		{"v0.1", UnknownCurrent},
		{"v0.1.34+local", UnknownCurrent},
	} {
		t.Run(test.current, func(t *testing.T) {
			result, err := newChecker(t, test.current, server.URL).Check(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			want := Result{Outcome: test.want, Current: test.current, Latest: "v0.1.34", URL: "https://github.com/rotari-dev/rotari/releases/tag/v0.1.34"}
			if result != want {
				t.Fatalf("Check() = %+v, want %+v", result, want)
			}
		})
	}
}

func TestCheckReportsFailuresAsErrors(t *testing.T) {
	big := `{"tag_name":"v0.1.34","html_url":"https://github.com/x","pad":"` + strings.Repeat("x", maxBody) + `"}`
	for _, test := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"not found", http.StatusNotFound, `{}`, "404"},
		{"server error", http.StatusBadGateway, ``, "502"},
		{"not JSON", http.StatusOK, `<html>`, "not a release"},
		{"no tag", http.StatusOK, `{"html_url":"https://github.com/x"}`, "no release version"},
		{"bad tag", http.StatusOK, `{"tag_name":"nightly","html_url":"https://github.com/x"}`, `tag "nightly"`},
		{"tag without v", http.StatusOK, `{"tag_name":"0.1.34","html_url":"https://github.com/x"}`, "no release version"},
		{"long tag", http.StatusOK, `{"tag_name":"v1.2.3-` + strings.Repeat("a", 80) + `","html_url":"https://github.com/x"}`, "..."},
		{"script URL", http.StatusOK, `{"tag_name":"v0.1.34","html_url":"javascript:alert(1)"}`, "unusable page address"},
		{"relative URL", http.StatusOK, `{"tag_name":"v0.1.34","html_url":"/releases"}`, "unusable page address"},
		{"too large", http.StatusOK, big, "larger than"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := releaseServer(t, test.status, test.body, nil)
			result, err := newChecker(t, "v0.1.33", server.URL).Check(context.Background())
			if err == nil {
				t.Fatalf("Check() = %+v, want an error", result)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func TestCheckNamesARateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-RateLimit-Remaining", "0")
		writer.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	_, err := newChecker(t, "v0.1.33", server.URL).Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "request limit reached") {
		t.Fatalf("error = %v, want one naming the request limit", err)
	}
}

func TestCheckReportsAnUnreachableHost(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := server.URL
	server.Close()
	_, err := newChecker(t, "v0.1.33", address).Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "asking ") {
		t.Fatalf("error = %v, want one saying the host could not be asked", err)
	}
}

func TestCheckTimesOut(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	checker := newChecker(t, "v0.1.33", server.URL)
	checker.client.Timeout = 50 * time.Millisecond
	_, err := checker.Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no answer within") {
		t.Fatalf("error = %v, want a timeout", err)
	}
}

func TestCheckKeepsAnswersButNotFailures(t *testing.T) {
	var requests atomic.Int32
	status := http.StatusInternalServerError
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(latestRelease))
	}))
	defer server.Close()
	checker := newChecker(t, "v0.1.33", server.URL)
	now := time.Unix(1000, 0)
	checker.now = func() time.Time { return now }

	if _, err := checker.Check(context.Background()); err == nil {
		t.Fatal("first Check() succeeded, want the server's error")
	}
	status = http.StatusOK
	if _, err := checker.Check(context.Background()); err != nil {
		t.Fatalf("Check() after a failure = %v, want a new fetch", err)
	}
	if _, err := checker.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2 (the failure is not kept, the answer is)", got)
	}
	now = now.Add(cacheFor)
	if _, err := checker.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("requests = %d after the answer expired, want 3", got)
	}
}

func TestConcurrentChecksShareOneFetch(t *testing.T) {
	var requests atomic.Int32
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		<-release
		_, _ = writer.Write([]byte(latestRelease))
	}))
	defer server.Close()
	checker := newChecker(t, "v0.1.33", server.URL)
	var group sync.WaitGroup
	errs := make(chan error, 5)
	for range 5 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := checker.Check(context.Background())
			errs <- err
		}()
	}
	for requests.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestNewRejectsAnUnusableURL(t *testing.T) {
	for _, address := range []string{"ftp://example.com/x", "example.com/x", "file:///etc/passwd"} {
		if _, err := New("v0.1.33", address); err == nil {
			t.Errorf("New(%q) succeeded, want an error", address)
		}
	}
	checker, err := New("v0.1.33", "")
	if err != nil || checker.url != DefaultURL {
		t.Fatalf("New with no URL = %v, %v; want DefaultURL", checker, err)
	}
}

// TestCheckNamesASignInPage checks that a redirect to another host is not followed and
// is named without its query, and that an HTML answer is named as such, as a network's
// sign-in page answers.
func TestCheckNamesASignInPage(t *testing.T) {
	portal := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		t.Error("the redirect to another host was followed")
		writer.Header().Set("Content-Type", "text/html")
		_, _ = writer.Write([]byte("<html>sign in</html>"))
	}))
	defer portal.Close()
	redirecting := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, strings.Replace(portal.URL, "127.0.0.1", "localhost", 1)+"/php/uid.php?token=secret", http.StatusFound)
	}))
	defer redirecting.Close()
	_, err := newChecker(t, "v0.1.33", redirecting.URL).Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "redirected the request to http://localhost:") || !strings.Contains(err.Error(), "/php/uid.php;") || !strings.Contains(err.Error(), "sign-in page") {
		t.Fatalf("error = %v, want one naming the other host and path", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error %q shows the redirect's query", err)
	}

	sameHost := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/moved" {
			http.Redirect(writer, request, "/moved", http.StatusMovedPermanently)
			return
		}
		_, _ = writer.Write([]byte(latestRelease))
	}))
	defer sameHost.Close()
	if result, err := newChecker(t, "v0.1.33", sameHost.URL).Check(context.Background()); err != nil || result.Outcome != UpdateAvailable {
		t.Fatalf("a redirect within the host: %+v, %v; want it followed", result, err)
	}

	html := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write([]byte("<html>sign in</html>"))
	}))
	defer html.Close()
	_, err = newChecker(t, "v0.1.33", html.URL).Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "answered with text/html, not a release in JSON") {
		t.Fatalf("error = %v, want one naming the HTML answer", err)
	}
}

func TestReleaseNotesURLIsTheReleasePageOfAReleaseTag(t *testing.T) {
	if got, ok := ReleaseNotesURL("v0.1.37"); !ok || got != "https://github.com/rotari-dev/rotari/releases/tag/v0.1.37" {
		t.Errorf("ReleaseNotesURL(v0.1.37) = %q, %v", got, ok)
	}
	for _, version := range []string{"dev", "", "0.1.37", "v0.1", "v0.1.37-rc1", "v0.1.37/../x", "v0.1.37 ", "v" + strings.Repeat("1", 70) + ".0.0"} {
		if got, ok := ReleaseNotesURL(version); ok || got != "" {
			t.Errorf("ReleaseNotesURL(%q) = %q, %v; want none", version, got, ok)
		}
	}
}
