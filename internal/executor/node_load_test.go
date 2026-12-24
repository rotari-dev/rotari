package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

// The status wrapper records its node's load, online CPUs, and memory at the
// attempt's start and end, however it ends, leaving out what is missing or
// malformed, and the job's exit code stays its own.
func TestWrapperRecordsItsNodesLoad(t *testing.T) {
	bytes := func(kib uint64) *uint64 { value := kib * 1024; return &value }
	full := map[string]string{
		"loadavg": "182.40 90.05 10.00 3/900 1234\n",
		"stat":    "cpu  1 2 3\ncpu0 1 2 3\ncpu1 1 2 3\nintr 5\n",
		"meminfo": "MemTotal:       2000 kB\nMemFree:  1 kB\nMemAvailable:    500 kB\n",
	}
	load := &model.LoadAverage{One: 182.4, Five: 90.05, Fifteen: 10}
	want := &model.NodeLoad{Load: load, CPUs: 2, MemoryAvailableBytes: bytes(500), MemoryTotalBytes: bytes(2000)}
	for _, test := range []struct {
		name    string
		files   map[string]string
		command []string
		checks  Prestart
		timeout string
		cancel  bool
		code    int
		want    *model.NodeLoad
	}{
		{name: "success", files: full, command: []string{"true"}, want: want},
		{name: "failure", files: full, command: []string{"sh", "-c", "exit 7"}, code: 7, want: want},
		{name: "timeout", files: full, command: []string{"sleep", "30"}, timeout: "1s", code: TimeoutExitCode, want: want},
		{name: "cancel", files: full, command: []string{"sleep", "30"}, cancel: true, code: 143, want: want},
		{name: "failed check", files: full, command: []string{"true"}, checks: Prestart{RequireReadable: []string{"/no/such/path"}}, code: 1, want: want},
		{name: "no files", command: []string{"sh", "-c", "exit 7"}, code: 7},
		{name: "only memory", files: map[string]string{"meminfo": full["meminfo"]}, command: []string{"true"}, want: &model.NodeLoad{MemoryAvailableBytes: bytes(500), MemoryTotalBytes: bytes(2000)}},
		{name: "malformed", files: map[string]string{"loadavg": "nan \"x\" 1.0\n", "stat": "cpu0\n", "meminfo": "MemTotal: lots kB\nMemAvailable: 5 kB\n"}, command: []string{"sh", "-c", "exit 7"}, code: 7, want: &model.NodeLoad{CPUs: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			jobDir, proc := filepath.Join(root, "job"), filepath.Join(root, "proc")
			for _, dir := range []string{jobDir, proc} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for name, content := range test.files {
				if err := os.WriteFile(filepath.Join(proc, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			script := StatusWrapperScript(test.command, jobDir, nil, root, test.checks, test.timeout, "")
			if strings.Count(script, nodeLoadShell("/proc")) != 1 {
				t.Fatal("the wrapper does not define node_load once")
			}
			wrapper := filepath.Join(jobDir, "wrapper.sh")
			if err := os.WriteFile(wrapper, []byte(strings.Replace(script, nodeLoadShell("/proc"), nodeLoadShell(proc), 1)), 0o755); err != nil {
				t.Fatal(err)
			}
			if test.cancel {
				if err := os.WriteFile(filepath.Join(jobDir, "cancelled"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("/bin/sh", wrapper)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			output, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != test.code {
				t.Errorf("exit code = %d, want %d\n%s", code, test.code, output)
			}
			status, ok := LoadWrapperStatus(testStore(), filepath.Join(jobDir, "status.json"))
			if !ok {
				data, _ := os.ReadFile(filepath.Join(jobDir, "status.json"))
				t.Fatalf("status.json does not parse: %q", data)
			}
			if !reflect.DeepEqual(status.NodeAtStart, test.want) || !reflect.DeepEqual(status.NodeAtFinish, test.want) {
				t.Errorf("node at start = %+v, at finish = %+v, want %+v", status.NodeAtStart, status.NodeAtFinish, test.want)
			}
		})
	}
}
