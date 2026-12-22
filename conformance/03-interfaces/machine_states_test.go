package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

type machineStateRow struct {
	Version      int    `json:"schema_version"`
	RunID        string `json:"run_id"`
	State        string `json:"state"`
	TimedOut     *bool  `json:"timed_out"`
	CLIExitCode  *int   `json:"cli_exit_code"`
	Interruption *struct {
		Message string `json:"message"`
	} `json:"interruption"`
	Runs []json.RawMessage `json:"runs"`
}

// decodeMachineRow reads one run's machine result; for status, the row of
// runID among its runs.
func decodeMachineRow(t *testing.T, result support.Result, runID string) machineStateRow {
	t.Helper()
	var row machineStateRow
	if err := json.Unmarshal([]byte(result.Stdout), &row); err != nil || row.Version != 1 {
		t.Fatalf("%s: expected one versioned JSON reply: %v", result, err)
	}
	if row.Runs == nil {
		return row
	}
	for _, raw := range row.Runs {
		var run machineStateRow
		if err := json.Unmarshal(raw, &run); err != nil {
			t.Fatal(err)
		}
		if run.RunID == runID {
			return run
		}
	}
	t.Fatalf("status lists no run %s: %s", runID, result)
	return row
}

// A run whose coordinator died reads as interrupted, with why, in every
// machine view; status says why without assessing the jobs' executions.
func TestMachineStateOfAnInterruptedRun(t *testing.T) {
	covers(t, "CLI-34")
	e := support.NewEnv(t)
	run := e.StartRun("cut", 1, false)
	support.KillStrays(t, e.Root)
	support.WaitForInterrupted(t, e, "cut")
	for _, args := range [][]string{{"status", "--json"}, {"show", run.RunID, "--json"}, {"lineage", "--json", "-r", run.RunID}} {
		result := e.Rotari(args...)
		row := decodeMachineRow(t, result, run.RunID)
		if result.Code != 0 || row.State != "interrupted" {
			t.Fatalf("%v: state %q, want interrupted: %s", args, row.State, result)
		}
		if args[0] != "lineage" && (row.Interruption == nil || row.Interruption.Message == "") {
			t.Fatalf("%v: no interruption: %s", args, result)
		}
		if args[0] == "status" && !strings.Contains(row.Interruption.Message, "not assessed") {
			t.Fatalf("status assessed the executions: %s", result)
		}
	}
}

// When wait --json stops at --timeout, the run is still running: state
// says so and timed_out says the wait ended, with cli_exit_code 4.
func TestMachineWaitTimeoutKeepsTheRunsState(t *testing.T) {
	covers(t, "CLI-34")
	e := support.NewEnv(t)
	run := e.StartRun("slow", 1, true)
	result := e.Rotari("wait", "--json", "--quiet", "--timeout", "1s", run.RunID)
	row := decodeMachineRow(t, result, run.RunID)
	if result.Code != 4 || row.State != "running" || row.TimedOut == nil || !*row.TimedOut || row.CLIExitCode == nil || *row.CLIExitCode != 4 || !strings.Contains(result.Stderr, "timed out waiting for run "+run.RunID) {
		t.Fatalf("wait --json past its timeout: %s", result)
	}
	if text := e.Rotari("wait", "--quiet", "--timeout", "1s", run.RunID); text.Code != 1 {
		t.Fatalf("wait past its timeout without --json: %s", text)
	}
}

// A smoke run whose jobs succeeded but whose checks failed is failed, as
// its exit code says.
func TestMachineStateOfAFailedSmokeRun(t *testing.T) {
	covers(t, "CLI-34", "RUN-29")
	e := support.NewEnv(t)
	config := filepath.Join(e.Root, "smoke.toml")
	if err := os.WriteFile(config, []byte("[smoke]\nexpect_written = [\"results/*.json\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.Root, "silent")
	if err := os.MkdirAll(filepath.Join(dir, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("add", "-p", "exp", "--working-directory", dir, "--", "true")
	trial := e.RotariRun("run", "-p", "exp", "--smoke", "--config", config, "--watch-dir", "results", "--json")
	row := decodeMachineRow(t, trial, "")
	if trial.Code != 1 || row.State != "failed" || row.CLIExitCode == nil || *row.CLIExitCode != 1 {
		t.Fatalf("run --smoke --json of a failed trial: %s", trial)
	}
	for _, args := range [][]string{{"status", "--json"}, {"show", row.RunID, "--json"}, {"wait", "--json", row.RunID}} {
		result := e.Rotari(args...)
		if got := decodeMachineRow(t, result, row.RunID); got.State != "failed" {
			t.Fatalf("%v: state %q, want failed: %s", args, got.State, result)
		}
	}
}
