package runlineage

import (
	"reflect"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func followed(job Job, runID, jobID string) Job {
	job.Origin = &model.JobOrigin{RunID: runID, JobID: jobID}
	return job
}

// Each job is followed through retries, branches, renames, and a job added
// again by name, to the newest run that has it.
func TestLatestFollowsEachJobToItsNewestRun(t *testing.T) {
	start := Run{ID: "run-1", Jobs: []Job{
		job("ok", StatusSuccess, "true"),
		job("flaky", StatusFailed, "false"),
		job("oom", StatusFailed, "train"),
		job("renamed", StatusFailed, "false"),
		job("left", StatusFailed, "false"),
		{Spec: model.JobSpec{ID: "unnamed-id", Command: []string{"false"}}, Status: StatusFailed},
	}}
	carriedOK := followed(job("ok", StatusSuccess, "true"), "run-1", "ok-id")
	carriedOK.Carried = true
	renamed := followed(job("renamed-v2", StatusSuccess, "true"), "run-1", "renamed-id")
	renamed.Spec.ID = "renamed-v2-id"
	later := []Run{
		// A retry of run-1: ok carries, flaky still fails, renamed is fixed
		// under a new name and ID.
		{ID: "run-2", Jobs: []Job{
			carriedOK,
			followed(job("flaky", StatusFailed, "false"), "run-1", "flaky-id"),
			followed(job("oom", StatusFailed, "train"), "run-1", "oom-id"),
			renamed,
			followed(job("left", StatusFailed, "false"), "run-1", "left-id"),
			followed(Job{Spec: model.JobSpec{ID: "unnamed-id"}, Status: StatusFailed}, "run-1", "unnamed-id"),
		}},
		// A rerun of a run before run-1: left continues by its name though
		// its origin is outside the chain; a new unnamed job continues
		// nothing.
		{ID: "branch", Jobs: []Job{
			followed(job("left", StatusSuccess, "true"), "run-0", "left-id"),
			{Spec: model.JobSpec{ID: "new-unnamed-id"}, Status: StatusSuccess},
		}},
		// A run that ignores ok's name: ok-v2 carries ok by origin, and a
		// new job reusing the name ok does not take it over.
		{ID: "reuse", Jobs: []Job{
			followed(job("ok-v2", StatusSuccess, "true"), "run-2", "ok-id"),
			job("ok", StatusFailed, "other"),
		}},
		// oom added again by name, without an origin, as a run of its own.
		{ID: "run-3", Jobs: []Job{job("oom", StatusSuccess, "train", "--mem=56G")}},
		// A retry of run-2, branching from it after run-3.
		{ID: "run-4", Jobs: []Job{
			followed(job("flaky", StatusUnfinished, "false"), "run-2", "flaky-id"),
			followed(job("renamed-v2", StatusSuccess, "true"), "run-2", "renamed-v2-id"),
		}},
	}
	result := Latest(start, later)
	want := []LatestJob{
		{Name: "ok", JobID: "ok-id", LatestRunID: "reuse", LatestJobID: "ok-v2-id", Status: StatusSuccess, MatchedBy: MatchedByOrigin},
		{Name: "flaky", JobID: "flaky-id", LatestRunID: "run-4", LatestJobID: "flaky-id", Status: StatusUnfinished, MatchedBy: MatchedByOrigin, FailedLater: true},
		{Name: "oom", JobID: "oom-id", LatestRunID: "run-3", LatestJobID: "oom-id", Status: StatusSuccess, MatchedBy: MatchedByName, FailedLater: true},
		{Name: "renamed", JobID: "renamed-id", LatestRunID: "run-4", LatestJobID: "renamed-v2-id", Status: StatusSuccess, MatchedBy: MatchedByOrigin},
		{Name: "left", JobID: "left-id", LatestRunID: "branch", LatestJobID: "left-id", Status: StatusSuccess, MatchedBy: MatchedByName, FailedLater: true},
		{Name: "unnamed-id", JobID: "unnamed-id", LatestRunID: "run-2", LatestJobID: "unnamed-id", Status: StatusFailed, MatchedBy: MatchedByOrigin, FailedLater: true},
	}
	if !reflect.DeepEqual(result.Jobs, want) {
		t.Fatalf("jobs = %+v\nwant %+v", result.Jobs, want)
	}
	if result.RunID != "run-1" || result.LatestRunID != "run-4" || !reflect.DeepEqual(result.LaterRuns, []string{"run-2", "branch", "reuse", "run-3", "run-4"}) {
		t.Fatalf("runs = %s latest %s later %v", result.RunID, result.LatestRunID, result.LaterRuns)
	}
	if want := (Counts{Jobs: 6, Succeeded: 4, Failed: 1, Unfinished: 1}); result.Counts != want {
		t.Fatalf("counts = %+v, want %+v", result.Counts, want)
	}
}

// A run that no later run continues is its own latest run, and a name two
// jobs share is not matched by name.
func TestLatestWithoutLaterRunsAndAmbiguousNames(t *testing.T) {
	first := Job{Spec: model.JobSpec{ID: "a-1", Name: "a"}, Status: StatusFailed}
	second := Job{Spec: model.JobSpec{ID: "a-2", Name: "a"}, Status: StatusFailed}
	start := Run{ID: "run-1", Jobs: []Job{first, second}}
	result := Latest(start, []Run{{ID: "run-2", Jobs: []Job{job("a", StatusSuccess, "true")}}})
	if result.LatestRunID != "run-1" || len(result.LaterRuns) != 0 || result.Counts.Failed != 2 {
		t.Fatalf("result = %+v", result)
	}
	for _, latest := range result.Jobs {
		if latest.LatestRunID != "run-1" || latest.MatchedBy != "" {
			t.Fatalf("job = %+v, want it in run-1", latest)
		}
	}
}
