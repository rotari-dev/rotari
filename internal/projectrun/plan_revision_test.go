package projectrun

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

func plannedRun(source string, execute []string, carry []string) PlannedRun {
	planned := PlannedRun{SourceRunID: source, Plan: run.Plan{Execute: map[string]bool{}, CarriedResults: map[string]model.JobResult{}}}
	for _, id := range execute {
		planned.Plan.Execute[id] = true
		planned.Queue.Commands = append(planned.Queue.Commands, model.QueuedCommand{ID: id, Name: "job-" + id, Command: []string{"true"}})
	}
	for _, id := range carry {
		planned.Plan.Execute[id] = false
		planned.Plan.CarriedResults[id] = model.JobResult{ID: id}
		planned.Queue.Commands = append(planned.Queue.Commands, model.QueuedCommand{ID: id, Command: []string{"true"}})
	}
	return planned
}

// TestPlanRevisionTellsPlansApart gives plans that differ in one fact each;
// every one gets its own revision, and the same plan always the same.
func TestPlanRevisionTellsPlansApart(t *testing.T) {
	base := plannedRun("r1", []string{"b", "a"}, []string{"c"})
	revision := PlanRevision("abc", base)
	if !strings.HasPrefix(revision, "abc.") || PlanRevision("abc", plannedRun("r1", []string{"a", "b"}, []string{"c"})) != revision {
		t.Fatalf("PlanRevision = %q, want the project revision and an order-independent plan hash", revision)
	}
	for name, other := range map[string]string{
		"project":  PlanRevision("abd", base),
		"source":   PlanRevision("abc", plannedRun("r2", []string{"a", "b"}, []string{"c"})),
		"executed": PlanRevision("abc", plannedRun("r1", []string{"a"}, []string{"b", "c"})),
		"carried":  PlanRevision("abc", plannedRun("r1", []string{"a", "b"}, nil)),
	} {
		if other == revision {
			t.Errorf("a plan with another %s has the same revision %q", name, revision)
		}
	}
}

func TestPlanRevisionIncludesCarriedProvenanceAndVerdict(t *testing.T) {
	base := plannedRun("r1", nil, []string{"carried"})
	base.Queue.Commands[0].Name = "carried-job"
	base.Queue.Commands[0].Origin = &model.JobOrigin{RunID: "r1", JobID: "carried"}
	base.Plan.CarriedResults["carried"] = model.JobResult{
		ID: "carried", AttemptID: "att_20260101-000000-00000001-carried-0",
	}
	revision := PlanRevision("project", base)

	changedOrigin := plannedRun("r1", nil, []string{"carried"})
	changedOrigin.Queue.Commands[0].Origin = &model.JobOrigin{RunID: "r2", JobID: "carried"}
	changedOrigin.Plan.CarriedResults["carried"] = base.Plan.CarriedResults["carried"]
	changedAttempt := plannedRun("r1", nil, []string{"carried"})
	changedAttempt.Queue.Commands[0].Origin = base.Queue.Commands[0].Origin
	changedAttempt.Plan.CarriedResults["carried"] = model.JobResult{ID: "carried", AttemptID: "att_20260101-000000-00000002-carried-0"}
	changedVerdict := plannedRun("r1", nil, []string{"carried"})
	changedVerdict.Queue.Commands[0].Origin = base.Queue.Commands[0].Origin
	changedVerdict.Plan.CarriedResults["carried"] = model.JobResult{ID: "carried", ExitCode: 1}

	for name, other := range map[string]string{
		"origin":  PlanRevision("project", changedOrigin),
		"attempt": PlanRevision("project", changedAttempt),
		"verdict": PlanRevision("project", changedVerdict),
	} {
		if other == revision {
			t.Errorf("a carried result with another %s has the same revision %q", name, revision)
		}
	}
}

func TestCheckRunPlanRevision(t *testing.T) {
	previewed := plannedRun("r1", []string{"a"}, []string{"b", "c"})
	started := plannedRun("r1", []string{"a", "b"}, []string{"c"})
	current := RunRevision{Queue: "qabc"}
	revision := current.Plan(previewed)
	if err := CheckRunPlanRevision("", current, started); err != nil {
		t.Errorf("no revision: %v", err)
	}
	if err := CheckRunPlanRevision("qabc", current, started); err != nil {
		t.Errorf("a queue revision, as check reports, refused the plan: %v", err)
	}
	if err := CheckRunPlanRevision(revision, current, previewed); err != nil {
		t.Errorf("the previewed plan was refused: %v", err)
	}
	err := CheckRunPlanRevision(revision, current, started)
	if !errors.Is(err, ErrPlanChanged) || !strings.Contains(err.Error(), "execute 2 job(s) (a job-a, b job-b)") {
		t.Errorf("another plan: error = %v, want ErrPlanChanged naming the jobs", err)
	}
	if got := queuePart(revision); got != "qabc" {
		t.Errorf("queuePart(%q) = %q", revision, got)
	}

	// Once a start is accepted with the revision, a fresh preview of the
	// same plan names another request, and the accepted revision is not
	// taken for it.
	accepted := RunRevision{Queue: "qabc", accepted: map[string]model.AcceptedStart{revision: {RunID: "first"}}}
	fresh := accepted.Plan(previewed)
	if fresh == revision || !strings.HasPrefix(fresh, "qabc.") {
		t.Fatalf("fresh preview after an accepted start = %q, accepted %q", fresh, revision)
	}
	if err := CheckRunPlanRevision(fresh, accepted, previewed); err != nil {
		t.Errorf("the fresh preview was refused: %v", err)
	}
	again := RunRevision{Queue: "qabc", accepted: map[string]model.AcceptedStart{revision: {RunID: "first"}, fresh: {RunID: "second"}}}
	if third := again.Plan(previewed); third == revision || third == fresh {
		t.Errorf("a third preview repeats an accepted revision: %q", third)
	}
}

// TestPlanRevisionLeavesOutAnUnusedSource gives a plain run of the queue,
// which executes every queued job whichever run is the latest, a source
// that another run changed: the revision stays. A plan that selects by
// earlier results, carries results or copies the source run still changes.
func TestPlanRevisionLeavesOutAnUnusedSource(t *testing.T) {
	plain := func(source string) PlannedRun { return plannedRun(source, []string{"a", "b"}, nil) }
	if PlanRevision("q", plain("r1")) != PlanRevision("q", plain("r2")) {
		t.Error("a plain run of the queue changed its revision with the latest run")
	}
	for name, change := range map[string]func(*PlannedRun){
		"selection": func(planned *PlannedRun) { planned.Request.Selection = "failed,unfinished" },
		"snapshot":  func(planned *PlannedRun) { planned.SnapshotFromSource = true },
		"changed":   func(planned *PlannedRun) { planned.Request.Filter.Changed = true },
		"exit code": func(planned *PlannedRun) { planned.Request.Filter.ExitCodes = []int{1} },
	} {
		first, second := plain("r1"), plain("r2")
		change(&first)
		change(&second)
		if PlanRevision("q", first) == PlanRevision("q", second) {
			t.Errorf("a plan that depends on its source by %s kept its revision for another source", name)
		}
	}
}

// TestCheckRunQueueRevision checks a run's revision against the project's
// queue: a project revision is refused as the other kind, a stale queue as
// changed, and a revision a guarded start was accepted with as already
// used, before the run would be planned again.
func TestCheckRunQueueRevision(t *testing.T) {
	_, paths := testRunner(t)
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "job", Command: []string{"true"}}}}); err != nil {
		t.Fatal(err)
	}
	current, err := CheckRunQueueRevision(paths, "")
	if err != nil || !project.IsQueueRevision(current.Queue) {
		t.Fatalf("CheckRunQueueRevision = %+v, %v", current, err)
	}
	if _, err := CheckRunQueueRevision(paths, current.Queue+".0123abcd"); err != nil {
		t.Errorf("a preview of the current queue: %v", err)
	}
	projectRevision, err := project.Revision(paths)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CheckRunQueueRevision(paths, projectRevision); !errors.Is(err, project.ErrRevisionKind) {
		t.Errorf("a project revision: error = %v, want ErrRevisionKind", err)
	}
	if _, err := CheckRunQueueRevision(paths, "q0000000000000000.0123abcd"); !errors.Is(err, project.ErrRevisionChanged) {
		t.Errorf("a stale queue: error = %v, want ErrRevisionChanged", err)
	}
	used := current.Queue + ".0123abcd"
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		t.Fatal(err)
	}
	meta.AcceptedStarts = map[string]model.AcceptedStart{used: {RunID: "first"}}
	if err := state.WriteJSON(paths.MetaFile, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckRunQueueRevision(paths, used); !errors.Is(err, project.ErrRevisionChanged) || !strings.Contains(err.Error(), "already started run first") {
		t.Errorf("an accepted revision: error = %v, want it named as used", err)
	}
}

// TestRunRevisionSkipsATrialsRevision has a smoke trial accepted with a
// preview's revision: the next preview names another, so a second trial of
// the same plan is not the first one replayed, while the real run the trial
// starts still takes the revision that was tried.
func TestRunRevisionSkipsATrialsRevision(t *testing.T) {
	baseDir := t.TempDir()
	paths, err := state.ResolveProjectPaths(baseDir, "exp")
	if err != nil {
		t.Fatal(err)
	}
	trialPaths, err := state.ResolveProjectPaths(baseDir, "exp"+state.SmokeProjectSuffix)
	if err != nil {
		t.Fatal(err)
	}
	planned := plannedRun("r1", []string{"a"}, nil)
	before, err := LoadRunRevision(paths)
	if err != nil {
		t.Fatal(err)
	}
	tried := before.Plan(planned)
	writeAccepted := func(paths state.ProjectPaths, revisions ...string) RunRevision {
		t.Helper()
		if err := os.MkdirAll(paths.ProjectDir, 0o700); err != nil {
			t.Fatal(err)
		}
		accepted := map[string]model.AcceptedStart{}
		for _, revision := range revisions {
			accepted[revision] = model.AcceptedStart{RunID: "run-of-" + revision}
		}
		if err := state.WriteJSON(paths.MetaFile, model.Meta{AcceptedStarts: accepted}); err != nil {
			t.Fatal(err)
		}
		loaded, err := LoadRunRevision(paths)
		if err != nil {
			t.Fatal(err)
		}
		return loaded
	}
	writeAccepted(trialPaths, tried)
	current, err := CheckRunQueueRevision(paths, tried)
	if err != nil {
		t.Fatalf("the real run was refused the tried revision: %v", err)
	}
	if err := CheckRunPlanRevision(tried, current, planned); err != nil {
		t.Errorf("the real run was refused the tried plan: %v", err)
	}
	fresh := current.Plan(planned)
	if fresh == tried {
		t.Fatalf("a preview after the trial repeats its revision %s", tried)
	}
	if err := CheckRunPlanRevision(fresh, current, planned); err != nil {
		t.Errorf("the fresh preview was refused: %v", err)
	}
	if err := CheckRunPlanRevision(fresh, current, plannedRun("r1", []string{"a", "b"}, nil)); !errors.Is(err, ErrPlanChanged) {
		t.Errorf("another plan: error = %v, want ErrPlanChanged", err)
	}
	// After the real run took the tried revision too, only the fresh one is
	// left.
	taken := writeAccepted(paths, tried)
	if _, err := CheckRunQueueRevision(paths, tried); !errors.Is(err, project.ErrRevisionChanged) {
		t.Errorf("the revision both took: error = %v, want ErrRevisionChanged", err)
	}
	if err := CheckRunPlanRevision(tried, taken, planned); !errors.Is(err, ErrPlanChanged) {
		t.Errorf("the plan of the revision both took: error = %v, want ErrPlanChanged", err)
	}
	if got := taken.Plan(planned); got != fresh {
		t.Errorf("preview = %s, want %s", got, fresh)
	}
}
