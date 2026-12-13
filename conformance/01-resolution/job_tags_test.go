package resolution

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestJobTagsAreSetChangedAndSelected checks that `add --tag` sets KEY=VALUE
// tags, `change --tag` and `--clear-tag` edit them, `show`, `show --json`,
// `/api/run`, and `export` give them, `copy` keeps them, `--filter-tag`
// selects by them, and a tag is not part of the job's definition (RES-35).
func TestJobTagsAreSetChangedAndSelected(t *testing.T) {
	covers(t, "RES-35")
	e := support.NewEnv(t)
	const project = "tags"
	a := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "a", "--tag", "idea=I-14", "--tag", "seed= 3 ", "--", "true"))
	b := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "b", "--tag", "idea=I-15", "--", "true"))
	c := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "c", "--", "true"))

	for _, args := range [][]string{
		{"add", "-p", project, "--tag", "a b=x", "--", "true"},
		{"add", "-p", project, "--tag", "idea=x", "--tag", "idea=y", "--", "true"},
		{"add", "-p", project, "--tag", "idea=", "--", "true"},
		{"change", "-p", project, "--job-name", "b", "--tag", "idea=x", "--clear-tag", "idea"},
		{"show", "-p", project, "--filter-tag", "idea"},
	} {
		if result := e.Rotari(args...); result.Code == 0 {
			t.Errorf("%v succeeded, want a refusal:\n%s", args, result.Stdout)
		}
	}

	queue := e.MustRotari("show", "-p", project, "--wide", "--no-pager").Stdout
	if !strings.Contains(queue, "TAGS") || !strings.Contains(queue, "idea=I-14,seed=3") || strings.Contains(queue, "idea=x") {
		t.Errorf("show --wide does not give the queued tags:\n%s", queue)
	}
	selected := e.MustRotari("show", "-p", project, "--filter-tag", "idea=I-14", "--no-pager").Stdout
	for id, want := range map[string]bool{a: true, b: false, c: false} {
		if strings.Contains(selected, id) != want {
			t.Errorf("show --filter-tag idea=I-14 lists %s = %t, want %t:\n%s", id, !want, want, selected)
		}
	}

	changed := e.MustRotari("change", "-p", project, "--job-name", "a", "--tag", "idea=I-16", "--clear-tag", "seed").Stdout
	if !strings.Contains(changed, "tag+=idea=I-16") {
		t.Errorf("change output does not report the tag change:\n%s", changed)
	}
	if detail := e.MustRotari("show", "-p", project, a).Stdout; !strings.Contains(detail, "\nTags: idea=I-16\n") {
		t.Errorf("show %s does not give its tags:\n%s", a, detail)
	}

	e.RotariRun("run", "-p", project, "--quiet")
	want := map[string]map[string]string{a: {"idea": "I-16"}, b: {"idea": "I-15"}, c: nil}
	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID   string            `json:"id"`
				Tags map[string]string `json:"tags"`
			} `json:"job"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Jobs) != len(want) {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	for _, job := range shown.Jobs {
		if !reflect.DeepEqual(job.Job.Tags, want[job.Job.ID]) {
			t.Errorf("show --json tags of %s = %v, want %v", job.Job.ID, job.Job.Tags, want[job.Job.ID])
		}
	}
	runTable := e.MustRotari("show", "-p", project, "--filter-tag", "idea=I-15", "--wide", "--no-pager").Stdout
	if !strings.Contains(runTable, b) || strings.Contains(runTable, a) || !strings.Contains(runTable, "idea=I-15") {
		t.Errorf("run table with --filter-tag idea=I-15 --wide:\n%s", runTable)
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(shown.RunID))
	var run struct {
		Jobs []struct {
			ID   string            `json:"id"`
			Tags map[string]string `json:"tags"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &run) != nil {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	for _, job := range run.Jobs {
		if !reflect.DeepEqual(job.Tags, want[job.ID]) {
			t.Errorf("/api/run tags of %s = %v, want %v", job.ID, job.Tags, want[job.ID])
		}
	}

	e.MustRotari("copy", "-p", project, "--filter-tag", "idea=I-16")
	if manifest := e.MustRotari("export", "-p", project).Stdout; !strings.Contains(manifest, "tags:\n      idea: I-16\n") || strings.Contains(manifest, "I-15") {
		t.Errorf("copy --filter-tag idea=I-16 then export:\n%s", manifest)
	}

	// A tag is not part of the definition: retagging the copied job does
	// not make it changed work, while a new environment variable does.
	e.MustRotari("change", "-p", project, "--job-name", "a", "--tag", "owner=me")
	if listed := e.MustRotari("show", "-p", project, "--filter-changed", "--no-pager").Stdout; strings.Contains(listed, a) {
		t.Errorf("show --filter-changed lists %s after only its tags changed:\n%s", a, listed)
	}
	e.MustRotari("change", "-p", project, "--job-name", "a", "--env", "X=1")
	if listed := e.MustRotari("show", "-p", project, "--filter-changed", "--no-pager").Stdout; !strings.Contains(listed, a) {
		t.Errorf("show --filter-changed does not list %s after its environment changed:\n%s", a, listed)
	}
}

func TestMatrixMemberTagsSurviveManifestRoundTrip(t *testing.T) {
	covers(t, "RES-35")
	for _, source := range []string{"queue", "run"} {
		t.Run(source, func(t *testing.T) {
			e := support.NewEnv(t)
			const project = "sweep"
			e.MustRotari("add", "-p", project, "--job-name", "train", "--matrix", "SEED=1,2,3", "--tag", "idea=base", "--", "true")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED2", "--tag", "idea=other")
			e.MustRotari("change", "-p", project, "--job-name", "train-SEED3", "--clear-tag", "idea")
			if source == "run" {
				if r := e.RotariRun("run", "-p", project, "--quiet"); r.Code != 0 {
					t.Fatal(r)
				}
			}
			path := filepath.Join(e.Root, source+".yaml")
			e.MustRotari("export", project, path)
			e.MustRotari("import", "--overwrite", path, project)
			for _, tc := range []struct{ tag, member string }{{"base", "train-SEED1"}, {"other", "train-SEED2"}} {
				output := e.MustRotari("show", "-p", project, "--matrix", "train", "--filter-tag", "idea="+tc.tag, "--no-pager").Stdout
				if !strings.Contains(output, tc.member) || strings.Count(output, "train-SEED") != 1 {
					t.Errorf("matrix member with idea=%s: want only %s; got:\n%s", tc.tag, tc.member, output)
				}
			}
		})
	}
}
