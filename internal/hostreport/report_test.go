package hostreport

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

func ptr[T any](value T) *T { return &value }

var base = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

func failedAttempt(host string, elapsed time.Duration, at time.Time, cause string) Attempt {
	return Attempt{Host: host, Status: runlineage.StatusFailed, Elapsed: elapsed, At: at, Failure: runlineage.JobFailure{Kind: "diagnosis", Cause: cause}}
}

func succeededAttempt(host string, at time.Time) Attempt {
	return Attempt{Host: host, Status: runlineage.StatusSuccess, Elapsed: time.Hour, At: at}
}

// Build counts each attempt on its host, by outcome and cause, and keeps the
// newest time of each outcome.
func TestBuildCountsAttemptsPerHost(t *testing.T) {
	runs := []RunRecord{{
		BaseDir: "/b", Project: "p", RunID: "r1", StartedAt: base,
		Attempts: []Attempt{
			failedAttempt("gpu12", 10*time.Second, base.Add(time.Minute), "Required path not readable on the node"),
			failedAttempt("gpu12", 2*time.Hour, base.Add(3*time.Hour), "CUDA/GPU unavailable"),
			failedAttempt("gpu12", 20*time.Second, base.Add(2*time.Minute), "Required path not readable on the node"),
			succeededAttempt("gpu12", base.Add(time.Hour)),
			{Host: "gpu07", Status: runlineage.StatusUnfinished, Elapsed: time.Hour, At: base.Add(4 * time.Hour)},
		},
	}}
	report := Build(runs, base.Add(-time.Hour), base.Add(5*time.Hour))
	if report.Runs != 1 || len(report.Hosts) != 2 {
		t.Fatalf("report = %+v, want one run and two hosts", report)
	}
	gpu12 := report.Hosts[0]
	if gpu12.Host != "gpu12" || gpu12.Attempts != 4 || gpu12.Failed != 3 || gpu12.QuickFailed != 2 || gpu12.Succeeded != 1 || gpu12.Running != 0 {
		t.Errorf("gpu12 counts = %+v", gpu12)
	}
	if len(gpu12.Causes) != 2 || gpu12.Causes[0].Cause != "Required path not readable on the node" || gpu12.Causes[0].Count != 2 || gpu12.Causes[1].Count != 1 {
		t.Errorf("gpu12 causes = %+v, want the most frequent first", gpu12.Causes)
	}
	if gpu12.LastFailed != base.Add(3*time.Hour).Format(time.RFC3339) || gpu12.LastSucceeded != base.Add(time.Hour).Format(time.RFC3339) || gpu12.LastSeen != gpu12.LastFailed {
		t.Errorf("gpu12 times = seen %s, failed %s, succeeded %s", gpu12.LastSeen, gpu12.LastFailed, gpu12.LastSucceeded)
	}
	if gpu07 := report.Hosts[1]; gpu07.Running != 1 || gpu07.Failed != 0 || gpu07.LastFailed != "" {
		t.Errorf("gpu07 = %+v, want one running attempt and no failure", gpu07)
	}
}

// A host is flagged only through runlineage.NodeFailures' suggestion on a
// run, newest run first, and flagged hosts come first even with fewer
// failures than others.
func TestBuildFlagsHostsThroughNodeFailures(t *testing.T) {
	runs := []RunRecord{
		{
			BaseDir: "/b", Project: "p", RunID: "r1", StartedAt: base,
			Attempts: []Attempt{failedAttempt("gpu03", 5*time.Second, base, "x"), failedAttempt("gpu03", 5*time.Second, base, "x")},
			Nodes:    []runlineage.NodeFailure{{Host: "gpu03", QuickFailed: 2, Suggestion: "old", ExcludeOption: "--exclude=gpu03-old"}},
		},
		{
			BaseDir: "/b", Project: "q", RunID: "r2", StartedAt: base.Add(time.Hour),
			Attempts: []Attempt{
				failedAttempt("gpu03", 5*time.Second, base.Add(time.Hour), "x"),
				failedAttempt("gpu09", 5*time.Second, base.Add(time.Hour), "y"),
				failedAttempt("gpu09", 5*time.Second, base.Add(time.Hour), "y"),
				failedAttempt("gpu09", 5*time.Second, base.Add(time.Hour), "y"),
			},
			// A host without a suggestion is not flagged.
			Nodes: []runlineage.NodeFailure{{Host: "gpu03", QuickFailed: 1, Suggestion: "new", ExcludeOption: "--exclude=gpu03"}, {Host: "gpu09", QuickFailed: 3}},
		},
		// A run with no attempt in the window flags nothing.
		{BaseDir: "/b", Project: "p", RunID: "r0", Nodes: []runlineage.NodeFailure{{Host: "gpu09", Suggestion: "outside"}}},
	}
	report := Build(runs, base, base.Add(2*time.Hour))
	if report.Runs != 2 {
		t.Errorf("runs = %d, want 2", report.Runs)
	}
	if len(report.Hosts) != 2 || report.Hosts[0].Host != "gpu03" || report.Hosts[1].Host != "gpu09" {
		t.Fatalf("hosts = %+v, want the flagged gpu03 first", report.Hosts)
	}
	flags := report.Hosts[0].Flags
	if len(flags) != 2 || flags[0].RunID != "r2" || flags[1].RunID != "r1" || flags[0].Project != "q" || flags[0].Suggestion != "new" {
		t.Errorf("gpu03 flags = %+v, want r2 then r1", flags)
	}
	if report.Hosts[0].ExcludeOption != "--exclude=gpu03" {
		t.Errorf("exclude option = %q, want the newest flag's", report.Hosts[0].ExcludeOption)
	}
	if len(report.Hosts[1].Flags) != 0 {
		t.Errorf("gpu09 flags = %+v, want none", report.Hosts[1].Flags)
	}
	// A failure is a possible node issue where its own run flagged its
	// host; the timeline marks carry the same.
	for _, host := range report.Hosts {
		if len(host.FailureMarks) != host.Failed || len(host.RecentFailures) != host.Failed {
			t.Fatalf("%s: %d marks and %d failures listed, want %d", host.Host, len(host.FailureMarks), len(host.RecentFailures), host.Failed)
		}
		for index, failure := range host.RecentFailures {
			want := host.Host == "gpu03"
			if failure.NodeIssue != want || host.FailureMarks[index].NodeIssue != want || host.FailureMarks[index].At != failure.At {
				t.Errorf("%s failure %+v, mark %+v: want node_issue %v", host.Host, failure, host.FailureMarks[index], want)
			}
		}
	}
}

// The probe keeps the newest report's facts of the node only, leaving out
// shared file systems, and counts attempts that saw fewer GPUs than they
// were allocated.
func TestBuildKeepsTheNodeFactsOfProbeReports(t *testing.T) {
	report := func(at time.Time, driver string) hostprobe.Report {
		return hostprobe.Report{
			ProbedAt: at,
			Memory:   hostprobe.Memory{HostTotalBytes: ptr(uint64(512)), CgroupLimitBytes: ptr(uint64(64))},
			GPUs:     hostprobe.GPUs{Usable: ptr(1), DriverCUDAVersion: ptr("12.4"), Devices: []hostprobe.GPU{{DriverVersion: driver}}},
			Disks: []hostprobe.Disk{
				{Path: "/tmp", Status: hostprobe.StatusOK, FSType: "ext4", FreeBytes: ptr(uint64(10))},
				{Path: "/data", Status: hostprobe.StatusOK, FSType: "nfs", FreeBytes: ptr(uint64(99))},
				{Path: "/gone", Status: hostprobe.StatusFailed},
			},
		}
	}
	older := succeededAttempt("gpu12", base)
	older.AttemptID, older.Probes, older.FewerGPUs = "a1", []hostprobe.Report{report(base, "535")}, true
	newer := succeededAttempt("gpu12", base.Add(time.Hour))
	newer.AttemptID, newer.Probes = "a2", []hostprobe.Report{report(base.Add(time.Hour), "550")}
	plain := succeededAttempt("gpu12", base.Add(2*time.Hour))
	result := Build([]RunRecord{{RunID: "r", Attempts: []Attempt{newer, older, plain}}}, base, base.Add(3*time.Hour))
	probe := result.Hosts[0].Probe
	if probe == nil || probe.Attempts != 2 || probe.FewerGPUs != 1 {
		t.Fatalf("probe = %+v, want two probed attempts, one with fewer GPUs", probe)
	}
	latest := probe.Latest
	if latest == nil || latest.AttemptID != "a2" || latest.DriverVersion != "550" || latest.DriverCUDAVersion != "12.4" || latest.MemoryTotalBytes == nil || *latest.MemoryTotalBytes != 512 {
		t.Fatalf("latest = %+v, want the newer report's node facts", latest)
	}
	if len(latest.LocalDisks) != 1 || latest.LocalDisks[0].Path != "/tmp" {
		t.Errorf("local disks = %+v, want /tmp only", latest.LocalDisks)
	}
}

// The checks shown are of the newest probe that checked something, so a later
// one without requirements leaves an unmet requirement in sight.
func TestBuildKeepsTheNewestProbeChecks(t *testing.T) {
	probed := func(id string, at time.Time, met bool, verdicts ...hostprobe.Verdict) Attempt {
		attempt := succeededAttempt("gpu12", at)
		attempt.AttemptID, attempt.Probes = id, []hostprobe.Report{{ProbedAt: at, Met: met, Requirements: verdicts}}
		return attempt
	}
	writable := hostprobe.Verdict{Kind: hostprobe.RequireWritable, Path: "/data"}
	met, unmet := writable, writable
	met.Met, met.Have = true, "writable"
	unmet.Have = "write timed out"
	first, second, plain := probed("a1", base, true, met), probed("a2", base.Add(time.Hour), false, unmet), probed("a3", base.Add(2*time.Hour), true)
	build := func(attempts ...Attempt) *Probe {
		return Build([]RunRecord{{RunID: "r", Attempts: attempts}}, base, base.Add(3*time.Hour)).Hosts[0].Probe
	}
	probe := build(second, plain, first)
	if probe.Latest.AttemptID != "a3" || probe.Checked == nil || probe.Checked.AttemptID != "a2" || probe.Checked.Met || len(probe.Checked.Requirements) != 1 || probe.Checked.Requirements[0] != unmet {
		t.Errorf("probe = %+v, checked %+v, want a3's facts and a2's checks", probe, probe.Checked)
	}
	if probe := build(plain); probe.Checked != nil {
		t.Errorf("checked = %+v for a probe without requirements, want none", probe.Checked)
	}
}

// A flagged host where an attempt succeeded after the last failure in a run
// that flagged it is ordered by its failures, not first.
func TestBuildOrdersARecoveredFlaggedHostByItsFailures(t *testing.T) {
	runs := []RunRecord{
		{
			RunID: "flagging", StartedAt: base,
			Attempts: []Attempt{failedAttempt("pscl7", 5*time.Second, base.Add(time.Minute), "x"), failedAttempt("pscl7", 5*time.Second, base.Add(2*time.Minute), "x")},
			Nodes:    []runlineage.NodeFailure{{Host: "pscl7", QuickFailed: 2, Suggestion: "s", ExcludeOption: "--exclude=pscl7"}},
		},
		{RunID: "later", StartedAt: base.Add(time.Hour), Attempts: []Attempt{succeededAttempt("pscl7", base.Add(2*time.Hour))}},
		{
			RunID: "other", StartedAt: base,
			Attempts: []Attempt{
				failedAttempt("kg2103", 5*time.Second, base, "y"), failedAttempt("kg2103", 5*time.Second, base, "y"),
				failedAttempt("kg2103", 5*time.Second, base, "y"),
			},
		},
	}
	report := Build(runs, base, base.Add(3*time.Hour))
	if len(report.Hosts) != 2 || report.Hosts[0].Host != "kg2103" {
		t.Fatalf("hosts = %+v, want kg2103's three quick failures before the recovered pscl7", report.Hosts)
	}
	pscl7 := report.Hosts[1]
	if !pscl7.SucceededAfterFlag || len(pscl7.Flags) != 1 || pscl7.Flags[0].LastFailed != base.Add(2*time.Minute).Format(time.RFC3339) {
		t.Errorf("pscl7 = %+v, want one flag and a success after it", pscl7)
	}
	// A success before the flagged failure does not count as recovery.
	runs[1].Attempts[0].At = base
	if report := Build(runs, base, base.Add(3*time.Hour)); report.Hosts[0].Host != "pscl7" || report.Hosts[0].SucceededAfterFlag {
		t.Errorf("hosts = %+v, want pscl7 first without recovery", report.Hosts)
	}
}

// Each cause keeps its newest failure, and a host lists its newest failures
// across runs, newest first and at most RecentFailures, each naming the run
// and job it came from.
func TestBuildKeepsWhenAndWhereFailuresHappened(t *testing.T) {
	busy := &model.NodeLoad{CPUs: 32}
	failure := func(run, job string, at time.Time, cause string) Attempt {
		attempt := failedAttempt("gpu12", time.Minute, at, cause)
		attempt.JobID, attempt.JobName, attempt.AttemptID = job, "name-"+job, run+"-"+job
		if job == "kt" {
			attempt.NodeAtFinish = busy
		}
		return attempt
	}
	older := RunRecord{BaseDir: "/b1", Project: "p1", RunID: "r1", StartedAt: base, Attempts: []Attempt{
		failure("r1", "j1", base.Add(time.Hour), "out of memory"),
		failure("r1", "j2", base.Add(2*time.Hour), "CUDA/GPU unavailable"),
	}}
	newer := RunRecord{BaseDir: "/b2", Project: "p2", RunID: "r2", StartedAt: base.Add(3 * time.Hour)}
	for index := 0; index < RecentFailures; index++ {
		newer.Attempts = append(newer.Attempts, failure("r2", "k"+string(rune('a'+index)), base.Add(4*time.Hour+time.Duration(index)*time.Minute), "out of memory"))
	}
	report := Build([]RunRecord{older, newer}, base, base.Add(24*time.Hour))
	host := report.Hosts[0]
	if host.Failed != RecentFailures+2 || len(host.RecentFailures) != RecentFailures {
		t.Fatalf("failed %d, %d listed; want %d and %d", host.Failed, len(host.RecentFailures), RecentFailures+2, RecentFailures)
	}
	// The timeline places every failure, not only the listed ones.
	if len(host.FailureMarks) != host.Failed || host.FailureMarks[len(host.FailureMarks)-1].At != base.Add(time.Hour).Format(time.RFC3339) {
		t.Errorf("failure marks = %+v, want all %d, the oldest last", host.FailureMarks, host.Failed)
	}
	newest := host.RecentFailures[0]
	want := Failure{At: base.Add(4*time.Hour + time.Duration(RecentFailures-1)*time.Minute).Format(time.RFC3339), BaseDir: "/b2", Project: "p2", RunID: "r2",
		JobID: "kt", JobName: "name-kt", AttemptID: "r2-kt", Kind: "diagnosis", Cause: "out of memory", ElapsedSeconds: 60, NodeAtFinish: busy}
	if newest != want {
		t.Errorf("newest failure = %+v, want %+v", newest, want)
	}
	for index := 1; index < len(host.RecentFailures); index++ {
		if host.RecentFailures[index].At > host.RecentFailures[index-1].At {
			t.Errorf("failures not newest first at %d: %+v", index, host.RecentFailures)
		}
	}
	causes := map[string]Cause{}
	for _, cause := range host.Causes {
		causes[cause.Cause] = cause
	}
	if memory := causes["out of memory"]; memory.Count != RecentFailures+1 || memory.Last != newest {
		t.Errorf("out of memory = %+v, want its newest failure %+v", memory, newest)
	}
	// The GPU failure is older than every listed one, and still its cause's
	// newest.
	if gpu := causes["CUDA/GPU unavailable"]; gpu.Count != 1 || gpu.Last.RunID != "r1" || gpu.Last.JobID != "j2" || gpu.Last.BaseDir != "/b1" || gpu.Last.At != base.Add(2*time.Hour).Format(time.RFC3339) {
		t.Errorf("CUDA/GPU unavailable = %+v, want r1 j2", gpu)
	}
}

// Attempts that recorded only a node's hostname count on the Slurm node other
// attempts recorded it for, and their run's flag names that node; a hostname
// recorded for two nodes stays a host of its own.
func TestBuildCountsAHostnameOnItsSlurmNode(t *testing.T) {
	const full = "gpu12.cluster.example"
	runs := []RunRecord{
		{
			BaseDir: "/b", Project: "p", RunID: "old", StartedAt: base,
			Attempts: []Attempt{failedAttempt(full, 5*time.Second, base, "x"), failedAttempt(full, 5*time.Second, base, "x"), succeededAttempt("shared", base)},
			Nodes:    []runlineage.NodeFailure{{Host: full, Failed: 2, QuickFailed: 2, Suggestion: "exclude " + full, ExcludeOption: "--exclude=" + full}},
		},
		{BaseDir: "/b", Project: "p", RunID: "new", StartedAt: base.Add(-time.Hour), Attempts: []Attempt{
			{Host: "gpu12", Hostname: full, Status: runlineage.StatusSuccess, At: base.Add(-time.Hour)},
			{Host: "node1", Hostname: "shared", Status: runlineage.StatusSuccess, At: base},
			{Host: "node2", Hostname: "shared", Status: runlineage.StatusSuccess, At: base},
		}},
	}
	report := Build(runs, base.Add(-2*time.Hour), base.Add(time.Hour))
	names := make([]string, 0, len(report.Hosts))
	for _, host := range report.Hosts {
		names = append(names, host.Host)
	}
	if want := []string{"gpu12", "node1", "node2", "shared"}; !slices.Equal(names, want) {
		t.Fatalf("hosts = %v, want %v", names, want)
	}
	gpu12 := report.Hosts[0]
	if gpu12.Failed != 2 || gpu12.Succeeded != 1 || !slices.Equal(gpu12.Hostnames, []string{full}) || gpu12.ExcludeOption != "--exclude=gpu12" {
		t.Errorf("gpu12 = %+v, want both names' attempts and its Slurm name excluded", gpu12)
	}
	if len(gpu12.Flags) != 1 || !strings.Contains(gpu12.Flags[0].Suggestion, "--exclude=gpu12") || strings.Contains(gpu12.Flags[0].Suggestion, full) || !gpu12.RecentFailures[0].NodeIssue {
		t.Errorf("gpu12 flags = %+v, failures %+v", gpu12.Flags, gpu12.RecentFailures)
	}
	if runs[0].Attempts[0].Host != full || runs[0].Nodes[0].Host != full {
		t.Errorf("Build changed its argument: %+v", runs[0])
	}
}
