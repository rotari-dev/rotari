package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

const updateCheckButton = `id="update-check-button"`

// fakeReleases answers as GitHub's latest-release endpoint does, with the release it
// holds, and counts what it was asked.
type fakeReleases struct {
	server   *httptest.Server
	requests atomic.Int32
	status   atomic.Int32
	tag      atomic.Value
}

func newFakeReleases(t *testing.T, tag string) *fakeReleases {
	t.Helper()
	fake := &fakeReleases{}
	fake.status.Store(http.StatusOK)
	fake.tag.Store(tag)
	fake.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		fake.requests.Add(1)
		writer.WriteHeader(int(fake.status.Load()))
		tag := fake.tag.Load().(string)
		_ = json.NewEncoder(writer).Encode(map[string]string{
			"tag_name": tag,
			"html_url": "https://github.com/rotari-dev/rotari/releases/tag/" + tag,
		})
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

type updateAnswer struct {
	Outcome string `json:"outcome"`
	Current string `json:"current"`
	Latest  string `json:"latest"`
	URL     string `json:"url"`
	Error   string `json:"error"`
}

func checkForUpdates(t *testing.T, e *support.Env, web string) (int, updateAnswer) {
	t.Helper()
	got := e.HTTPGet(web + "/_server/update-check")
	var answer updateAnswer
	if err := json.Unmarshal([]byte(got.Body), &answer); err != nil {
		t.Fatalf("update check answered %d with %q, not JSON: %v", got.Status, got.Body, err)
	}
	return got.Status, answer
}

// TestWebUpdateCheck checks that the live server asks for the latest release only when
// Check for updates asks, compares it with the release version it was built as, and
// answers a failure as an error; read-only servers answer too, and a static export
// offers no check.
func TestWebUpdateCheck(t *testing.T) {
	covers(t, "WEB-67")
	release := filepath.Join(t.TempDir(), "rotari")
	if err := support.BuildReleaseRotari(release, "v0.1.33"); err != nil {
		t.Fatal(err)
	}

	t.Run("NewerRelease", func(t *testing.T) {
		fake := newFakeReleases(t, "v0.1.34")
		e := support.NewEnv(t)
		e.UseBinary(release)
		e.Setenv("ROTARI_UPDATE_CHECK_URL", fake.server.URL)
		web := e.StartWeb("--allow-control=false")
		for _, path := range []string{"/", "/jobs/"} {
			page := e.HTTPGet(web + path)
			if page.Status != http.StatusOK || !strings.Contains(page.Body, updateCheckButton) {
				t.Fatalf("%s: status %d, Check for updates offered: %v", path, page.Status, strings.Contains(page.Body, updateCheckButton))
			}
		}
		if got := fake.requests.Load(); got != 0 {
			t.Fatalf("opening pages asked for the latest release %d times, want 0", got)
		}
		status, answer := checkForUpdates(t, e, web)
		want := updateAnswer{Outcome: "update_available", Current: "v0.1.33", Latest: "v0.1.34", URL: "https://github.com/rotari-dev/rotari/releases/tag/v0.1.34"}
		if status != http.StatusOK || answer != want {
			t.Fatalf("update check = %d %+v, want 200 %+v", status, answer, want)
		}
		if got := fake.requests.Load(); got != 1 {
			t.Fatalf("one check asked %d times, want 1", got)
		}
		if got := e.HTTPDo(http.MethodPost, web+"/_server/update-check", map[string]string{"Content-Type": "application/json"}, "{}"); got.Status != http.StatusMethodNotAllowed {
			t.Fatalf("POST update check: status %d, want 405", got.Status)
		}
	})

	t.Run("SameRelease", func(t *testing.T) {
		fake := newFakeReleases(t, "v0.1.33")
		e := support.NewEnv(t)
		e.UseBinary(release)
		e.Setenv("ROTARI_UPDATE_CHECK_URL", fake.server.URL)
		web := e.StartWeb()
		if status, answer := checkForUpdates(t, e, web); status != http.StatusOK || answer.Outcome != "up_to_date" || answer.Latest != "v0.1.33" {
			t.Fatalf("update check = %d %+v, want 200 up_to_date v0.1.33", status, answer)
		}
	})

	t.Run("DevelopmentBuild", func(t *testing.T) {
		fake := newFakeReleases(t, "v0.1.34")
		e := support.NewEnv(t)
		e.Setenv("ROTARI_UPDATE_CHECK_URL", fake.server.URL)
		web := e.StartWeb()
		if status, answer := checkForUpdates(t, e, web); status != http.StatusOK || answer.Outcome != "unknown_current" || answer.Latest != "v0.1.34" {
			t.Fatalf("update check = %d %+v, want 200 unknown_current v0.1.34", status, answer)
		}
	})

	t.Run("FailureIsAnError", func(t *testing.T) {
		fake := newFakeReleases(t, "v0.1.34")
		fake.status.Store(http.StatusInternalServerError)
		e := support.NewEnv(t)
		e.UseBinary(release)
		e.Setenv("ROTARI_UPDATE_CHECK_URL", fake.server.URL)
		web := e.StartWeb()
		status, answer := checkForUpdates(t, e, web)
		if status != http.StatusBadGateway || answer.Outcome != "" || !strings.Contains(answer.Error, "500") {
			t.Fatalf("update check = %d %+v, want 502 with an error naming 500", status, answer)
		}
		// A failure is not kept: the next check asks again and can succeed.
		fake.status.Store(http.StatusOK)
		if status, answer := checkForUpdates(t, e, web); status != http.StatusOK || answer.Outcome != "update_available" {
			t.Fatalf("update check after a failure = %d %+v, want 200 update_available", status, answer)
		}
	})

	t.Run("MalformedReleaseIsAnError", func(t *testing.T) {
		fake := newFakeReleases(t, "nightly")
		e := support.NewEnv(t)
		e.UseBinary(release)
		e.Setenv("ROTARI_UPDATE_CHECK_URL", fake.server.URL)
		web := e.StartWeb()
		if status, answer := checkForUpdates(t, e, web); status != http.StatusBadGateway || !strings.Contains(answer.Error, "no release version") {
			t.Fatalf("update check = %d %+v, want 502 saying there is no release version", status, answer)
		}
	})

	t.Run("BadURLStopsTheServer", func(t *testing.T) {
		e := support.NewEnv(t)
		e.Setenv("ROTARI_UPDATE_CHECK_URL", "ftp://example.com/releases")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := e.Command("web", "--port", "0")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(stderr.String(), "ROTARI_UPDATE_CHECK_URL") {
				t.Fatalf("rotari web with a bad update check URL: %v, stderr %q; want a failure naming the variable", err, stderr.String())
			}
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			t.Fatal("rotari web served with a bad update check URL")
		}
	})

	t.Run("StaticExportOffersNone", func(t *testing.T) {
		e := support.NewEnv(t)
		e.UseBinary(release)
		export := filepath.Join(e.Root, "export")
		e.MustRotari("web", "--static-dir", export)
		page, err := os.ReadFile(filepath.Join(export, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(page), updateCheckButton) {
			t.Fatal("a static export offers Check for updates")
		}
	})
}
