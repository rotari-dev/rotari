package executor

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestSchedulerArrayNamesShowTheProjectAndArrayJob(t *testing.T) {
	task := 3
	named := model.JobSpec{ID: "sweep-3", Name: "train[3]", ProjectName: "proj", ArrayGroup: "sweep", ArrayTaskID: &task}
	unnamed := model.JobSpec{ID: "sweep-3", Name: "sweep-3", ProjectName: "proj", ArrayGroup: "sweep", ArrayTaskID: &task}
	bracketed := model.JobSpec{ID: "x-3", Name: "a[b][3]", ProjectName: "p", ArrayGroup: "x", ArrayTaskID: &task}
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"slurm named", schedulerArrayName(named), "rotari:proj/train"},
		{"slurm unnamed", schedulerArrayName(unnamed), "rotari:proj/sweep"},
		{"lsf brackets", lsfArrayName(bracketed), "rotari:p/a(b)"},
		{"pbs named", pbsArrayName(named), "rotari-train"},
		{"pbs replaces and limits", pbsArrayName(model.JobSpec{ID: "j", Name: "my model_run.v2[3]", ArrayTaskID: &task}), "rotari-my-model"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	long := model.JobSpec{ID: "j", Name: strings.Repeat("é", 300), ProjectName: "p"}
	if got := schedulerArrayName(long); len(got) > schedulerMaxJobNameBytes || !strings.HasPrefix(got, "rotari:p/é") {
		t.Errorf("long name = %q (%d bytes)", got, len(got))
	}
}
