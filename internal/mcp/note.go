package mcp

import (
	"errors"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/queueops"
	"github.com/rotari-dev/rotari/internal/state"
)

type NoteInput struct {
	RunID     string `json:"run_id,omitempty" jsonschema:"exact run ID to add the note to; give this or attempt_id"`
	AttemptID string `json:"attempt_id,omitempty" jsonschema:"exact attempt ID (att_...) to add the note to one job's attempt; give this or run_id"`
	Text      string `json:"text" jsonschema:"the note, kept as given (newlines too); rotari_run_summary and rotari_compare_runs return it"`
}

type NoteOutput struct {
	Project   string `json:"project"`
	RunID     string `json:"run_id"`
	JobID     string `json:"job_id,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`
	At        string `json:"at"`
}

// addNote adds a note to a registered run, or to one attempt of it, as
// rotari note does. A note changes no project revision, so it needs no
// preview.
func addNote(masterDir string, input NoteInput) (NoteOutput, error) {
	runID := input.RunID
	switch {
	case input.RunID != "" && input.AttemptID != "":
		return NoteOutput{}, errors.New("give run_id or attempt_id, not both")
	case input.AttemptID != "":
		payload, err := state.DecodeAttemptID(input.AttemptID)
		if err != nil {
			return NoteOutput{}, errors.New("attempt_id must be an attempt ID (att_...); give a run ID as run_id")
		}
		runID = payload.RunID
	case input.RunID == "":
		return NoteOutput{}, errors.New("run_id or attempt_id is required")
	case strings.HasPrefix(input.RunID, "att_"):
		return NoteOutput{}, errors.New("run_id must be a run ID; give an attempt ID as attempt_id")
	}
	if strings.TrimSpace(input.Text) == "" {
		return NoteOutput{}, errors.New("text must not be empty")
	}
	location, paths, err := registeredRun(masterDir, runID)
	if err != nil {
		return NoteOutput{}, err
	}
	note, err := queueops.AddNote(paths, location.RunID, input.AttemptID, input.Text, time.Now())
	if err != nil {
		return NoteOutput{}, err
	}
	return NoteOutput{Project: location.ProjectName, RunID: location.RunID, JobID: note.JobID, AttemptID: note.AttemptID, At: note.At}, nil
}
