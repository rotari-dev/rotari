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

// TestAttemptsRecordTheirGPUCount checks that each attempt records its GPU
// count and source: `add --gpus` reaches the job as ROTARI_GPUS and is
// recorded as "option", a job without it records what the wrapper detects
// in its environment, an inherited ROTARI_GPUS is not taken for one, and
// `show JOB`, `show --json`, and `/api/run` give the count (RES-36).
func TestAttemptsRecordTheirGPUCount(t *testing.T) {
	covers(t, "RES-36")
	e := support.NewEnv(t)
	const project = "gpus"
	echo := []string{"sh", "-c", `echo "seen=[$ROTARI_GPUS]"`}
	given := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "given", "--gpus", "3", "--"}, echo...)...))
	detected := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "detected", "--gpus", "1", "--env", "CUDA_VISIBLE_DEVICES=0,1", "--"}, echo...)...))
	unknown := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "unknown", "--"}, echo...)...))

	for _, args := range [][]string{
		{"add", "-p", project, "--gpus=-1", "--", "true"},
		{"add", "-p", project, "--gpus", "100001", "--", "true"},
		{"add", "-p", project, "--gpus", "two", "--", "true"},
		{"change", "-p", project, "--job-name", "given", "--gpus", "2", "--clear-gpus"},
	} {
		if result := e.Rotari(args...); result.Code == 0 {
			t.Errorf("%v succeeded, want a refusal:\n%s", args, result.Stdout)
		}
	}
	if detail := e.MustRotari("show", "-p", project, given).Stdout; !strings.Contains(detail, "\nGPUs: 3\n") {
		t.Errorf("show %s does not give the queued GPU count:\n%s", given, detail)
	}
	if changed := e.MustRotari("change", "-p", project, "--job-name", "detected", "--clear-gpus").Stdout; !strings.Contains(changed, "gpus=1->-") {
		t.Errorf("change --clear-gpus output does not report the change:\n%s", changed)
	}
	if detail := e.MustRotari("show", "-p", project, detected).Stdout; strings.Contains(detail, "GPUs:") {
		t.Errorf("show %s gives a GPU count after --clear-gpus:\n%s", detected, detail)
	}

	if r := e.WithVar("ROTARI_GPUS", "9").RotariRun("run", "-p", project, "--quiet"); r.Code != 0 {
		t.Fatal(r)
	}
	type recorded struct {
		gpus   int
		source string
		seen   string
	}
	want := map[string]*recorded{given: {3, "option", "seen=[3]"}, detected: {2, "cuda_visible_devices", "seen=[]"}, unknown: {seen: "seen=[]"}}

	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID   string `json:"id"`
				GPUs *int   `json:"gpus"`
			} `json:"job"`
			Attempts []struct {
				GPUs       *int   `json:"gpus"`
				GPUsSource string `json:"gpus_source"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Jobs) != len(want) {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	for _, job := range shown.Jobs {
		w := want[job.Job.ID]
		if (job.Job.GPUs != nil) != (job.Job.ID == given) || len(job.Attempts) != 1 {
			t.Errorf("show --json job %s: gpus %s, %d attempts", job.Job.ID, gpuCount(job.Job.GPUs), len(job.Attempts))
			continue
		}
		attempt := job.Attempts[0]
		if w.source == "" {
			if attempt.GPUs != nil || attempt.GPUsSource != "" {
				t.Errorf("show --json attempt of %s records %s GPUs from %q, want none", job.Job.ID, gpuCount(attempt.GPUs), attempt.GPUsSource)
			}
		} else if attempt.GPUs == nil || *attempt.GPUs != w.gpus || attempt.GPUsSource != w.source {
			t.Errorf("show --json attempt of %s = %s GPUs from %q, want %d from %s", job.Job.ID, gpuCount(attempt.GPUs), attempt.GPUsSource, w.gpus, w.source)
		}
	}

	for id, line := range map[string]string{given: "GPUs: 3 (option)", detected: "GPUs: 2 (cuda_visible_devices)", unknown: ""} {
		detail := e.MustRotari("show", "-p", project, "-r", shown.RunID, "-j", id).Stdout
		if !strings.Contains(detail, want[id].seen) {
			t.Errorf("show %s: the job did not see ROTARI_GPUS as %s:\n%s", id, want[id].seen, detail)
		}
		header := ""
		for _, row := range strings.Split(detail, "\n") {
			if strings.Contains(row, "ATTEMPT") && strings.Contains(row, "HOSTS") {
				header = row
			}
		}
		if hasColumn := strings.Contains(header, "GPUS"); hasColumn != (line != "") || line != "" && !strings.Contains(detail, "\n"+line+"\n") || line == "" && strings.Contains(detail, "\nGPUs:") {
			t.Errorf("show %s: want %q, and the attempt table's GPUS column only with a count:\n%s", id, line, detail)
		}
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(shown.RunID))
	var run struct {
		Jobs []struct {
			ID       string `json:"id"`
			GPUs     *int   `json:"gpus"`
			Attempts []struct {
				GPUs       *int   `json:"gpus"`
				GPUsSource string `json:"gpus_source"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &run) != nil || len(run.Jobs) != len(want) {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	for _, job := range run.Jobs {
		w := want[job.ID]
		if (job.GPUs != nil) != (job.ID == given) || len(job.Attempts) != 1 {
			t.Errorf("/api/run job %s: gpus %s, %d attempts", job.ID, gpuCount(job.GPUs), len(job.Attempts))
			continue
		}
		if attempt := job.Attempts[0]; (attempt.GPUs == nil) != (w.source == "") || (attempt.GPUs != nil && *attempt.GPUs != w.gpus) || attempt.GPUsSource != w.source {
			t.Errorf("/api/run attempt of %s = %s GPUs from %q, want %d from %q", job.ID, gpuCount(attempt.GPUs), attempt.GPUsSource, w.gpus, w.source)
		}
	}

	// The count is not part of the definition: changing it on a copied job
	// does not make the job changed work.
	e.MustRotari("copy", "-p", project)
	if detail := e.MustRotari("show", "-p", project, given).Stdout; !strings.Contains(detail, "\nGPUs: 3\n") {
		t.Errorf("copy did not keep the GPU count of %s:\n%s", given, detail)
	}
	e.MustRotari("change", "-p", project, "--job-name", "given", "--gpus", "8")
	if listed := e.MustRotari("show", "-p", project, "--filter-changed", "--no-pager").Stdout; strings.Contains(listed, given) {
		t.Errorf("show --filter-changed lists %s after only its GPU count changed:\n%s", given, listed)
	}
}

// gpuCount is a recorded GPU count for a failure message.
func gpuCount(gpus *int) string {
	if gpus == nil {
		return "no"
	}
	return strconv.Itoa(*gpus)
}

// TestMatrixMemberGPUsSurviveManifestRoundTrip checks that queue and run
// manifests, including TOML, which has no null, keep each matrix member's
// own GPU count within the matrix group (RES-36).
func TestMatrixMemberGPUsSurviveManifestRoundTrip(t *testing.T) {
	covers(t, "RES-36")
	for _, tc := range []struct{ source, format string }{{"queue", "yaml"}, {"run", "toml"}} {
		t.Run(tc.source+"-"+tc.format, func(t *testing.T) {
			e := support.NewEnv(t)
			const project = "sweep"
			e.MustRotari("add", "-p", project, "--job-name", "train", "--matrix", "SEED=1,2,3", "--gpus", "1", "--", "true")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED2", "--gpus", "2")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED3", "--clear-gpus")
			if tc.source == "run" {
				if r := e.RotariRun("run", "-p", project, "--quiet"); r.Code != 0 {
					t.Fatal(r)
				}
			}
			path := filepath.Join(e.Root, "sweep."+tc.format)
			e.MustRotari("export", "--format", tc.format, project, path)
			e.MustRotari("import", "--overwrite", path, project)
			for member, want := range map[string]string{"train-SEED1": "\nGPUs: 1\n", "train-SEED2": "\nGPUs: 2\n", "train-SEED3": ""} {
				detail := e.MustRotari("show", "-p", project, "--job-name", member).Stdout
				if want == "" && strings.Contains(detail, "GPUs:") || want != "" && !strings.Contains(detail, want) {
					t.Errorf("show %s after the round trip, want %q:\n%s", member, strings.TrimSpace(want), detail)
				}
			}
			if listed := e.MustRotari("show", "-p", project, "--matrix", "train", "--no-pager").Stdout; strings.Count(listed, "train-SEED") != 3 {
				t.Errorf("the round trip did not keep the matrix group:\n%s", listed)
			}
		})
	}
}
