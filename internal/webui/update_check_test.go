package webui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/updatecheck"
)

// TestUpdateCheckRoute checks GET /_server/update-check's answers, that read-only servers
// answer too, and that pages offer Check for updates only when the server has a check.
func TestUpdateCheckRoute(t *testing.T) {
	calls := 0
	var answer updatecheck.Result
	var failure error
	check := func(context.Context) (updatecheck.Result, error) {
		calls++
		return answer, failure
	}
	request := func(options Options, method string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		Handler(options).ServeHTTP(w, httptest.NewRequest(method, "http://localhost"+serverUpdateCheckPath, nil))
		return w
	}
	readOnly := testOptions(t.TempDir(), false)
	readOnly.UpdateCheck = check

	if w := request(testOptions(t.TempDir(), true), http.MethodGet); w.Code != http.StatusNotFound {
		t.Errorf("no check wired: status %d, want 404", w.Code)
	}
	if w := request(readOnly, http.MethodPost); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodGet {
		t.Errorf("POST: status %d, Allow %q; want 405 GET", w.Code, w.Header().Get("Allow"))
	}
	if calls != 0 {
		t.Fatalf("refused requests checked %d times", calls)
	}

	answer = updatecheck.Result{Outcome: updatecheck.UpdateAvailable, Current: "v0.1.33", Latest: "v0.1.34", URL: "https://github.com/r/releases/tag/v0.1.34"}
	w := request(readOnly, http.MethodGet)
	var got updatecheck.Result
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK || got != answer {
		t.Fatalf("read-only GET: status %d, %+v (%v); want 200 %+v", w.Code, got, err, answer)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", w.Header().Get("Cache-Control"))
	}

	failure = errors.New("asking api.github.com: no answer within 10s")
	w = request(readOnly, http.MethodGet)
	var failed struct {
		Error   string `json:"error"`
		Outcome string `json:"outcome"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &failed); err != nil || w.Code != http.StatusBadGateway || failed.Error != failure.Error() || failed.Outcome != "" {
		t.Fatalf("failed check: status %d, %s; want 502 with only the error", w.Code, w.Body)
	}

	about := About{Version: "rotari v0.1.33", Executable: "/opt/rotari"}
	for _, c := range []struct {
		name    string
		options Options
		want    bool
	}{
		{"with a check", Options{BaseDir: t.TempDir(), About: about, UpdateCheck: check}, true},
		{"without a check", Options{BaseDir: t.TempDir(), About: about}, false},
		{"without an About section", Options{BaseDir: t.TempDir(), UpdateCheck: check}, false},
	} {
		server := httptest.NewServer(Handler(c.options))
		for _, path := range []string{"/", "/jobs"} {
			response, err := http.Get(server.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			if got := strings.Contains(string(body), `id="update-check-button"`); got != c.want {
				t.Errorf("%s %s: Check for updates offered %v, want %v", c.name, path, got, c.want)
			}
		}
		server.Close()
	}
	if calls != 2 {
		t.Errorf("checks = %d, want 2 (pages never check)", calls)
	}
}
