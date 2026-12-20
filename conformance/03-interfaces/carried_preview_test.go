package interfaces

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestRetryPreviewsCarriedAttemptInCLIAndMCP(t *testing.T) {
	covers(t, "RUN-48", "CLI-53", "MCP-21")
	e := support.NewEnv(t)
	train := support.AddedJobID(t, e.MustRotari("add", "-p", "restore", "--job-name", "train", "--", "true"))
	eval := filepath.Join(e.Root, "evaluated")
	e.MustRotari("add", "-p", "restore", "--job-name", "eval", "--", "sh", "-c", `test -f "$1"`, "sh", eval)
	bad := support.AddedJobID(t, e.MustRotari("add", "-p", "restore", "--job-name", "bad", "--", "sh", "-c", "exit 7"))

	if result := e.RotariRun("run", "-p", "restore", "--quiet"); result.Code == 0 {
		t.Fatalf("first run unexpectedly succeeded: %s", result)
	}
	var first struct {
		RunID   string `json:"run_id"`
		Summary struct {
			Results []struct {
				ID        string `json:"id"`
				AttemptID string `json:"attempt_id"`
				ExitCode  int    `json:"exit_code"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "restore", "--json").Stdout), &first); err != nil {
		t.Fatal(err)
	}
	var trainAttempt string
	var trainExit int
	var badAttempt string
	var badExit int
	for _, result := range first.Summary.Results {
		switch result.ID {
		case train:
			trainAttempt = result.AttemptID
			trainExit = result.ExitCode
		case bad:
			badAttempt = result.AttemptID
			badExit = result.ExitCode
		}
	}
	if first.RunID == "" || trainAttempt == "" || badAttempt == "" {
		t.Fatalf("first run/attempt missing: %+v", first)
	}
	if err := os.WriteFile(eval, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.RotariRun("retry", "-p", "restore", "--job-name", "eval", "--quiet")
	var source struct {
		RunID   string `json:"run_id"`
		Summary struct {
			Results []struct {
				ID        string `json:"id"`
				AttemptID string `json:"attempt_id"`
				ExitCode  int    `json:"exit_code"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "restore", "--json").Stdout), &source); err != nil {
		t.Fatal(err)
	}
	if source.RunID == first.RunID {
		t.Fatalf("retry reused run ID %s", first.RunID)
	}
	for _, result := range source.Summary.Results {
		switch result.ID {
		case train:
			if result.AttemptID != trainAttempt || result.ExitCode != trainExit {
				t.Fatalf("carried train result = %+v, want first run attempt %s with exit %d", result, trainAttempt, trainExit)
			}
		case bad:
			if result.AttemptID != badAttempt || result.ExitCode != badExit {
				t.Fatalf("carried failed result = %+v, want first run attempt %s with exit %d", result, badAttempt, badExit)
			}
		}
	}

	e.MustRotari("change", "-p", "restore", "-r", source.RunID, "--job-name", "eval", "--tag", "reviewed=yes")
	cli := e.MustRotari("retry", "-p", "restore", "--job-name", "eval", "--dry-run", "--json")
	var cliPreview struct {
		CarriedJobs []struct {
			JobID     string `json:"job_id"`
			RunID     string `json:"run_id"`
			SourceRun string `json:"source_run_id"`
			AttemptID string `json:"attempt_id"`
			Status    string `json:"status"`
			ExitCode  *int   `json:"exit_code"`
		} `json:"carried_jobs"`
	}
	if err := json.Unmarshal([]byte(cli.Stdout), &cliPreview); err != nil {
		t.Fatalf("decode CLI preview: %v\n%s", err, cli.Stdout)
	}
	if len(cliPreview.CarriedJobs) != 2 {
		t.Fatalf("CLI carried jobs = %+v, want train and bad", cliPreview.CarriedJobs)
	}
	seenTrain, seenBad := false, false
	for _, carried := range cliPreview.CarriedJobs {
		switch carried.JobID {
		case train:
			seenTrain = carried.RunID == first.RunID && carried.SourceRun == source.RunID &&
				carried.AttemptID == trainAttempt && carried.Status == "success" &&
				carried.ExitCode != nil && *carried.ExitCode == trainExit
		case bad:
			seenBad = carried.RunID == first.RunID && carried.SourceRun == source.RunID &&
				carried.AttemptID == badAttempt && carried.Status == "failed" &&
				carried.ExitCode != nil && *carried.ExitCode == badExit
		}
	}
	if !seenTrain || !seenBad {
		t.Fatalf("CLI carried provenance = %+v, want train from %s and bad from %s carried by %s", cliPreview.CarriedJobs, first.RunID, first.RunID, source.RunID)
	}
	text := e.MustRotari("retry", "-p", "restore", "--job-name", "eval", "--dry-run")
	textRow := fmt.Sprintf("carried job_id=%s status=failed source_run_id=%s source_job_id=%s run_id=%s attempt_job_id=%s attempt_id=%s exit_code=%d accepted=false",
		bad, source.RunID, bad, first.RunID, bad, badAttempt, badExit)
	if !strings.Contains(text.Stdout, textRow) {
		t.Fatalf("text preview does not show carried provenance row %q:\n%s", textRow, text.Stdout)
	}

	session := startMCP(t, e)
	var mcpPreview struct {
		SourceRun   string `json:"source_run"`
		Carried     int    `json:"carried"`
		CarriedJobs []struct {
			JobID     string `json:"job_id"`
			RunID     string `json:"run_id"`
			SourceRun string `json:"source_run_id"`
			AttemptID string `json:"attempt_id"`
			Status    string `json:"status"`
			ExitCode  *int   `json:"exit_code"`
		} `json:"carried_jobs"`
	}
	target := map[string]any{
		"basedir_ref": baseDirRef(t, session, "restore"),
		"project":     "restore",
		"retry":       true,
	}
	if message := session.call("rotari_preview_run", target, &mcpPreview); message != "" {
		t.Fatal(message)
	}
	if mcpPreview.SourceRun != source.RunID || mcpPreview.Carried != 2 || len(mcpPreview.CarriedJobs) != 2 {
		t.Fatalf("MCP preview = %+v, want two carried results from %s", mcpPreview, source.RunID)
	}
	foundMCPTrain := false
	for _, carried := range mcpPreview.CarriedJobs {
		if carried.JobID != train {
			continue
		}
		foundMCPTrain = true
		if carried.JobID == train && (carried.RunID != first.RunID || carried.SourceRun != source.RunID ||
			carried.AttemptID != trainAttempt || carried.Status != "success" ||
			carried.ExitCode == nil || *carried.ExitCode != trainExit) {
			t.Fatalf("MCP carried train = %+v, want attempt %s from %s", carried, trainAttempt, first.RunID)
		}
	}
	if !foundMCPTrain {
		t.Fatalf("MCP carried jobs omit train: %+v", mcpPreview.CarriedJobs)
	}
}
