package lifecycle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestRunWithoutConcurrencySettingsHasNoLimit(t *testing.T) {
	covers(t, "RUN-44")
	e := support.NewEnv(t)
	bin, started, submitted := t.TempDir(), t.TempDir(), t.TempDir()
	for name, script := range map[string]string{
		"sbatch":   `n=$(($(ls "$SUBMITTED" | wc -l) + 1)); : > "$SUBMITTED/$n"; echo $((1000 + n))`,
		"squeue":   `if [ ! -f "$GATE" ]; then echo 'PENDING|Priority'; fi`,
		"sacct":    "echo 'COMPLETED|0:0'",
		"scancel":  "exit 0",
		"scontrol": "exit 0",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gate := filepath.Join(e.Root, "release")
	e.Setenv("GATE", gate)
	e.Setenv("STARTED", started)
	e.Setenv("SUBMITTED", submitted)
	e.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project, jobs = "unlimited", 12
	for i := range jobs {
		e.MustRotari("add", "-p", project, "--job-name", fmt.Sprintf("local%d", i), "--",
			"sh", "-c", `: > "$STARTED/$1"; until test -f "$GATE"; do sleep 0.05; done`, "job", fmt.Sprint(i))
		e.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", fmt.Sprintf("slurm%d", i), "--", "true")
	}
	for _, option := range []string{"--local-concurrency", "--batch-concurrency", "--slurm-concurrency"} {
		if result := e.Rotari("run", "-p", project, option, "-1", "--dry-run"); result.Code == 0 || result.Stderr == "" {
			t.Errorf("run %s -1 was accepted: %+v", option, result)
		}
	}
	e.MustRotari("run", "-p", project, "--async", "--quiet", "--batch-concurrency", "0")
	id := e.LastRunID(project)
	t.Cleanup(func() {
		_ = os.WriteFile(gate, nil, 0o600)
		e.Rotari("wait", "--run-id", id, "--timeout", "15s", "--quiet")
	})
	count := func(dir string) int {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	support.WaitUntil(t, 20*time.Second, func() (bool, string) {
		return count(started) == jobs && count(submitted) == jobs,
			fmt.Sprintf("%d local jobs started and %d Slurm jobs submitted of %d each", count(started), count(submitted), jobs)
	})
	text := e.MustRotari("status", "-r", id).Stdout
	for _, want := range []string{"local=no limit;", "slurm=no limit (CLI --batch-concurrency)"} {
		if !strings.Contains(text, want) {
			t.Errorf("status lacks %q: %s", want, text)
		}
	}
	if strings.Contains(text, "concurrency limit") {
		t.Errorf("status reports a concurrency wait without a limit: %s", text)
	}
	var status struct {
		Runs []struct {
			Concurrency struct {
				Executors map[string]struct {
					Limit  int    `json:"limit"`
					Option string `json:"option"`
					Source string `json:"source"`
				} `json:"executors"`
			} `json:"concurrency"`
			Waits struct {
				Executors map[string]struct {
					Occupied int `json:"occupied"`
					Limit    int `json:"limit"`
				} `json:"executors"`
			} `json:"waits"`
		} `json:"runs"`
	}
	// sbatch has returned before rotari records the submission, so wait for the lanes to fill.
	support.WaitUntil(t, 20*time.Second, func() (bool, string) {
		out := e.MustRotari("status", "-r", id, "--json").Stdout
		if err := json.Unmarshal([]byte(out), &status); err != nil || len(status.Runs) != 1 {
			t.Fatalf("status --json: %v: %s", err, out)
		}
		lanes := status.Runs[0].Waits.Executors
		return lanes["local"].Occupied == jobs && lanes["slurm"].Occupied == jobs, fmt.Sprintf("lanes: %+v", lanes)
	})
	limits, lanes := status.Runs[0].Concurrency.Executors, status.Runs[0].Waits.Executors
	if limits["local"].Limit != 0 || limits["local"].Source != "default" ||
		limits["slurm"].Limit != 0 || limits["slurm"].Source != "cli" || limits["slurm"].Option != "batch-concurrency" {
		t.Errorf("limits: %+v", limits)
	}
	if lanes["local"].Limit != 0 || lanes["slurm"].Limit != 0 {
		t.Errorf("lanes: %+v", lanes)
	}
}
