package hostprobe

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"strconv"
	"strings"
)

// cgroupRoot is where the cgroup file systems are mounted.
const cgroupRoot = "/sys/fs/cgroup"

// v1UnlimitedMemory: cgroup v1 reports no memory limit as a value near the
// largest int64, rounded down to a page.
const v1UnlimitedMemory = uint64(1) << 62

// cpuLimit and memoryLimit are a cgroup limit as read, with how it was read.
type cpuLimit struct {
	status string
	quota  float64
	source Source
}

type memoryLimit struct {
	status string
	bytes  uint64
	source Source
}

// readCgroupLimits reads the CPU quota and memory limit of the process's
// cgroup and every cgroup above it; the smallest applies. Off Linux there are
// no cgroups, so there is no limit.
func readCgroupLimits(env Env) (cpuLimit, memoryLimit) {
	if env.GOOS != "linux" {
		source := Source{Name: "cgroup", Status: StatusUnsupported, Detail: "no cgroups on " + env.GOOS}
		return cpuLimit{status: LimitNone, source: source}, memoryLimit{status: LimitNone, source: source}
	}
	membership, err := os.ReadFile(env.path("/proc/self/cgroup"))
	if err != nil {
		source := Source{Name: "cgroup", Status: StatusFailed, Detail: Sanitize(err.Error())}
		return cpuLimit{status: LimitUnknown, source: source}, memoryLimit{status: LimitUnknown, source: source}
	}
	lines := parseCgroupMembership(string(membership))
	if _, err := os.Stat(env.path(cgroupRoot + "/cgroup.controllers")); err == nil {
		return readCgroupV2(env, lines)
	}
	return readCgroupV1(env, lines)
}

// cgroupLine is one line of /proc/self/cgroup: hierarchy:controllers:path.
type cgroupLine struct {
	controllers []string
	path        string
	unified     bool
}

func parseCgroupMembership(text string) []cgroupLine {
	var lines []cgroupLine
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		fields := strings.SplitN(scanner.Text(), ":", 3)
		if len(fields) != 3 {
			continue
		}
		line := cgroupLine{path: fields[2], unified: fields[0] == "0" && fields[1] == ""}
		if fields[1] != "" {
			line.controllers = strings.Split(fields[1], ",")
		}
		lines = append(lines, line)
	}
	return lines
}

// cgroupLevels lists the directories from the process's cgroup up to the
// mount at base. When the process's own directory is not visible, as in a
// container with its own cgroup namespace whose mount shows only its cgroup,
// only base is read.
func cgroupLevels(env Env, base, cgroupPath string) []string {
	leaf := path.Join(base, path.Clean("/"+cgroupPath))
	if _, err := os.Stat(env.path(leaf)); err != nil {
		leaf = base
	}
	var levels []string
	for dir := leaf; ; dir = path.Dir(dir) {
		levels = append(levels, dir)
		if dir == base || dir == "/" || dir == "." {
			return levels
		}
	}
}

// readLevels reads each level with read, which reports whether the level
// sets a limit and its value; the smallest limit applies. read gives no limit
// for a level without its file; any other read or parse error makes the
// limit unknown.
func readLevels(levels []string, read func(dir string) (float64, bool, error)) (limit float64, set bool, err error) {
	limit = math.Inf(1)
	for _, dir := range levels {
		value, limited, err := read(dir)
		if err != nil {
			return 0, false, err
		}
		if limited && value < limit {
			limit, set = value, true
		}
	}
	return limit, set, nil
}

// readLimitFile reads file in dir and parses it; a missing file sets no
// limit.
func readLimitFile(env Env, dir, file string, parse func(string) (float64, bool, error)) (float64, bool, error) {
	text, exists, err := readCgroupFile(env, dir, file)
	if err != nil || !exists {
		return 0, false, err
	}
	value, limited, err := parse(text)
	if err != nil {
		return 0, false, fmt.Errorf("%s: %w", path.Join(dir, file), err)
	}
	return value, limited, nil
}

func readCgroupFile(env Env, dir, file string) (text string, exists bool, err error) {
	data, err := os.ReadFile(env.path(path.Join(dir, file)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(data)), true, nil
}

func readCgroupV2(env Env, lines []cgroupLine) (cpuLimit, memoryLimit) {
	var cgroupPath string
	found := false
	for _, line := range lines {
		if line.unified {
			cgroupPath, found = line.path, true
		}
	}
	if !found {
		source := Source{Name: "cgroup v2", Status: StatusFailed, Detail: "no unified hierarchy line in /proc/self/cgroup"}
		return cpuLimit{status: LimitUnknown, source: source}, memoryLimit{status: LimitUnknown, source: source}
	}
	levels := cgroupLevels(env, cgroupRoot, cgroupPath)
	cpu := cpuLimit{source: Source{Name: "cgroup v2 cpu.max", Status: StatusOK}}
	quota, set, err := readLevels(levels, func(dir string) (float64, bool, error) {
		return readLimitFile(env, dir, "cpu.max", parseCPUMax)
	})
	cpu.status, cpu.quota = limitStatus(set, err), quota
	if err != nil {
		cpu.source.Status, cpu.source.Detail = StatusFailed, Sanitize(err.Error())
	}
	memory := memoryLimit{source: Source{Name: "cgroup v2 memory.max", Status: StatusOK}}
	bytes, set, err := readLevels(levels, func(dir string) (float64, bool, error) {
		return readLimitFile(env, dir, "memory.max", parseMemoryMax)
	})
	memory.status = limitStatus(set, err)
	if set {
		memory.bytes = uint64(bytes)
	}
	if err != nil {
		memory.source.Status, memory.source.Detail = StatusFailed, Sanitize(err.Error())
	}
	return cpu, memory
}

func readCgroupV1(env Env, lines []cgroupLine) (cpuLimit, memoryLimit) {
	cpu := cpuLimit{source: Source{Name: "cgroup v1 cpu.cfs_quota_us", Status: StatusOK}}
	if base, cgroupPath, ok := v1Mount(env, lines, "cpu"); ok {
		levels := cgroupLevels(env, base, cgroupPath)
		quota, set, err := readLevels(levels, func(dir string) (float64, bool, error) {
			return readCFSQuota(env, dir)
		})
		cpu.status, cpu.quota = limitStatus(set, err), quota
		if err != nil {
			cpu.source.Status, cpu.source.Detail = StatusFailed, Sanitize(err.Error())
		}
	} else {
		cpu.status, cpu.source.Status, cpu.source.Detail = LimitUnknown, StatusMissing, "no cpu controller mount found"
	}
	memory := memoryLimit{source: Source{Name: "cgroup v1 memory.limit_in_bytes", Status: StatusOK}}
	if base, cgroupPath, ok := v1Mount(env, lines, "memory"); ok {
		levels := cgroupLevels(env, base, cgroupPath)
		bytes, set, err := readLevels(levels, func(dir string) (float64, bool, error) {
			return readLimitFile(env, dir, "memory.limit_in_bytes", parseV1MemoryLimit)
		})
		memory.status = limitStatus(set, err)
		if set {
			memory.bytes = uint64(bytes)
		}
		if err != nil {
			memory.source.Status, memory.source.Detail = StatusFailed, Sanitize(err.Error())
		}
	} else {
		memory.status, memory.source.Status, memory.source.Detail = LimitUnknown, StatusMissing, "no memory controller mount found"
	}
	return cpu, memory
}

// v1Mount finds the mount of a cgroup v1 controller and the process's path
// in it. The mount is named after the controllers it holds, such as
// cpu,cpuacct, or after the controller alone.
func v1Mount(env Env, lines []cgroupLine, controller string) (base, cgroupPath string, ok bool) {
	for _, line := range lines {
		for _, name := range line.controllers {
			if name != controller {
				continue
			}
			for _, candidate := range []string{strings.Join(line.controllers, ","), controller} {
				dir := path.Join(cgroupRoot, candidate)
				if info, err := os.Stat(env.path(dir)); err == nil && info.IsDir() {
					return dir, line.path, true
				}
			}
		}
	}
	return "", "", false
}

func limitStatus(set bool, err error) string {
	switch {
	case err != nil:
		return LimitUnknown
	case set:
		return LimitSet
	default:
		return LimitNone
	}
}

// parseCPUMax reads cgroup v2 cpu.max: "max PERIOD" or "QUOTA PERIOD", in
// microseconds.
func parseCPUMax(text string) (float64, bool, error) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > 2 {
		return 0, false, fmt.Errorf("unexpected cpu.max %q", text)
	}
	if fields[0] == "max" {
		return 0, false, nil
	}
	quota, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || quota <= 0 {
		return 0, false, fmt.Errorf("unexpected cpu.max %q", text)
	}
	period := 100000.0
	if len(fields) == 2 {
		period, err = strconv.ParseFloat(fields[1], 64)
		if err != nil || period <= 0 {
			return 0, false, fmt.Errorf("unexpected cpu.max %q", text)
		}
	}
	return quota / period, true, nil
}

// readCFSQuota reads cgroup v1 cpu.cfs_quota_us in dir, -1 for none, as a
// number of CPUs against the cpu.cfs_period_us beside it.
func readCFSQuota(env Env, dir string) (float64, bool, error) {
	quotaText, exists, err := readCgroupFile(env, dir, "cpu.cfs_quota_us")
	if err != nil || !exists {
		return 0, false, err
	}
	quota, err := strconv.ParseInt(quotaText, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("%s: unexpected value %q", path.Join(dir, "cpu.cfs_quota_us"), quotaText)
	}
	if quota < 0 {
		return 0, false, nil
	}
	periodText, exists, err := readCgroupFile(env, dir, "cpu.cfs_period_us")
	if err != nil {
		return 0, false, err
	}
	if !exists {
		return 0, false, fmt.Errorf("%s: cpu.cfs_quota_us is set without cpu.cfs_period_us", dir)
	}
	period, err := strconv.ParseInt(periodText, 10, 64)
	if err != nil || period <= 0 {
		return 0, false, fmt.Errorf("%s: unexpected value %q", path.Join(dir, "cpu.cfs_period_us"), periodText)
	}
	return float64(quota) / float64(period), true, nil
}

// parseMemoryMax reads cgroup v2 memory.max: "max" or bytes.
func parseMemoryMax(text string) (float64, bool, error) {
	if text == "max" {
		return 0, false, nil
	}
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("unexpected memory.max %q", text)
	}
	return float64(value), true, nil
}

// parseV1MemoryLimit reads cgroup v1 memory.limit_in_bytes, whose largest
// values mean no limit.
func parseV1MemoryLimit(text string) (float64, bool, error) {
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("unexpected memory.limit_in_bytes %q", text)
	}
	if value >= v1UnlimitedMemory {
		return 0, false, nil
	}
	return float64(value), true, nil
}
