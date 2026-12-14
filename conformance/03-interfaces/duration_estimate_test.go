package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

type durationEstimate struct {
	MedianSeconds float64 `json:"median_seconds"`
	MinSeconds    float64 `json:"min_seconds"`
	MaxSeconds    float64 `json:"max_seconds"`
	Samples       int     `json:"samples"`
	MatchLevel    string  `json:"match_level"`
}

type runDurationEstimate struct {
	Seconds     float64 `json:"seconds"`
	Method      string  `json:"method"`
	Concurrency int     `json:"concurrency"`
}

func TestRunPreviewAndUsageReportHistoricalDurationEstimates(t *testing.T) {
	covers(t, "RUN-26", "CLI-39")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "p1", "--", "sleep", "1")
	e.RotariRun("run", "-p", "p1", "--quiet")
	jobID := support.AddedJobID(t, e.MustRotari("add", "-p", "p1", "--", "sleep", "1"))

	preview := e.MustRotari("run", "-p", "p1", "--dry-run", "--json")
	var cli struct {
		Execute []struct {
			JobID    string            `json:"job_id"`
			Estimate *durationEstimate `json:"estimate"`
		} `json:"execute"`
		TotalEstimate *runDurationEstimate `json:"total_estimate"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &cli); err != nil {
		t.Fatalf("run preview JSON is invalid: %v\n%s", err, preview.Stdout)
	}
	if len(cli.Execute) != 1 || cli.Execute[0].JobID != jobID || cli.Execute[0].Estimate == nil {
		t.Fatalf("run preview estimates = %+v, want an estimate for %s", cli.Execute, jobID)
	}
	jobEstimate := cli.Execute[0].Estimate
	if jobEstimate.MatchLevel != "fingerprint" || jobEstimate.Samples != 1 ||
		jobEstimate.MinSeconds <= 0 || jobEstimate.MedianSeconds != jobEstimate.MinSeconds || jobEstimate.MaxSeconds != jobEstimate.MinSeconds {
		t.Errorf("job estimate = %+v, want one positive exact-fingerprint sample", jobEstimate)
	}
	if cli.TotalEstimate == nil || cli.TotalEstimate.Method != "longest-job" ||
		cli.TotalEstimate.Seconds != jobEstimate.MedianSeconds {
		t.Errorf("run total estimate = %+v, want the one job's median using longest-job", cli.TotalEstimate)
	}

	text := e.MustRotari("run", "-p", "p1", "--dry-run")
	if !strings.Contains(text.Stdout, "estimate_match=fingerprint") || !strings.Contains(text.Stdout, "estimated run duration=") {
		t.Errorf("text preview omits the job or run estimate:\n%s", text.Stdout)
	}

	session := startMCP(t, e)
	var mcp struct {
		Execute []struct {
			ID       string            `json:"id"`
			Estimate *durationEstimate `json:"estimate"`
		} `json:"execute"`
		TotalEstimate *runDurationEstimate `json:"total_estimate"`
	}
	if message := session.call("rotari_preview_run", map[string]any{
		"basedir_ref": baseDirRef(t, session, "p1"), "project": "p1",
	}, &mcp); message != "" {
		t.Fatal(message)
	}
	if len(mcp.Execute) != 1 || mcp.Execute[0].ID != jobID || mcp.Execute[0].Estimate == nil ||
		*mcp.Execute[0].Estimate != *jobEstimate || mcp.TotalEstimate == nil || *mcp.TotalEstimate != *cli.TotalEstimate {
		t.Errorf("MCP preview estimates = %+v and %+v, want parity with CLI JSON %+v and %+v",
			mcp.Execute, mcp.TotalEstimate, cli.Execute, cli.TotalEstimate)
	}

	usageResult := e.MustRotari("usage", "p1", "--by", "script", "--estimate", "--json")
	var report struct {
		Estimate bool `json:"estimate"`
		Groups   []struct {
			By       map[string]string `json:"by"`
			Estimate *durationEstimate `json:"estimate"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(usageResult.Stdout), &report); err != nil {
		t.Fatalf("usage estimate JSON is invalid: %v\n%s", err, usageResult.Stdout)
	}
	if !report.Estimate || len(report.Groups) != 1 || report.Groups[0].By["script"] != "sleep" ||
		report.Groups[0].Estimate == nil || report.Groups[0].Estimate.MatchLevel != "script" ||
		report.Groups[0].Estimate.Samples != 1 || report.Groups[0].Estimate.MedianSeconds != jobEstimate.MedianSeconds {
		t.Errorf("usage estimate report = %+v, want one per-script estimate from the same history", report)
	}
}
