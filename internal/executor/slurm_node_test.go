package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

// The status wrapper records SLURMD_NODENAME, Slurm's name for the node that
// --exclude takes, beside the hostname, escaped as JSON string content, and
// nothing outside Slurm; the job's result carries it.
func TestWrapperRecordsTheSlurmNodeName(t *testing.T) {
	for _, test := range []struct {
		name string
		env  []string
		want string
	}{
		{"under Slurm", []string{"SLURMD_NODENAME=ks000"}, "ks000"},
		{"a name needing escapes", []string{"SLURMD_NODENAME=a\"b\\c\td"}, "a\"b\\cd"},
		{"outside Slurm", nil, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			jobDir := filepath.Join(t.TempDir(), "job")
			if err := os.MkdirAll(jobDir, 0o755); err != nil {
				t.Fatal(err)
			}
			wrapperPath := filepath.Join(jobDir, "wrapper.sh")
			if err := os.WriteFile(wrapperPath, []byte(StatusWrapperScript([]string{"true"}, jobDir, nil, t.TempDir(), Prestart{}, "", "")), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/sh", wrapperPath)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, test.env...)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("wrapper: %v\n%s", err, output)
			}
			status, ok := LoadWrapperStatus(testStore(), filepath.Join(jobDir, "status.json"))
			if !ok {
				data, _ := os.ReadFile(filepath.Join(jobDir, "status.json"))
				t.Fatalf("status.json does not parse: %q", data)
			}
			if status.Phase != "finished" || len(status.Hosts) != 1 || status.SlurmNode != test.want {
				t.Fatalf("status = %+v, want slurm_node %q beside one host", status, test.want)
			}
			if result := jobResultFromStatus("j", []string{"true"}, status); result.SlurmNode != test.want {
				t.Fatalf("result slurm node = %q, want %q", result.SlurmNode, test.want)
			}
		})
	}
}
