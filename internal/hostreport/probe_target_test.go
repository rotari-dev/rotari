package hostreport

import (
	"reflect"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

// A host's probe is made for the newest run that flagged it, else the one
// that last failed there, else the one that last ran there: that run's state
// directory and what its jobs needed. A probe-hosts run counts only where no
// other ran, and a host without a Slurm name has no command.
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
	unnamed.SlurmNode, unnamed.Need.Executor = false, "pbs"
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
		{"no Slurm name", []RunRecord{run("/a", "r1", 1, true, unnamed)}, "/a", "", []string{"/a"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := Build(test.runs, at(0), at(10)).Hosts[0]
			target := host.ProbeTarget
			if target == nil || target.Host != "n1" || target.BaseDir != test.base || target.RequireGPUs != test.gpus || !reflect.DeepEqual(target.RequireWritable, test.dirs) {
				t.Fatalf("target = %+v, want base %s, gpus %q, dirs %v", target, test.base, test.gpus, test.dirs)
			}
			wantExecutor, unconfirmed := "slurm", test.name == "no Slurm name"
			if unconfirmed {
				wantExecutor = "pbs"
			}
			if target.Executor != wantExecutor || target.HostUnconfirmed != unconfirmed || (target.Command == "") != unconfirmed {
				t.Errorf("target = %+v, want executor %s, unconfirmed and without a command %v", target, wantExecutor, unconfirmed)
			}
		})
	}
}

// A host's probe also checks what any earlier probe there missed, also one
// whose run it is not made for, and a flag stands until a job succeeds there
// or probes met all that the flagged jobs failed on.
func TestBuildKeepsAFlagUntilAProbeMetWhatFailed(t *testing.T) {
	at := func(hour int) time.Time { return base.Add(time.Duration(hour) * time.Hour) }
	verdict := func(dir string, met bool) hostprobe.Verdict {
		return hostprobe.Verdict{Kind: hostprobe.RequireWritable, Path: dir, Met: met}
	}
	probed := func(attempt Attempt, hour int, verdicts ...hostprobe.Verdict) Attempt {
		met := true
		for _, verdict := range verdicts {
			met = met && verdict.Met
		}
		attempt.SlurmNode = true
		attempt.Need.WorkingDirectory = "/work"
		attempt.Probes = []hostprobe.Report{{ProbedAt: at(hour), Met: met, Requirements: verdicts}}
		return attempt
	}
	stopped := func(verdicts ...hostprobe.Verdict) Attempt {
		return probed(failedAttempt("n1", time.Second, at(1), model.ProbeRequirementNotMetRule), 1, verdicts...)
	}
	other := probed(failedAttempt("n1", time.Second, at(1), "CUDA/GPU unavailable"), 1)
	flagged := func(attempts ...Attempt) RunRecord {
		return RunRecord{BaseDir: "/b", Project: "p", RunID: "r1", StartedAt: at(1), Attempts: attempts, Nodes: []runlineage.NodeFailure{{Host: "n1", Suggestion: "exclude"}}}
	}
	probe := func(hour int, verdicts ...hostprobe.Verdict) RunRecord {
		return RunRecord{BaseDir: "/probes", Project: model.ProbeHostsProject, RunID: "r2", StartedAt: at(hour), Attempts: []Attempt{probed(succeededAttempt("n1", at(hour)), hour, verdicts...)}}
	}
	readable := func(path string, met bool) hostprobe.Verdict {
		return hostprobe.Verdict{Kind: hostprobe.RequireReadable, Path: path, Met: met}
	}
	// Stopped by its wrapper's check, without a probe of its own.
	unreadable := probed(failedAttempt("n1", time.Second, at(1), model.FailureKindUnreadablePath), 1)
	unreadable.Failure.Kind = model.FailureKindUnreadablePath
	unreadable.Probes, unreadable.Unreadable = nil, []hostprobe.Probed{hostprobe.Unreadable(at(1), []string{"/work", "/data"})}
	job := RunRecord{BaseDir: "/b", Project: "p", RunID: "r3", StartedAt: at(3), Attempts: []Attempt{succeededAttempt("n1", at(3))}}
	missed := verdict("/data", false)
	for _, test := range []struct {
		name    string
		runs    []RunRecord
		cleared bool
		passed  bool
		dirs    []string
	}{
		{"no probe since", []RunRecord{flagged(stopped(missed))}, false, false, []string{"/data", "/work"}},
		{"another check passed", []RunRecord{flagged(stopped(missed)), probe(2, verdict("/work", true))}, false, true, []string{"/data", "/work"}},
		{"the check passed", []RunRecord{flagged(stopped(missed)), probe(2, verdict("/data", true))}, true, true, []string{"/work"}},
		{"one of two passed", []RunRecord{flagged(stopped(missed), stopped(verdict("/more", false))), probe(2, verdict("/data", true))}, false, true, []string{"/more", "/work"}},
		{"another cause", []RunRecord{flagged(other), probe(2, verdict("/work", true))}, false, true, []string{"/work"}},
		{"another cause beside", []RunRecord{flagged(stopped(missed), other), probe(2, verdict("/data", true))}, false, true, []string{"/work"}},
		{"paths unreadable, one read since", []RunRecord{flagged(unreadable), probe(2, readable("/data", true))}, false, true, []string{"/work"}},
		{"paths unreadable, all read since", []RunRecord{flagged(unreadable), probe(2, readable("/data", true), readable("/work", true))}, true, true, []string{"/work"}},
		{"paths unreadable, only written since", []RunRecord{flagged(unreadable), probe(2, verdict("/data", true), verdict("/work", true))}, false, true, []string{"/work"}},
		{"a job succeeded", []RunRecord{flagged(other), job}, true, false, []string{"/work"}},
		{"another run's probe missed one", []RunRecord{{BaseDir: "/b", Project: "p", RunID: "r1", Attempts: []Attempt{other}}, {
			BaseDir: "/probes", Project: model.ProbeHostsProject, RunID: "r2", Attempts: []Attempt{stopped(missed)},
		}}, false, false, []string{"/data", "/work"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := Build(test.runs, at(0), at(10)).Hosts[0]
			if host.SucceededAfterFlag != test.cleared || (host.ProbePassedAfterFlag != "") != test.passed {
				t.Errorf("succeeded after flag = %v, probe passed %q; want %v, %v", host.SucceededAfterFlag, host.ProbePassedAfterFlag, test.cleared, test.passed)
			}
			if !reflect.DeepEqual(host.ProbeTarget.RequireWritable, test.dirs) {
				t.Errorf("probe checks %v, want %v", host.ProbeTarget.RequireWritable, test.dirs)
			}
		})
	}
}
