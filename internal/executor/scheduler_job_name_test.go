package executor

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestSingleSchedulerJobsAreNamedAfterTheJob(t *testing.T) {
	task := 18
	named := model.JobSpec{ID: "j-1", AttemptID: "att_r-j-1", Name: "cap_c8_k2_s0_e174", Command: []string{"python", "train.py"}}
	unnamed := model.JobSpec{ID: "j-1", AttemptID: "att_r-j-1", Command: []string{"python", "train.py"}}
	idAsName := model.JobSpec{ID: "j-1", AttemptID: "att_r-j-1", Name: "j-1", Command: []string{"true"}}
	arrayTask := model.JobSpec{ID: "asr-18", AttemptID: "att_r-asr-18", Name: "asr[18]", ArrayTaskID: &task, Command: []string{"true"}}
	digit := model.JobSpec{ID: "j-2", AttemptID: "att_r-j-2", Name: "1st run", Command: []string{"true"}}
	control := model.JobSpec{ID: "j-3", AttemptID: "att_r-j-3", Name: "a\nb\tc", Command: []string{"true"}}
	format := model.JobSpec{ID: "j-4", AttemptID: "att_r-j-4", Name: "evil\u202ecod.exe", Command: []string{"true"}}
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"named", schedulerJobName(named), "cap_c8_k2_s0_e174 (rotari show att_r-j-1)"},
		{"unnamed keeps the command", schedulerJobName(unnamed), "rotari show att_r-j-1 (python train.py)"},
		{"job ID as name is no name", schedulerJobName(idAsName), "rotari show att_r-j-1 (true)"},
		{"array task submitted alone", schedulerJobName(arrayTask), "asr[18] (rotari show att_r-asr-18)"},
		{"control characters", schedulerJobName(control), "a_b_c (rotari show att_r-j-3)"},
		{"format characters", schedulerJobName(format), "evil_cod.exe (rotari show att_r-j-4)"},
		{"lsf brackets", lsfJobName(arrayTask), "asr(18) (rotari show att_r-asr-18)"},
		{"sge", sgeJobName(named), "cap_c8_k2_s0_e174__rotari_show_att_r-j-1_"},
		{"sge digit start", sgeJobName(digit), "r_1st_run__rotari_show_att_r-j-2_"},
		{"pbs named", pbsJobName(named), "rotari-cap-c8-k"},
		{"pbs unnamed", pbsJobName(unnamed), "rotari-j-1"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestLongJobNameKeepsTheAttemptID(t *testing.T) {
	job := model.JobSpec{ID: "j", AttemptID: "att_run-1-job-0", Name: strings.Repeat("あ", 80)}
	got := schedulerJobName(job)
	if len(got) > schedulerMaxJobNameBytes || !utf8.ValidString(got) {
		t.Fatalf("job name = %q (%d bytes), want valid UTF-8 within %d bytes", got, len(got), schedulerMaxJobNameBytes)
	}
	if !strings.HasPrefix(got, "あ") || !strings.HasSuffix(got, "... (rotari show att_run-1-job-0)") {
		t.Fatalf("job name = %q, want the shortened name, then the attempt", got)
	}
	digits := model.JobSpec{ID: "j", AttemptID: "att_run-1-job-0", Name: strings.Repeat("9", 200)}
	if got := sgeJobName(digits); len(got) > schedulerMaxJobNameBytes || !strings.HasPrefix(got, "r_9") || !strings.HasSuffix(got, "...__rotari_show_att_run-1-job-0_") {
		t.Fatalf("sge job name = %q (%d bytes), want r_, the shortened name, then the whole attempt", got, len(got))
	}
}
