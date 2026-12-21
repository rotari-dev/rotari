package jobstatus

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestRunUsageMeasuresEachAttemptOrSaysWhyNot(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	at := func(offset time.Duration) string { return now.Add(offset).Format(time.RFC3339Nano) }
	job := model.JobSpec{ID: "job", Command: []string{"true"}}
	type want struct {
		started    bool
		wall       float64
		outcome    string
		running    bool
		estimated  bool
		unmeasured string
		cpuHours   float64
	}
	tests := []struct {
		name      string
		runEnd    string // "" leaves the run live
		released  string // a recovery time without a summary
		continued string // a continue takeover time without a summary
		heartbeat string // the coordinator's last beat
		files     map[string]string
		scheduler string
		want      want
	}{
		{name: "not started", files: map[string]string{"submitted_at": at(-time.Hour)}, want: want{}},
		{name: "finished", files: map[string]string{
			"status.json": `{"phase":"finished","exit_code":0,"started_at":"` + at(-2*time.Hour) + `","finished_at":"` + at(-time.Hour) + `","cpus":4}`,
		}, want: want{started: true, wall: 3600, outcome: OutcomeSuccess, cpuHours: 4}},
		{name: "failed", files: map[string]string{
			"status.json": `{"phase":"finished","exit_code":3,"started_at":"` + at(-2*time.Hour) + `","finished_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, wall: 3600, outcome: OutcomeFailed}},
		{name: "running", files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `","cpus":2}`,
		}, want: want{started: true, wall: 3600, outcome: OutcomeRunning, running: true, cpuHours: 2}},
		{name: "running with its node's clock ahead", files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(5*time.Minute) + `"}`,
		}, want: want{started: true, outcome: OutcomeRunning, running: true}},
		{name: "out of memory in an ended run", runEnd: at(-30 * time.Minute), scheduler: "out_of_memory", files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `","cpus":2}`,
		}, want: want{started: true, wall: 1800, outcome: OutcomeFailed, estimated: true, cpuHours: 1}},
		{name: "out of memory in a live run", scheduler: "out_of_memory", files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, outcome: OutcomeFailed, unmeasured: "run has not ended"}},
		{name: "unknown outcome in an ended run", runEnd: at(-30 * time.Minute), files: map[string]string{
			"status.json":       `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
			"final_result.json": `{"id":"job","exit_code":1,"outcome_unknown":true}`,
		}, want: want{started: true, wall: 1800, outcome: OutcomeUnknown, estimated: true}},
		{name: "still running in an ended run", runEnd: at(-30 * time.Minute), files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, wall: 1800, outcome: OutcomeUnknown, estimated: true}},
		{name: "still running in a released run", released: at(-15 * time.Minute), files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, wall: 2700, outcome: OutcomeUnknown, estimated: true}},
		// A coordinator that stopped beating is gone: the run ended at its
		// last beat, whether or not anyone has unlocked it since.
		{name: "still running in a run whose coordinator stopped", heartbeat: at(-40 * time.Minute), files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, wall: 1200, outcome: OutcomeUnknown, estimated: true}},
		{name: "still running in a run whose coordinator beat recently", heartbeat: at(-time.Minute), files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, wall: 3600, outcome: OutcomeRunning, running: true}},
		{name: "still running in a run released long after its coordinator stopped", heartbeat: at(-40 * time.Minute), released: at(-15 * time.Minute), files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, wall: 1200, outcome: OutcomeUnknown, estimated: true}},
		{name: "still running in a continued run", continued: at(-15 * time.Minute), files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, wall: 3600, outcome: OutcomeRunning, running: true}},
		{name: "ended run before the start on a skewed clock", runEnd: at(-2 * time.Hour), files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, outcome: OutcomeUnknown, estimated: true}},
		{name: "invalid start", files: map[string]string{
			"status.json": `{"phase":"finished","exit_code":0,"started_at":"yesterday","finished_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, outcome: OutcomeSuccess, unmeasured: `invalid start time "yesterday"`}},
		{name: "finish before start", files: map[string]string{
			"status.json": `{"phase":"finished","exit_code":0,"started_at":"` + at(-time.Hour) + `","finished_at":"` + at(-2*time.Hour) + `"}`,
		}, want: want{started: true, outcome: OutcomeSuccess, unmeasured: "is before start time"}},
		{name: "undecodable record", files: map[string]string{
			"status.json": `{"phase":"running","started_at":"` + at(-time.Hour) + `","gpus":"two"}`,
		}, want: want{started: true, outcome: OutcomeRunning, unmeasured: "cannot be decoded"}},
		{name: "control characters in a reason", files: map[string]string{
			"status.json": `{"phase":"finished","exit_code":0,"started_at":"bad\u001b[31m","finished_at":"` + at(-time.Hour) + `"}`,
		}, want: want{started: true, outcome: OutcomeSuccess, unmeasured: `invalid start time "bad`}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runDir := filepath.Join(t.TempDir(), "run")
			attemptDir, err := state.SpecificAttemptJobDir(runDir, job.ID, state.MakeAttemptID("run", job.ID, 0))
			if err != nil {
				t.Fatal(err)
			}
			for name, contents := range test.files {
				writeFile(t, filepath.Join(attemptDir, name), contents)
			}
			if test.scheduler != "" {
				writeSchedulerState(t, attemptDir, test.scheduler)
			}
			if test.runEnd != "" {
				if err := testStore().WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: "run", FinishedAt: test.runEnd}); err != nil {
					t.Fatal(err)
				}
			}
			if test.released != "" {
				if err := state.SaveContext(testStore(), runDir, model.RunContext{Recovery: &model.RunRecovery{At: test.released, Action: "release"}}); err != nil {
					t.Fatal(err)
				}
			}
			if test.heartbeat != "" {
				if err := testStore().WriteHeartbeat(runDir, state.Heartbeat{Seq: 3, At: test.heartbeat}); err != nil {
					t.Fatal(err)
				}
			}
			if test.continued != "" {
				if err := state.SaveContext(testStore(), runDir, model.RunContext{Recovery: &model.RunRecovery{At: test.continued, Action: model.RunRecoveryActionContinue}}); err != nil {
					t.Fatal(err)
				}
			}
			got := NewRunUsage(testStore(), runDir, now).Measure(attemptDir, job)
			if got.Started != test.want.started {
				t.Fatalf("started = %t, want %t: %+v", got.Started, test.want.started, got)
			}
			if !got.Started {
				return
			}
			if got.Outcome != test.want.outcome {
				t.Errorf("outcome = %q, want %q", got.Outcome, test.want.outcome)
			}
			if test.want.unmeasured != "" {
				if got.Measurement != nil || !strings.Contains(got.Unmeasured, test.want.unmeasured) {
					t.Errorf("usage = %+v, want unmeasured because %q", got, test.want.unmeasured)
				}
				if strings.ContainsAny(got.Unmeasured, "\x1b\n") {
					t.Errorf("reason %q keeps control characters", got.Unmeasured)
				}
				return
			}
			measurement := got.Measurement
			if measurement == nil || got.Unmeasured != "" {
				t.Fatalf("usage = %+v, want a measurement", got)
			}
			if measurement.WallSeconds != test.want.wall || measurement.Running != test.want.running || measurement.EndEstimated != test.want.estimated || measurement.Outcome != test.want.outcome {
				t.Errorf("measurement = %+v, want %+v", measurement, test.want)
			}
			if test.want.estimated && measurement.FinishedAt == "" {
				t.Errorf("estimated end has no finish time: %+v", measurement)
			}
			if test.want.cpuHours != 0 && (measurement.CPUHours == nil || *measurement.CPUHours != test.want.cpuHours) {
				t.Errorf("CPU hours = %v, want %v", measurement.CPUHours, test.want.cpuHours)
			}
		})
	}
}

func TestSumUsageCountsUnmeasuredAttemptsApart(t *testing.T) {
	two, half := 2.0, 0.5
	totals := SumUsage([]AttemptUsage{
		{},
		{Started: true, Measurement: &Measurement{CPUHours: &two}},
		{Started: true, Measurement: &Measurement{GPUHours: &half}},
		{Started: true, Unmeasured: "invalid start time"},
	})
	if totals.Attempts != 3 || totals.UnmeasuredAttempts != 1 || totals.CPUHours == nil || *totals.CPUHours != 2 || totals.CPUUnknownAttempts != 1 ||
		totals.GPUHours == nil || *totals.GPUHours != 0.5 || totals.GPUUnknownAttempts != 1 {
		t.Errorf("totals = %+v, want three started attempts, one unmeasured, and the measured hours", totals)
	}
}
