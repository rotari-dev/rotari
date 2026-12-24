package hostprobe

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func probeCPUs(env Env, limit cpuLimit) CPUs {
	cpus := CPUs{Usable: env.NumCPU(), QuotaStatus: limit.status}
	affinity := Source{Name: "affinity", Status: StatusOK}
	if env.GOOS != "linux" {
		affinity.Name = "os"
	}
	cpus.Sources = []Source{affinity, limit.source}
	if limit.status == LimitSet {
		quota := limit.quota
		cpus.Quota = &quota
	}
	return cpus
}

// EffectiveCPUs is the CPU time the process may use, in CPUs: its usable
// CPUs, capped by the quota; ok is false when the quota is unknown.
func (c CPUs) EffectiveCPUs() (cpus float64, ok bool) {
	switch c.QuotaStatus {
	case LimitNone:
		return float64(c.Usable), true
	case LimitSet:
		return min(float64(c.Usable), *c.Quota), true
	default:
		return 0, false
	}
}

func probeMemory(env Env, limit memoryLimit) Memory {
	memory := Memory{CgroupLimitStatus: limit.status}
	total, source := hostMemoryTotal(env)
	memory.Sources = []Source{source, limit.source}
	if source.Status == StatusOK {
		memory.HostTotalBytes = &total
	}
	if limit.status == LimitSet {
		bytes := limit.bytes
		memory.CgroupLimitBytes = &bytes
	}
	if memory.HostTotalBytes != nil && limit.status != LimitUnknown {
		effective := total
		if limit.status == LimitSet && limit.bytes < effective {
			effective = limit.bytes
		}
		memory.EffectiveBytes = &effective
	}
	return memory
}

// hostMemoryTotal reads MemTotal from /proc/meminfo on Linux, and asks the
// system elsewhere.
func hostMemoryTotal(env Env) (uint64, Source) {
	if env.GOOS != "linux" {
		source := Source{Name: "sysctl", Status: StatusOK}
		if env.HostMemory == nil {
			source.Status, source.Detail = StatusUnsupported, "host memory is not read on "+env.GOOS
			return 0, source
		}
		total, err := env.HostMemory()
		if err != nil {
			source.Status, source.Detail = StatusFailed, Sanitize(err.Error())
			if err == errUnsupported {
				source.Status = StatusUnsupported
			}
			return 0, source
		}
		return total, source
	}
	source := Source{Name: "/proc/meminfo", Status: StatusOK}
	data, err := os.ReadFile(env.path("/proc/meminfo"))
	if err != nil {
		source.Status, source.Detail = StatusFailed, Sanitize(err.Error())
		return 0, source
	}
	total, err := parseMeminfo(data, "MemTotal")
	if err != nil {
		source.Status, source.Detail = StatusFailed, err.Error()
		return 0, source
	}
	return total, source
}

// parseMeminfo is the bytes of the field name of /proc/meminfo.
func parseMeminfo(data []byte, name string) (uint64, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || fields[0] != name+":" {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil || len(fields) != 3 || fields[2] != "kB" {
			return 0, fmt.Errorf("unexpected %s line %q", name, Sanitize(scanner.Text()))
		}
		return value * 1024, nil
	}
	return 0, fmt.Errorf("no %s line", name)
}
