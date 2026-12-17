package model

import (
	"slices"
	"testing"
)

func TestFailureKindsReadOOMAsAWord(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{text: "OOM", want: true},
		{text: "job hit OOM on node01", want: true},
		{text: "oom-kill event in step 0", want: true},
		{text: "container OOMKilled", want: true},
		{text: "oom_killer invoked", want: true},
		{text: "out of memory", want: true},
		{text: "out_of_memory", want: true},
		{text: "exceeded memory limit", want: true},
		{text: "no room left in the queue"},
		{text: "zoom client failed"},
		{text: "bloom filter is corrupt"},
	}
	for _, test := range tests {
		kinds := FailureKinds(JobResult{ExitCode: 1, Error: test.text})
		if got := slices.Contains(kinds, FailureKindOOM); got != test.want {
			t.Errorf("FailureKinds(%q) = %v, oom = %v, want %v", test.text, kinds, got, test.want)
		}
	}
}

// A saved diagnosis adds the failure kinds its rule implies, in kind order and
// once each, so an OOM that only the log showed is kind oom and not error. A
// diagnosis saved before rules declared kinds adds none.
func TestFailureKindsAddSavedDiagnosisKinds(t *testing.T) {
	oom := RuleDiagnosis{Name: "Python memory error", Kinds: []string{FailureKindOOM}}
	for _, test := range []struct {
		name   string
		result JobResult
		want   []string
	}{
		{name: "log-only memory error", result: JobResult{ExitCode: 1, Diagnoses: []RuleDiagnosis{oom}}, want: []string{FailureKindOOM}},
		{name: "with a signal", result: JobResult{ExitCode: 137, Diagnoses: []RuleDiagnosis{oom}}, want: []string{FailureKindOOM, FailureKindSignal}},
		{name: "error text and diagnosis agree", result: JobResult{ExitCode: 1, Error: "out of memory", Diagnoses: []RuleDiagnosis{oom, oom}}, want: []string{FailureKindOOM}},
		{name: "timeout before oom", result: JobResult{ExitCode: TimeoutExitCode, Diagnoses: []RuleDiagnosis{oom}}, want: []string{FailureKindTimeout, FailureKindOOM}},
		{name: "saved before kinds", result: JobResult{ExitCode: 1, Diagnoses: []RuleDiagnosis{{Name: "Python memory error"}}}, want: []string{FailureKindError}},
		{name: "a success has none", result: JobResult{Diagnoses: []RuleDiagnosis{oom}}, want: nil},
		{name: "required output missing", result: JobResult{ExitCode: 1, RequiredWrittenMissing: []string{"results/a.csv"}}, want: []string{FailureKindMissingWritten}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := FailureKinds(test.result); !slices.Equal(got, test.want) {
				t.Fatalf("FailureKinds = %q, want %q", got, test.want)
			}
		})
	}
}

// A failed check before the command started is unreadable_path, whatever
// words its host or path holds, and is the result's cause ahead of a saved
// diagnosis or missing required outputs, since the command never ran.
func TestUnreadablePathErrorIsItsOwnKindAndCause(t *testing.T) {
	for _, test := range []struct {
		name   string
		result JobResult
	}{
		{name: "required path", result: JobResult{ExitCode: 1, Error: UnreadablePathErrorPrefix + "node07: /shared/timeout/oom"}},
		{name: "working directory", result: JobResult{ExitCode: 1, Error: InaccessibleWorkdirErrorPrefix + "node07: /shared/cancelled",
			RequiredWrittenMissing: []string{"out.csv"}, Diagnoses: []RuleDiagnosis{{Name: "Python memory error", Kinds: []string{FailureKindOOM}}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			kinds := FailureKinds(test.result)
			if !slices.Contains(kinds, FailureKindUnreadablePath) || slices.Contains(kinds, FailureKindTimeout) || slices.Contains(kinds, FailureKindCancelled) || slices.Contains(kinds, FailureKindError) {
				t.Fatalf("FailureKinds = %q", kinds)
			}
			if kind, name := FailureCause(test.result); kind != FailureKindUnreadablePath || name != FailureKindUnreadablePath {
				t.Fatalf("FailureCause = %q, %q", kind, name)
			}
		})
	}
	if text, ok := UnreadablePathErrorFromLog(UnreadablePathLogPrefix + "node07: /shared/a b"); !ok || text != UnreadablePathErrorPrefix+"node07: /shared/a b" {
		t.Fatalf("UnreadablePathErrorFromLog = %q, %v", text, ok)
	}
	if _, ok := UnreadablePathErrorFromLog("required path is not readable"); ok {
		t.Fatal("UnreadablePathErrorFromLog accepted another line")
	}
}

func TestValidateRequireReadableRejectsUnusablePaths(t *testing.T) {
	if err := ValidateRequireReadable([]string{"/shared/data", "relative dir/it's $HOME", "~/x"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "a\nb", "a\x00b"} {
		if err := ValidateRequireReadable([]string{path}); err == nil {
			t.Errorf("ValidateRequireReadable(%q) accepted it", path)
		}
	}
}
