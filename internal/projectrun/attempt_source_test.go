package projectrun

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

// TestAttemptSourceComparisonAndWarning compares attempt revisions with
// the run's: a new commit, a tree that became dirty, a failed read, and a
// lost repository differ; untracked paths alone, or uncommitted changes on
// the same commit both times, do not. The run warns once per revision,
// and once more when a repository passes the limit.
func TestAttemptSourceComparisonAndWarning(t *testing.T) {
	run := model.SourceRevision{Root: "/repo", VCS: "git", CommitID: "1111111111111111"}
	dirtyRun := model.SourceRevision{Root: "/repo", VCS: "git", CommitID: "1111111111111111", Dirty: true}
	revision := func(commit string, dirty bool, untracked int, err string) *model.SourceRevision {
		return &model.SourceRevision{Root: "/repo", VCS: "git", CommitID: commit, Dirty: dirty, Untracked: untracked, Error: err}
	}
	for _, test := range []struct {
		name    string
		attempt *model.SourceRevision
		run     model.SourceRevision
		change  string
		differs bool
	}{
		{"same", revision(run.CommitID, false, 0, ""), run, model.SourceUnchanged, false},
		{"untracked", revision(run.CommitID, false, 3, ""), run, model.SourceUnchanged, false},
		{"committed", revision("2222222222222222", false, 0, ""), run, model.SourceChanged, true},
		{"became dirty", revision(run.CommitID, true, 0, ""), run, model.SourceUnknown, true},
		{"dirty both times", revision(run.CommitID, true, 0, ""), dirtyRun, model.SourceUnknown, false},
		{"failed read", &model.SourceRevision{Root: "/repo", VCS: "git", Error: "git: timed out"}, run, model.SourceUnknown, true},
		{"no repository", nil, run, model.SourceUnknown, true},
	} {
		runRevision := test.run
		source := model.NewAttemptSource(test.attempt, &runRevision, "2026-12-22T00:00:00Z")
		if source.Change != test.change || source.Differs != test.differs {
			t.Errorf("%s: change %q, differs %v; want %q, %v", test.name, source.Change, source.Differs, test.change, test.differs)
		}
	}

	sources := newAttemptSources(nil, model.RunSources{Sources: []model.SourceRevision{run}})
	job := func(attempt int) model.JobSpec {
		return model.JobSpec{ID: "train", AttemptID: fmt.Sprintf("att-%d", attempt)}
	}
	unchanged := model.NewAttemptSource(revision(run.CommitID, false, 0, ""), &run, "")
	if warning := sources.warning(job(0), unchanged); warning != "" {
		t.Fatalf("an unchanged attempt warns %q", warning)
	}
	changed := model.NewAttemptSource(revision("2222222222222222", false, 0, ""), &run, "")
	want := "job train attempt att-1 started from git 222222222222 (clean), the run recorded git 111111111111 (clean) in /repo"
	if warning := sources.warning(job(1), changed); warning != want {
		t.Fatalf("warning = %q, want %q", warning, want)
	}
	if warning := sources.warning(job(2), changed); warning != "" {
		t.Fatalf("a second attempt at the same revision warns %q", warning)
	}
	failed := model.NewAttemptSource(&model.SourceRevision{Root: "/repo", VCS: "git", Error: "git: timed out"}, &run, "")
	if warning := sources.warning(job(3), failed); !strings.Contains(warning, "started from git unknown (git: timed out), the run recorded") {
		t.Fatalf("a failed read warns %q", warning)
	}
	for attempt := 4; attempt < 4+attemptSourceWarningLimit-2; attempt++ {
		next := model.NewAttemptSource(revision(fmt.Sprintf("%02d00000000000000", attempt), false, 0, ""), &run, "")
		if warning := sources.warning(job(attempt), next); warning == "" {
			t.Fatalf("attempt %d at a new revision does not warn", attempt)
		}
	}
	past := model.NewAttemptSource(revision("9999999999999999", false, 0, ""), &run, "")
	if warning := sources.warning(job(20), past); !strings.Contains(warning, "yet another revision of /repo; later ones are not warned about") {
		t.Fatalf("the revision past the limit warns %q", warning)
	}
	if warning := sources.warning(job(21), model.NewAttemptSource(revision("8888888888888888", false, 0, ""), &run, "")); warning != "" {
		t.Fatalf("a revision after the limit warns %q", warning)
	}
}
