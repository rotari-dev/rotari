package jobstatus

import (
	"strings"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/state"
)

// AttemptProbe is one report rotari probe saved in an attempt, or why it
// cannot be read.
type AttemptProbe struct {
	Name   string            `json:"name"`
	Report *hostprobe.Report `json:"report,omitempty"`
	Error  string            `json:"error,omitempty"`
}

// ReadProbes reads the probe reports of the attempt in jobDir, oldest first;
// none when the attempt saved none. Every renderer reads them here.
func ReadProbes(jobDir string) ([]AttemptProbe, error) {
	files, err := state.ReadAttemptProbes(jobDir)
	if err != nil || len(files) == 0 {
		return nil, err
	}
	probes := make([]AttemptProbe, 0, len(files))
	for _, file := range files {
		probe := AttemptProbe{Name: file.Name}
		if file.Err != nil {
			probe.Error = file.Err.Error()
		} else if report, err := hostprobe.Decode(file.Data); err != nil {
			probe.Error = err.Error()
		} else {
			probe.Report = &report
		}
		probes = append(probes, probe)
	}
	return probes, nil
}

// ProbeVerdict sums up an attempt's probes in a few words, as show and the
// Web UI's Probe column give it: the unmet requirements of the latest report
// that has some, else that a report is unreadable, else "ok". It is empty
// without probes. An unreadable report never hides a failed one.
func ProbeVerdict(probes []AttemptProbe) string {
	if len(probes) == 0 {
		return ""
	}
	failed, unreadable := "", false
	for _, probe := range probes {
		if probe.Report == nil {
			unreadable = true
			continue
		}
		var unmet []string
		for _, requirement := range probe.Report.Requirements {
			if !requirement.Met {
				unmet = append(unmet, requirement.String())
			}
		}
		if len(unmet) > 0 {
			failed = "FAIL " + strings.Join(unmet, "; ")
		}
	}
	switch {
	case failed != "":
		return failed
	case unreadable:
		return "unreadable report"
	default:
		return "ok"
	}
}
