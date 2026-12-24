package hostprobe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// nvidiaSMIQuery asks nvidia-smi for one line per device it can see.
var nvidiaSMIQuery = []string{"--query-gpu=index,uuid,name,memory.total,driver_version,pci.bus_id", "--format=csv,noheader,nounits"}

// nvidiaSMICompute asks nvidia-smi for its short report, whose header names
// the CUDA version the driver supports; no --query-gpu field gives it.
var nvidiaSMICompute = []string{"-q", "-d", "COMPUTE"}

// Source names of the two nvidia-smi calls.
const (
	sourceNVIDIASMI     = "nvidia-smi"
	sourceNVIDIASMICUDA = "nvidia-smi -q"
)

// maxGPUs bounds how many devices a report lists.
const maxGPUs = 64

func probeGPUs(ctx context.Context, env Env, timeout time.Duration) GPUs {
	gpus := GPUs{DeviceFiles: []string{}, Devices: []GPU{}}
	visible, set := env.LookupEnv("CUDA_VISIBLE_DEVICES")
	if set {
		value := Sanitize(visible)
		gpus.CUDAVisibleDevices = &value
	}
	gpus.Sources = append(gpus.Sources, deviceFiles(env, &gpus))
	smi := Source{Name: sourceNVIDIASMI, Status: StatusOK}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stdout, stderr, err := env.RunCommand(queryCtx, "nvidia-smi", nvidiaSMIQuery...)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		smi.Status, smi.Detail = StatusMissing, "nvidia-smi is not on PATH"
	case queryCtx.Err() != nil:
		smi.Status, smi.Detail = StatusTimedOut, fmt.Sprintf("no answer within %s", timeout)
	case noDevicesFound(stdout, stderr):
		smi.Detail = "no devices found"
	case err != nil:
		smi.Status, smi.Detail = StatusFailed, Sanitize(commandError(err, stderr, stdout))
	default:
		devices, parseErr := parseNVIDIASMI(stdout)
		if parseErr != nil {
			smi.Status, smi.Detail = StatusFailed, parseErr.Error()
		} else {
			gpus.Devices = devices
			smi.Detail = fmt.Sprintf("%d devices", len(devices))
		}
	}
	gpus.Sources = append(gpus.Sources, smi)
	if smi.Status != StatusOK {
		return gpus
	}
	if len(gpus.Devices) > 0 {
		version, source := driverCUDAVersion(ctx, env, timeout)
		gpus.DriverCUDAVersion = version
		gpus.Sources = append(gpus.Sources, source)
	}
	if !set {
		usable := len(gpus.Devices)
		gpus.Usable = &usable
		return gpus
	}
	usable, detail := cudaVisibleCount(visible, gpus.Devices)
	gpus.Usable = usable
	visibility := Source{Name: "CUDA_VISIBLE_DEVICES", Status: StatusOK, Detail: detail}
	if usable == nil {
		visibility.Status = StatusFailed
	}
	gpus.Sources = append(gpus.Sources, visibility)
	return gpus
}

// deviceFiles lists /dev/nvidia0, /dev/nvidia1, ...: the device nodes the
// process's mount namespace has, whatever its device cgroup allows.
func deviceFiles(env Env, gpus *GPUs) Source {
	source := Source{Name: "/dev/nvidia*", Status: StatusOK}
	matches, err := filepath.Glob(env.path("/dev/nvidia[0-9]*"))
	if err != nil {
		source.Status, source.Detail = StatusFailed, err.Error()
		return source
	}
	for _, match := range matches {
		name := filepath.Base(match)
		if _, err := strconv.Atoi(strings.TrimPrefix(name, "nvidia")); err == nil {
			gpus.DeviceFiles = append(gpus.DeviceFiles, "/dev/"+name)
		}
	}
	slices.Sort(gpus.DeviceFiles)
	source.Detail = fmt.Sprintf("%d device files", len(gpus.DeviceFiles))
	return source
}

func noDevicesFound(stdout, stderr []byte) bool {
	text := strings.ToLower(string(stdout) + string(stderr))
	return strings.Contains(text, "no devices were found")
}

// commandError describes a failed command by its error and the first line
// it wrote, stderr first.
func commandError(err error, stderr, stdout []byte) string {
	for _, output := range [][]byte{stderr, stdout} {
		if line := firstLine(output); line != "" {
			return err.Error() + ": " + line
		}
	}
	return err.Error()
}

func firstLine(output []byte) string {
	for _, line := range bytes.Split(output, []byte("\n")) {
		if text := strings.TrimSpace(string(line)); text != "" {
			return text
		}
	}
	return ""
}

func parseNVIDIASMI(output []byte) ([]GPU, error) {
	devices := []GPU{}
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, ",")
		if len(fields) != 6 {
			return nil, fmt.Errorf("unexpected nvidia-smi line %q", Sanitize(line))
		}
		for index := range fields {
			fields[index] = Sanitize(strings.TrimSpace(fields[index]))
		}
		if len(devices) == maxGPUs {
			return nil, fmt.Errorf("nvidia-smi listed more than %d devices", maxGPUs)
		}
		devices = append(devices, GPU{Index: fields[0], UUID: fields[1], Name: fields[2], MemoryTotalMiB: fields[3], DriverVersion: fields[4], PCIBusID: fields[5]})
	}
	return devices, nil
}

// cudaVisibleCount counts the devices that CUDA_VISIBLE_DEVICES leaves
// visible, as the CUDA runtime reads it: entries are device indexes or UUID
// prefixes, separated by commas, and the first entry that names no device
// (such as -1 or an index past the last device) ends the list. Indexes are
// read against nvidia-smi's order. MIG instances are not listed by
// nvidia-smi --query-gpu, so a MIG entry leaves the count unknown.
func cudaVisibleCount(value string, devices []GPU) (*int, string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "NoDevFiles" {
		zero := 0
		return &zero, "set to hide every device"
	}
	seen := map[int]bool{}
	for _, entry := range strings.Split(trimmed, ",") {
		entry = strings.TrimSpace(entry)
		if strings.HasPrefix(entry, "MIG-") {
			return nil, "MIG devices in CUDA_VISIBLE_DEVICES are not checked"
		}
		device := -1
		if index, err := strconv.Atoi(entry); err == nil {
			if index >= 0 && index < len(devices) {
				device = index
			}
		} else if entry != "" {
			for index, gpu := range devices {
				if strings.HasPrefix(gpu.UUID, entry) {
					device = index
					break
				}
			}
		}
		if device < 0 {
			break
		}
		seen[device] = true
	}
	count := len(seen)
	return &count, fmt.Sprintf("%d of %d devices visible", count, len(devices))
}

// driverCUDAVersion reads the "CUDA Version : 12.5" line of nvidia-smi -q:
// the newest CUDA version the installed driver supports.
func driverCUDAVersion(ctx context.Context, env Env, timeout time.Duration) (*string, Source) {
	source := Source{Name: sourceNVIDIASMICUDA, Status: StatusOK}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stdout, stderr, err := env.RunCommand(queryCtx, "nvidia-smi", nvidiaSMICompute...)
	switch {
	case queryCtx.Err() != nil:
		source.Status, source.Detail = StatusTimedOut, fmt.Sprintf("no answer within %s", timeout)
		return nil, source
	case err != nil:
		source.Status, source.Detail = StatusFailed, Sanitize(commandError(err, stderr, stdout))
		return nil, source
	}
	for _, line := range strings.Split(string(stdout), "\n") {
		name, value, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(name) != "CUDA Version" {
			continue
		}
		value = strings.TrimSpace(value)
		if _, err := ParseCUDAVersion(value); err != nil {
			source.Status, source.Detail = StatusFailed, fmt.Sprintf("unexpected CUDA Version %q", Sanitize(value))
			return nil, source
		}
		return &value, source
	}
	source.Status, source.Detail = StatusFailed, "no CUDA Version line"
	return nil, source
}

// runCommand runs name with args under ctx.
func runCommand(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, nil, err
	}
	var stdout, stderr limitedBuffer
	stdout.limit, stderr.limit = 1<<20, 64<<10
	command := exec.CommandContext(ctx, path, args...)
	command.Stdout, command.Stderr = &stdout, &stderr
	command.WaitDelay = time.Second
	err = command.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// limitedBuffer keeps the first limit bytes written to it.
type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}
