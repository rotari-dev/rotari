package hostprobe

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// fixture is an Env over a fake root, with no GPUs and every directory
// answering statfs with plenty of room.
type fixture struct {
	t      *testing.T
	root   string
	env    Env
	vars   map[string]string
	writes []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, root: t.TempDir(), vars: map[string]string{"TMPDIR": "/tmp"}}
	f.env = Env{
		GOOS: "linux",
		LookupEnv: func(name string) (string, bool) {
			value, ok := f.vars[name]
			return value, ok
		},
		Hostname: func() (string, error) { return "node07", nil },
		NumCPU:   func() int { return 8 },
		RunCommand: func(context.Context, string, ...string) ([]byte, []byte, error) {
			return nil, nil, &exec.Error{Name: "nvidia-smi", Err: exec.ErrNotFound}
		},
		Statfs: func(string) (FSStat, error) {
			return FSStat{Type: "ext4", FreeBytes: 100 << 30, TotalBytes: 200 << 30, FreeInodes: 1000}, nil
		},
		WriteCheck: func(dir string) error {
			f.writes = append(f.writes, dir)
			return nil
		},
		ReadCheck: func(string) error { return nil },
		Now:       func() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC) },
	}
	f.env.Root = f.root
	f.write("/proc/meminfo", "MemTotal:       16384000 kB\nMemFree: 1 kB\n")
	return f
}

func (f *fixture) write(path, content string) {
	f.t.Helper()
	full := filepath.Join(f.root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) mkdir(path string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Join(f.root, path), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) probe(options Options) Report {
	f.t.Helper()
	if options.WorkingDirectory == "" {
		options.WorkingDirectory = "/work"
	}
	if options.Timeout == 0 {
		options.Timeout = time.Second
	}
	return Probe(context.Background(), f.env, options)
}

func intPointer(value int) *int { return &value }

func TestCgroupV2TakesTheSmallestLimitUpTheTree(t *testing.T) {
	f := newFixture(t)
	f.write("/proc/self/cgroup", "0::/slurm/job1/step0\n")
	f.write("/sys/fs/cgroup/cgroup.controllers", "cpu memory\n")
	f.write("/sys/fs/cgroup/slurm/memory.max", "max\n")
	f.write("/sys/fs/cgroup/slurm/job1/memory.max", "8589934592\n")
	f.write("/sys/fs/cgroup/slurm/job1/cpu.max", "200000 100000\n")
	f.write("/sys/fs/cgroup/slurm/job1/step0/memory.max", "max\n")
	f.write("/sys/fs/cgroup/slurm/job1/step0/cpu.max", "max 100000\n")
	report := f.probe(Options{})
	if report.Memory.CgroupLimitStatus != LimitSet || *report.Memory.CgroupLimitBytes != 8<<30 {
		t.Errorf("memory limit = %s %v, want set 8 GiB", report.Memory.CgroupLimitStatus, report.Memory.CgroupLimitBytes)
	}
	if *report.Memory.EffectiveBytes != 8<<30 {
		t.Errorf("effective memory = %d, want 8 GiB", *report.Memory.EffectiveBytes)
	}
	if report.CPUs.QuotaStatus != LimitSet || *report.CPUs.Quota != 2 {
		t.Errorf("cpu quota = %s %v, want set 2", report.CPUs.QuotaStatus, report.CPUs.Quota)
	}
	if effective, ok := report.CPUs.EffectiveCPUs(); !ok || effective != 2 {
		t.Errorf("effective CPUs = %v %v, want 2", effective, ok)
	}
}

func TestCgroupV2WithoutLimitsAndInItsOwnNamespace(t *testing.T) {
	f := newFixture(t)
	// The process's path is not visible under the mount, as in a container
	// with its own cgroup namespace: the mount's own files apply.
	f.write("/proc/self/cgroup", "0::/elsewhere/job\n")
	f.write("/sys/fs/cgroup/cgroup.controllers", "cpu memory\n")
	report := f.probe(Options{})
	if report.Memory.CgroupLimitStatus != LimitNone || report.CPUs.QuotaStatus != LimitNone {
		t.Errorf("limits = %s %s, want none none", report.Memory.CgroupLimitStatus, report.CPUs.QuotaStatus)
	}
	if *report.Memory.EffectiveBytes != 16384000*1024 {
		t.Errorf("effective memory = %d, want the host total", *report.Memory.EffectiveBytes)
	}
	f.write("/sys/fs/cgroup/memory.max", "1073741824\n")
	report = f.probe(Options{})
	if report.Memory.CgroupLimitStatus != LimitSet || *report.Memory.CgroupLimitBytes != 1<<30 {
		t.Errorf("namespace root limit = %s %v, want set 1 GiB", report.Memory.CgroupLimitStatus, report.Memory.CgroupLimitBytes)
	}
}

func TestCgroupV1ReadsEachControllerMount(t *testing.T) {
	f := newFixture(t)
	f.write("/proc/self/cgroup", "4:memory:/slurm/uid_1/job_2\n3:cpu,cpuacct:/slurm/uid_1/job_2\n1:name=systemd:/x\n")
	f.write("/sys/fs/cgroup/memory/memory.limit_in_bytes", "9223372036854771712\n")
	f.write("/sys/fs/cgroup/memory/slurm/uid_1/job_2/memory.limit_in_bytes", "4294967296\n")
	f.write("/sys/fs/cgroup/cpu,cpuacct/cpu.cfs_quota_us", "-1\n")
	f.write("/sys/fs/cgroup/cpu,cpuacct/cpu.cfs_period_us", "100000\n")
	f.write("/sys/fs/cgroup/cpu,cpuacct/slurm/uid_1/job_2/cpu.cfs_quota_us", "150000\n")
	f.write("/sys/fs/cgroup/cpu,cpuacct/slurm/uid_1/job_2/cpu.cfs_period_us", "100000\n")
	report := f.probe(Options{Requirements: Requirements{CPUs: intPointer(2)}})
	if report.Memory.CgroupLimitStatus != LimitSet || *report.Memory.CgroupLimitBytes != 4<<30 {
		t.Errorf("memory limit = %s %v, want set 4 GiB", report.Memory.CgroupLimitStatus, report.Memory.CgroupLimitBytes)
	}
	if report.CPUs.QuotaStatus != LimitSet || *report.CPUs.Quota != 1.5 {
		t.Errorf("cpu quota = %s %v, want set 1.5", report.CPUs.QuotaStatus, report.CPUs.Quota)
	}
	if report.Met || report.Requirements[0].Have != "8 usable, quota 1.5" {
		t.Errorf("cpus >= 2 = %+v, want unmet by the quota", report.Requirements)
	}
}

func TestUnreadableLimitIsUnknownAndFailsItsRequirement(t *testing.T) {
	f := newFixture(t)
	f.write("/proc/self/cgroup", "0::/job\n")
	f.write("/sys/fs/cgroup/cgroup.controllers", "memory\n")
	f.write("/sys/fs/cgroup/job/memory.max", "lots\n")
	memory := uint64(1 << 30)
	report := f.probe(Options{Requirements: Requirements{Memory: &memory}})
	if report.Memory.CgroupLimitStatus != LimitUnknown || report.Memory.EffectiveBytes != nil {
		t.Fatalf("memory = %+v, want an unknown limit and no effective value", report.Memory)
	}
	verdict := report.Requirements[0]
	if verdict.Met || report.Met || !strings.HasPrefix(verdict.Have, "unknown: cgroup v2 memory.max failed") {
		t.Errorf("verdict = %+v, want unmet naming the failed source", verdict)
	}
}

func TestNoCgroupsOffLinux(t *testing.T) {
	f := newFixture(t)
	f.env.GOOS = "darwin"
	f.env.HostMemory = func() (uint64, error) { return 32 << 30, nil }
	memory, cpus := uint64(16<<30), 8
	report := f.probe(Options{Requirements: Requirements{Memory: &memory, CPUs: &cpus}})
	if report.Memory.CgroupLimitStatus != LimitNone || report.CPUs.QuotaStatus != LimitNone {
		t.Errorf("limits = %s %s, want none none", report.Memory.CgroupLimitStatus, report.CPUs.QuotaStatus)
	}
	if !report.Met {
		t.Errorf("requirements = %+v, want met", report.Requirements)
	}
}

func smiOutput(lines ...string) func(context.Context, string, ...string) ([]byte, []byte, error) {
	return func(context.Context, string, ...string) ([]byte, []byte, error) {
		return []byte(strings.Join(lines, "\n") + "\n"), nil, nil
	}
}

func TestUsableGPUsFollowCUDAVisibleDevices(t *testing.T) {
	devices := []string{
		"0, GPU-aaaa1111-0000, NVIDIA A100-SXM4-40GB, 40960, 535.104.05, 00000000:0C:00.0",
		"1, GPU-bbbb2222-0000, NVIDIA A100-SXM4-40GB, 40960, 535.104.05, 00000000:0C:00.0",
	}
	for _, test := range []struct {
		name    string
		visible *string
		want    *int
	}{
		{"unset", nil, intPointer(2)},
		{"one index", strPointer("0"), intPointer(1)},
		{"both in another order", strPointer("1,0"), intPointer(2)},
		{"empty hides all", strPointer(""), intPointer(0)},
		{"NoDevFiles", strPointer("NoDevFiles"), intPointer(0)},
		{"-1 ends the list", strPointer("-1,0"), intPointer(0)},
		{"an index past the last ends the list", strPointer("0,5,1"), intPointer(1)},
		{"UUID prefix", strPointer("GPU-bbbb"), intPointer(1)},
		{"unknown UUID", strPointer("GPU-cccc"), intPointer(0)},
		{"duplicate counts once", strPointer("0,0"), intPointer(1)},
		{"MIG is not checked", strPointer("MIG-1234"), nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			f.env.RunCommand = smiOutput(devices...)
			if test.visible != nil {
				f.vars["CUDA_VISIBLE_DEVICES"] = *test.visible
			}
			report := f.probe(Options{Requirements: Requirements{GPUs: intPointer(1)}})
			got := report.GPUs.Usable
			if (got == nil) != (test.want == nil) || (got != nil && *got != *test.want) {
				t.Fatalf("usable = %v, want %v", deref(got), deref(test.want))
			}
			if len(report.GPUs.Devices) != 2 || report.GPUs.Devices[1].UUID != "GPU-bbbb2222-0000" || report.GPUs.Devices[0].MemoryTotalMiB != "40960" {
				t.Errorf("devices = %+v", report.GPUs.Devices)
			}
			wantMet := test.want != nil && *test.want >= 1
			if report.Met != wantMet {
				t.Errorf("gpus >= 1 met = %v (%v), want %v", report.Met, report.Requirements, wantMet)
			}
		})
	}
}

func strPointer(value string) *string { return &value }

func deref(value *int) string {
	if value == nil {
		return "unknown"
	}
	return fmt.Sprint(*value)
}

func TestNVIDIASMIOutcomes(t *testing.T) {
	for _, test := range []struct {
		name       string
		run        func(context.Context, string, ...string) ([]byte, []byte, error)
		wantStatus string
		wantUsable *int
		wantHave   string
	}{
		{
			name:       "missing",
			run:        nil,
			wantStatus: StatusMissing,
			wantHave:   "unknown: nvidia-smi missing (nvidia-smi is not on PATH)",
		},
		{
			name: "no devices",
			run: func(context.Context, string, ...string) ([]byte, []byte, error) {
				return []byte("No devices were found\n"), nil, errors.New("exit status 6")
			},
			wantStatus: StatusOK,
			wantUsable: intPointer(0),
			wantHave:   "0 usable",
		},
		{
			name: "driver failure",
			run: func(context.Context, string, ...string) ([]byte, []byte, error) {
				return []byte("NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.\n"), nil, errors.New("exit status 9")
			},
			wantStatus: StatusFailed,
			wantHave:   "unknown: nvidia-smi failed (exit status 9: NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.)",
		},
		{
			name: "hangs",
			run: func(ctx context.Context, _ string, _ ...string) ([]byte, []byte, error) {
				<-ctx.Done()
				return nil, nil, ctx.Err()
			},
			wantStatus: StatusTimedOut,
			wantHave:   "unknown: nvidia-smi timed out (no answer within 50ms)",
		},
		{
			name:       "unexpected output",
			run:        smiOutput("garbage"),
			wantStatus: StatusFailed,
			wantHave:   `unknown: nvidia-smi failed (unexpected nvidia-smi line "garbage")`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			if test.run != nil {
				f.env.RunCommand = test.run
			}
			report := f.probe(Options{Timeout: 50 * time.Millisecond, Requirements: Requirements{GPUs: intPointer(0)}})
			smi := report.GPUs.Sources[1]
			if smi.Name != "nvidia-smi" || smi.Status != test.wantStatus {
				t.Errorf("nvidia-smi source = %+v, want status %s", smi, test.wantStatus)
			}
			if deref(report.GPUs.Usable) != deref(test.wantUsable) {
				t.Errorf("usable = %s, want %s", deref(report.GPUs.Usable), deref(test.wantUsable))
			}
			if have := report.Requirements[0].Have; have != test.wantHave {
				t.Errorf("have = %q, want %q", have, test.wantHave)
			}
		})
	}
}

func TestGPUTextFromTheHostIsSanitized(t *testing.T) {
	f := newFixture(t)
	f.env.RunCommand = smiOutput("0, GPU-1, Evil\x1b[31mName, 1, 2, 3")
	report := f.probe(Options{})
	if name := report.GPUs.Devices[0].Name; name != "Evil [31mName" {
		t.Errorf("name = %q, want control characters replaced", name)
	}
}

func TestDeviceFilesAreListed(t *testing.T) {
	f := newFixture(t)
	f.write("/dev/nvidia0", "")
	f.write("/dev/nvidia1", "")
	f.write("/dev/nvidiactl", "")
	f.write("/dev/nvidia-uvm", "")
	report := f.probe(Options{})
	if got := strings.Join(report.GPUs.DeviceFiles, " "); got != "/dev/nvidia0 /dev/nvidia1" {
		t.Errorf("device files = %q", got)
	}
}

func TestDisksWriteOnlyWhereNamed(t *testing.T) {
	f := newFixture(t)
	f.vars["TMPDIR"] = "/work"
	report := f.probe(Options{
		Paths:        []string{"out"},
		Requirements: Requirements{Free: []model.FreeRequirement{{Dir: "/scratch", Bytes: 50 << 30}}, Writable: []string{"/work/out"}},
	})
	var summary []string
	for _, disk := range report.Disks {
		summary = append(summary, fmt.Sprintf("%s %v write=%v", disk.Path, disk.Roles, disk.Write != nil))
	}
	want := []string{
		"/work [working_directory tmpdir] write=false",
		"/work/out [path require_writable] write=true",
		"/scratch [require_free] write=true",
	}
	if strings.Join(summary, "; ") != strings.Join(want, "; ") {
		t.Errorf("disks = %q, want %q", summary, want)
	}
	if strings.Join(f.writes, " ") != "/work/out /scratch" {
		t.Errorf("wrote in %q, want only the named directories", f.writes)
	}
	if !report.Met {
		t.Errorf("requirements = %+v, want met", report.Requirements)
	}
}

func TestDiskRequirementOutcomes(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	readOnly := errors.New("open: read-only file system")
	for _, test := range []struct {
		name     string
		statfs   func(string) (FSStat, error)
		write    func(string) error
		want     uint64
		wantHave string
		wantMet  bool
	}{
		{"enough", nil, nil, 50 << 30, "100 GiB free", true},
		{"full", nil, nil, 200 << 30, "100 GiB free", false},
		{
			"missing",
			func(path string) (FSStat, error) {
				return FSStat{}, &fs.PathError{Op: "statfs", Path: path, Err: syscall.ENOENT}
			},
			nil, 1, "missing: statfs /scratch: no such file or directory", false,
		},
		{
			"hung",
			func(string) (FSStat, error) { <-block; return FSStat{}, nil },
			nil, 1, "timed out: no answer within 50ms", false,
		},
		{
			"read-only",
			func(string) (FSStat, error) { return FSStat{Type: "nfs", FreeBytes: 1 << 40, ReadOnly: true}, nil },
			func(string) error { return readOnly },
			1, "read-only file system: open: read-only file system", false,
		},
		{
			"write hangs",
			nil,
			func(string) error { <-block; return nil },
			1, "write timed out: no answer within 50ms", false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			if test.statfs != nil {
				f.env.Statfs = test.statfs
			}
			if test.write != nil {
				f.env.WriteCheck = test.write
			}
			report := f.probe(Options{Timeout: 50 * time.Millisecond, Requirements: Requirements{Free: []model.FreeRequirement{{Dir: "/scratch", Bytes: test.want}}}})
			verdict := report.Requirements[0]
			if verdict.Have != test.wantHave || verdict.Met != test.wantMet {
				t.Errorf("verdict = %+v, want have %q met %v", verdict, test.wantHave, test.wantMet)
			}
		})
	}
}

func TestWriteCheckLeavesNothingBehind(t *testing.T) {
	dir := t.TempDir()
	if err := writeCheck(dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("entries = %v %v, want none", entries, err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only directory")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if err := writeCheck(dir); err == nil || !strings.HasPrefix(err.Error(), "create: ") {
		t.Errorf("write check of a read-only directory = %v, want a create error", err)
	}
}

func TestSystemStatfsReadsATemporaryDirectory(t *testing.T) {
	stat, err := statfs(t.TempDir())
	if errors.Is(err, errUnsupported) {
		t.Skip(err)
	}
	if err != nil || stat.TotalBytes == 0 || stat.Type == "" {
		t.Errorf("statfs = %+v, %v", stat, err)
	}
}

func TestFormatBytes(t *testing.T) {
	for bytes, want := range map[uint64]string{
		0: "0 B", 1023: "1023 B", 1024: "1 KiB", 50 << 30: "50 GiB", 3 << 39: "1.5 TiB",
	} {
		if got := FormatBytes(bytes); got != want {
			t.Errorf("FormatBytes(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func TestReportWithoutRequirementsIsMet(t *testing.T) {
	f := newFixture(t)
	report := f.probe(Options{})
	if !report.Met || len(report.Requirements) != 0 || report.Host != "node07" || report.SchemaVersion != SchemaVersion {
		t.Errorf("report = %+v", report)
	}
	if report.GPUs.Usable != nil {
		t.Errorf("usable GPUs without nvidia-smi = %d, want unknown", *report.GPUs.Usable)
	}
}

// smiWithCUDA answers the device query with devices and nvidia-smi -q with
// compute, the report whose header names the driver's CUDA version.
func smiWithCUDA(compute string, devices ...string) func(context.Context, string, ...string) ([]byte, []byte, error) {
	return func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
		if len(args) > 0 && args[0] == "-q" {
			return []byte(compute), nil, nil
		}
		return []byte(strings.Join(devices, "\n") + "\n"), nil, nil
	}
}

const computeReport = `
==============NVSMI LOG==============

Timestamp                                 : Tue Dec 22 14:07:53 2026
Driver Version                            : 555.42.02
CUDA Version                              : 12.5

Attached GPUs                             : 1
`

func TestDriverCUDAVersionAndItsRequirement(t *testing.T) {
	device := "0, GPU-aaaa, Test GPU, 16384, 555.42.02, 00000000:0C:00.0"
	for _, test := range []struct {
		name     string
		run      func(context.Context, string, ...string) ([]byte, []byte, error)
		want     string
		wantHave string
		wantMet  bool
	}{
		{"newer than required", smiWithCUDA(computeReport, device), "12.1", "driver supports 12.5", true},
		{"equal", smiWithCUDA(computeReport, device), "12.5", "driver supports 12.5", true},
		{"major only", smiWithCUDA(computeReport, device), "12", "driver supports 12.5", true},
		{"older than required", smiWithCUDA(computeReport, device), "12.6", "driver supports 12.5", false},
		{"no CUDA line", smiWithCUDA("Driver Version : 555.42.02\n", device), "11", "unknown: nvidia-smi -q failed (no CUDA Version line)", false},
		{"odd CUDA line", smiWithCUDA("CUDA Version : N/A\n", device), "11", `unknown: nvidia-smi -q failed (unexpected CUDA Version "N/A")`, false},
		{"no devices", smiWithCUDA(computeReport), "11", "unknown: no GPU listed", false},
		{"no nvidia-smi", nil, "11", "unknown: nvidia-smi missing (nvidia-smi is not on PATH)", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			if test.run != nil {
				f.env.RunCommand = test.run
			}
			want, err := ParseCUDAVersion(test.want)
			if err != nil {
				t.Fatal(err)
			}
			report := f.probe(Options{Requirements: Requirements{CUDA: &want}})
			verdict := report.Requirements[0]
			if verdict.Have != test.wantHave || verdict.Met != test.wantMet || verdict.Kind != RequireCUDA {
				t.Errorf("verdict = %+v, want have %q met %v", verdict, test.wantHave, test.wantMet)
			}
			if test.wantMet && (report.GPUs.DriverCUDAVersion == nil || *report.GPUs.DriverCUDAVersion != "12.5") {
				t.Errorf("driver CUDA version = %v, want 12.5", report.GPUs.DriverCUDAVersion)
			}
		})
	}
}

func TestParseCUDAVersion(t *testing.T) {
	for text, want := range map[string]CUDAVersion{"12.1": {12, 1}, "12": {12, 0}, " 11.8 ": {11, 8}, "12.10": {12, 10}} {
		if got, err := ParseCUDAVersion(text); err != nil || got != want {
			t.Errorf("ParseCUDAVersion(%q) = %v, %v, want %v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "12.", ".1", "12.1.1", "v12", "-1", "+12", "12.+1", "N/A"} {
		if _, err := ParseCUDAVersion(text); err == nil {
			t.Errorf("ParseCUDAVersion(%q) succeeded, want an error", text)
		}
	}
	if !(CUDAVersion{12, 1}).Less(CUDAVersion{12, 10}) || (CUDAVersion{12, 1}).Less(CUDAVersion{11, 9}) {
		t.Error("Less does not compare minor versions numerically")
	}
}

// A GPU requirement beyond the job's allocation, and a free-space one on a
// network file system, are noted as the same on every node with a scope; a
// shortfall within the allocation, or on a local or FUSE file system, is
// not.
func TestUnmetRequirementsSharedByEveryNodeHaveAScope(t *testing.T) {
	devices := []string{"0, GPU-aaaa, Test GPU, 16384, 550.1, 00000000:0C:00.0", "1, GPU-bbbb, Test GPU, 16384, 550.1, 00000000:0C:00.0"}
	for _, test := range []struct {
		name               string
		required, allocate *int
		wantHave, wantKind string
	}{
		{"beyond the allocation", intPointer(3), intPointer(2), "2 usable (the job's allocation has 2 GPUs, the same on every node)", model.UnmetScopeAllocation},
		{"no GPU allocated", intPointer(1), intPointer(0), "0 usable (the job's allocation has 0 GPUs, the same on every node)", model.UnmetScopeAllocation},
		{"within the allocation", intPointer(3), intPointer(3), "2 usable", ""},
		{"no allocation given", intPointer(3), nil, "2 usable", ""},
		{"met", intPointer(2), intPointer(1), "2 usable", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			f.env.RunCommand = smiOutput(devices...)
			if test.wantKind == model.UnmetScopeAllocation && *test.allocate == 0 {
				f.vars["CUDA_VISIBLE_DEVICES"] = ""
			}
			report := f.probe(Options{Requirements: Requirements{GPUs: test.required, AllocatedGPUs: test.allocate}})
			verdict := report.Requirements[0]
			if verdict.Have != test.wantHave || verdict.Scope != test.wantKind {
				t.Errorf("verdict = %+v, want have %q scope %q", verdict, test.wantHave, test.wantKind)
			}
			if got := model.UnmetRequirementScope(verdict.String()); !verdict.Met && got != test.wantKind {
				t.Errorf("scope read back from %q = %q, want %q", verdict.String(), got, test.wantKind)
			}
		})
	}
	for _, test := range []struct {
		fsType, wantHave, wantKind string
	}{
		{"nfs", "100 GiB free (a shared nfs file system, the same on every node)", model.UnmetScopeShared},
		{"lustre", "100 GiB free (a shared lustre file system, the same on every node)", model.UnmetScopeShared},
		{"ext4", "100 GiB free", ""},
		{"fuse", "100 GiB free", ""},
	} {
		t.Run("free on "+test.fsType, func(t *testing.T) {
			f := newFixture(t)
			f.env.Statfs = func(string) (FSStat, error) {
				return FSStat{Type: test.fsType, FreeBytes: 100 << 30, TotalBytes: 1 << 40}, nil
			}
			report := f.probe(Options{Requirements: Requirements{Free: []model.FreeRequirement{{Dir: "/scratch", Bytes: 200 << 30}}}})
			if verdict := report.Requirements[0]; verdict.Met || verdict.Have != test.wantHave || verdict.Scope != test.wantKind {
				t.Errorf("verdict = %+v, want unmet with have %q scope %q", verdict, test.wantHave, test.wantKind)
			}
		})
	}
}
