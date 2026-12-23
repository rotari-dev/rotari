package mcp

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/hostreport"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/resolve"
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
// directory by basedir_ref.
type HostReportHost struct {
	Host               string             `json:"host"`
	Attempts           int                `json:"attempts"`
	Failed             int                `json:"failed"`
	QuickFailed        int                `json:"quick_failed"`
	Succeeded          int                `json:"succeeded"`
	Running            int                `json:"running"`
	Causes             []hostreport.Cause `json:"causes,omitempty"`
	LastSeen           string             `json:"last_seen,omitempty"`
	LastFailed         string             `json:"last_failed,omitempty"`
	LastSucceeded      string             `json:"last_succeeded,omitempty"`
	Flags              []HostReportFlag   `json:"flags,omitempty"`
	ExcludeOption      string             `json:"exclude_option,omitempty"`
	SucceededAfterFlag bool               `json:"succeeded_after_flag,omitempty"`
	Probe              *hostreport.Probe  `json:"probe,omitempty"`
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
	start := now.Add(-window)
	runs, problems := hostreport.Collect(state.NewStore(state.DirectoryMode(), state.FileMode()), baseDirs, input.Project, start, now)
	if len(baseDirs) > 0 && unreadableStateDirs(problems) == len(baseDirs) {
		return HostReportOutput{}, fmt.Errorf("no state directory could be read: %w", problems[0])
	}
	built := hostreport.Build(runs, start, now)
	hide := func(text string) string {
		for _, baseDir := range baseDirs {
			text = hideBaseDir(text, baseDir)
		}
		return text
	}
	output := HostReportOutput{Since: built.Since, Until: built.Until, Runs: built.Runs, Hosts: make([]HostReportHost, 0, len(built.Hosts)), Problems: make([]string, 0, len(problems))}
	for _, problem := range problems {
		output.Problems = append(output.Problems, hide(problem.Error()))
	}
	for _, host := range built.Hosts {
		shown := HostReportHost{
			Host: host.Host, Attempts: host.Attempts, Failed: host.Failed, QuickFailed: host.QuickFailed,
			Succeeded: host.Succeeded, Running: host.Running, Causes: host.Causes,
			LastSeen: host.LastSeen, LastFailed: host.LastFailed, LastSucceeded: host.LastSucceeded,
			ExcludeOption: host.ExcludeOption, SucceededAfterFlag: host.SucceededAfterFlag, Probe: host.Probe,
		}
		for _, flag := range host.Flags {
			shown.Flags = append(shown.Flags, HostReportFlag{
				BaseDirRef: basedirregistry.Ref(flag.BaseDir), BaseDirName: filepath.Base(flag.BaseDir),
				Project: flag.Project, RunID: flag.RunID, RunStartedAt: flag.RunStartedAt,
				QuickFailed: flag.QuickFailed, LastFailed: flag.LastFailed, Suggestion: flag.Suggestion,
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
			shown.Probe = &probe
		}
		output.Hosts = append(output.Hosts, shown)
	}
	return output, nil
}

// unreadableStateDirs counts the problems that are whole state directories.
func unreadableStateDirs(problems []joblist.Problem) int {
	count := 0
	for _, problem := range problems {
		if problem.Project == "" && problem.RunID == "" {
			count++
		}
	}
	return count
}
