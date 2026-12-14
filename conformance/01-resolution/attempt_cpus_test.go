package resolution

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestAttemptsRecordTheirCPUCount checks verified scheduler detection,
// accounting fallbacks, and the count exposed to jobs and attempt readers
// (RES-37).
func TestAttemptsRecordTheirCPUCount(t *testing.T) {
	covers(t, "RES-37")
	e := support.NewEnv(t)
	const project = "cpus"
	echo := []string{"sh", "-c", `echo "seen=[$ROTARI_CPU_COUNT] assumed=[$ROTARI_ASSUMED_CPU_COUNT]"`}
	given := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "given", "--assume-cpus", "3", "--"}, echo...)...))
	detected := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "detected", "--assume-cpus", "1", "--env", "SLURM_JOB_ID=1", "--env", "SLURM_JOB_CPUS_PER_NODE=4(x2),2", "--"}, echo...)...))
	cleared := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "cleared", "--assume-cpus", "2", "--"}, echo...)...))
	unknown := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "unknown", "--"}, echo...)...))
	e.MustRotari("change", "-p", project, "--job-id", given, "--assume-cpus", "5")
	if changed := e.MustRotari("change", "-p", project, "--job-id", cleared, "--clear-assume-cpus").Stdout; !strings.Contains(changed, "cpus=2->-") {
		t.Errorf("change --clear-assume-cpus output does not report the change:\n%s", changed)
	}
	if detail := e.MustRotari("show", "-p", project, cleared).Stdout; strings.Contains(detail, "Assumed CPUs:") {
		t.Errorf("show %s gives an assumed CPU count after --clear-assume-cpus:\n%s", cleared, detail)
	}

	for _, args := range [][]string{
		{"add", "-p", project, "--cpus", "2", "--", "true"},
		{"add", "-p", project, "--assume-cpus=-1", "--", "true"},
		{"add", "-p", project, "--assume-cpus", "100001", "--", "true"},
		{"add", "-p", project, "--assume-cpus", "two", "--", "true"},
		{"change", "-p", project, "--job-name", "given", "--assume-cpus", "2", "--clear-assume-cpus"},
	} {
		if result := e.Rotari(args...); result.Code == 0 {
			t.Errorf("%v succeeded, want a refusal:\n%s", args, result.Stdout)
		}
	}
	if detail := e.MustRotari("show", "-p", project, given).Stdout; !strings.Contains(detail, "\nAssumed CPUs: 5\n") {
		t.Errorf("show %s does not give the queued CPU count:\n%s", given, detail)
	}
	if r := e.WithVar("ROTARI_CPU_COUNT", "90").WithVar("ROTARI_ASSUMED_CPU_COUNT", "80").RotariRun("run", "-p", project, "--quiet"); r.Code != 0 {
		t.Fatal(r)
	}
	type recorded struct {
		cpus   int
		source string
		seen   string
	}
	want := map[string]*recorded{
		given:    {5, "assumed", "seen=[5] assumed=[]"},
		detected: {10, "slurm", "seen=[10] assumed=[]"},
		cleared:  {seen: "seen=[] assumed=[]"},
		unknown:  {seen: "seen=[] assumed=[]"},
	}
	assumptions := map[string]int{given: 5, detected: 1}

	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID   string `json:"id"`
				CPUs *int   `json:"cpus"`
			} `json:"job"`
			Attempts []struct {
				CPUs       *int   `json:"cpus"`
				CPUsSource string `json:"cpus_source"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Jobs) != len(want) {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	for _, job := range shown.Jobs {
		w := want[job.Job.ID]
		assumption, hasAssumption := assumptions[job.Job.ID]
		if (job.Job.CPUs != nil) != hasAssumption || hasAssumption && *job.Job.CPUs != assumption || len(job.Attempts) != 1 {
			t.Errorf("show --json job %s: cpus %s, %d attempts", job.Job.ID, cpuCount(job.Job.CPUs), len(job.Attempts))
			continue
		}
		attempt := job.Attempts[0]
		if w.source == "" {
			if attempt.CPUs != nil || attempt.CPUsSource != "" {
				t.Errorf("show --json attempt of %s records %s CPUs from %q, want none", job.Job.ID, cpuCount(attempt.CPUs), attempt.CPUsSource)
			}
		} else if attempt.CPUs == nil || *attempt.CPUs != w.cpus || attempt.CPUsSource != w.source {
			t.Errorf("show --json attempt of %s = %s CPUs from %q, want %d from %s", job.Job.ID, cpuCount(attempt.CPUs), attempt.CPUsSource, w.cpus, w.source)
		}
	}

	for id, line := range map[string]string{given: "CPUs: 5 (assumed)", detected: "CPUs: 10 (slurm)", cleared: "", unknown: ""} {
		detail := e.MustRotari("show", "-p", project, "-r", shown.RunID, "-j", id).Stdout
		if !strings.Contains(detail, want[id].seen) {
			t.Errorf("show %s: the job did not see ROTARI_CPU_COUNT as %s:\n%s", id, want[id].seen, detail)
		}
		header := ""
		for _, row := range strings.Split(detail, "\n") {
			if strings.Contains(row, "ATTEMPT") && strings.Contains(row, "HOSTS") {
				header = row
			}
		}
		if hasColumn := strings.Contains(header, "CPUS"); hasColumn != (line != "") || line != "" && !strings.Contains(detail, "\n"+line+"\n") || line == "" && strings.Contains(detail, "\nCPUs:") {
			t.Errorf("show %s: want %q, and the attempt table's CPUS column only with a count:\n%s", id, line, detail)
		}
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(shown.RunID))
	var run struct {
		Jobs []struct {
			ID       string `json:"id"`
			CPUs     *int   `json:"cpus"`
			Attempts []struct {
				CPUs       *int   `json:"cpus"`
				CPUsSource string `json:"cpus_source"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &run) != nil || len(run.Jobs) != len(want) {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	for _, job := range run.Jobs {
		w := want[job.ID]
		assumption, hasAssumption := assumptions[job.ID]
		if (job.CPUs != nil) != hasAssumption || hasAssumption && *job.CPUs != assumption || len(job.Attempts) != 1 {
			t.Errorf("/api/run job %s: cpus %s, %d attempts", job.ID, cpuCount(job.CPUs), len(job.Attempts))
			continue
		}
		if attempt := job.Attempts[0]; (attempt.CPUs == nil) != (w.source == "") || (attempt.CPUs != nil && *attempt.CPUs != w.cpus) || attempt.CPUsSource != w.source {
			t.Errorf("/api/run attempt of %s = %s CPUs from %q, want %d from %q", job.ID, cpuCount(attempt.CPUs), attempt.CPUsSource, w.cpus, w.source)
		}
	}

	e.MustRotari("copy", "-p", project)
	if detail := e.MustRotari("show", "-p", project, given).Stdout; !strings.Contains(detail, "\nAssumed CPUs: 5\n") {
		t.Errorf("copy did not keep the CPU count of %s:\n%s", given, detail)
	}
	e.MustRotari("change", "-p", project, "--job-name", "given", "--assume-cpus", "6")
	if listed := e.MustRotari("show", "-p", project, "--filter-changed", "--no-pager").Stdout; strings.Contains(listed, given) {
		t.Errorf("show --filter-changed lists %s after only its CPU count changed:\n%s", given, listed)
	}
}

func cpuCount(cpus *int) string {
	if cpus == nil {
		return "no"
	}
	return strconv.Itoa(*cpus)
}

// TestMatrixMemberCPUsSurviveManifestRoundTrip checks that queue and run
// manifests preserve each matrix member's own CPU fallback (RES-37).
func TestMatrixMemberCPUsSurviveManifestRoundTrip(t *testing.T) {
	covers(t, "RES-37")
	for _, tc := range []struct{ source, format string }{{"queue", "yaml"}, {"run", "toml"}} {
		t.Run(tc.source+"-"+tc.format, func(t *testing.T) {
			e := support.NewEnv(t)
			const project = "sweep"
			e.MustRotari("add", "-p", project, "--job-name", "train", "--matrix", "SEED=1,2,3", "--assume-cpus", "4", "--", "true")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED2", "--assume-cpus", "6")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED3", "--clear-assume-cpus")
			if tc.source == "run" {
				if r := e.RotariRun("run", "-p", project, "--quiet"); r.Code != 0 {
					t.Fatal(r)
				}
			}
			path := filepath.Join(e.Root, "sweep."+tc.format)
			e.MustRotari("export", "--format", tc.format, project, path)
			e.MustRotari("import", "--overwrite", path, project)
			for member, want := range map[string]string{"train-SEED1": "\nAssumed CPUs: 4\n", "train-SEED2": "\nAssumed CPUs: 6\n", "train-SEED3": ""} {
				detail := e.MustRotari("show", "-p", project, "--job-name", member).Stdout
				if want == "" && strings.Contains(detail, "CPUs:") || want != "" && !strings.Contains(detail, want) {
					t.Errorf("show %s after the round trip, want %q:\n%s", member, strings.TrimSpace(want), detail)
				}
			}
			if listed := e.MustRotari("show", "-p", project, "--matrix", "train", "--no-pager").Stdout; strings.Count(listed, "train-SEED") != 3 {
				t.Errorf("the round trip did not keep the matrix group:\n%s", listed)
			}
		})
	}
}
