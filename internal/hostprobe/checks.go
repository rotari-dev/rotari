package hostprobe

import (
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// Probed is a report an attempt saved, with the GPUs its wrapper recorded as
// allocated to it, nil when unknown.
type Probed struct {
	Report        Report
	AllocatedGPUs *int
}

// Check is a requirement of a report in a form that compares between
// reports, whose verdicts are text and whose directories may be relative.
type Check struct {
	Kind string
	// Dir is the absolute directory of a free or writable requirement, or
	// path of a readable one.
	Dir string
	// Amount is what was required: a count, bytes, or a CUDA version in
	// order; 0 for writable,
	// readable, and cuda_init.
	Amount uint64
	Met    bool
	// Ask is the amount a new probe of the node has to require to look at an
	// unmet requirement again, and AskAgain whether one can: not when other
	// nodes share the shortage (Verdict.Scope), when the job had not been
	// allocated what it required, or for CPUs and memory, which are the
	// job's allocation.
	Ask      uint64
	AskAgain bool
	// known is false for a verdict that cannot be read back, such as one
	// whose directory was cut short.
	known bool
}

// Checks are the requirements of the report, in its order.
func (probed Probed) Checks() []Check {
	checks := make([]Check, 0, len(probed.Report.Requirements))
	for _, verdict := range probed.Report.Requirements {
		check := Check{Kind: verdict.Kind, Met: verdict.Met, known: true}
		switch verdict.Kind {
		case RequireFree:
			check.Amount, check.known = wantedBytes(verdict.Want)
		case RequireMemory:
			check.Amount, check.known = wantedBytes(verdict.Want)
		case RequireCUDA:
			version, err := ParseCUDAVersion(verdict.Want)
			check.Amount, check.known = uint64(version.Major)<<32|uint64(version.Minor), err == nil
		case RequireGPUs, RequireCPUs:
			count, err := strconv.ParseUint(verdict.Want, 10, 32)
			check.Amount, check.known = count, err == nil
		case RequireWritable, RequireReadable, RequireCUDAInit:
		default:
			check.known = false
		}
		if verdict.Kind == RequireFree || verdict.Kind == RequireWritable || verdict.Kind == RequireReadable {
			dir, ok := probed.Report.directory(verdict.Path)
			check.Dir, check.known = dir, check.known && ok
		}
		if check.known && !check.Met && verdict.Scope == "" {
			switch check.Kind {
			case RequireGPUs:
				check.Ask, check.AskAgain = probed.gpusToAsk(check.Amount)
			case RequireCUDAInit:
				// Without an allocated GPU it fails on every node.
				check.AskAgain = probed.AllocatedGPUs == nil || *probed.AllocatedGPUs > 0
			case RequireCUDA, RequireFree, RequireWritable, RequireReadable:
				check.Ask, check.AskAgain = check.Amount, true
			}
		}
		checks = append(checks, check)
	}
	return checks
}

// gpusToAsk is how many GPUs a probe asks for to look again at want GPUs
// that were not met: no more than the job was allocated, since a node may not
// have more, and one when that is unknown. It is false when the job saw that
// many, so that only its allocation was short.
func (probed Probed) gpusToAsk(want uint64) (uint64, bool) {
	ask := uint64(1)
	if allocated := probed.AllocatedGPUs; allocated != nil {
		ask = min(want, uint64(max(*allocated, 0)))
	}
	usable := probed.Report.GPUs.Usable
	return ask, ask > 0 && (usable == nil || uint64(max(*usable, 0)) < ask)
}

// directory is path, a verdict's, as an absolute directory. A relative one is
// under the probe's working directory. It is false for one that Sanitize cut.
func (report Report) directory(path string) (string, bool) {
	if !filepath.IsAbs(path) {
		index := slices.IndexFunc(report.Disks, func(disk Disk) bool { return slices.Contains(disk.Roles, RoleWorkingDirectory) })
		if index < 0 || path == "" {
			return "", false
		}
		path = absolute(report.Disks[index].Path, path)
	}
	path = filepath.Clean(path)
	return path, filepath.IsAbs(path) && !strings.Contains(path, "…") && model.CheckRequirementDir(path) == nil
}

// wantedBytes reads back a size FormatBytes wrote, whose one decimal place is
// rounded up to a whole MiB.
func wantedBytes(text string) (uint64, bool) {
	number, unit, found := strings.Cut(text, " ")
	shift := slices.Index([]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}, unit) * 10
	if !found || shift < 0 {
		return 0, false
	}
	if whole, err := strconv.ParseUint(number, 10, 64); err == nil {
		return whole << shift, whole <= math.MaxUint64>>shift
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil || value < 0 || value > 1024 {
		return 0, false
	}
	const mib = 1 << 20
	return uint64(math.Ceil(value*float64(uint64(1)<<shift)/mib)) * mib, true
}

// sameSubject reports that two checks are of the same thing, whatever amount
// each required.
func (check Check) sameSubject(other Check) bool {
	return check.known && other.known && check.Kind == other.Kind && check.Dir == other.Dir
}

// StillUnmet are the requirements that reports, all of one node, found not
// met and that no later one found met, the newest finding first: a later
// report settles one only by requiring at least as much of the same thing,
// so what it did not check stays. Several of one thing are one, with the
// most each asked.
func StillUnmet(reports []Probed) []Check {
	reports = slices.Clone(reports)
	slices.SortStableFunc(reports, func(left, right Probed) int { return left.Report.ProbedAt.Compare(right.Report.ProbedAt) })
	unmet := []Check{}
	for _, probed := range reports {
		for _, check := range probed.Checks() {
			index := slices.IndexFunc(unmet, check.sameSubject)
			switch {
			case !check.known:
			case check.Met:
				if index >= 0 && check.Amount >= unmet[index].Amount {
					unmet = slices.Delete(unmet, index, index+1)
				}
			default:
				if index >= 0 {
					check.Amount = max(check.Amount, unmet[index].Amount)
					check.Ask = max(check.Ask, unmet[index].Ask)
					check.AskAgain = check.AskAgain || unmet[index].AskAgain
					unmet = slices.Delete(unmet, index, index+1)
				}
				unmet = slices.Insert(unmet, 0, check)
			}
		}
	}
	return unmet
}

// Settled reports that every requirement probed did not meet, one at least,
// is no longer among stillUnmet, what StillUnmet gives for reports of its
// node with probed among them.
func (probed Probed) Settled(stillUnmet []Check) bool {
	found := false
	for _, check := range probed.Checks() {
		if check.Met {
			continue
		}
		found = true
		if !check.known || slices.ContainsFunc(stillUnmet, check.sameSubject) {
			return false
		}
	}
	return found
}

// Option is the check as the value rotari probe-hosts takes for its kind:
// N, MAJOR.MINOR, DIR=SIZE, DIR, or PATH; "" for cuda_init, which takes none.
func (check Check) Option() string {
	switch check.Kind {
	case RequireCUDA:
		return CUDAVersion{Major: int(check.Ask >> 32), Minor: int(check.Ask & math.MaxUint32)}.String()
	case RequireFree:
		size, suffixes := check.Ask, []string{"", "K", "M", "G", "T", "P"}
		index := 0
		for size > 0 && size%1024 == 0 && index < len(suffixes)-1 {
			size, index = size/1024, index+1
		}
		return check.Dir + "=" + strconv.FormatUint(size, 10) + suffixes[index]
	case RequireWritable, RequireReadable:
		return check.Dir
	case RequireCUDAInit:
		return ""
	default:
		return strconv.FormatUint(check.Ask, 10)
	}
}
