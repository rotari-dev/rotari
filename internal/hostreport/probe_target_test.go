package hostreport

import (
	"reflect"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

// A host's probe is made for the newest run that flagged it, else the one
// that last failed there, else the one that last ran there: that run's state
// directory and what its jobs needed. A probe-hosts run counts only where no
// other ran, and a host without a Slurm name has no probe.
func TestBuildChoosesTheRunAHostsProbeIsFor(t *testing.T) {
	at := func(hour int) time.Time { return base.Add(time.Duration(hour) * time.Hour) }
	needing := func(attempt Attempt, dir string, gpus bool) Attempt {
		attempt.SlurmNode = true
		attempt.Need = runlineage.ProbeNeed{WorkingDirectory: dir, GPUs: gpus}
		return attempt
	}
	failed := func(hour int, dir string) Attempt {
		return needing(failedAttempt("n1", time.Second, at(hour), "x"), dir, false)
	}
	ran := func(hour int, dir string) Attempt { return needing(succeededAttempt("n1", at(hour)), dir, true) }
	run := func(base, id string, hour int, flagged bool, attempts ...Attempt) RunRecord {
		record := RunRecord{BaseDir: base, Project: "p", RunID: id, StartedAt: at(hour), Attempts: attempts}
		if flagged {
			record.Nodes = []runlineage.NodeFailure{{Host: "n1", Suggestion: "exclude"}}
		}
		return record
	}
	probeRun := run("/probes", "r9", 9, false, failed(9, "/probes"))
	probeRun.Project = model.ProbeHostsProject
	unnamed := failed(1, "/a")
	unnamed.SlurmNode = false
	for _, test := range []struct {
		name string
		runs []RunRecord
		base string
		gpus string
		dirs []string
	}{
		{"the newest flagging run", []RunRecord{
			run("/a", "r1", 1, true, failed(1, "/a/w")), run("/b", "r2", 2, true, failed(2, "/b/w"), failed(2, "/b/w"), failed(2, "relative"), ran(2, "/b/ok")),
			run("/c", "r3", 3, false, failed(3, "/c/w")),
		}, "/b", "", []string{"/b/w"}},
		{"the last failure", []RunRecord{
			run("/a", "r1", 1, false, failed(1, "/a/w")), run("/b", "r2", 2, false, failed(2, "/b/w")), run("/c", "r3", 3, false, ran(3, "/c/w")), probeRun,
		}, "/b", "", []string{"/b/w"}},
		{"the last job, at most three directories", []RunRecord{
			run("/a", "r1", 1, false, ran(1, "/a/w")), run("/b", "r2", 2, false, ran(2, "/1"), ran(2, "/2"), ran(2, "/3"), ran(2, "/4")), probeRun,
		}, "/b", "1", []string{"/1", "/2", "/3"}},
		{"only a probe", []RunRecord{probeRun}, "/probes", "", []string{"/probes"}},
		{"no Slurm name", []RunRecord{run("/a", "r1", 1, true, unnamed)}, "", "", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := Build(test.runs, at(0), at(10)).Hosts[0]
			target := host.ProbeTarget
			if test.base == "" {
				if target != nil {
					t.Fatalf("target = %+v, want none", target)
				}
				return
			}
			if target == nil || target.Host != "n1" || target.BaseDir != test.base || target.RequireGPUs != test.gpus || !reflect.DeepEqual(target.RequireWritable, test.dirs) {
				t.Errorf("target = %+v, want base %s, gpus %q, dirs %v", target, test.base, test.gpus, test.dirs)
			}
		})
	}
}
