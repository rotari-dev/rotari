package jobstatus

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestResolveOriginTimestampsUsesOnlyCarriedOriginTimes(t *testing.T) {
	origin := &model.JobOrigin{RunID: "run-1", JobID: "job-1", SubmittedAt: "origin-start", FinishedAt: "origin-finish"}
	gotSubmitted, gotFinished := resolveOriginTimestamps(origin.SubmittedAt, origin.FinishedAt, origin, func(string, string) (string, string) {
		return "source-start", "source-finish"
	})
	if gotSubmitted != "origin-start" || gotFinished != "origin-finish" {
		t.Fatalf("timestamps = %q, %q", gotSubmitted, gotFinished)
	}
}

func TestResolveOriginTimestampsUsesSourceFallback(t *testing.T) {
	origin := &model.JobOrigin{RunID: "run-1", JobID: "job-1"}
	gotSubmitted, gotFinished := resolveOriginTimestamps("", "", origin, func(runID, jobID string) (string, string) {
		if runID != "run-1" || jobID != "job-1" {
			t.Fatalf("source args = %q, %q", runID, jobID)
		}
		return "source-start", "source-finish"
	})
	if gotSubmitted != "source-start" || gotFinished != "source-finish" {
		t.Fatalf("timestamps = %q, %q", gotSubmitted, gotFinished)
	}
}

func TestTimestampsReadsSourceRun(t *testing.T) {
	runsDir := t.TempDir()
	writeFile(t, filepath.Join(runsDir, "run-1", "job-0", "submitted_at"), "source-start\n")
	writeFile(t, filepath.Join(runsDir, "run-1", "job-0", "finished_at"), "source-finish\n")
	writeFile(t, filepath.Join(runsDir, "run-2", "job-1", "submitted_at"), "local-start\n")
	submittedAt, finishedAt := Timestamps(filepath.Join(runsDir, "run-2"), filepath.Join(runsDir, "run-2", "job-1"), &model.JobOrigin{RunID: "run-1", JobID: "job-0"}, true)
	if submittedAt != "source-start" || finishedAt != "source-finish" {
		t.Fatalf("Timestamps() = %q, %q, want both carried timestamps from source", submittedAt, finishedAt)
	}
}

func TestTimestampsForExecutedJobDoNotUseOrigin(t *testing.T) {
	runsDir := t.TempDir()
	writeFile(t, filepath.Join(runsDir, "run-1", "job-1", "submitted_at"), "old-start\n")
	writeFile(t, filepath.Join(runsDir, "run-1", "job-1", "finished_at"), "old-finish\n")
	writeFile(t, filepath.Join(runsDir, "run-2", "job-1", "submitted_at"), "local-start\n")
	submittedAt, finishedAt := Timestamps(filepath.Join(runsDir, "run-2"), filepath.Join(runsDir, "run-2", "job-1"), &model.JobOrigin{RunID: "run-1", JobID: "job-1"}, false)
	if submittedAt != "local-start" || finishedAt != "" {
		t.Fatalf("Timestamps() = %q, %q; want only local current-run timestamps", submittedAt, finishedAt)
	}
}

func TestTimestampsRejectsUnsafeOriginRunID(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run-2")
	for _, runID := range []string{"../outside", `..\outside`, "a/b", `a\b`} {
		if submittedAt, finishedAt := Timestamps(runDir, filepath.Join(runDir, "job-1"), &model.JobOrigin{RunID: runID, JobID: "job-1"}, true); submittedAt != "" || finishedAt != "" {
			t.Fatalf("unsafe origin %q timestamps = %q, %q, want empty", runID, submittedAt, finishedAt)
		}
	}
}

// TestLastOutputAtTakesTheLatestNonEmptyLog checks that a job's last output
// is the latest write to any of its logs, and that empty logs do not count.
func TestLastOutputAtTakesTheLatestNonEmptyLog(t *testing.T) {
	jobDir := t.TempDir()
	if _, ok := LastOutputAt(jobDir); ok {
		t.Fatal("LastOutputAt reports output for a job without logs")
	}
	write := func(name, content string, at time.Time) {
		path := filepath.Join(jobDir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Date(2026, 10, 10, 1, 0, 0, 0, time.UTC)
	write("stdout", "", base.Add(time.Hour))
	if _, ok := LastOutputAt(jobDir); ok {
		t.Fatal("LastOutputAt counts an empty log as output")
	}
	write("output", "early\n", base)
	write("stderr", "late\n", base.Add(time.Minute))
	if got, ok := LastOutputAt(jobDir); !ok || !got.Equal(base.Add(time.Minute)) {
		t.Fatalf("LastOutputAt = %v, %v; want %v", got, ok, base.Add(time.Minute))
	}
}

// TestMeasureRunTime checks a finished, a running, a silent, and an
// unsubmitted job, and a finished job whose finish time is unknown.
func TestMeasureRunTime(t *testing.T) {
	now := time.Date(2026, 10, 10, 1, 20, 0, 0, time.UTC)
	submitted := now.Add(-12 * time.Minute)
	quietDir := t.TempDir()
	output := filepath.Join(quietDir, "output")
	if err := os.WriteFile(output, []byte("started\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(output, now.Add(-11*time.Minute), now.Add(-11*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name                string
		jobDir              string
		submitted, finished time.Time
		done                bool
		want                RunTime
	}{
		{name: "finished", jobDir: quietDir, submitted: submitted, finished: now.Add(-2 * time.Minute), done: true, want: RunTime{Elapsed: 10 * time.Minute, Quiet: -1}},
		{name: "running and quiet", jobDir: quietDir, submitted: submitted, want: RunTime{Elapsed: 12 * time.Minute, Running: true, Quiet: 11 * time.Minute}},
		{name: "running without output", jobDir: t.TempDir(), submitted: submitted, want: RunTime{Elapsed: 12 * time.Minute, Running: true, Quiet: -1}},
		{name: "not submitted", jobDir: t.TempDir(), want: RunTime{Elapsed: -1, Quiet: -1}},
		{name: "finish unknown", jobDir: quietDir, submitted: submitted, done: true, want: RunTime{Elapsed: -1, Quiet: -1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := MeasureRunTime(t.TempDir(), test.jobDir, test.submitted, test.finished, test.done, now); got != test.want {
				t.Fatalf("MeasureRunTime() = %+v, want %+v", got, test.want)
			}
		})
	}
}

// TestQuietTimeCorrectsTheFileServersClock gives a job output written one
// minute ago on a file server whose clock is behind, ahead, or in step, as
// the run's heartbeat shows.
func TestQuietTimeCorrectsTheFileServersClock(t *testing.T) {
	now := time.Date(2026, 10, 13, 1, 20, 0, 0, time.UTC)
	for _, test := range []struct {
		name      string
		behind    time.Duration
		heartbeat bool
		want      time.Duration
	}{
		{name: "behind", behind: 832 * time.Second, heartbeat: true, want: time.Minute},
		{name: "ahead", behind: -10 * time.Minute, heartbeat: true, want: time.Minute},
		{name: "in step", heartbeat: true, want: time.Minute},
		{name: "small difference", behind: 2 * time.Second, heartbeat: true, want: 62 * time.Second},
		{name: "behind without a heartbeat", behind: 832 * time.Second, want: 892 * time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			runDir := t.TempDir()
			jobDir := filepath.Join(runDir, "job-1", "attempts", "a1")
			stamp := func(path, content string, at time.Time) {
				writeFile(t, path, content)
				if err := os.Chtimes(path, at.Add(-test.behind), at.Add(-test.behind)); err != nil {
					t.Fatal(err)
				}
			}
			stamp(filepath.Join(jobDir, "output"), "started\n", now.Add(-time.Minute))
			if test.heartbeat {
				beat := now.Add(-20 * time.Second)
				stamp(filepath.Join(runDir, state.HeartbeatFileName), `{"seq":3,"at":"`+beat.Format(time.RFC3339Nano)+`"}`, beat)
			}
			want := RunTime{Elapsed: 2 * time.Minute, Running: true, Quiet: test.want}
			if got := MeasureRunTime(runDir, jobDir, now.Add(-2*time.Minute), time.Time{}, false, now); got != want {
				t.Fatalf("MeasureRunTime() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestExecutionMeasuresTheAttemptOnItsHosts(t *testing.T) {
	now := time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC)
	started := now.Add(-10 * time.Minute).Format(time.RFC3339)
	wrapperFinished := now.Add(-9 * time.Minute).Format(time.RFC3339)
	recordedFinish := now.Add(-8 * time.Minute).Format(time.RFC3339)
	seconds := int64(30)
	wrapper := func(source Source, hosts ...string) Attempt {
		return Attempt{Source: source, HasWrapper: true, Wrapper: executor.WrapperStatus{Hosts: hosts, StartedAt: started, FinishedAt: wrapperFinished}}
	}
	slurm := &model.SlurmEvidence{SlurmAllocation: model.SlurmAllocation{NodeList: "gpu12", ElapsedSeconds: &seconds}}
	withSlurm := func(attempt Attempt, evidence *model.SlurmEvidence) Attempt {
		attempt.Slurm = evidence
		return attempt
	}
	onNode := func(node string, hosts ...string) Attempt {
		attempt := wrapper(SourceWrapper, hosts...)
		attempt.Wrapper.SlurmNode = node
		return attempt
	}
	for _, test := range []struct {
		name       string
		attempt    Attempt
		finishedAt string
		hosts      []string
		hostname   string
		elapsed    time.Duration
		ok         bool
	}{
		{name: "a slurm node by its slurm name", attempt: onNode("gpu01", "gpu01.cluster.example"), hosts: []string{"gpu01"}, hostname: "gpu01.cluster.example", elapsed: time.Minute, ok: true},
		{name: "a slurm node named as its host", attempt: onNode("gpu01", "gpu01"), hosts: []string{"gpu01"}, elapsed: time.Minute, ok: true},
		{name: "an unusable slurm name", attempt: onNode("gpu[01-02]", "gpu01.cluster.example"), hosts: []string{"gpu01.cluster.example"}, elapsed: time.Minute, ok: true},
		{name: "several hosts keep their hostnames", attempt: onNode("gpu01", "gpu01.cluster.example", "gpu02.cluster.example"), hosts: []string{"gpu01.cluster.example", "gpu02.cluster.example"}, elapsed: time.Minute, ok: true},
		{name: "finished at the recorded time", attempt: wrapper(SourceWrapper, "gpu01"), finishedAt: recordedFinish, hosts: []string{"gpu01"}, elapsed: 2 * time.Minute, ok: true},
		{name: "finished at the wrapper's time", attempt: wrapper(SourceWrapper, "gpu01", "gpu02"), hosts: []string{"gpu01", "gpu02"}, elapsed: time.Minute, ok: true},
		{name: "running until now", attempt: wrapper(SourceNone, "gpu01"), hosts: []string{"gpu01"}, elapsed: 10 * time.Minute, ok: true},
		{name: "slurm without a wrapper host", attempt: withSlurm(Attempt{Source: SourceStatus}, slurm), hosts: []string{"gpu12"}, elapsed: 30 * time.Second, ok: true},
		{name: "slurm still running", attempt: withSlurm(Attempt{}, slurm), elapsed: -1},
		{name: "slurm with several nodes", attempt: withSlurm(Attempt{Source: SourceStatus}, &model.SlurmEvidence{SlurmAllocation: model.SlurmAllocation{NodeList: "kg[2103-2104]", ElapsedSeconds: &seconds}}), elapsed: -1},
		{name: "nothing recorded", attempt: Attempt{Source: SourceStatus}, elapsed: -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			hosts, elapsed, ok := Execution(test.attempt, test.finishedAt, now)
			if !slices.Equal(hosts, test.hosts) || elapsed != test.elapsed || ok != test.ok {
				t.Fatalf("Execution() = %v, %v, %v, want %v, %v, %v", hosts, elapsed, ok, test.hosts, test.elapsed, test.ok)
			}
			if hostname := Hostname(test.attempt); hostname != test.hostname {
				t.Fatalf("Hostname() = %q, want %q", hostname, test.hostname)
			}
		})
	}
}
