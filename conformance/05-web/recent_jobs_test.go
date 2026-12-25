package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestRecentJobsSelectsFinishedJobsByRange checks the Recent jobs page lists
// jobs that finished inside a dragged range or a preset window, leaves them
// out of a range before they finished, and refuses the since parameter it no
// longer takes.
func TestRecentJobsSelectsFinishedJobsByRange(t *testing.T) {
	covers(t, "WEB-23")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	web := e.StartWeb()
	now := time.Now().UTC()
	at := func(offset time.Duration) string { return now.Add(offset).Format(time.RFC3339) }

	inside := web + "/jobs/?from=" + at(-time.Hour) + "&to=" + at(time.Hour)
	if got := e.RecentJobs(inside); got.Status != 200 || !strings.Contains(got.Body, run.BadAttempt) {
		t.Fatalf("GET %s: status %d, want 200 listing %s:\n%s", inside, got.Status, run.BadAttempt, got.Body)
	} else if !strings.Contains(got.Body, "jobs finished from ") {
		t.Fatalf("GET %s does not describe the range:\n%s", inside, got.Body)
	}
	// A range long before the bar's first view, with the bar paged back.
	before := web + "/jobs/?from=" + at(-60*24*time.Hour) + "&to=" + at(-59*24*time.Hour) + "&view=30d&end=" + at(-30*24*time.Hour)
	if got := e.RecentJobs(before); got.Status != 200 || strings.Contains(got.Body, run.BadAttempt) {
		t.Fatalf("GET %s: status %d, want 200 without %s", before, got.Status, run.BadAttempt)
	}
	// With a run in the last 24 hours, the default is those 24 hours.
	if got := e.RecentJobs(web + "/jobs/"); got.Status != 200 || !strings.Contains(got.Body, run.BadAttempt) || !strings.Contains(got.Body, "jobs finished in the last 24 hours") {
		t.Fatalf("GET /jobs/: status %d, want 200 listing %s in the last 24 hours:\n%s", got.Status, run.BadAttempt, got.Body)
	}
	recent := web + "/jobs/?window=1h"
	if got := e.RecentJobs(recent); got.Status != 200 || !strings.Contains(got.Body, run.BadAttempt) || !strings.Contains(got.Body, "jobs finished in the last hour") {
		t.Fatalf("GET %s: status %d, want 200 listing %s in the last hour:\n%s", recent, got.Status, run.BadAttempt, got.Body)
	}
	for _, path := range []string{
		"/jobs/?since=7d",
		"/jobs/?window=2h",
		"/jobs/?window=6h&from=" + at(-time.Hour) + "&to=" + at(0),
		"/jobs/?from=" + at(-time.Hour),
		"/jobs/?from=" + at(time.Hour) + "&to=" + at(2*time.Hour),
		"/jobs/?from=" + at(0) + "&to=" + at(-time.Hour),
		"/jobs/?from=" + at(-31*24*time.Hour) + "&to=" + at(0),
		"/jobs/?view=14d",
		"/jobs/?end=" + at(time.Hour),
	} {
		if got := e.HTTPGet(web + path); got.Status != 400 {
			t.Errorf("GET %s: status %d, want 400", path, got.Status)
		}
	}
}

// TestRecentJobsListsEveryBasedirByState checks that Recent jobs is one page
// across the registered state directories: every one by default, or one
// chosen (a state directory's own address redirects to it), narrowed by
// state group, with failed jobs' cause and follow-up, grouped by cause on
// request, naming an unreadable state directory and run while listing the rest, and
// refusing unknown choices.
func TestRecentJobsListsEveryBasedirByState(t *testing.T) {
	covers(t, "WEB-93")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	other := filepath.Join(e.Root, "other-basedir")
	e.MustRotari("basedirs", "create", other)
	e.MustRotari("add", "--basedir", other, "-p", "elsewhere", "--job-name", "fine", "--", "true")
	e.MustRotari("run", "--basedir", other, "-p", "elsewhere", "--quiet")
	broken := filepath.Join(e.Root, "broken-basedir")
	e.MustRotari("basedirs", "create", broken)
	if err := os.MkdirAll(filepath.Join(broken, "projects", "q"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "projects", "q", "runs"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("add", "-p", "damaged", "--", "true")
	e.MustRotari("run", "-p", "damaged", "--quiet")
	damagedRun := e.LastRunID("damaged")
	if err := os.WriteFile(filepath.Join(e.Base, "projects", "damaged", "runs", damagedRun, "commands.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	web := e.StartWeb()
	var listed struct {
		BaseDirs []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"basedirs"`
	}
	if err := json.Unmarshal([]byte(e.HTTPGet(web+"/api/basedirs").Body), &listed); err != nil {
		t.Fatal(err)
	}
	otherID := ""
	for _, entry := range listed.BaseDirs {
		if entry.Path == other {
			otherID = entry.ID
		}
	}
	if otherID == "" {
		t.Fatalf("/api/basedirs does not list %s: %+v", other, listed)
	}

	all := e.RecentJobs(web + "/jobs/")
	for _, want := range []string{run.BadAttempt, ">fine</a>", "<th data-sort=\"cause\">Cause</th>", ">error</td>", ">still failing</td>", "Jobs could not be listed for state directory " + broken, "Jobs could not be listed for run " + damagedRun + " of project damaged"} {
		if all.Status != 200 || !strings.Contains(all.Body, want) {
			t.Errorf("GET /jobs/: status %d, want 200 with %q", all.Status, want)
		}
	}
	if got := e.RecentJobs(web + "/jobs/?show=failed"); got.Status != 200 || !strings.Contains(got.Body, run.BadAttempt) || strings.Contains(got.Body, ">fine</a>") {
		t.Errorf("GET /jobs/?show=failed: status %d, want the failed job alone", got.Status)
	}
	if got := e.RecentJobs(web + "/jobs/?show=running"); got.Status != 200 || strings.Contains(got.Body, run.BadAttempt) || !strings.Contains(got.Body, "No running jobs found.") {
		t.Errorf("GET /jobs/?show=running: status %d, want no jobs", got.Status)
	}
	// The other state directory's own address opens the page with it chosen.
	chosen := e.RecentJobs(web + "/_basedir/" + otherID + "/jobs/")
	if chosen.Status != 200 || !strings.Contains(chosen.Body, ">fine</a>") || strings.Contains(chosen.Body, run.BadAttempt) || !strings.Contains(chosen.Body, `data-basedir-id="`+otherID+`"`) {
		t.Errorf("GET /_basedir/%s/jobs/: status %d, want that state directory's jobs alone", otherID, chosen.Status)
	}
	if got := e.RecentJobs(web + "/jobs/?group=cause"); got.Status != 200 || !strings.Contains(got.Body, `<h2 class="jobs-cause-title">error</h2>`) || !strings.Contains(got.Body, "1 job, 1 still failing") {
		t.Errorf("GET /jobs/?group=cause: status %d, want the failure under its cause", got.Status)
	}
	for _, query := range []string{"basedir=nope", "basedir=", "show=", "show=done", "group=host", "show=failed&show=running"} {
		for _, path := range []string{"/jobs/?", "/jobs/rows?"} {
			if got := e.HTTPGet(web + path + query); got.Status != 400 {
				t.Errorf("GET %s%s: status %d, want 400", path, query, got.Status)
			}
		}
	}
	// The page comes before its rows, with a loading mark where they go.
	if page := e.HTTPGet(web + "/jobs/?show=failed"); page.Status != 200 || strings.Contains(page.Body, run.BadAttempt) || !strings.Contains(page.Body, `data-jobs-rows-url="rows?show=failed"`) || !strings.Contains(page.Body, "Loading jobs…") {
		t.Errorf("GET /jobs/?show=failed: status %d, want the page without its rows, naming where they are", page.Status)
	}
}
