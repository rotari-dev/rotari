// Package hostprobe reports what the calling process can use on its host
// (CPUs, memory, NVIDIA GPUs, and disks) and checks requirements stated
// against those facts. It backs rotari probe, which a job runs in front of
// its own command to stop at once on a node that cannot run it.
//
// A fact that cannot be determined is reported as unknown, never as zero,
// and a requirement on an unknown fact is not met.
package hostprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// SchemaVersion is the version of the Report document, as rotari probe
// --json prints it.
const SchemaVersion = 1

// DefaultTimeout bounds each check that may block: running nvidia-smi, starting
// CUDA, and reading or writing each directory.
const DefaultTimeout = 10 * time.Second

// MaxTimeout is the longest timeout Options accepts.
const MaxTimeout = 10 * time.Minute

// Source statuses: how one source of a fact answered.
const (
	StatusOK          = "ok"
	StatusMissing     = "missing"
	StatusFailed      = "failed"
	StatusTimedOut    = "timed_out"
	StatusUnsupported = "unsupported"
	StatusSkipped     = "skipped"
)

// Limit states of a cgroup limit.
const (
	LimitNone    = "none"
	LimitSet     = "set"
	LimitUnknown = "unknown"
)

// Disk roles: why a directory was probed.
const (
	RoleWorkingDirectory = "working_directory"
	RoleTMPDIR           = "tmpdir"
	RolePath             = "path"
	RoleRequireFree      = "require_free"
	RoleRequireWritable  = "require_writable"
)

// Source is how one source of a fact answered.
type Source struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// CPUs are the CPUs the process may run on.
type CPUs struct {
	// Usable is the number of CPUs the process may be scheduled on (its
	// affinity on Linux).
	Usable int `json:"usable"`
	// Quota is the cgroup CPU quota in CPUs, when QuotaStatus is set.
	Quota       *float64 `json:"quota"`
	QuotaStatus string   `json:"quota_status"`
	Sources     []Source `json:"sources"`
}

// Memory is the memory the process may use.
type Memory struct {
	HostTotalBytes    *uint64  `json:"host_total_bytes"`
	CgroupLimitBytes  *uint64  `json:"cgroup_limit_bytes"`
	CgroupLimitStatus string   `json:"cgroup_limit_status"`
	EffectiveBytes    *uint64  `json:"effective_bytes"`
	Sources           []Source `json:"sources"`
}

// GPU is one device nvidia-smi listed.
type GPU struct {
	Index          string `json:"index"`
	UUID           string `json:"uuid"`
	Name           string `json:"name"`
	MemoryTotalMiB string `json:"memory_total_mib"`
	DriverVersion  string `json:"driver_version"`
	// PCIBusID names the device as the driver's errors do, whatever index the
	// job sees it under; empty in reports saved before it was read.
	PCIBusID string `json:"pci_bus_id,omitempty"`
}

// GPUs are the NVIDIA GPUs the process can see.
type GPUs struct {
	// Usable is the number of devices nvidia-smi lists, narrowed by
	// CUDA_VISIBLE_DEVICES when set; null when unknown.
	Usable *int `json:"usable"`
	// CUDAVisibleDevices is the variable's value, null when unset.
	CUDAVisibleDevices *string `json:"cuda_visible_devices"`
	// DriverCUDAVersion is the newest CUDA version the driver supports, as
	// nvidia-smi reports it, such as "12.5"; null when unknown or when no
	// device is listed.
	DriverCUDAVersion *string `json:"driver_cuda_version"`
	// CUDAInit is nil unless Requirements.CUDAInit asked for it.
	CUDAInit    *CUDAInit `json:"cuda_init,omitempty"`
	DeviceFiles []string  `json:"device_files"`
	Devices     []GPU     `json:"devices"`
	Sources     []Source  `json:"sources"`
}

// WriteCheck is the outcome of creating, writing, syncing, and removing a
// small file in a directory.
type WriteCheck struct {
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Disk is one probed directory.
type Disk struct {
	Path       string      `json:"path"`
	Roles      []string    `json:"roles"`
	Status     string      `json:"status"`
	Detail     string      `json:"detail,omitempty"`
	FSType     string      `json:"fs_type,omitempty"`
	FreeBytes  *uint64     `json:"free_bytes"`
	TotalBytes *uint64     `json:"total_bytes"`
	FreeInodes *uint64     `json:"free_inodes"`
	ReadOnly   *bool       `json:"read_only"`
	Write      *WriteCheck `json:"write"`
}

// Report is everything one probe found.
type Report struct {
	SchemaVersion int       `json:"schema_version"`
	ProbedAt      time.Time `json:"probed_at"`
	Host          string    `json:"host"`
	CPUs          CPUs      `json:"cpus"`
	Memory        Memory    `json:"memory"`
	// Node is how busy the node was, whoever's work that is; nil where it is
	// not read.
	Node  *model.NodeLoad `json:"node,omitempty"`
	GPUs  GPUs            `json:"gpus"`
	Disks []Disk          `json:"disks"`
	// Readable are the paths of Requirements.Readable, in their order.
	Readable     []ReadCheck `json:"readable,omitempty"`
	Requirements []Verdict   `json:"requirements"`
	// Met is whether every requirement was met; true without requirements.
	Met bool `json:"met"`
}

// Options say what to probe and require.
type Options struct {
	// WorkingDirectory is the absolute directory relative paths are read
	// against; it is probed as a disk.
	WorkingDirectory string
	// Paths are further directories to probe, write check included.
	Paths        []string
	Requirements Requirements
	// Timeout bounds each blocking check; zero means DefaultTimeout.
	Timeout time.Duration
}

// Env is where a probe reads its facts. SystemEnv reads the real host;
// tests replace parts of it.
type Env struct {
	// Root prefixes /proc, /sys, and /dev; empty means the real root.
	Root      string
	GOOS      string
	LookupEnv func(string) (string, bool)
	Hostname  func() (string, error)
	NumCPU    func() int
	// HostMemory gives the host's total memory where it is not read from
	// Root/proc/meminfo (macOS).
	HostMemory func() (uint64, error)
	// RunCommand runs a program, returning its stdout and stderr; a
	// missing program gives an error wrapping exec.ErrNotFound.
	RunCommand func(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)
	Statfs     func(path string) (FSStat, error)
	WriteCheck func(dir string) error
	ReadCheck  func(path string) error
	Now        func() time.Time
}

// SystemEnv reads the host the process runs on.
func SystemEnv() Env {
	return Env{
		GOOS:       runtime.GOOS,
		LookupEnv:  os.LookupEnv,
		Hostname:   os.Hostname,
		NumCPU:     runtime.NumCPU,
		HostMemory: hostMemory,
		RunCommand: runCommand,
		Statfs:     statfs,
		WriteCheck: writeCheck,
		ReadCheck:  readCheck,
		Now:        time.Now,
	}
}

// path gives the host path p (such as /proc/meminfo) under env's root.
func (env Env) path(p string) string {
	if env.Root == "" {
		return p
	}
	return filepath.Join(env.Root, p)
}

// Probe collects the facts and checks the requirements.
func Probe(ctx context.Context, env Env, options Options) Report {
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	report := Report{SchemaVersion: SchemaVersion, ProbedAt: env.Now().UTC()}
	if host, err := env.Hostname(); err == nil {
		report.Host = Sanitize(host)
	}
	cpuQuota, memoryLimit := readCgroupLimits(env)
	report.CPUs = probeCPUs(env, cpuQuota)
	report.Memory = probeMemory(env, memoryLimit)
	report.Node = probeNodeLoad(env)
	report.GPUs = probeGPUs(ctx, env, timeout)
	if options.Requirements.CUDAInit {
		report.GPUs.CUDAInit = probeCUDAInit(ctx, env, timeout)
	}
	report.Disks = probeDisks(env, options, timeout)
	report.Readable = probeReadable(env, options, timeout)
	report.Requirements = options.Requirements.check(report, options.WorkingDirectory)
	report.Met = true
	for _, verdict := range report.Requirements {
		if !verdict.Met {
			report.Met = false
		}
	}
	return report
}

// withTimeout runs fn, giving up after timeout. A call that does not return,
// such as a stat on a hung network file system, is abandoned; its goroutine
// ends when the call does, or with the process.
func withTimeout[T any](timeout time.Duration, fn func() (T, error)) (value T, timedOut bool, err error) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := fn()
		done <- result{value, err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.value, false, r.err
	case <-timer.C:
		return value, true, nil
	}
}

// Decode reads a report saved by rotari probe. A report from a newer schema
// is refused rather than half read.
func Decode(data []byte) (Report, error) {
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return Report{}, fmt.Errorf("invalid probe report: %w", err)
	}
	if report.SchemaVersion != SchemaVersion {
		return Report{}, fmt.Errorf("probe report has schema version %d; this rotari reads %d", report.SchemaVersion, SchemaVersion)
	}
	return report, nil
}
