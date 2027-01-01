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

type schedulesListing struct {
	Enabled     bool     `json:"enabled"`
	CanSchedule bool     `json:"can_schedule"`
	TasksOn     int      `json:"tasks_on"`
	Warnings    []string `json:"warnings"`
	Project     string   `json:"project"`
	Directory   string   `json:"directory"`
	BaseDirs    []struct {
		SchedulerProblem string `json:"scheduler_problem"`
		Problem          string `json:"problem"`
		Queues           []struct {
			Project string `json:"project"`
			Jobs    int    `json:"jobs"`
			Problem string `json:"problem"`
		} `json:"queues"`
		Schedules []struct {
			Name        string    `json:"name"`
			Enabled     bool      `json:"enabled"`
			At          string    `json:"at"`
			Once        bool      `json:"once"`
			Interval    string    `json:"interval"`
			JobCount    int       `json:"job_count"`
			RunID       string    `json:"run_id"`
			LastRoundAt time.Time `json:"last_round_at"`
			NextRoundAt time.Time `json:"next_round_at"`
			Skipped     string    `json:"skipped"`
			Error       string    `json:"error"`
			Problem     string    `json:"problem"`
		} `json:"schedules"`
	} `json:"basedirs"`
}

func schedulesOf(t *testing.T, response support.HTTPResult) schedulesListing {
	t.Helper()
	var listing schedulesListing
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &listing) != nil || len(listing.BaseDirs) != 1 {
		t.Fatalf("/api/schedules = %d %s", response.Status, response.Body)
	}
	return listing
}

// waitForSchedule polls until the first schedule satisfies done.
func waitForSchedule(t *testing.T, e *support.Env, base, what string, done func(schedulesListing) bool) schedulesListing {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		listing := schedulesOf(t, e.HTTPGet(base+"/api/schedules"))
		if done(listing) {
			return listing
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: schedules = %+v", what, listing)
		}
	}
}

func change(e *support.Env, name, action string, more map[string]any) map[string]any {
	body := map[string]any{"basedir": basedirIDOf(e.T, e.Base), "name": name, "action": action}
	for key, value := range more {
		body[key] = value
	}
	return body
}

// A queue scheduled from the Web UI runs in a project of its own, from the
// copy made then, in the directory its jobs were added in, once however many
// servers run; the queue it came from stays as it is.
func TestWebRunsAScheduledQueue(t *testing.T) {
	covers(t, "WEB-105")
	e := support.NewEnv(t)
	out := filepath.Join(e.Root, "ran")
	e.MustRotari("add", "-p", "exp", "--job-name", "eval", "--", "sh", "-c", `echo "$PWD" >> "$0"; [ ! -e "$0.hold" ] || sleep 60`, out)
	first := e.StartWeb("--allow-terminal")
	second := e.StartWeb()

	created := schedulesOf(t, e.HTTPPostJSON(first+"/api/schedules", change(e, "often", "create", map[string]any{"from": "exp", "directory": e.Root, "interval": "10m"})))
	if !created.CanSchedule || created.TasksOn != 1 || created.BaseDirs[0].Schedules[0].JobCount != 1 {
		t.Fatalf("created = %+v", created)
	}
	ran := waitForSchedule(t, e, second, "the first round", func(listing schedulesListing) bool { return listing.BaseDirs[0].Schedules[0].RunID != "" })
	round := ran.BaseDirs[0].Schedules[0]
	e.MustRotari("wait", "-p", "often", round.RunID)
	if data, err := os.ReadFile(out); err != nil || strings.TrimSpace(string(data)) != e.Root {
		t.Errorf("the job wrote %q, %v; want its own directory %s once", data, err, e.Root)
	}
	if next := round.NextRoundAt.Sub(round.LastRoundAt); next != 10*time.Minute {
		t.Errorf("the next round is %s after the first", next)
	}
	if shown := e.MustRotari("show", "-p", "often", round.RunID).Stdout; !strings.Contains(shown, "scheduled round of often") {
		t.Errorf("the run lacks the schedule's note:\n%s", shown)
	}
	if suggested := schedulesOf(t, e.HTTPGet(first+"/api/schedules?from=often&basedir="+basedirIDOf(t, e.Base))); suggested.Directory != e.Root {
		t.Errorf("the directory suggested for the project is %q, want that of its last run", suggested.Directory)
	}
	if queue := e.MustRotari("show", "-p", "exp", "--queue").Stdout; !strings.Contains(queue, "eval") {
		t.Errorf("scheduling took the queue's job:\n%s", queue)
	}

	// The jobs go back to an empty queue to be changed, never over others.
	if refused := e.HTTPPostJSON(first+"/api/schedules", change(e, "often", "edit", nil)); refused.Status == 200 || !strings.Contains(refused.Body, "--overwrite") {
		t.Errorf("edit over a queue in use = %d %s", refused.Status, refused.Body)
	}
	e.MustRotari("reset", "-p", "exp")
	if edited := schedulesOf(t, e.HTTPPostJSON(first+"/api/schedules", change(e, "often", "edit", nil))); edited.Project != "exp" {
		t.Errorf("edit = %+v", edited)
	}
	if queue := e.MustRotari("show", "-p", "exp", "--queue").Stdout; !strings.Contains(queue, "eval") {
		t.Errorf("the job is not back in the queue:\n%s", queue)
	}

	// A due round is left out while the one before it runs.
	if err := os.WriteFile(out+".hold", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	due := func() {
		records := filepath.Join(e.Base, "projects", "often", "schedules.json")
		data, err := os.ReadFile(records)
		if err != nil {
			t.Fatal(err)
		}
		var file map[string]any
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatal(err)
		}
		file["schedules"].(map[string]any)["often"].(map[string]any)["last_round_at"] = time.Now().Add(-time.Hour)
		if data, err = json.Marshal(file); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(records, data, 0o600); err != nil {
			t.Fatal(err)
		}
		// A change of the schedule makes the server look now.
		schedulesOf(t, e.HTTPPostJSON(first+"/api/schedules", change(e, "often", "change", map[string]any{"enabled": true})))
	}
	due()
	held := waitForSchedule(t, e, first, "the second round", func(listing schedulesListing) bool { return listing.BaseDirs[0].Schedules[0].RunID != round.RunID })
	due()
	skipped := waitForSchedule(t, e, first, "a round while one runs", func(listing schedulesListing) bool { return listing.BaseDirs[0].Schedules[0].Skipped != "" })
	if got := skipped.BaseDirs[0].Schedules[0]; got.RunID != held.BaseDirs[0].Schedules[0].RunID || !strings.Contains(got.Skipped, "still running") {
		t.Errorf("skipped = %+v", got)
	}
	e.MustRotari("cancel", "-p", "often", "--run-id", held.BaseDirs[0].Schedules[0].RunID, "--wait")

	// Deleting it keeps the runs.
	if left := schedulesOf(t, e.HTTPPostJSON(first+"/api/schedules", change(e, "often", "delete", nil))); len(left.BaseDirs[0].Schedules) != 0 || left.TasksOn != 0 {
		t.Errorf("after delete = %+v", left)
	}
	e.MustRotari("show", "-p", "often", round.RunID)
	// Or the cancelled run still writes while the test's directory is removed.
	support.WaitForSupervisors(t, e.Base)
}

// Saying what a schedule runs needs the terminal, since a queue can hold any
// command; its times can be changed with job control alone, and a daily
// schedule does not make up for a time that had passed when it was made.
func TestWebSchedulesAQueueOnlyWithTheTerminal(t *testing.T) {
	covers(t, "WEB-105")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "exp", "--", "true")
	open := e.StartWeb("--allow-terminal")
	plain := e.StartWeb("--allow-terminal=false")
	readOnly := e.StartWeb("--allow-control=false")
	passed := time.Now().Add(-time.Minute).Format("15:04")
	create := change(e, "nightly", "create", map[string]any{"from": "exp", "directory": e.Root, "at": passed})
	for _, base := range []string{plain, readOnly} {
		if refused := e.HTTPPostJSON(base+"/api/schedules", create); refused.Status != 403 {
			t.Errorf("create at a server that may not = %d %s", refused.Status, refused.Body)
		}
	}
	created := schedulesOf(t, e.HTTPPostJSON(open+"/api/schedules", create))
	if next := created.BaseDirs[0].Schedules[0].NextRoundAt; !next.After(time.Now()) {
		t.Errorf("a time that had passed is due at %s", next)
	}
	if again := e.HTTPPostJSON(open+"/api/schedules", create); again.Status != 409 {
		t.Errorf("a second schedule of the name = %d %s", again.Status, again.Body)
	}
	if listing := schedulesOf(t, e.HTTPGet(plain+"/api/schedules")); listing.CanSchedule {
		t.Error("a server without the terminal offers to schedule a queue")
	}
	for _, action := range []string{"edit", "create"} {
		if refused := e.HTTPPostJSON(plain+"/api/schedules", change(e, "nightly", action, map[string]any{"from": "exp", "at": "02:00", "replace": true})); refused.Status != 403 {
			t.Errorf("%s without the terminal = %d %s", action, refused.Status, refused.Body)
		}
	}
	changed := schedulesOf(t, e.HTTPPostJSON(plain+"/api/schedules", change(e, "nightly", "change", map[string]any{"enabled": false, "at": "03:30"})))
	if got := changed.BaseDirs[0].Schedules[0]; got.Enabled || got.At != "03:30" || got.RunID != "" {
		t.Errorf("changed = %+v", got)
	}

	// Jobs that others could have written are refused.
	if err := os.Chmod(filepath.Join(e.Base, "projects", "nightly", "workflow.yaml"), 0o666); err != nil {
		t.Fatal(err)
	}
	if refused := e.HTTPPostJSON(plain+"/api/schedules", change(e, "nightly", "change", map[string]any{"enabled": true})); refused.Status == 200 {
		t.Errorf("a schedule others may write was turned on: %s", refused.Body)
	}
	if got := schedulesOf(t, e.HTTPGet(plain+"/api/schedules")).BaseDirs[0].Schedules[0]; got.RunID != "" || !strings.Contains(got.Problem, "cannot read the schedule's jobs") {
		t.Errorf("unreadable = %+v", got)
	}
}

// The queues that could be scheduled are listed when asked for, empty ones
// too, and one that cannot be read with why; the project of a schedule is not
// among them.
func TestWebListsTheQueuesToSchedule(t *testing.T) {
	covers(t, "WEB-105")
	e := support.NewEnv(t)
	for _, project := range []string{"broken", "done", "new", "new"} {
		e.MustRotari("add", "-p", project, "--", "true")
	}
	e.MustRotari("run", "-p", "done", "--quiet")
	if err := os.WriteFile(filepath.Join(e.Base, "projects", "broken", "queue.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb("--allow-terminal")
	schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", change(e, "nightly", "create", map[string]any{"from": "new", "directory": e.Root, "at": "02:00"})))
	queues := schedulesOf(t, e.HTTPGet(base+"/api/schedules?queues=1")).BaseDirs[0].Queues
	if len(queues) != 3 || queues[0].Project != "broken" || queues[0].Problem == "" ||
		queues[1].Project != "done" || queues[1].Jobs != 0 || queues[2].Project != "new" || queues[2].Jobs != 2 {
		t.Errorf("queues = %+v, want broken with its problem, done without jobs, and new with two", queues)
	}
	if plain := schedulesOf(t, e.HTTPGet(base+"/api/schedules")).BaseDirs[0].Queues; plain != nil {
		t.Errorf("queues not asked for = %+v", plain)
	}
}

// An empty queue is scheduled without jobs, and no round starts until the
// queue is scheduled again with some; emptied later, it takes none away.
func TestWebSchedulesAnEmptyQueue(t *testing.T) {
	covers(t, "WEB-105")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "exp", "--", "true")
	e.MustRotari("reset", "-p", "exp")
	base := e.StartWeb("--allow-terminal")
	create := func(from string, more map[string]any) map[string]any {
		body := change(e, "often", "create", map[string]any{"from": from, "directory": e.Root, "interval": "6h"})
		for key, value := range more {
			body[key] = value
		}
		return body
	}
	if unknown := e.HTTPPostJSON(base+"/api/schedules", create("nosuch", nil)); unknown.Status == 200 {
		t.Errorf("a project that does not exist was scheduled: %s", unknown.Body)
	}
	made := schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", create("exp", nil)))
	if got := made.BaseDirs[0].Schedules[0]; made.TasksOn != 0 || got.JobCount != 0 || !got.Enabled || got.Problem != "" || !got.NextRoundAt.IsZero() {
		t.Errorf("made without jobs = %+v", made)
	}
	if refused := e.HTTPPostJSON(base+"/api/schedules", change(e, "often", "edit", nil)); refused.Status == 200 || !strings.Contains(refused.Body, "no jobs yet") {
		t.Errorf("edit without jobs = %d %s", refused.Status, refused.Body)
	}

	e.MustRotari("add", "-p", "exp", "--", "true")
	if got := schedulesOf(t, e.HTTPGet(base+"/api/schedules")).BaseDirs[0].Schedules[0]; got.JobCount != 0 || got.RunID != "" {
		t.Errorf("a job added to the queue reached the schedule: %+v", got)
	}
	schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", create("exp", nil)))
	waitForSchedule(t, e, base, "the first round", func(listing schedulesListing) bool {
		got := listing.BaseDirs[0].Schedules[0]
		return got.JobCount == 1 && got.RunID != ""
	})
	e.MustRotari("reset", "-p", "exp")
	if refused := e.HTTPPostJSON(base+"/api/schedules", create("exp", map[string]any{"replace": true})); refused.Status == 200 || !strings.Contains(refused.Body, "is empty") {
		t.Errorf("an empty queue replaced the jobs: %d %s", refused.Status, refused.Body)
	}
	if got := schedulesOf(t, e.HTTPGet(base+"/api/schedules")).BaseDirs[0].Schedules[0]; got.JobCount != 1 {
		t.Errorf("after the refusal = %+v", got)
	}
}

// A daily schedule deleted and made again under its name waits for its time,
// although its project still has the record of the old one's rounds.
func TestWebScheduleMadeAgainWaitsForItsTime(t *testing.T) {
	covers(t, "WEB-105")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "exp", "--", "true")
	base := e.StartWeb("--allow-terminal")
	create := change(e, "nightly", "create", map[string]any{"from": "exp", "directory": e.Root, "at": time.Now().Add(-time.Minute).Format("15:04")})
	schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", create))
	records := filepath.Join(e.Base, "projects", "nightly", "schedules.json")
	var data []byte
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var err error
		if data, err = os.ReadFile(records); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", change(e, "nightly", "delete", nil)))

	// As if the old one had been on for days.
	var file map[string]any
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	file["schedules"].(map[string]any)["nightly"].(map[string]any)["daily_since"] = time.Now().AddDate(0, 0, -9)
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(records, data, 0o600); err != nil {
		t.Fatal(err)
	}
	again := schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", create))
	if got := again.BaseDirs[0].Schedules[0]; !got.NextRoundAt.After(time.Now()) || got.RunID != "" {
		t.Errorf("made again = %+v, want no round before its time", got)
	}
}

// A schedule to run once takes the jobs out of the queue, starts one round at
// its time, and turns itself off. Jobs it has not run yet are replaced only
// when asked; once they ran, scheduling again turns it on for others.
func TestWebRunsAScheduleOnce(t *testing.T) {
	covers(t, "WEB-105")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "exp", "--", "true")
	base := e.StartWeb("--allow-terminal")
	create := change(e, "tonight", "create", map[string]any{"from": "exp", "directory": e.Root, "at": time.Now().Add(-time.Minute).Format("15:04"), "once": true})
	if refused := e.HTTPPostJSON(base+"/api/schedules", change(e, "x", "create", map[string]any{"from": "exp", "directory": e.Root, "interval": "6h", "once": true})); refused.Status == 200 {
		t.Errorf("once with an interval was accepted: %s", refused.Body)
	}
	made := schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", create)).BaseDirs[0].Schedules[0]
	queued := func() string { return e.MustRotari("show", "-p", "exp", "--queue", "--json").Stdout }
	if left := queued(); strings.Contains(left, `"true"`) {
		t.Errorf("the jobs to run once stayed in the queue: %s", left)
	}
	e.MustRotari("add", "-p", "exp", "--", "echo", "next")
	if pending := e.HTTPPostJSON(base+"/api/schedules", create); pending.Status != 409 || !strings.Contains(pending.Body, "have not run yet") {
		t.Errorf("replacing jobs that have not run = %d %s", pending.Status, pending.Body)
	}
	if left := queued(); !strings.Contains(left, "next") {
		t.Errorf("a refused schedule took the queue's job: %s", left)
	}
	if !made.Once || !made.Enabled || !made.NextRoundAt.After(time.Now()) {
		t.Errorf("made = %+v", made)
	}
	// As if it had been made yesterday, its time has come.
	records := filepath.Join(e.Base, "projects", "tonight", "schedules.json")
	support.WaitUntil(t, 30*time.Second, func() (bool, string) {
		_, err := os.Stat(records)
		return err == nil, "the schedule has no record"
	})
	yesterday := time.Now().AddDate(0, 0, -1).Format(time.RFC3339)
	content := `{"version": 1, "schedules": {"tonight": {"daily_at": "` + made.At + `", "daily_since": "` + yesterday + `"}}}`
	if err := os.WriteFile(records, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	// Any change makes the server look for due rounds.
	schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", change(e, "tonight", "change", map[string]any{"enabled": true})))
	ran := waitForSchedule(t, e, base, "the round", func(listing schedulesListing) bool {
		got := listing.BaseDirs[0].Schedules[0]
		return got.RunID != "" && !got.Enabled
	}).BaseDirs[0].Schedules[0]
	if !ran.NextRoundAt.IsZero() || !ran.Once {
		t.Errorf("after its round = %+v", ran)
	}
	create["replace"] = true
	if again := schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", create)).BaseDirs[0].Schedules[0]; !again.Enabled || !again.NextRoundAt.After(time.Now()) {
		t.Errorf("scheduled again = %+v, want it on for its next time", again)
	}
	if left := queued(); strings.Contains(left, "next") {
		t.Errorf("the next jobs stayed in the queue: %s", left)
	}
	// Turned off before its time, it still holds jobs that have not run, though the
	// name has a round from before.
	schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", change(e, "tonight", "change", map[string]any{"enabled": false})))
	e.MustRotari("add", "-p", "exp", "--", "echo", "third")
	delete(create, "replace")
	if pending := e.HTTPPostJSON(base+"/api/schedules", create); pending.Status != 409 || !strings.Contains(pending.Body, "have not run yet") {
		t.Errorf("replacing jobs that have not run under a name used before = %d %s", pending.Status, pending.Body)
	}
	support.WaitForSupervisors(t, e.Base)
}

// A definition written by hand in a project runs, though another project's is
// broken; its time changes from the page without losing a comment; import
// refuses it and leaves the queue; and it ends with its project.
func TestWebRunsAWorkflowDefinitionWrittenByHand(t *testing.T) {
	covers(t, "WEB-105")
	e := support.NewEnv(t)
	out := filepath.Join(e.Root, "ran")
	definition := "# mine\nversion: 2\ndirectory: " + e.Root + "\ntriggers:\n  - schedule: {interval: 6h} # often\njobs:\n  - name: eval\n    command: [sh, -c, 'pwd >> \"$0\"', " + out + "]\n"
	path := func(project string) string { return filepath.Join(e.Base, "projects", project, "workflow.yaml") }
	for project, content := range map[string]string{
		"broken": strings.Replace(definition, "schedule", "run_finished", 1),
		"hand":   definition,
	} {
		if err := os.MkdirAll(filepath.Dir(path(project)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path(project), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e.MustRotari("add", "-p", "exp", "--job-name", "kept", "--", "true")
	refused := e.Rotari("import", "-p", "exp", "--overwrite", path("hand"))
	if refused.Code == 0 || !strings.Contains(refused.Stderr, "this is a workflow definition") {
		t.Errorf("import = %+v", refused)
	}
	if queue := e.MustRotari("show", "-p", "exp", "--queue").Stdout; !strings.Contains(queue, "kept") {
		t.Errorf("a refused import changed the queue:\n%s", queue)
	}

	base := e.StartWeb()
	ran := waitForSchedule(t, e, base, "the first round", func(listing schedulesListing) bool {
		schedules := listing.BaseDirs[0].Schedules
		return len(schedules) == 2 && schedules[1].RunID != ""
	}).BaseDirs[0].Schedules
	if ran[0].Name != "broken" || !strings.Contains(ran[0].Problem, `unknown trigger "run_finished"`) || ran[1].Name != "hand" || !ran[1].Enabled {
		t.Errorf("schedules = %+v", ran)
	}
	e.MustRotari("wait", "-p", "hand", ran[1].RunID)
	if data, err := os.ReadFile(out); err != nil || strings.TrimSpace(string(data)) != e.Root {
		t.Errorf("the job wrote %q, %v", data, err)
	}
	schedulesOf(t, e.HTTPPostJSON(base+"/api/schedules", change(e, "hand", "change", map[string]any{"at": "03:30", "enabled": false})))
	if data, err := os.ReadFile(path("hand")); err != nil || string(data) != strings.Replace(definition, "interval: 6h", `at: "03:30"`, 1) {
		t.Errorf("changed definition =\n%s\n%v", data, err)
	}

	e.MustRotari("delete", "--project", "-p", "hand")
	if left := schedulesOf(t, e.HTTPGet(base+"/api/schedules")).BaseDirs[0].Schedules; len(left) != 1 || left[0].Name != "broken" {
		t.Errorf("after its project was deleted = %+v", left)
	}
}
