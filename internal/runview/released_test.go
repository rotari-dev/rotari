package runview

import (
	"testing"

	"github.com/rotari-dev/rotari/internal/runlineage"
)

func TestReleasedRunLabel(t *testing.T) {
	for _, test := range []struct {
		released ReleasedRun
		want     string
	}{
		{ReleasedRun{ReleasedAt: "t", Counts: runlineage.Counts{Jobs: 13, Unfinished: 1}}, "released, 1 of 13 jobs unfinished"},
		{ReleasedRun{ReleasedAt: "t", Counts: runlineage.Counts{Jobs: 13, Unfinished: 1}, RetriedBy: []string{"R2", "R3"}}, "released, retried by R2 and 1 later run(s)"},
		{ReleasedRun{ReleasedAt: "t", Counts: runlineage.Counts{Jobs: 2, Succeeded: 2}}, "released"},
		{ReleasedRun{Counts: runlineage.Counts{Jobs: 2, Unfinished: 2}}, "no summary, 2 of 2 jobs unfinished"},
		{ReleasedRun{}, "no summary, no jobs recorded"},
	} {
		if got := test.released.Label(); got != test.want {
			t.Errorf("Label(%+v) = %q, want %q", test.released, got, test.want)
		}
	}
}
