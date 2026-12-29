package coordination

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

type continueAllReport struct {
	Runs []struct {
		Project string `json:"project"`
		RunID   string `json:"run_id"`
		Status  string `json:"status"`
		Code    string `json:"code"`
		Command string `json:"command"`
	} `json:"runs"`
}

func continueAll(t *testing.T, e *support.Env, args ...string) (continueAllReport, support.Result) {
	t.Helper()
	result := e.Rotari(append([]string{"continue", "--all", "--json"}, args...)...)
	var report continueAllReport
	if err := json.Unmarshal([]byte(result.Stdout), &report); err != nil {
		t.Fatalf("continue --all: %v: %s", err, result)
	}
	return report, result
}

// startLogged starts, in the background, a run of project whose only job
// adds a line to the returned file and then runs until release exists.
func startLogged(t *testing.T, e *support.Env, project string, args ...string) (runID, log, release string) {
	t.Helper()
	dir := t.TempDir()
	log, release = filepath.Join(dir, "log"), filepath.Join(dir, "release")
	job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "sh", "-c", "echo started >> '"+log+"'; while [ ! -e '"+release+"' ]; do sleep 0.1; done"))
	e.MustRotari(append([]string{"run", "-p", project, "--async"}, args...)...)
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, job) > 0, "the job did not start"
	})
	return e.LastRunID(project), log, release
}

func finishLogged(t *testing.T, e *support.Env, project, runID, log, release string) {
	t.Helper()
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("wait", "-p", project, runID, "--timeout", "60s")
	if data, err := os.ReadFile(log); err != nil || string(data) != "started\n" {
		t.Errorf("the job of %s started as %q, %v; want once", project, data, err)
	}
}

// continue --all hands every interrupted run of every registered state
// directory that needs no attestation to a new supervisor, once though two
// passes run at the same time, without starting its active job again. It
// leaves a live run unmentioned and says why it leaves the others.
func TestContinueAllContinuesWhatNeedsNoAttestation(t *testing.T) {
	covers(t, "ADOPT-7")
	e := support.NewEnv(t)
	other := e.WithVar("ROTARI_BASEDIR", filepath.Join(e.Root, "other"))
	other.Base = filepath.Join(e.Root, "other")
	if report, result := continueAll(t, e); result.Code != 0 || report.Runs == nil || len(report.Runs) != 0 {
		t.Fatalf("without runs: %s", result)
	}
	here, hereLog, hereRelease := startLogged(t, e, "here")
	there, thereLog, thereRelease := startLogged(t, other, "there", "--save-env")
	changed, changedLog, changedRelease := startLogged(t, e.WithVar("CONFORMANCE_CHANGED", "x"), "changed")
	support.KillSupervisors(t, e.Root)
	live, liveLog, liveRelease := startLogged(t, e, "live")
	for project, env := range map[string]*support.Env{"here": e, "there": other, "changed": e} {
		support.WaitForInterrupted(t, env, project)
	}

	preview, result := continueAll(t, e, "--dry-run")
	if len(preview.Runs) != 3 || result.Code != 1 {
		t.Fatalf("dry run: %s", result)
	}
	reports := make([]continueAllReport, 2)
	var wait sync.WaitGroup
	for index := range reports {
		wait.Go(func() { reports[index], _ = continueAll(t, e) })
	}
	wait.Wait()
	continued := map[string]int{}
	for _, report := range reports {
		for _, run := range report.Runs {
			switch {
			case run.Status == "continued":
				continued[run.RunID]++
			case run.RunID == changed:
				if run.Status != "refused" || run.Code != "environment_changed" || !strings.Contains(run.Command, changed) {
					t.Errorf("the run with a changed environment = %+v", run)
				}
			case run.RunID == live:
				t.Errorf("a live run was reported: %+v", run)
			}
		}
	}
	if len(continued) != 2 || continued[here] != 1 || continued[there] != 1 {
		t.Errorf("continued %v, want %s and %s once each", continued, here, there)
	}
	finishLogged(t, e, "here", here, hereLog, hereRelease)
	finishLogged(t, other, "there", there, thereLog, thereRelease)
	finishLogged(t, e, "live", live, liveLog, liveRelease)
	if state := e.RunLifecycle("changed", changed); state != "interrupted" {
		t.Errorf("the run left alone is %s", state)
	}
	e.MustRotari("continue", "-p", "changed", "--accept-environment-change", "--async")
	finishLogged(t, e, "changed", changed, changedLog, changedRelease)

	for _, args := range [][]string{{here}, {"--run-id", here}, {"-p", "here"}, {"--assume-stopped"}, {"--accept-environment-change"}} {
		if refused := e.Rotari(append([]string{"continue", "--all"}, args...)...); refused.Code == 0 || !strings.Contains(refused.Stderr, "--all cannot be combined") {
			t.Errorf("--all with %v: %s", args, refused)
		}
	}
}

// A run whose supervisor keeps being ended is continued three times within
// an hour by --all and then left, while its owner can still continue it.
func TestContinueAllStopsAfterRepeatedStops(t *testing.T) {
	covers(t, "ADOPT-7")
	e := support.NewEnv(t)
	runID, log, release := startLogged(t, e, "p")
	for attempt := 1; attempt <= 4; attempt++ {
		support.KillSupervisors(t, e.Root)
		support.WaitForInterrupted(t, e, "p")
		report, result := continueAll(t, e)
		if len(report.Runs) != 1 {
			t.Fatalf("attempt %d: %s", attempt, result)
		}
		switch run := report.Runs[0]; {
		case attempt <= 3 && run.Status != "continued":
			t.Fatalf("attempt %d = %+v", attempt, run)
		case attempt == 4 && (run.Status != "refused" || run.Code != "continued_often"):
			t.Fatalf("attempt 4 = %+v", run)
		}
	}
	e.MustRotari("continue", "-p", "p", "--run-id", runID, "--async")
	finishLogged(t, e, "p", runID, log, release)
}
