package hostprobe

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// CUDAInit is whether the driver's CUDA library starts for the process, which
// nvidia-smi does not show: it can list a good GPU while a faulty one of the
// same node keeps CUDA from starting.
type CUDAInit struct {
	// Status is StatusOK when it started with a device, StatusFailed when it
	// did not, StatusTimedOut, or StatusMissing when it could not be tried.
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// cudaInitScript starts CUDA through the driver's library and prints one
// line: "ok COUNT", "load REASON", or "error CALL CODE NAME". It runs in
// Python because rotari is built without cgo, and in a process of its own
// because a faulty driver can hang or crash the caller.
const cudaInitScript = `
import ctypes, sys
try:
    cuda = ctypes.CDLL("libcuda.so.1")
except OSError as error:
    sys.exit(print("load", error))
def call(name, *args):
    code = getattr(cuda, name)(*args)
    if code:
        text = ctypes.c_char_p()
        cuda.cuGetErrorName(code, ctypes.byref(text))
        sys.exit(print("error", name, code, (text.value or b"").decode("ascii", "replace")))
call("cuInit", 0)
count = ctypes.c_int(0)
call("cuDeviceGetCount", ctypes.byref(count))
print("ok", count.value)
`

func probeCUDAInit(ctx context.Context, env Env, timeout time.Duration) *CUDAInit {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// -I and -S keep the job's Python settings and packages out of it.
	stdout, stderr, err := env.RunCommand(runCtx, "python3", "-I", "-S", "-c", cudaInitScript)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return &CUDAInit{Status: StatusMissing, Detail: "python3, which starts CUDA for the check, is not on PATH"}
	case runCtx.Err() != nil:
		return &CUDAInit{Status: StatusTimedOut, Detail: fmt.Sprintf("no answer within %s", timeout)}
	case err != nil:
		return &CUDAInit{Status: StatusFailed, Detail: Sanitize(commandError(err, stderr, stdout))}
	}
	line := firstLine(stdout)
	word, rest, _ := strings.Cut(line, " ")
	switch fields := strings.Fields(rest); {
	case word == "ok" && len(fields) == 1:
		if count, err := strconv.Atoi(fields[0]); err == nil && count > 0 {
			return &CUDAInit{Status: StatusOK, Detail: "started, devices: " + fields[0]}
		} else if err == nil {
			return &CUDAInit{Status: StatusFailed, Detail: "started without a device"}
		}
	case word == "load":
		return &CUDAInit{Status: StatusFailed, Detail: Sanitize("libcuda.so.1 cannot be loaded: " + rest)}
	case word == "error" && len(fields) == 3:
		return &CUDAInit{Status: StatusFailed, Detail: Sanitize(fields[0] + " failed: " + fields[2] + " (" + fields[1] + ")")}
	case word == "error" && len(fields) == 2:
		return &CUDAInit{Status: StatusFailed, Detail: Sanitize(fields[0] + " failed: error " + fields[1])}
	}
	return &CUDAInit{Status: StatusFailed, Detail: Sanitize(fmt.Sprintf("unexpected answer %q", line))}
}

// verdict is the outcome of requiring that CUDA starts.
func (init *CUDAInit) verdict() Verdict {
	verdict := Verdict{Kind: RequireCUDAInit, Have: "unknown: not tried"}
	if init == nil {
		return verdict
	}
	switch init.Status {
	case StatusOK:
		verdict.Have, verdict.Met = init.Detail, true
	case StatusMissing:
		verdict.Have = "unknown: " + init.Detail
	case StatusTimedOut:
		verdict.Have = "timed out: " + init.Detail
	default:
		verdict.Have = init.Detail
	}
	return verdict
}
