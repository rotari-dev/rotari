package web

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/sourcerev"
)

// graphText draws a repository one row a line: lane, commit or fold, runs.
func graphText(repository SourceRepository) string {
	var lines []string
	for _, row := range repository.Rows {
		text := fmt.Sprintf("%d %s", row.Lane, row.CommitID)
		if row.Folded > 0 {
			text = fmt.Sprintf("%d folded %d", row.Lane, row.Folded)
		}
		for _, version := range row.Versions {
			if version.Earlier {
				text += " earlier " + version.CommitID
			}
			for _, run := range version.Runs {
				text += " " + run.RunID
			}
		}
		if row.Continues {
			text += " ..."
		}
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n")
}

func commits(lines ...string) sourcerev.History {
	var history sourcerev.History
	for _, line := range lines {
		name, parents, _ := strings.Cut(line, " ")
		// "change/commit" is a jj commit, and "change/commit!" a hidden one.
		change, id, jj := strings.Cut(name, "/")
		if !jj {
			change, id = "", name
		}
		commit := sourcerev.Commit{ID: strings.TrimSuffix(id, "!"), ChangeID: change, Hidden: strings.HasSuffix(id, "!"), Parents: strings.Fields(parents)}
		history.Commits = append(history.Commits, commit)
	}
	return history
}

func ran(pairs ...string) []RecordedSource {
	var recorded []RecordedSource
	for _, pair := range pairs {
		run, commit, _ := strings.Cut(pair, "@")
		recorded = append(recorded, RecordedSource{RunID: run, Revision: model.SourceRevision{Root: "/w", VCS: "git", CommitID: commit}})
	}
	return recorded
}

func TestBuildSourceRepository(t *testing.T) {
	for name, test := range map[string]struct {
		history  sourcerev.History
		recorded []RecordedSource
		want     string
		edges    []SourceEdge
		lanes    int
	}{
		"runs of one commit": {
			commits("a z"), ran("r2@a", "r1@a"),
			"0 a r2 r1 ...", nil, 1,
		},
		"a fork": {
			commits("d c", "c b", "s b", "b z"), ran("r3@d", "r2@s", "r1@b"),
			"0 d r3\n0 c\n1 s r2\n0 b r1 ...",
			[]SourceEdge{{0, 1, 0}, {1, 3, 0}, {2, 3, 1}}, 2,
		},
		"a fork without a run where it starts": {
			commits("d b", "s b", "b z"), ran("r3@d", "r2@s"),
			"0 d r3\n1 s r2\n0 b ...", []SourceEdge{{0, 2, 0}, {1, 2, 1}}, 2,
		},
		"a merge": {
			commits("m a b", "b f", "a f", "f"), ran("r2@m", "r1@f"),
			"0 m r2\n1 b\n0 a\n0 f r1",
			[]SourceEdge{{0, 2, 0}, {0, 1, 1}, {1, 3, 1}, {2, 3, 0}}, 2,
		},
		"a line without runs": {
			commits("e d", "d c", "c b", "b a", "a"), ran("r2@e", "r1@a"),
			"0 e r2\n0 folded 3\n0 a r1", []SourceEdge{{0, 1, 0}, {1, 2, 0}}, 1,
		},
		"two histories": {
			commits("b a", "a", "y"), ran("r3@b", "r2@y", "r1@a"),
			"0 b r3\n0 a r1\n0 y r2", []SourceEdge{{0, 1, 0}}, 1,
		},
		"a jj change edited between runs": {
			commits("x/x3 b1", "x/x2! b1", "x/x1! b1", "b/b1 z"), ran("r4@x2", "r3@x3", "r2@x1", "r1@x2"),
			"0 x3 r3 earlier x2 r4 r1 earlier x1 r2 ...", nil, 1,
		},
		"a jj change rebased, and one abandoned": {
			commits("c/c2 b2", "b/b2 a1", "c/c1! b1", "b/b1! a1", "q/q1! a1", "a/a1 z"), ran("r3@c1", "r2@q1", "r1@b1"),
			"0 c2 earlier c1 r3\n0 b2 earlier b1 r1\n1 q1 r2\n0 a1 ...",
			[]SourceEdge{{0, 1, 0}, {1, 3, 0}, {2, 3, 1}}, 2,
		},
		"a divergent jj change": {
			commits("x/x2 a1", "x/x1 a1", "a/a1 z"), ran("r2@x2", "r1@x1"),
			"0 x2 r2\n1 x1 r1\n0 a1 ...", []SourceEdge{{0, 2, 0}, {1, 2, 1}}, 2,
		},
		"abandoned jj changes that were reordered": {
			commits("p/p2! q1", "q/q1! p1", "p/p1! o"), ran("r2@p2", "r1@q1"),
			"0 p2 r2\n0 q1 r1", []SourceEdge{{0, 1, 0}}, 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := BuildSourceRepository(test.recorded, test.history)
			if text := graphText(got); text != test.want {
				t.Errorf("rows:\n%s\nwant:\n%s", text, test.want)
			}
			if !reflect.DeepEqual(got.Edges, test.edges) || got.Lanes != test.lanes {
				t.Errorf("edges %v in %d lanes, want %v in %d", got.Edges, got.Lanes, test.edges, test.lanes)
			}
		})
	}
}

func TestBuildSourceRepositoryKeepsRunsItCannotPlace(t *testing.T) {
	recorded := ran("r3@gone", "r2@a", "r1@gone")
	recorded[1].Revision.Dirty, recorded[1].Revision.Untracked = true, 2
	recorded = append(recorded, RecordedSource{RunID: "r0", Revision: model.SourceRevision{Root: "/w", VCS: "git", Error: "git: failed"}})
	got := BuildSourceRepository(recorded, commits("a"))
	if len(got.Unplaced) != 1 || len(got.Unplaced[0].Runs) != 2 || got.Unplaced[0].Runs[1].RunID != "r1" {
		t.Errorf("unplaced = %+v", got.Unplaced)
	}
	if run := got.Rows[0].Versions[0].Runs[0]; !run.Dirty || run.Untracked != 2 {
		t.Errorf("run = %+v, want its uncommitted changes", run)
	}
	if len(got.Failed) != 1 || got.Failed[0].Error != "git: failed" || got.Root != "/w" {
		t.Errorf("repository = %+v", got)
	}
}
