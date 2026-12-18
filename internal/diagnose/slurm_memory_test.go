package diagnose

import (
	"errors"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestAnalyzeResultUsesStructuredSlurmOOMBeforeGenericFailure(t *testing.T) {
	result := AnalyzeResult(model.JobResult{
		ID:       "job-1",
		ExitCode: 137,
		Slurm: &model.SlurmEvidence{
			Source: "accounting",
			Memory: &model.SlurmMemoryEvidence{
				State: "FAILED", OOMStepID: "12345.batch", OOMStepState: "OUT_OF_MEMORY",
				MaxRSS: "50.1G", MaxRSSStepID: "12345.batch", ReqMem: "48Gn", MemoryExceeded: true,
			},
		},
	}, "", errors.New("stdout could not be read"))
	if result.DiagnosisStatus != model.DiagnosisMatched || len(result.Diagnoses) != 1 {
		t.Fatalf("structured OOM diagnosis = %+v", result)
	}
	if !result.NoLog {
		t.Fatal("accounting-only OOM evidence with empty output was not marked as logless")
	}
	diagnosis := result.Diagnoses[0]
	if diagnosis.Name != "Slurm memory limit exceeded" || len(diagnosis.Kinds) == 0 ||
		!strings.Contains(diagnosis.Evidence, "OUT_OF_MEMORY") ||
		!strings.Contains(diagnosis.Evidence, "50.1G > ReqMem 48G") {
		t.Fatalf("structured OOM diagnosis = %+v", diagnosis)
	}
}

func TestAnalyzeResultDoesNotInferOOMFromExit137OrRSS(t *testing.T) {
	result := AnalyzeResult(model.JobResult{
		ID:       "job-1",
		ExitCode: 137,
		Slurm: &model.SlurmEvidence{
			Source: "sacct",
			Memory: &model.SlurmMemoryEvidence{
				State: "FAILED", MaxRSS: "50.1G", ReqMem: "48Gn",
			},
		},
	}, "Killed", nil)
	for _, diagnosis := range result.Diagnoses {
		if diagnosis.Name == "Slurm memory limit exceeded" {
			t.Fatalf("exit 137 and RSS alone were diagnosed as OOM: %+v", diagnosis)
		}
	}
}

func TestMatchesResultSelectorsUsesSlurmOOMStateWithoutCounters(t *testing.T) {
	result := model.JobResult{
		ExitCode: 137,
		Slurm: &model.SlurmEvidence{
			Memory: &model.SlurmMemoryEvidence{State: "OUT_OF_MEMORY"},
		},
	}
	if !MatchesResultSelectors([]string{"slurm memory limit exceeded"}, result, "") {
		t.Fatal("current diagnosis selector did not match structured Slurm OOM state")
	}
}
