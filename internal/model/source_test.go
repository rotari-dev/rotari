package model

import "testing"

func TestSourceForTakesTheInnermostRepository(t *testing.T) {
	sources := RunSources{Sources: []SourceRevision{{Root: "/work"}, {Root: "/work/vendor/lib"}}}
	for dir, want := range map[string]string{
		"/work":                "/work",
		"/work/src":            "/work",
		"/work/vendor/lib/a":   "/work/vendor/lib",
		"/work-other":          "",
		"/workspace/unrelated": "",
		"/":                    "",
	} {
		source, ok := sources.SourceFor(dir)
		if (want == "") == ok || source.Root != want {
			t.Errorf("SourceFor(%q) = %+v, %v; want %q", dir, source, ok, want)
		}
	}
}

func TestFormatSourceRevision(t *testing.T) {
	for _, test := range []struct {
		revision SourceRevision
		want     string
	}{
		{SourceRevision{VCS: "git", CommitID: "89281f8c3a1b2c3d4e5f"}, "git 89281f8c3a1b (clean)"},
		{SourceRevision{VCS: "git", CommitID: "89281f8c3a1b2c3d4e5f", Dirty: true}, "git 89281f8c3a1b (uncommitted changes)"},
		{SourceRevision{VCS: "git", CommitID: "89281f8c3a1b2c3d4e5f", Untracked: 1}, "git 89281f8c3a1b (1 untracked path)"},
		{SourceRevision{VCS: "git", CommitID: "89281f8c3a1b2c3d4e5f", Dirty: true, Untracked: 3}, "git 89281f8c3a1b (uncommitted changes, 3 untracked paths)"},
		{SourceRevision{VCS: "jj", CommitID: "1a2b3c4d5e6f7a8b", ChangeID: "kxqzmwuotplsvyrn"}, "jj 1a2b3c4d5e6f (change kxqzmwuotpls)"},
		{SourceRevision{VCS: "git", Error: "git: fatal"}, "git unknown (git: fatal)"},
	} {
		if got := FormatSourceRevision(test.revision); got != test.want {
			t.Errorf("FormatSourceRevision(%+v) = %q, want %q", test.revision, got, test.want)
		}
	}
	if got := SourceLabel(SourceRevision{Root: "/work", VCS: "git", CommitID: "abc"}); got != "git abc (clean) in /work" {
		t.Errorf("SourceLabel = %q", got)
	}
}

// A key is shared only by records that CompareSourceRevisions calls
// unchanged, whatever the order of the repositories.
func TestCodeKeyAgreesWithTheComparison(t *testing.T) {
	clean := SourceRevision{Root: "/a", VCS: "git", CommitID: "c1"}
	untracked := SourceRevision{Root: "/a", VCS: "git", CommitID: "c1", Untracked: 2}
	revisions := []SourceRevision{
		clean, untracked,
		{Root: "/a", VCS: "git", CommitID: "c1", Dirty: true},
		{Root: "/a", VCS: "git", CommitID: "c2"},
		{Root: "/a", VCS: "jj", CommitID: "c1", ChangeID: "x"},
		{Root: "/a", VCS: "jj", CommitID: "c3", ChangeID: "x"},
		{Root: "/a", VCS: "git", Error: "git: failed"},
	}
	for i := range revisions {
		for j := range revisions {
			from := RunSources{Sources: revisions[i : i+1]}.CodeKey()
			to := RunSources{Sources: revisions[j : j+1]}.CodeKey()
			same := from != "" && from == to
			if want := CompareSourceRevisions(&revisions[i], &revisions[j]) == SourceUnchanged; same != want {
				t.Errorf("keys of %+v and %+v equal: %v, the comparison says %v", revisions[i], revisions[j], same, want)
			}
		}
	}
	other := SourceRevision{Root: "/b", VCS: "git", CommitID: "c9"}
	both := RunSources{Sources: []SourceRevision{clean, other}}.CodeKey()
	if both == "" || both != (RunSources{Sources: []SourceRevision{other, untracked}}).CodeKey() {
		t.Errorf("two repositories in another order have another key: %q", both)
	}
	if both == (RunSources{Sources: []SourceRevision{clean}}).CodeKey() {
		t.Error("a run that recorded one of the repositories has the key of both")
	}
	if key := (RunSources{}).CodeKey(); key != "" {
		t.Errorf("a run without sources has the key %q", key)
	}
}
