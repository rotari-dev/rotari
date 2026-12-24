package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/resolve"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/usage"
)

// usageCacheTTL is how long the server reuses a usage scan or a duration
// history, so regrouping the Usage page or reopening a queue within a minute
// does not read every run again. refresh=true reads them again at once.
const usageCacheTTL = time.Minute

// usageCache holds the scans and histories behind /api/usage and
// /api/queue-estimates, and the reports behind /api/hosts, for one server, shared by its basedir mounts. A
// request for a key being computed waits for that computation instead of
// starting another. A failed computation is not kept.
type usageCache struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]*usageCacheEntry
}

type usageCacheEntry struct {
	done chan struct{}
	// at is when the computation started: a scan measures running attempts
	// up to it.
	at    time.Time
	value any
	err   error
}

func newUsageCache() *usageCache {
	return &usageCache{now: time.Now, entries: make(map[string]*usageCacheEntry)}
}

// load returns key's value computed within usageCacheTTL, or computes it
// with the current time. refresh skips a finished value. Without a cache,
// such as in a static export, it always computes.
func (cache *usageCache) load(key string, refresh bool, compute func(now time.Time) (any, error)) (any, time.Time, error) {
	if cache == nil {
		now := time.Now()
		value, err := compute(now)
		return value, now, err
	}
	cache.mu.Lock()
	now := cache.now()
	for name, entry := range cache.entries {
		if entry.finished() && now.Sub(entry.at) >= usageCacheTTL {
			delete(cache.entries, name)
		}
	}
	if entry, ok := cache.entries[key]; ok && (!refresh || !entry.finished()) {
		cache.mu.Unlock()
		<-entry.done
		return entry.value, entry.at, entry.err
	}
	entry := &usageCacheEntry{done: make(chan struct{}), at: now}
	cache.entries[key] = entry
	cache.mu.Unlock()
	value, err := compute(now)
	cache.mu.Lock()
	entry.value, entry.err = value, err
	if err != nil && cache.entries[key] == entry {
		delete(cache.entries, key)
	}
	close(entry.done)
	cache.mu.Unlock()
	return value, now, err
}

func (entry *usageCacheEntry) finished() bool {
	select {
	case <-entry.done:
		return true
	default:
		return false
	}
}

// scan returns the attempts of scopes started within window, as usage.ScanAttempts
// reads them, measured up to when they were read.
func (cache *usageCache) scan(store stateinternal.Store, scopes []usage.Scope, window usage.Window, refresh bool) (*usage.Scan, error) {
	key, err := usageScopeKey(scopes)
	if err != nil {
		return nil, err
	}
	value, _, err := cache.load("scan\x00"+window.Text+"\x00"+window.RunID+"\x00"+key, refresh, func(now time.Time) (any, error) {
		window.Now = now
		return usage.ScanAttempts(store, scopes, window)
	})
	if err != nil {
		return nil, err
	}
	return value.(*usage.Scan), nil
}

// history returns the successful attempt history of scopes that duration
// estimates read, and when it was read.
func (cache *usageCache) history(store stateinternal.Store, scopes []usage.Scope, refresh bool) (*usage.History, time.Time, error) {
	key, err := usageScopeKey(scopes)
	if err != nil {
		return nil, time.Time{}, err
	}
	value, at, err := cache.load("history\x00"+key, refresh, func(time.Time) (any, error) {
		return usage.LoadHistory(store, scopes)
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	return value.(*usage.History), at, nil
}

func usageScopeKey(scopes []usage.Scope) (string, error) {
	key, err := json.Marshal(scopes)
	if err != nil {
		return "", fmt.Errorf("usage scope key: %w", err)
	}
	return string(key), nil
}

// usageRequest is a parsed /api/usage query: the options of `rotari usage`
// (by, since, success, estimate, attempts, project), the basedir by ID
// instead of --basedir, and refresh.
type usageRequest struct {
	options usage.Options
	window  usage.Window
	basedir string
	project string
	runID   string
	refresh bool
}

// usageParameters are the query parameters /api/usage accepts; only by may
// repeat.
var usageParameters = map[string]bool{
	"by": true, "since": true, "success": true, "estimate": true, "attempts": true,
	"basedir": true, "project": true, "run": true, "refresh": true,
}

// parseUsageRequest reads an /api/usage query. An unknown or repeated
// parameter, or an invalid value, is an error, never ignored.
func parseUsageRequest(query url.Values) (usageRequest, error) {
	names := make([]string, 0, len(query))
	for name := range query {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !usageParameters[name] {
			return usageRequest{}, fmt.Errorf("unknown parameter %q", name)
		}
		if name != "by" && len(query[name]) > 1 {
			return usageRequest{}, fmt.Errorf("%s is given more than once", name)
		}
	}
	parsed := usageRequest{basedir: query.Get("basedir"), project: query.Get("project"), runID: query.Get("run")}
	parsed.options.By = query["by"]
	if query.Has("run") && parsed.runID == "" {
		return usageRequest{}, fmt.Errorf("run must not be empty")
	}
	if parsed.runID != "" && parsed.project == "" {
		return usageRequest{}, fmt.Errorf("run requires project")
	}
	since := usage.DefaultSinceText
	if parsed.runID != "" && !query.Has("since") {
		parsed.window = usage.Window{Text: "whole run", RunID: parsed.runID, WholeRun: true}
	} else {
		if query.Has("since") {
			since = query.Get("since")
		}
		window, err := joblist.ParseSince(since)
		if since == "" || err != nil {
			return usageRequest{}, fmt.Errorf("invalid since duration %q", since)
		}
		parsed.window = usage.Window{Since: window, Text: since, RunID: parsed.runID}
	}
	for _, flag := range []struct {
		name  string
		value *bool
	}{
		{"success", &parsed.options.SuccessOnly},
		{"estimate", &parsed.options.Estimate},
		{"attempts", &parsed.options.Attempts},
		{"refresh", &parsed.refresh},
	} {
		if !query.Has(flag.name) {
			continue
		}
		value, err := strconv.ParseBool(query.Get(flag.name))
		if err != nil {
			return usageRequest{}, fmt.Errorf("%s must be true or false, not %q", flag.name, query.Get(flag.name))
		}
		*flag.value = value
	}
	if query.Has("project") && parsed.project == "" {
		return usageRequest{}, fmt.Errorf("project must not be empty")
	}
	if err := parsed.options.Validate(); err != nil {
		return usageRequest{}, err
	}
	return parsed, nil
}

// handleUsage serves /api/usage: what `rotari usage --json` prints for the
// same options over every registered basedir, or the one basedir names.
func (s site) handleUsage(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	parsed, err := parseUsageRequest(request.URL.Query())
	if err != nil {
		writeWebError(writer, err)
		return
	}
	baseDirs, err := s.usageBaseDirs(parsed.basedir)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	scopes, err := usage.Scopes(baseDirs, parsed.project)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	scan, err := s.usageCache.scan(s.Store, scopes, parsed.window, parsed.refresh)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	var history *usage.History
	if parsed.options.Estimate {
		if history, _, err = s.usageCache.history(s.Store, scopes, parsed.refresh); err != nil {
			writeWebError(writer, err)
			return
		}
	}
	report, err := scan.Report(parsed.options, history)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	writeWebJSON(writer, report)
}

// usageBaseDirs lists the registered basedirs usage reads: the one with id,
// or, when id is empty, every one that exists.
func (s site) usageBaseDirs(id string) ([]string, error) {
	var baseDirs []string
	for _, entry := range s.basedirEntries() {
		if id != "" && entry.ID != id {
			continue
		}
		if entry.Missing {
			if id != "" {
				return nil, fmt.Errorf("basedir %q no longer exists: %s", id, entry.Path)
			}
			continue
		}
		baseDirs = append(baseDirs, entry.Path)
	}
	if id != "" && len(baseDirs) == 0 {
		return nil, fmt.Errorf("unknown basedir %q", id)
	}
	return baseDirs, nil
}

// queueEstimatesResponse is what /api/queue-estimates returns: each queued
// job's duration estimate, in queue order, as `rotari run --dry-run`
// estimates the jobs it would execute, and the queue's total if every queued
// job ran without a concurrency limit. An estimate or total without
// history is null. UnreadableRuns are the runs of the history that could not
// be read, which no estimate counts.
type queueEstimatesResponse struct {
	ComputedAt     string                     `json:"computed_at"`
	Jobs           []queueJobEstimate         `json:"jobs"`
	TotalEstimate  *usage.RunDurationEstimate `json:"total_estimate"`
	UnreadableRuns []usage.UnreadableRun      `json:"unreadable_runs,omitempty"`
}

// queueJobEstimate is one queued job's estimate; an array task names its
// queued array in ArrayGroup.
type queueJobEstimate struct {
	JobID      string                  `json:"job_id"`
	ArrayGroup string                  `json:"array_group,omitempty"`
	Estimate   *usage.DurationEstimate `json:"estimate"`
}

// handleQueueEstimates serves /api/queue-estimates?project_name=NAME for the
// mount's basedir, from the successful attempts of all its projects.
func (s site) handleQueueEstimates(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	query := request.URL.Query()
	for name, values := range query {
		if name != "project_name" && name != "refresh" {
			writeWebError(writer, fmt.Errorf("unknown parameter %q", name))
			return
		}
		if len(values) > 1 {
			writeWebError(writer, fmt.Errorf("%s is given more than once", name))
			return
		}
	}
	refresh := false
	if query.Has("refresh") {
		value, err := strconv.ParseBool(query.Get("refresh"))
		if err != nil {
			writeWebError(writer, fmt.Errorf("refresh must be true or false, not %q", query.Get("refresh")))
			return
		}
		refresh = value
	}
	response, err := s.queueEstimates(s.BaseDir, query.Get("project_name"), refresh)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	writeWebJSON(writer, response)
}

func (s site) queueEstimates(baseDir, projectName string, refresh bool) (queueEstimatesResponse, error) {
	if projectName == "" {
		return queueEstimatesResponse{}, fmt.Errorf("project_name is required")
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return queueEstimatesResponse{}, err
	}
	if err := resolve.RequireProject(baseDir, projectName); err != nil {
		return queueEstimatesResponse{}, err
	}
	queue, err := stateinternal.LoadQueue(paths.QueueFile)
	if err != nil {
		return queueEstimatesResponse{}, err
	}
	projects, err := joblist.Projects(baseDir, "")
	if err != nil {
		return queueEstimatesResponse{}, err
	}
	history, at, err := s.usageCache.history(s.Store, []usage.Scope{{BaseDir: baseDir, Projects: projects}}, refresh)
	if err != nil {
		return queueEstimatesResponse{}, err
	}
	jobs := model.QueueToJobs(queue.Commands)
	estimates, err := history.EstimateJobs(queue, jobs)
	if err != nil {
		return queueEstimatesResponse{}, err
	}
	response := queueEstimatesResponse{
		ComputedAt:     at.UTC().Format(time.RFC3339),
		Jobs:           make([]queueJobEstimate, 0, len(jobs)),
		TotalEstimate:  usage.EstimateTotal(jobs, estimates, 0),
		UnreadableRuns: history.UnreadableRuns(),
	}
	for _, job := range jobs {
		response.Jobs = append(response.Jobs, queueJobEstimate{JobID: job.ID, ArrayGroup: job.ArrayGroup, Estimate: estimates[job.ID]})
	}
	return response, nil
}
