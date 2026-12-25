package hostreport

import (
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

// ProbeTarget is the probe that looks at a host now, the state directory
// that records it, and the command that submits it, "" for an unconfirmed host.
type ProbeTarget struct {
	BaseDir string `json:"base_dir"`
	runlineage.ProbeTarget
	Command string `json:"command,omitempty"`
}

// How a run stands as the one a host's probe is made for, the best last.
const (
	// probeRound is a run of rotari probe-hosts itself, whose jobs need
	// nothing of the host: used only when no other ran there.
	probeRound = iota
	ranOnHost
	failedOnHost
	flaggedHost
)

// probeTargets gives each host its probe: for the
// newest run that flagged it, else the run that last failed there, else the
// run that last ran there. That run's state directory records it, and its
// attempts on the host, the failed ones where any failed, say what to check,
// and so do reports, every probe report of each host, whichever run saved it.
func probeTargets(runs []RunRecord, reports map[string][]hostprobe.Probed) map[string]*ProbeTarget {
	type choice struct {
		run   RunRecord
		rank  int
		at    time.Time
		needs []runlineage.ProbeNeed
	}
	slurmNodes := make(map[string]bool)
	chosen := make(map[string]choice)
	for _, run := range runs {
		flagged := make(map[string]runlineage.NodeFailure)
		for _, node := range run.Nodes {
			if node.Suggestion != "" {
				flagged[node.Host] = node
			}
		}
		// Each host's attempts in the run, all and the failed ones.
		here := make(map[string]*[2]choice)
		for _, attempt := range run.Attempts {
			slurmNodes[attempt.Host] = slurmNodes[attempt.Host] || attempt.SlurmNode
			both := here[attempt.Host]
			if both == nil {
				both = &[2]choice{{run: run, rank: ranOnHost}, {run: run, rank: failedOnHost}}
				here[attempt.Host] = both
			}
			for index := range both {
				if index == 1 && attempt.Status != runlineage.StatusFailed {
					continue
				}
				current := &both[index]
				current.needs = append(current.needs, attempt.Need)
				if attempt.At.After(current.at) {
					current.at = attempt.At
				}
			}
		}
		for host, both := range here {
			candidate := both[0]
			if len(both[1].needs) > 0 {
				candidate = both[1]
			}
			if run.Project == model.ProbeHostsProject {
				candidate.rank = probeRound
			}
			if node, ok := flagged[host]; ok {
				if node.GPUFault != nil {
					candidate.needs = append(candidate.needs, runlineage.ProbeNeed{GPUs: true, GPUFault: true})
				}
				// Flags are ordered by their runs' starts.
				candidate.rank, candidate.at = flaggedHost, run.StartedAt
			}
			best, seen := chosen[host]
			newer := candidate.at.After(best.at) || (candidate.at.Equal(best.at) && candidate.run.RunID > best.run.RunID)
			if !seen || candidate.rank > best.rank || (candidate.rank == best.rank && newer) {
				chosen[host] = candidate
			}
		}
	}
	targets := make(map[string]*ProbeTarget)
	for host, choice := range chosen {
		slurmNode := ""
		if slurmNodes[host] {
			slurmNode = host
		}
		target := &ProbeTarget{BaseDir: choice.run.BaseDir, ProbeTarget: *runlineage.NewHostProbeTarget(host, slurmNode, choice.needs, reports[host])}
		if !target.HostUnconfirmed {
			target.Command = target.ProbeTarget.Command(choice.run.BaseDir, executor.ShellQuote)
		}
		targets[host] = target
	}
	return targets
}
