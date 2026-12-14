package jobscript

import "testing"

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
		if got := CommandScript(test.command); got != test.want {
			t.Errorf("CommandScript(%q) = %q, want %q", test.command, got, test.want)
		}
	}
}
