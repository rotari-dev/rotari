package mcp

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/hostreport"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

// HostReportInput selects what rotari_host_report reads.
type HostReportInput struct {
	BaseDirRef string `json:"basedir_ref,omitempty" jsonschema:"read only this state directory (basedir_ref from rotari_list_projects); without it, every registered state directory"`
	Project    string `json:"project,omitempty" jsonschema:"read only this project's runs"`
	Since      string `json:"since,omitempty" jsonschema:"count attempts last seen within this window, such as 24h or 30d (default 7d)"`
}

// HostReportOutput is rotari host-report --json with state directories named
// by basedir_ref instead of their paths.
type HostReportOutput struct {
	Since string           `json:"since"`
	Until string           `json:"until"`
	Runs  int              `json:"runs"`
	Hosts []HostReportHost `json:"hosts"`
	// Problems are the state directories, projects, and runs that could not
	// be read and were left out.
	Problems []string `json:"problems"`
}

// HostReportHost is one host of the report, its flags naming their state
// directory by basedir_ref. It leaves out the failure marks that place
// every failure on the Web UI's timeline; recent_failures lists the newest.
type HostReportHost struct {
	Host                 string              `json:"host"`
	Hostnames            []string            `json:"hostnames,omitempty"`
	Attempts             int                 `json:"attempts"`
	Failed               int                 `json:"failed"`
	QuickFailed          int                 `json:"quick_failed"`
	Succeeded            int                 `json:"succeeded"`
	Running              int                 `json:"running"`
	Causes               []HostReportCause   `json:"causes,omitempty"`
	RecentFailures       []HostReportFailure `json:"recent_failures,omitempty"`
	LastSeen             string              `json:"last_seen,omitempty"`
	LastFailed           string              `json:"last_failed,omitempty"`
	LastSucceeded        string              `json:"last_succeeded,omitempty"`
	Flags                []HostReportFlag    `json:"flags,omitempty"`
	ExcludeOption        string              `json:"exclude_option,omitempty"`
	SucceededAfterFlag   bool                `json:"succeeded_after_flag,omitempty"`
	ProbePassedAfterFlag string              `json:"probe_passed_after_flag,omitempty"`
	Probe                *hostreport.Probe   `json:"probe,omitempty"`
}

// HostReportCause is a count of failures with one cause and the newest of
// them.
type HostReportCause struct {
	Kind  string            `json:"kind"`
	Cause string            `json:"cause"`
	Count int               `json:"count"`
	Last  HostReportFailure `json:"last"`
}

// HostReportFailure is one failed attempt on the host, its state directory
// named by basedir_ref.
type HostReportFailure struct {
	At             string  `json:"at"`
	BaseDirRef     string  `json:"basedir_ref"`
	BaseDirName    string  `json:"basedir_name"`
	Project        string  `json:"project"`
	RunID          string  `json:"run_id"`
	JobID          string  `json:"job_id"`
	JobName        string  `json:"job_name,omitempty"`
	AttemptID      string  `json:"attempt_id"`
	Kind           string  `json:"kind"`
	Cause          string  `json:"cause"`
	ElapsedSeconds float64 `json:"elapsed_seconds"`
	NodeIssue      bool    `json:"node_issue,omitempty"`
	// NodeAtFinish is how busy the host was as the attempt finished.
	NodeAtFinish *model.NodeLoad `json:"node_at_finish,omitempty"`
}

func hostReportFailure(failure hostreport.Failure) HostReportFailure {
	return HostReportFailure{
		At: failure.At, BaseDirRef: basedirregistry.Ref(failure.BaseDir), BaseDirName: filepath.Base(failure.BaseDir),
		Project: failure.Project, RunID: failure.RunID, JobID: failure.JobID, JobName: failure.JobName,
		AttemptID: failure.AttemptID, Kind: failure.Kind, Cause: failure.Cause, ElapsedSeconds: failure.ElapsedSeconds,
		NodeIssue: failure.NodeIssue, NodeAtFinish: failure.NodeAtFinish,
	}
}

// HostReportFlag is a run that flagged the host as a possible node issue.
type HostReportFlag struct {
	BaseDirRef   string `json:"basedir_ref"`
	BaseDirName  string `json:"basedir_name"`
	Project      string `json:"project"`
	RunID        string `json:"run_id"`
	RunStartedAt string `json:"run_started_at,omitempty"`
	QuickFailed  int    `json:"quick_failed"`
	LastFailed   string `json:"last_failed,omitempty"`
	Suggestion   string `json:"suggestion"`
	// GPUFault is a job's log line that shows a fault of the host's GPU.
	GPUFault *runlineage.GPUFault `json:"gpu_fault,omitempty"`
}

// redactedGPUFault is fault with the secrets its log line may hold hidden.
func redactedGPUFault(fault *runlineage.GPUFault) *runlineage.GPUFault {
	if fault == nil {
		return nil
	}
	return &runlineage.GPUFault{JobID: fault.JobID, Evidence: report.RedactPatterns(fault.Evidence)}
}

// hostReport gathers, as rotari host-report does, how attempts ended on each
// host across the registered state directories, or the one named.
func hostReport(masterDir string, input HostReportInput, now time.Time) (HostReportOutput, error) {
	since := input.Since
	if since == "" {
		since = hostreport.DefaultSinceText
	}
	window, err := joblist.ParseSince(since)
	if err != nil {
		return HostReportOutput{}, fmt.Errorf("invalid since %q: use a duration such as 24h or 7d", since)
	}
	if input.Project != "" && !state.IsValidPathElement(input.Project) {
		return HostReportOutput{}, fmt.Errorf("invalid project name %q", input.Project)
	}
	var baseDirs []string
	if input.BaseDirRef != "" {
		baseDir, err := basedirregistry.Find(masterDir, input.BaseDirRef)
		if err != nil {
			return HostReportOutput{}, err
		}
		baseDirs = []string{baseDir}
	} else if baseDirs, _, err = basedirregistry.Discover(masterDir); err != nil {
		return HostReportOutput{}, err
	}
	if input.Project != "" {
		found := false
		for _, baseDir := range baseDirs {
			found = found || resolve.ProjectExists(baseDir, input.Project)
		}
		if !found {
			return HostReportOutput{}, fmt.Errorf("project %q does not exist in the registered state directories; rotari_list_projects lists them", input.Project)
		}
	}
	gathered, err := hostreport.Gather(state.NewStore(state.DirectoryMode(), state.FileMode()), baseDirs, input.Project, window, now)
	hide := func(text string) string {
		for _, baseDir := range baseDirs {
			text = hideBaseDir(text, baseDir)
		}
		return text
	}
	if err != nil {
		return HostReportOutput{}, errors.New(hide(err.Error()))
	}
	built := gathered.Report
	output := HostReportOutput{Since: built.Since, Until: built.Until, Runs: built.Runs, Hosts: make([]HostReportHost, 0, len(built.Hosts)), Problems: make([]string, 0, len(gathered.Problems))}
	for _, problem := range gathered.Problems {
		output.Problems = append(output.Problems, hide(problem))
	}
	for _, host := range built.Hosts {
		shown := HostReportHost{
			Host: host.Host, Hostnames: host.Hostnames, Attempts: host.Attempts, Failed: host.Failed, QuickFailed: host.QuickFailed,
			Succeeded: host.Succeeded, Running: host.Running,
			LastSeen: host.LastSeen, LastFailed: host.LastFailed, LastSucceeded: host.LastSucceeded,
			ExcludeOption: host.ExcludeOption, SucceededAfterFlag: host.SucceededAfterFlag, ProbePassedAfterFlag: host.ProbePassedAfterFlag, Probe: host.Probe,
		}
		for _, cause := range host.Causes {
			shown.Causes = append(shown.Causes, HostReportCause{Kind: cause.Kind, Cause: cause.Cause, Count: cause.Count, Last: hostReportFailure(cause.Last)})
		}
		for _, failure := range host.RecentFailures {
			shown.RecentFailures = append(shown.RecentFailures, hostReportFailure(failure))
		}
		for _, flag := range host.Flags {
			shown.Flags = append(shown.Flags, HostReportFlag{
				BaseDirRef: basedirregistry.Ref(flag.BaseDir), BaseDirName: filepath.Base(flag.BaseDir),
				Project: flag.Project, RunID: flag.RunID, RunStartedAt: flag.RunStartedAt,
				QuickFailed: flag.QuickFailed, LastFailed: flag.LastFailed, Suggestion: flag.Suggestion, GPUFault: redactedGPUFault(flag.GPUFault),
			})
		}
		if host.Probe != nil && host.Probe.Latest != nil {
			// A probed directory can lie under a state directory, whose path
			// no tool returns.
			probe := *host.Probe
			latest := *probe.Latest
			latest.LocalDisks = append([]hostreport.Disk(nil), latest.LocalDisks...)
			for index := range latest.LocalDisks {
				latest.LocalDisks[index].Path = hide(latest.LocalDisks[index].Path)
			}
			probe.Latest = &latest
			if probe.Checked != nil {
				checked := *probe.Checked
				checked.Requirements = append([]hostprobe.Verdict(nil), checked.Requirements...)
				for index := range checked.Requirements {
					verdict := &checked.Requirements[index]
					verdict.Path, verdict.Have = hide(verdict.Path), hide(verdict.Have)
				}
				probe.Checked = &checked
			}
			shown.Probe = &probe
		}
		output.Hosts = append(output.Hosts, shown)
	}
	return output, nil
}
