package queueops

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestCommandScriptNamesTheScriptAJobRuns(t *testing.T) {
	for _, test := range []struct {
		command []string
		want    string
	}{
		{[]string{"python", "train.py", "--lr", "0.1"}, "train.py"},
		{[]string{"/usr/bin/python3.11", "-u", "./train.py"}, "train.py"},
		{[]string{"python", "-m", "pkg.train"}, "-m pkg.train"},
		{[]string{"python", "-c", "print(1)"}, ""},
		{[]string{"uv", "run", "--frozen", "python", "scripts/train.py"}, "scripts/train.py"},
		{[]string{"env", "-i", "A=1", "bash", "run.sh"}, "run.sh"},
		{[]string{"sh", "-c", "STEPS=1 python train.py --x"}, "train.py"},
		{[]string{"bash", "-c", "cd exp && python train.py"}, ""},
		{[]string{"bash", "-lc"}, ""},
		{[]string{"./run.sh", "a"}, "run.sh"},
		{[]string{"torchrun", "--nproc", "2", "train.py"}, "torchrun"},
		{nil, ""},
	} {
		if got := commandScript(test.command); got != test.want {
			t.Errorf("commandScript(%q) = %q, want %q", test.command, got, test.want)
		}
	}
}

func TestEnvDriftComparesKeysGivenWithEnv(t *testing.T) {
	earlier := model.QueuedCommand{ID: "a", Name: "e174", Command: []string{"python", "train.py"}, Environment: []string{"STEPS=1", "ROTARI_X=1", "SEED=0"},
		Matrix: &model.MatrixSpec{Dimensions: []model.MatrixDimension{{Name: "SEED", Values: []string{"0"}}}}}
	added := []model.QueuedCommand{
		{ID: "b", Name: "e175", Command: []string{"python", "train.py"}, Environment: []string{"EXTRA=1"}},
		{ID: "c", Name: "e176", Command: []string{"python", "train.py"}, Environment: []string{"EXTRA=2"}},
		{ID: "d", Name: "ok", Command: []string{"python", "train.py"}, Environment: []string{"STEPS=2"}},
		{ID: "e", Name: "other", Command: []string{"python", "eval.py"}},
	}
	check := newEnvDriftCheck("p", added)
	check.findIn("p", []model.QueuedCommand{earlier})
	warnings := check.warnings()
	if len(warnings) != 1 {
		t.Fatalf("warnings = %q, want one grouped warning", warnings)
	}
	for _, want := range []string{`2 jobs ("e175", "e176") do not set STEPS,`, `earlier job "e174" of the same script train.py`, "Only the new job sets EXTRA.", "--env STEPS=VALUE"} {
		if !strings.Contains(warnings[0], want) {
			t.Errorf("warning lacks %q: %s", want, warnings[0])
		}
	}
	if strings.Contains(warnings[0], "SEED") || strings.Contains(warnings[0], "ROTARI_X") {
		t.Errorf("warning names a matrix or rotari variable: %s", warnings[0])
	}
}
