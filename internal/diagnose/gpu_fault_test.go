package diagnose

import (
	"strings"
	"testing"
)

func TestGPUFault(t *testing.T) {
	const handle = "Unable to determine the device handle for gpu 0000:0C:00.0: Unknown Error"
	for _, test := range []struct{ name, log, want string }{
		{"hidden behind the last error", handle + "\ncuda False\nrun.sh: line 9: uv: command not found\n", handle},
		{"the most telling line, not the last", "\x1b[31m" + handle + "\x1b[0m\nUserWarning: CUDA initialization: CUDA driver initialization failed, you might not have a CUDA gpu.\n", handle},
		{"driver did not start", "  CUDA initialization:\tCUDA driver initialization failed\n", "CUDA initialization: CUDA driver initialization failed"},
		{"no device", "RuntimeError: No CUDA-capable device is detected", "RuntimeError: No CUDA-capable device is detected"},
		{"ECC", "RuntimeError: CUDA error: uncorrectable ECC error encountered", "RuntimeError: CUDA error: uncorrectable ECC error encountered"},
		{"a script's own line", "cuda False\n", ""},
		{"driver too old for the job", "The NVIDIA driver on your system is too old (found version 10010)", ""},
		{"out of memory", "torch.cuda.OutOfMemoryError: CUDA out of memory.", ""},
		{"empty", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := GPUFault(test.log); got != test.want {
				t.Errorf("GPUFault = %q, want %q", got, test.want)
			}
		})
	}
	if got := []rune(GPUFault("nvrm: xid " + strings.Repeat("あ", 1000))); len(got) != maxGPUFaultLength+1 {
		t.Errorf("a long line is cut to %d characters, want %d", len(got), maxGPUFaultLength+1)
	}
}
