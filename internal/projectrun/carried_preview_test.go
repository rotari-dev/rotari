package projectrun

import (
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
)

func TestCarriedJobPreviewDoesNotInventAttemptEvidence(t *testing.T) {
	planned := PlannedRun{
		SourceRunID: "source-run",
		Queue: model.Queue{Commands: []model.QueuedCommand{
			{ID: "job", Name: "accepted", Command: []string{"true"}, Origin: &model.JobOrigin{RunID: "source-run", JobID: "job"}},
		}},
		Plan: run.Plan{
			CarriedResults: map[string]model.JobResult{
				"job": {ID: "job", Accepted: true},
			},
		},
	}

	previews, err := CarriedJobPreviews(planned)
	if err != nil {
		t.Fatal(err)
	}
	if len(previews) != 1 {
		t.Fatalf("previews = %+v, want one carried result", previews)
	}
	got := previews[0]
	if got.Status != model.StatusSuccess || !got.Accepted || got.RunID != "" || got.AttemptID != "" || got.ExitCode != nil ||
		got.SourceRunID != "source-run" || got.SourceJobID != "job" {
		t.Fatalf("carried preview = %+v, want accepted result without invented attempt evidence", got)
	}
}
