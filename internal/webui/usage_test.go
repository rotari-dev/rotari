package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
)

func TestParseUsageRequestRejectsInvalidQueries(t *testing.T) {
	parsed, err := parseUsageRequest(url.Values{"by": {"project", "script"}, "since": {"7d"}, "success": {"true"}, "attempts": {"1"}, "basedir": {"b1"}, "project": {"asr"}, "run": {"run-1"}, "refresh": {"true"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(parsed.options.By, ",") != "project,script" || parsed.window.Text != "7d" || parsed.window.Since != 7*24*time.Hour ||
		!parsed.options.SuccessOnly || !parsed.options.Attempts || parsed.options.Estimate || parsed.basedir != "b1" || parsed.project != "asr" || parsed.runID != "run-1" || parsed.window.RunID != "run-1" || parsed.window.WholeRun || !parsed.refresh {
		t.Fatalf("parsed = %+v", parsed)
	}
	if parsed, err := parseUsageRequest(url.Values{"by": {"project"}}); err != nil || parsed.window.Text != "30d" {
		t.Fatalf("default window = %+v, %v; want 30d", parsed.window, err)
	}
	if parsed, err := parseUsageRequest(url.Values{"by": {"job-id"}, "project": {"asr"}, "run": {"old-run"}}); err != nil ||
		!parsed.window.WholeRun || parsed.window.RunID != "old-run" || parsed.window.Text != "whole run" {
		t.Fatalf("run default window = %+v, %v; want whole run", parsed.window, err)
	}
	for query, want := range map[string]string{
		"":                                   "at least one --by key is required",
		"by=project&color=red":               `unknown parameter "color"`,
		"by=project&since=7d&since=30d":      "since is given more than once",
		"by=project&since=":                  `invalid since duration ""`,
		"by=project&since=soon":              `invalid since duration "soon"`,
		"by=project&success=maybe":           `success must be true or false, not "maybe"`,
		"by=project&refresh=yes":             `refresh must be true or false, not "yes"`,
		"by=project&project=":                "project must not be empty",
		"by=project&by=project":              `--by key "project" is given more than once`,
		"by=bad%20key":                       `invalid --by key "bad key"`,
		"by=project&estimate=true":           "duration estimates require exactly one --by script",
		"by=script&by=stage&estimate=1":      "duration estimates require exactly one --by script",
		"by=project&attempts=true&by=":       `invalid --by key ""`,
		"by=project&basedir=a&basedir=b":     "basedir is given more than once",
		"by=project&run=":                    "run must not be empty",
		"by=project&run=old-run":             "run requires project",
		"by=project&project=asr&run=x&run=y": "run is given more than once",
	} {
		values, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parseUsageRequest(values); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseUsageRequest(%q) error = %v, want %q", query, err, want)
		}
	}
}

// The cache answers a key from one computation for a minute, waits for one
// in progress, computes again on refresh or once the minute is over, and
// does not keep a failure.
func TestUsageCacheReusesRefreshesAndExpires(t *testing.T) {
	cache := newUsageCache()
	clock := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	cache.now = func() time.Time { return clock }
	computed := 0
	load := func(refresh bool) (any, time.Time) {
		t.Helper()
		value, at, err := cache.load("k", refresh, func(now time.Time) (any, error) {
			computed++
			return computed, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return value, at
	}
	start := clock
	if value, at := load(false); value != 1 || !at.Equal(start) {
		t.Fatalf("first load = %v at %v", value, at)
	}
	clock = clock.Add(59 * time.Second)
	if value, at := load(false); value != 1 || !at.Equal(start) {
		t.Fatalf("load within the minute = %v at %v, want the first computation", value, at)
	}
	if value, at := load(true); value != 2 || !at.Equal(clock) {
		t.Fatalf("refresh = %v at %v, want a new computation now", value, at)
	}
	clock = clock.Add(usageCacheTTL)
	if value, _ := load(false); value != 3 {
		t.Fatalf("load after the minute = %v, want a new computation", value)
	}

	failure := errors.New("unreadable")
	if _, _, err := cache.load("bad", false, func(time.Time) (any, error) { return nil, failure }); !errors.Is(err, failure) {
		t.Fatalf("failed load error = %v", err)
	}
	if value, _, err := cache.load("bad", false, func(time.Time) (any, error) { return "ok", nil }); err != nil || value != "ok" {
		t.Fatalf("load after a failure = %v, %v; want a new computation", value, err)
	}

	release := make(chan struct{})
	started := make(chan struct{})
	first := make(chan any)
	go func() {
		value, _, _ := cache.load("slow", false, func(time.Time) (any, error) {
			close(started)
			<-release
			return "slow", nil
		})
		first <- value
	}()
	<-started
	// load reads the clock under its lock, just before it looks the key up.
	entered := make(chan struct{})
	cache.now = func() time.Time { close(entered); return clock }
	second := make(chan any)
	go func() {
		value, _, _ := cache.load("slow", true, func(time.Time) (any, error) { return "again", nil })
		second <- value
	}()
	<-entered
	close(release)
	if value := <-first; value != "slow" {
		t.Fatalf("first concurrent load = %v", value)
	}
	if value := <-second; value != "slow" {
		t.Fatalf("a refresh during a computation = %v, want to wait for it", value)
	}
}

func TestUsageAPI(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "asr")
	if err != nil {
		t.Fatal(err)
	}
	if err := stateinternal.WriteJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	handler := Handler(testOptions(baseDir, false))
	response := serveWebGet(t, handler, "/api/usage?by=project&basedir="+basedirID(baseDir))
	if response.Code != http.StatusOK {
		t.Fatalf("GET /api/usage = %d %s", response.Code, response.Body.String())
	}
	var report map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if string(report["groups"]) != "[]" || string(report["tag_keys"]) != "[]" || string(report["since"]) != `"30d"` || string(report["by"]) != `["project"]` {
		t.Fatalf("empty usage report = %s", response.Body.String())
	}
	for target, want := range map[string]string{
		"/api/usage?by=project&basedir=nope": `unknown basedir "nope"`,
		"/api/usage?by=project&project=tts":  "tts",
		"/api/usage?by=project&since=soon":   `invalid since duration "soon"`,
	} {
		response := serveWebGet(t, handler, target)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), want) {
			t.Errorf("GET %s = %d %q, want 400 naming %q", target, response.Code, response.Body.String(), want)
		}
	}
	for _, target := range []string{"/api/usage?by=project", "/api/queue-estimates?project_name=asr"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, target, nil))
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, want 405", target, recorder.Code)
		}
	}
}

// Without history every queued job, each array task naming its array, has
// a null estimate, and so does the total.
func TestQueueEstimatesAPIListsQueuedJobsAndArrayTasks(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "asr")
	if err != nil {
		t.Fatal(err)
	}
	queue := model.Queue{Commands: []model.QueuedCommand{
		{ID: "prep", Command: []string{"python", "prep.py"}},
		{ID: "sweep", Command: []string{"python", "train.py"}, Array: &model.ArraySpec{First: 1, Last: 2}},
	}}
	if err := stateinternal.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	handler := Handler(testOptions(baseDir, false))
	response := serveWebGet(t, handler, "/api/queue-estimates?project_name=asr")
	if response.Code != http.StatusOK {
		t.Fatalf("GET /api/queue-estimates = %d %s", response.Code, response.Body.String())
	}
	var estimates struct {
		ComputedAt    string `json:"computed_at"`
		Jobs          []map[string]any
		TotalEstimate any `json:"total_estimate"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &estimates); err != nil {
		t.Fatal(err)
	}
	jobs := model.QueueToJobs(queue.Commands)
	if len(estimates.Jobs) != 3 || len(jobs) != 3 || estimates.TotalEstimate != nil || estimates.ComputedAt == "" {
		t.Fatalf("queue estimates = %s", response.Body.String())
	}
	for index, job := range jobs {
		got := estimates.Jobs[index]
		if got["job_id"] != job.ID || got["estimate"] != nil || (got["array_group"] != nil) != (job.ArrayGroup != "") ||
			(job.ArrayGroup != "" && got["array_group"] != "sweep") {
			t.Errorf("estimate %d = %v, want job %s of array %q with no estimate", index, got, job.ID, job.ArrayGroup)
		}
	}
	for target, want := range map[string]string{
		"/api/queue-estimates":                                        "project_name is required",
		"/api/queue-estimates?project_name=tts":                       `project "tts" does not exist`,
		"/api/queue-estimates?project_name=asr&color=red":             `unknown parameter "color"`,
		"/api/queue-estimates?project_name=asr&refresh=maybe":         `refresh must be true or false, not "maybe"`,
		"/api/queue-estimates?project_name=asr&project_name=asr":      "project_name is given more than once",
		"/api/queue-estimates?project_name=" + url.QueryEscape("a/b"): "a/b",
	} {
		response := serveWebGet(t, handler, target)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), want) {
			t.Errorf("GET %s = %d %q, want 400 naming %q", target, response.Code, response.Body.String(), want)
		}
	}
}
