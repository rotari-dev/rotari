package executor

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestSlurmMemoryAccountingMatchesExactTaskAndSteps(t *testing.T) {
	const jobID = "12345_1"
	output := strings.Join([]string{
		"12345|FAILED|900G|900Gn|",
		"12345_10|OUT_OF_MEMORY|999G|999Gn|",
		"12345_1|FAILED|1G|48Gn|",
		"12345_1.batch|FAILED|50.1G|48Gn|",
		"12345_1.extern|COMPLETED|4K|48Gn|",
		"12345_1.0|OUT_OF_MEMORY|51G|48Gn|",
	}, "\n")
	evidence, found, err := parseSlurmMemoryAccounting(jobID, []byte(output))
	if err != nil || !found {
		t.Fatalf("parseSlurmMemoryAccounting() = %+v, %v, %v", evidence, found, err)
	}
	if evidence.State != "FAILED" || evidence.ReqMem != "48Gn" ||
		evidence.MaxRSS != "51G" || evidence.MaxRSSStepID != "12345_1.0" ||
		evidence.OOMStepID != "12345_1.0" || evidence.OOMStepState != "OUT_OF_MEMORY" ||
		!evidence.MemoryExceeded {
		t.Fatalf("memory evidence = %+v", evidence)
	}
}

func TestSlurmMemoryAccountingDoesNotPrefixMatchOrInferOOM(t *testing.T) {
	for _, output := range []string{
		"12345_10|OUT_OF_MEMORY|99G|48Gn|",
		"12345|OUT_OF_MEMORY|99G|48Gn|",
	} {
		if evidence, found, err := parseSlurmMemoryAccounting("12345_1", []byte(output)); err != nil || found {
			t.Errorf("unrelated accounting row %q matched: evidence=%+v found=%v err=%v", output, evidence, found, err)
		}
	}
	evidence, found, err := parseSlurmMemoryAccounting("12345_1", []byte(
		"12345_1|FAILED|50G|48Gn|\n12345_1.batch|FAILED|50G|48Gn|",
	))
	if err != nil || !found || evidence.OOMStepID != "" || evidence.State != "FAILED" {
		t.Fatalf("non-OOM accounting became OOM evidence: %+v, found=%v err=%v", evidence, found, err)
	}
}

func TestSlurmMemoryAccountingKeepsUnsupportedCounterUnknown(t *testing.T) {
	evidence, found, err := parseSlurmMemoryAccounting("12345", []byte(
		"12345|OUT_OF_MEMORY|not-a-size|48Gn|",
	))
	if err != nil || !found || evidence.MaxRSS != "" || evidence.Error == "" || evidence.State != "OUT_OF_MEMORY" {
		t.Fatalf("unsupported MaxRSS evidence = %+v, found=%v err=%v", evidence, found, err)
	}
}

func TestSlurmMemoryExceededRequiresPerNodeComparableValues(t *testing.T) {
	tests := []struct {
		name     string
		evidence model.SlurmMemoryEvidence
		want     bool
	}{
		{name: "over per-node request", evidence: model.SlurmMemoryEvidence{MaxRSS: "50.1G", ReqMem: "48Gn"}, want: true},
		{name: "under per-node request", evidence: model.SlurmMemoryEvidence{MaxRSS: "47G", ReqMem: "48Gn"}},
		{name: "per-cpu request", evidence: model.SlurmMemoryEvidence{MaxRSS: "50.1G", ReqMem: "48Gc"}},
		{name: "missing counter", evidence: model.SlurmMemoryEvidence{ReqMem: "48Gn"}},
		{name: "unknown unit", evidence: model.SlurmMemoryEvidence{MaxRSS: "50.1X", ReqMem: "48Gn"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := slurmMemoryExceeded(test.evidence); got != test.want {
				t.Fatalf("slurmMemoryExceeded(%+v) = %v, want %v", test.evidence, got, test.want)
			}
		})
	}
}

func TestSlurmMemoryAccountingCommandIncludesStepsAndRequiredFields(t *testing.T) {
	args := slurmMemoryAccountingCommand("12345_1")
	if strings.Contains(strings.Join(args, " "), "--allocations") ||
		!strings.Contains(strings.Join(args, " "), "--jobs 12345_1") ||
		!strings.Contains(strings.Join(args, " "), "--format=JobID,State,MaxRSS,ReqMem") {
		t.Fatalf("supplemental sacct command = %q", args)
	}
}

func TestSlurmMemoryAccountingTreatsEmptyOutputAsNoRows(t *testing.T) {
	if evidence, found, err := parseSlurmMemoryAccounting("12345", nil); err != nil || found {
		t.Fatalf("empty sacct output = %+v, found=%v err=%v", evidence, found, err)
	}
}
