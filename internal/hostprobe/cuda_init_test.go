package hostprobe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Requiring that CUDA starts is met only when it started with a device, and
// says apart what failed from what could not be tried.
func TestRequireCUDAInit(t *testing.T) {
	answer := func(stdout string, err error) func(context.Context, string, ...string) ([]byte, []byte, error) {
		return func(_ context.Context, name string, _ ...string) ([]byte, []byte, error) {
			if name != "python3" {
				return []byte("0, GPU-1, Test GPU, 16384, 550.1, 00000000:0C:00.0\n"), nil, nil
			}
			return []byte(stdout), nil, err
		}
	}
	for _, test := range []struct {
		name string
		run  func(context.Context, string, ...string) ([]byte, []byte, error)
		want string
		met  bool
	}{
		{"started", answer("ok 2\n", nil), "started, devices: 2", true},
		{"no device", answer("ok 0\n", nil), "started without a device", false},
		{"cuInit fails", answer("error cuInit 3 CUDA_ERROR_NOT_INITIALIZED\n", nil), "cuInit failed: CUDA_ERROR_NOT_INITIALIZED (3)", false},
		{"unnamed error", answer("error cuInit 999 \n", nil), "cuInit failed: error 999", false},
		{"no library", answer("load libcuda.so.1: cannot open\x1b shared object file\n", nil), "libcuda.so.1 cannot be loaded: libcuda.so.1: cannot open  shared object file", false},
		{"crash", answer("", errors.New("signal: segmentation fault")), "signal: segmentation fault", false},
		{"nothing printed", answer("", nil), `unexpected answer ""`, false},
		{"no python3", answer("", &exec.Error{Name: "python3", Err: exec.ErrNotFound}), "unknown: python3, which starts CUDA for the check, is not on PATH", false},
		{"hangs", func(ctx context.Context, name string, _ ...string) ([]byte, []byte, error) {
			if name != "python3" {
				return nil, nil, exec.ErrNotFound
			}
			<-ctx.Done()
			return nil, nil, ctx.Err()
		}, "timed out: no answer within 20ms", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			f.env.RunCommand = test.run
			report := f.probe(Options{Timeout: 20 * time.Millisecond, Requirements: Requirements{CUDAInit: true}})
			verdict := report.Requirements[0]
			if verdict.Kind != RequireCUDAInit || verdict.Have != test.want || verdict.Met != test.met || report.Met != test.met {
				t.Errorf("verdict = %+v, want have %q met %v", verdict, test.want, test.met)
			}
			if got := verdict.String(); got != "CUDA starts: "+test.want {
				t.Errorf("verdict text = %q", got)
			}
		})
	}
	f := newFixture(t)
	f.env.RunCommand = answer("ok 1\n", nil)
	if report := f.probe(Options{}); report.GPUs.CUDAInit != nil || report.GPUs.Devices[0].PCIBusID != "00000000:0C:00.0" {
		t.Errorf("GPUs without the requirement = %+v, want no CUDA start and the bus ID", report.GPUs)
	}
}

// The script itself, against a libcuda.so.1 built here.
func TestCUDAInitScript(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the library is found through LD_LIBRARY_PATH, which only Linux's loader reads")
	}
	for _, tool := range []string{"python3", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	for _, test := range []struct{ name, source, want string }{
		{"starts", "int cuInit(unsigned f) { return 0; } int cuDeviceGetCount(int *n) { *n = 3; return 0; }", "started, devices: 3"},
		{"cuInit fails", `int cuInit(unsigned f) { return 3; } int cuDeviceGetCount(int *n) { return 0; }
int cuGetErrorName(int code, const char **text) { *text = "CUDA_ERROR_NOT_INITIALIZED"; return 0; }`, "cuInit failed: CUDA_ERROR_NOT_INITIALIZED (3)"},
		{"not a library", "", "libcuda.so.1 cannot be loaded: "},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			library := filepath.Join(dir, "libcuda.so.1")
			if test.source == "" {
				if err := os.WriteFile(library, []byte("text"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				source := filepath.Join(dir, "cuda.c")
				if err := os.WriteFile(source, []byte(test.source), 0o600); err != nil {
					t.Fatal(err)
				}
				if output, err := exec.Command("cc", "-shared", "-fPIC", "-o", library, source).CombinedOutput(); err != nil {
					t.Skipf("cannot build a shared library: %v\n%s", err, output)
				}
			}
			t.Setenv("LD_LIBRARY_PATH", dir)
			got := probeCUDAInit(context.Background(), SystemEnv(), 30*time.Second)
			if !strings.HasPrefix(got.Detail, test.want) || (got.Status == StatusOK) != (test.name == "starts") {
				t.Errorf("CUDA start = %+v, want %q", got, test.want)
			}
		})
	}
}
