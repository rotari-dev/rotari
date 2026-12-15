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
// count and source: `add --assume-gpus` is used only when the wrapper cannot
// detect a count, the job sees the resolved count as ROTARI_GPU_COUNT, inherited
// values do not pass through, and `show JOB`, `show --json`, and `/api/run`
// give the count (RES-36).
func TestAttemptsRecordTheirGPUCount(t *testing.T) {
	covers(t, "RES-36")
	e := support.NewEnv(t)
	const project = "gpus"
	echo := []string{"sh", "-c", `echo "seen=[$ROTARI_GPU_COUNT] assumed=[$ROTARI_ASSUMED_GPU_COUNT]"`}
	given := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "given", "--assume-gpus", "3", "--"}, echo...)...))
	detected := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "detected", "--assume-gpus", "1", "--env", "CUDA_VISIBLE_DEVICES=0,1", "--"}, echo...)...))
	cleared := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "cleared", "--assume-gpus", "1", "--"}, echo...)...))
	unknown := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "unknown", "--"}, echo...)...))
	if changed := e.MustRotari("change", "-p", project, "--job-id", cleared, "--clear-assume-gpus").Stdout; !strings.Contains(changed, "gpus=1->-") {
		t.Errorf("change --clear-assume-gpus output does not report the change:\n%s", changed)
	}
	if detail := e.MustRotari("show", "-p", project, cleared).Stdout; strings.Contains(detail, "Assumed GPUs:") {
		t.Errorf("show %s gives an assumed GPU count after --clear-assume-gpus:\n%s", cleared, detail)
	}

	for _, args := range [][]string{
		{"add", "-p", project, "--gpus", "2", "--", "true"},
		{"add", "-p", project, "--assume-gpus=-1", "--", "true"},
		{"add", "-p", project, "--assume-gpus", "100001", "--", "true"},
		{"add", "-p", project, "--assume-gpus", "two", "--", "true"},
		{"change", "-p", project, "--job-name", "given", "--assume-gpus", "2", "--clear-assume-gpus"},
	} {
		if result := e.Rotari(args...); result.Code == 0 {
			t.Errorf("%v succeeded, want a refusal:\n%s", args, result.Stdout)
		}
	}
	if detail := e.MustRotari("show", "-p", project, given).Stdout; !strings.Contains(detail, "\nAssumed GPUs: 3\n") {
		t.Errorf("show %s does not give the queued GPU count:\n%s", given, detail)
	}
	if r := e.WithVar("ROTARI_GPU_COUNT", "9").WithVar("ROTARI_ASSUMED_GPU_COUNT", "8").RotariRun("run", "-p", project, "--env", "NONE", "--quiet"); r.Code != 0 {
		t.Fatal(r)
	}
	type recorded struct {
		gpus   int
		source string
		seen   string
	}
	want := map[string]*recorded{given: {3, "assumed", "seen=[3] assumed=[]"}, detected: {2, "cuda_visible_devices", "seen=[2] assumed=[]"}, cleared: {seen: "seen=[] assumed=[]"}, unknown: {seen: "seen=[] assumed=[]"}}
	assumptions := map[string]int{given: 3, detected: 1}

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
		assumption, hasAssumption := assumptions[job.Job.ID]
		if (job.Job.GPUs != nil) != hasAssumption || hasAssumption && *job.Job.GPUs != assumption || len(job.Attempts) != 1 {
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

	for id, line := range map[string]string{given: "GPUs: 3 (assumed)", detected: "GPUs: 2 (cuda_visible_devices)", cleared: "", unknown: ""} {
		detail := e.MustRotari("show", "-p", project, "-r", shown.RunID, "-j", id).Stdout
		if !strings.Contains(detail, want[id].seen) {
			t.Errorf("show %s: the job did not see ROTARI_GPU_COUNT as %s:\n%s", id, want[id].seen, detail)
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
		assumption, hasAssumption := assumptions[job.ID]
		if (job.GPUs != nil) != hasAssumption || hasAssumption && *job.GPUs != assumption || len(job.Attempts) != 1 {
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
	if detail := e.MustRotari("show", "-p", project, given).Stdout; !strings.Contains(detail, "\nAssumed GPUs: 3\n") {
		t.Errorf("copy did not keep the GPU count of %s:\n%s", given, detail)
	}
	e.MustRotari("change", "-p", project, "--job-name", "given", "--assume-gpus", "8")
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
			e.MustRotari("add", "-p", project, "--job-name", "train", "--matrix", "SEED=1,2,3", "--assume-gpus", "1", "--", "true")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED2", "--assume-gpus", "2")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED3", "--clear-assume-gpus")
			if tc.source == "run" {
				if r := e.RotariRun("run", "-p", project, "--quiet"); r.Code != 0 {
					t.Fatal(r)
				}
			}
			path := filepath.Join(e.Root, "sweep."+tc.format)
			e.MustRotari("export", "--format", tc.format, project, path)
			e.MustRotari("import", "--overwrite", path, project)
			for member, want := range map[string]string{"train-SEED1": "\nAssumed GPUs: 1\n", "train-SEED2": "\nAssumed GPUs: 2\n", "train-SEED3": ""} {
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

// TestLocalJobsInsideAnAllocationRecordTheirOwnCounts checks that a local
// job started inside a scheduler allocation does not record the
// allocation's GPU and CPU counts as its own: the scheduler variables and
// CUDA_VISIBLE_DEVICES it inherits are not read, so it records its
// fallback, or the CUDA_VISIBLE_DEVICES its definition sets, and the job
// still sees the inherited variables (RES-38).
func TestLocalJobsInsideAnAllocationRecordTheirOwnCounts(t *testing.T) {
	covers(t, "RES-38")
	e := support.NewEnv(t)
	const project = "inside-allocation"
	echo := []string{"sh", "-c", `echo "slurm=[$SLURM_JOB_ID] cuda=[$CUDA_VISIBLE_DEVICES] gpus=[$ROTARI_GPU_COUNT] cpus=[$ROTARI_CPU_COUNT]"`}
	assumed := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "assumed", "--assume-gpus", "1", "--assume-cpus", "2", "--"}, echo...)...))
	given := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "given", "--env", "CUDA_VISIBLE_DEVICES=3", "--"}, echo...)...))
	unknown := support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", "unknown", "--"}, echo...)...))
	allocation := e.WithVar("SLURM_JOB_ID", "4242").WithVar("SLURM_GPUS_ON_NODE", "8").WithVar("SLURM_JOB_NUM_NODES", "1").
		WithVar("SLURM_JOB_CPUS_PER_NODE", "64").WithVar("CUDA_VISIBLE_DEVICES", "0,1,2,3,4,5,6,7")
	if r := allocation.RotariRun("run", "-p", project, "--quiet"); r.Code != 0 {
		t.Fatal(r)
	}
	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
			Attempts []struct {
				GPUs       *int   `json:"gpus"`
				GPUsSource string `json:"gpus_source"`
				CPUs       *int   `json:"cpus"`
				CPUsSource string `json:"cpus_source"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Jobs) != 3 {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	want := map[string]string{
		assumed: "1 assumed, 2 assumed",
		given:   "1 cuda_visible_devices, - ",
		unknown: "- , - ",
	}
	for _, job := range shown.Jobs {
		if len(job.Attempts) != 1 {
			t.Errorf("job %s has %d attempts, want one", job.Job.ID, len(job.Attempts))
			continue
		}
		attempt := job.Attempts[0]
		got := countText(attempt.GPUs, attempt.GPUsSource) + ", " + countText(attempt.CPUs, attempt.CPUsSource)
		if got != want[job.Job.ID] {
			t.Errorf("job %s recorded %q, want %q (not the allocation's 8 GPUs and 64 CPUs)", job.Job.ID, got, want[job.Job.ID])
		}
	}
	if detail := e.MustRotari("show", "-p", project, "-r", shown.RunID, "-j", assumed).Stdout; !strings.Contains(detail, "slurm=[4242] cuda=[0,1,2,3,4,5,6,7] gpus=[1] cpus=[2]") {
		t.Errorf("the job did not see the inherited allocation and its own counts:\n%s", detail)
	}
}

func countText(count *int, source string) string {
	if count == nil {
		return "- " + source
	}
	return strconv.Itoa(*count) + " " + source
}
