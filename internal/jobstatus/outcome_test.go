package jobstatus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestOutcomeRendersEveryResolvedSource(t *testing.T) {
	spec := model.JobSpec{ID: "job-1", Command: []string{"true"}}
	required := model.JobSpec{ID: "job-1", Command: []string{"true"}, RequireWritten: []string{"out/x.txt"}}
	const finishedWrapper = `{"phase":"finished","exit_code":0,"finished_at":"2026-12-15T00:00:00Z"}`
	tests := []struct {
		name    string
		files   map[string]string
		spec    model.JobSpec
		summary *model.JobResult
		latest  bool
		want    string
		tone    OutcomeTone
		origin  OutcomeOrigin
		// why is the reason the attempt has no logs of its own.
		why string
	}{
		{name: "status success", files: map[string]string{"status": "0\n"}, latest: true, want: "0", tone: ToneSuccess, origin: OriginExitStatus},
		{name: "status failure", files: map[string]string{"status": "3\n"}, latest: true, want: "3", tone: ToneFailure, origin: OriginExitStatus},
		{name: "finished wrapper", files: map[string]string{"status.json": finishedWrapper}, latest: true, want: "finished (exit code 0)", tone: ToneSuccess, origin: OriginWrapper},
		{name: "running wrapper", files: map[string]string{"status.json": `{"phase":"running","exit_code":0}`}, latest: true, want: "running (exit code 0)", tone: ToneNeutral, origin: OriginWrapper},
		{name: "scheduler state", files: map[string]string{"scheduler_status.json": `{"state":"failed"}`}, latest: true, want: "failed (exit code 1)", tone: ToneFailure, origin: OriginScheduler},
		{
			name:  "required output missing",
			files: map[string]string{"status.json": finishedWrapper, model.OutputCheckFileName: `{"missing_required":["out/x.txt"]}`}, spec: required, latest: true,
			want: "1 (required output missing: out/x.txt)", tone: ToneFailure, origin: OriginOutputCheck,
		},
		{
			name:  "required output missing, run finished",
			files: map[string]string{"status.json": finishedWrapper, model.OutputCheckFileName: `{"missing_required":["out/x.txt"]}`}, spec: required, latest: true,
			summary: &model.JobResult{ID: "job-1", ExitCode: 1, Error: "required output missing: out/x.txt", RequiredWrittenMissing: []string{"out/x.txt"}},
			want:    "1 (required output missing: out/x.txt)", tone: ToneFailure, origin: OriginOutputCheck,
		},
		{
			name:  "older attempt keeps its own verdict",
			files: map[string]string{"status.json": finishedWrapper, model.OutputCheckFileName: `{"missing_required":["out/x.txt"]}`}, spec: required,
			summary: &model.JobResult{ID: "job-1", ExitCode: 0},
			want:    "1 (required output missing: out/x.txt)", tone: ToneFailure, origin: OriginOutputCheck,
		},
		{
			name:  "output check record unreadable",
			files: map[string]string{"status.json": finishedWrapper, model.OutputCheckFileName: "{"}, latest: true,
			want: "1 (output check record is unreadable: ", tone: ToneFailure, origin: OriginOutputCheck,
		},
		{
			name:  "output check record missing",
			files: map[string]string{"status": "0\n"}, spec: required, latest: true,
			want: "1 (required output could not be verified: ", tone: ToneFailure, origin: OriginOutputCheck,
		},
		{
			name:  "submission failure",
			files: map[string]string{"final_result.json": `{"id":"job-1","exit_code":1,"error":"sbatch: error:\ninvalid partition","submission_failure":"invalid partition"}`}, latest: true,
			want: "1 (sbatch: error: invalid partition)", tone: ToneFailure, origin: OriginRun, why: "sbatch: error:\ninvalid partition",
		},
		{
			name:    "submission failure, run finished",
			files:   map[string]string{"final_result.json": `{"id":"job-1","exit_code":1,"submission_failure":"invalid partition"}`},
			summary: &model.JobResult{ID: "job-1", ExitCode: 1, SubmissionFailure: "invalid partition"}, latest: true,
			want: "1 (invalid partition)", tone: ToneFailure, origin: OriginRun, why: "invalid partition",
		},
		{
			name: "carried success", summary: &model.JobResult{ID: "job-1", ExitCode: 0}, latest: true,
			want: "0", tone: ToneSuccess, origin: OriginRun,
		},
		{
			name: "summary-only failure", summary: &model.JobResult{ID: "job-1", ExitCode: 1, Error: "scheduler submission failed"}, latest: true,
			want: "1 (scheduler submission failed)", tone: ToneFailure, origin: OriginRun, why: "scheduler submission failed",
		},
		{
			name: "accepted", summary: &model.JobResult{ID: "job-1", ExitCode: 1, Error: "exit status 1", Accepted: true}, latest: true,
			want: "success (accepted)", tone: ToneSuccess, origin: OriginRun, why: "exit status 1",
		},
		{
			name: "blocked", summary: &model.JobResult{ID: "job-1", ExitCode: 1, Error: "blocked by failed dependency"}, latest: true,
			want: "blocked (dependency failed)", tone: ToneNeutral, origin: OriginRun, why: "blocked by failed dependency",
		},
		{name: "nothing recorded", latest: true, want: "", tone: ToneNeutral, origin: OriginNone},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "job-1", "attempts", "att-1")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for name, contents := range test.files {
				writeFile(t, filepath.Join(dir, name), contents)
			}
			if test.spec.ID == "" {
				test.spec = spec
			}
			summary, hasSummary := model.JobResult{}, test.summary != nil
			if hasSummary {
				summary = *test.summary
			}
			job := ResolveAttempt(ReadAttempt(testStore(), dir), test.latest, summary, hasSummary)
			outcome := job.Outcome(test.spec)
			if got := outcome.Text(); !strings.HasPrefix(got, test.want) || (test.want == "") != (got == "") {
				t.Errorf("Text() = %q, want %q", got, test.want)
			}
			if outcome.Tone() != test.tone || outcome.Origin != test.origin {
				t.Errorf("Outcome() = %+v, tone %d, want tone %d, origin %d", outcome, outcome.Tone(), test.tone, test.origin)
			}
			if got := outcome.RecordedOnlyByRun(); got != test.why {
				t.Errorf("RecordedOnlyByRun() = %q, want %q", got, test.why)
			}
			// The outcome agrees with the result every other view reads.
			if result, ok := job.Result(test.spec); ok && (result.ExitCode != outcome.ExitCode || !outcome.Finished) {
				t.Errorf("Outcome() = %+v disagrees with Result() = %+v", outcome, result)
			}
		})
	}
}

func TestOutcomeMapsEverySource(t *testing.T) {
	for source := SourceStatus; source < sourceCount; source++ {
		job := ResolveJob(Attempt{Source: source, ExitCode: 1}, model.JobResult{ID: "job-1", ExitCode: 1}, true)
		if outcome := job.Outcome(model.JobSpec{ID: "job-1"}); !outcome.Finished || outcome.Origin == OriginNone || outcome.Text() == "" {
			t.Errorf("source %d: Outcome() = %+v, want a finished outcome with text", source, outcome)
		}
	}
}

func TestOutcomeOfAResubmittedAttempt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "job-1", "attempts", "att-1")
	writeFile(t, filepath.Join(dir, "status"), "143\n")
	writeFile(t, filepath.Join(dir, ResubmittedMarkerName), "")
	job := ResolveAttempt(ReadAttempt(testStore(), dir), true, model.JobResult{}, false)
	outcome := job.Outcome(model.JobSpec{ID: "job-1"})
	if !job.Attempt.Resubmitted || outcome.Text() != "143" || outcome.Tone() != ToneFailure {
		t.Errorf("resubmitted attempt: %+v, %q", outcome, outcome.Text())
	}
	if final, err := job.Final(); final || err != nil {
		t.Errorf("Final() = %v, %v, want a job that runs again", final, err)
	}
}

func TestStatusLineBoundsRecordedText(t *testing.T) {
	outcome := Outcome{Origin: OriginRun, Finished: true, ExitCode: 1, Reason: "a\x1b[31m\r\nb\t" + strings.Repeat("x", 600)}
	text := outcome.Text()
	if strings.ContainsFunc(text, func(r rune) bool { return r < ' ' }) || !strings.HasPrefix(text, "1 (a [31m b ") || !strings.HasSuffix(text, "…)") {
		t.Errorf("Text() = %q, want one bounded line", text)
	}
}

func TestFinalFollowsTheRunsFinalRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "job-1", "attempts", "att-1")
	writeFile(t, filepath.Join(dir, "status"), "3\n")
	read := func(summary bool) Job {
		return ReadJob(testStore(), dir, model.JobResult{ID: "job-1", ExitCode: 3}, summary)
	}
	if final, err := read(false).Final(); final || err != nil {
		t.Errorf("failure awaiting retry: Final() = %v, %v", final, err)
	}
	if final, err := read(true).Final(); !final || err != nil {
		t.Errorf("summary result: Final() = %v, %v", final, err)
	}
	writeFile(t, filepath.Join(dir, "final_result.json"), "{")
	if final, err := read(false).Final(); !final || err != nil {
		t.Errorf("final record, even unreadable: Final() = %v, %v", final, err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads any directory")
	}
	if err := os.Chmod(dir, 0o200); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if final, err := read(false).Final(); final || err == nil {
		t.Errorf("unreadable directory: Final() = %v, %v, want an error", final, err)
	}
}
