package jobstatus

import (
	"fmt"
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

// ProbeLines gives each probe in a line, as show -j and the job report list
// them: when and where it ran, the GPUs it saw, and each requirement, or why
// its report cannot be read.
func ProbeLines(probes []AttemptProbe) []string {
	lines := make([]string, 0, len(probes))
	for _, probe := range probes {
		if probe.Report == nil {
			lines = append(lines, probe.Name+": unreadable ("+probe.Error+")")
			continue
		}
		lines = append(lines, probeSummaryLine(*probe.Report))
	}
	return lines
}

func probeSummaryLine(report hostprobe.Report) string {
	host := report.Host
	if host == "" {
		host = "unknown host"
	}
	parts := []string{report.ProbedAt.Local().Format("2006-01-02 15:04:05"), "on " + host}
	if report.GPUs.Usable != nil {
		noun := "GPUs"
		if *report.GPUs.Usable == 1 {
			noun = "GPU"
		}
		gpus := fmt.Sprintf("%d %s usable", *report.GPUs.Usable, noun)
		if report.GPUs.DriverCUDAVersion != nil {
			gpus += " (driver CUDA " + *report.GPUs.DriverCUDAVersion + ")"
		}
		parts = append(parts, gpus)
	} else {
		parts = append(parts, "GPUs unknown")
	}
	for _, verdict := range report.Requirements {
		mark := "ok"
		if !verdict.Met {
			mark = "FAIL"
		}
		parts = append(parts, mark+" "+verdict.String())
	}
	return strings.Join(parts, ", ")
}

// FewestGPUsSeen returns the fewest usable GPUs a report in probes saw when
// that is fewer than allocated, the GPUs the attempt's wrapper recorded as
// allocated, and false when no report saw fewer or either count is unknown.
// A job allocated GPUs that its process cannot see points at the node, not at
// what the job asked for.
func FewestGPUsSeen(allocated *int, probes []AttemptProbe) (int, bool) {
	if allocated == nil {
		return 0, false
	}
	fewest, found := 0, false
	for _, probe := range probes {
		if probe.Report == nil || probe.Report.GPUs.Usable == nil {
			continue
		}
		if usable := *probe.Report.GPUs.Usable; usable < *allocated && (!found || usable < fewest) {
			fewest, found = usable, true
		}
	}
	return fewest, found
}
