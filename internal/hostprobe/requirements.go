package hostprobe

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/rotari-dev/rotari/internal/model"
)

// Requirements are the conditions a probe checks. A nil count is not
// required.
type Requirements struct {
	GPUs *int
	// AllocatedGPUs is the number of GPUs the scheduler allocated to the
	// job, as its wrapper detected them, nil when not given. A GPUs
	// requirement beyond it gets the scope model.UnmetScopeAllocation.
	AllocatedGPUs *int
	CUDA          *CUDAVersion
	// CUDAInit requires that CUDA starts with a device (GPUs.CUDAInit).
	CUDAInit bool
	CPUs     *int
	Memory   *uint64
	Free     []model.FreeRequirement
	Writable []string
	// Readable are files or directories, in the order of Report.Readable.
	Readable []string
}

// Requirement kinds.
const (
	RequireGPUs     = "gpus"
	RequireCUDA     = "cuda"
	RequireCUDAInit = "cuda_init"
	RequireCPUs     = "cpus"
	RequireMemory   = "memory"
	RequireFree     = "free"
	RequireWritable = "writable"
	RequireReadable = "readable"
)

// RequirementNotMetPrefix starts the stderr line rotari probe prints for
// each requirement that is not met; a built-in diagnosis rule matches it.
const RequirementNotMetPrefix = model.ProbeRequirementNotMetPrefix

// Verdict is one requirement's outcome.
type Verdict struct {
	Kind string `json:"kind"`
	// Path is the directory of a free or writable requirement, or the path of
	// a readable one, as given.
	Path string `json:"path,omitempty"`
	// Want is the required amount, such as "1" or "50 GiB".
	Want string `json:"want,omitempty"`
	// Have says what was found, such as "0 usable" or "unknown: ...". An
	// unmet requirement with a Scope ends with the model.Unmet*Note saying
	// why no other node meets it either.
	Have string `json:"have"`
	Met  bool   `json:"met"`
	// Scope is model.UnmetScopeAllocation or model.UnmetScopeShared for an
	// unmet requirement that other nodes share, and empty otherwise.
	Scope string `json:"scope,omitempty"`
}

// String gives the requirement and what was found, such as
// "gpus >= 1: 0 usable".
func (v Verdict) String() string {
	return v.Requirement() + ": " + v.Have
}

// Requirement gives the requirement alone, such as "free /scratch >= 50 GiB".
func (v Verdict) Requirement() string {
	switch v.Kind {
	case RequireFree:
		return "free " + v.Path + " >= " + v.Want
	case RequireWritable:
		return "writable " + v.Path
	case RequireReadable:
		return "readable " + v.Path
	case RequireCUDAInit:
		return "CUDA starts"
	default:
		return v.Kind + " >= " + v.Want
	}
}

func (r Requirements) check(report Report, workingDirectory string) []Verdict {
	verdicts := []Verdict{}
	if r.GPUs != nil {
		verdict := Verdict{Kind: RequireGPUs, Want: strconv.Itoa(*r.GPUs)}
		if usable := report.GPUs.Usable; usable == nil {
			verdict.Have = "unknown: " + unknownReason(report.GPUs.Sources, sourceNVIDIASMICUDA)
		} else {
			verdict.Have, verdict.Met = fmt.Sprintf("%d usable", *usable), *usable >= *r.GPUs
		}
		// Short of the allocation, every node gives the job as few; within
		// it, the node may be at fault, as when it lost a GPU.
		if allocated := r.AllocatedGPUs; !verdict.Met && allocated != nil && *allocated < *r.GPUs {
			verdict.Have += model.UnmetAllocationNote(*allocated)
			verdict.Scope = model.UnmetScopeAllocation
		}
		verdicts = append(verdicts, verdict)
	}
	if r.CUDA != nil {
		verdict := Verdict{Kind: RequireCUDA, Want: r.CUDA.String()}
		if text := report.GPUs.DriverCUDAVersion; text == nil {
			reason := unknownReason(report.GPUs.Sources, "/dev/nvidia*", "CUDA_VISIBLE_DEVICES")
			if len(report.GPUs.Devices) == 0 && reason == "no source answered" {
				reason = "no GPU listed"
			}
			verdict.Have = "unknown: " + reason
		} else {
			have, _ := ParseCUDAVersion(*text)
			verdict.Have, verdict.Met = "driver supports "+*text, !have.Less(*r.CUDA)
		}
		verdicts = append(verdicts, verdict)
	}
	if r.CUDAInit {
		verdicts = append(verdicts, report.GPUs.CUDAInit.verdict())
	}
	if r.CPUs != nil {
		verdict := Verdict{Kind: RequireCPUs, Want: strconv.Itoa(*r.CPUs)}
		if effective, ok := report.CPUs.EffectiveCPUs(); !ok {
			verdict.Have = "unknown: " + unknownReason(report.CPUs.Sources)
		} else {
			verdict.Have, verdict.Met = formatCPUs(report.CPUs), effective >= float64(*r.CPUs)
		}
		verdicts = append(verdicts, verdict)
	}
	if r.Memory != nil {
		verdict := Verdict{Kind: RequireMemory, Want: FormatBytes(*r.Memory)}
		if effective := report.Memory.EffectiveBytes; effective == nil {
			verdict.Have = "unknown: " + unknownReason(report.Memory.Sources)
		} else {
			verdict.Have, verdict.Met = FormatBytes(*effective)+" usable", *effective >= *r.Memory
		}
		verdicts = append(verdicts, verdict)
	}
	for _, free := range r.Free {
		disk := findDisk(report.Disks, absolute(workingDirectory, free.Dir))
		verdict := Verdict{Kind: RequireFree, Path: Sanitize(free.Dir), Want: FormatBytes(free.Bytes)}
		switch {
		case disk.Status != StatusOK:
			verdict.Have = diskProblem(disk)
		case disk.Write.Status != StatusOK:
			verdict.Have = writeProblem(disk)
		default:
			verdict.Have, verdict.Met = FormatBytes(*disk.FreeBytes)+" free", *disk.FreeBytes >= free.Bytes
			if !verdict.Met && sharedFSTypes[disk.FSType] {
				verdict.Have += model.UnmetSharedNote(disk.FSType)
				verdict.Scope = model.UnmetScopeShared
			}
		}
		verdicts = append(verdicts, verdict)
	}
	for _, dir := range r.Writable {
		disk := findDisk(report.Disks, absolute(workingDirectory, dir))
		verdict := Verdict{Kind: RequireWritable, Path: Sanitize(dir)}
		switch {
		case disk.Status != StatusOK:
			verdict.Have = diskProblem(disk)
		case disk.Write.Status != StatusOK:
			verdict.Have = writeProblem(disk)
		default:
			verdict.Have, verdict.Met = "writable", true
		}
		verdicts = append(verdicts, verdict)
	}
	for index, path := range r.Readable {
		verdicts = append(verdicts, report.Readable[index].verdict(path))
	}
	return verdicts
}

// sharedFSTypes are the network file systems, as statfs names them, that
// every node mounting them sees the same, so that their free space is not a
// node's. FUSE is left out: it may be local.
var sharedFSTypes = map[string]bool{
	"nfs": true, "cifs": true, "smb2": true, "lustre": true, "gpfs": true,
	"beegfs": true, "ceph": true, "panfs": true,
}

// SharedFileSystem reports whether fsType, as statfs names it, is one of the
// network file systems every node sees the same (sharedFSTypes), so that a
// disk of that type tells nothing about the node it was probed on.
func SharedFileSystem(fsType string) bool {
	return sharedFSTypes[fsType]
}

func findDisk(disks []Disk, path string) Disk {
	for _, disk := range disks {
		if disk.Path == Sanitize(path) {
			return disk
		}
	}
	return Disk{Status: StatusFailed, Detail: "not probed"}
}

func diskProblem(disk Disk) string {
	switch disk.Status {
	case StatusMissing:
		return "missing: " + disk.Detail
	case StatusTimedOut:
		return "timed out: " + disk.Detail
	default:
		return "unknown: " + disk.Detail
	}
}

func writeProblem(disk Disk) string {
	if disk.Write.Status == StatusTimedOut {
		return "write timed out: " + disk.Write.Detail
	}
	if disk.ReadOnly != nil && *disk.ReadOnly {
		return "read-only file system: " + disk.Write.Detail
	}
	return "not writable: " + disk.Write.Detail
}

// unknownReason names the sources that did not answer, but those named in
// skip.
func unknownReason(sources []Source, skip ...string) string {
	var reasons []string
	for _, source := range sources {
		if source.Status != StatusOK && !slices.Contains(skip, source.Name) {
			reason := source.Name + " " + strings.ReplaceAll(source.Status, "_", " ")
			if source.Detail != "" {
				reason += " (" + source.Detail + ")"
			}
			reasons = append(reasons, reason)
		}
	}
	if len(reasons) == 0 {
		return "no source answered"
	}
	return strings.Join(reasons, "; ")
}

func formatCPUs(cpus CPUs) string {
	text := fmt.Sprintf("%d usable", cpus.Usable)
	if cpus.QuotaStatus == LimitSet {
		text += ", quota " + strconv.FormatFloat(*cpus.Quota, 'f', -1, 64)
	}
	return text
}

// CUDAVersion is a CUDA version such as 12.1.
type CUDAVersion struct {
	Major, Minor int
}

// ParseCUDAVersion reads MAJOR or MAJOR.MINOR, such as 12 or 12.1.
func ParseCUDAVersion(text string) (CUDAVersion, error) {
	invalid := fmt.Errorf("invalid CUDA version %q: want MAJOR.MINOR, such as 12.1", text)
	majorText, minorText, hasMinor := strings.Cut(strings.TrimSpace(text), ".")
	major, err := strconv.Atoi(majorText)
	if err != nil || major < 0 || major > 1000 || strings.HasPrefix(majorText, "+") {
		return CUDAVersion{}, invalid
	}
	version := CUDAVersion{Major: major}
	if hasMinor {
		minor, err := strconv.Atoi(minorText)
		if err != nil || minor < 0 || minor > 1000 || strings.HasPrefix(minorText, "+") {
			return CUDAVersion{}, invalid
		}
		version.Minor = minor
	}
	return version, nil
}

// Less reports whether v is older than other.
func (v CUDAVersion) Less(other CUDAVersion) bool {
	return v.Major < other.Major || (v.Major == other.Major && v.Minor < other.Minor)
}

func (v CUDAVersion) String() string {
	return fmt.Sprintf("%d.%d", v.Major, v.Minor)
}

// FormatBytes gives bytes in binary units, such as "50 GiB" or "1.5 TiB".
func FormatBytes(bytes uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	value := float64(bytes)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", bytes)
	}
	text := strconv.FormatFloat(value, 'f', 1, 64)
	text = strings.TrimSuffix(text, ".0")
	return text + " " + units[unit]
}

// maxTextLength bounds text a report copies from the host, such as a
// device name or an error.
const maxTextLength = 512

// Sanitize makes text from the host safe to print and store: control
// characters become spaces, and it is cut to a bounded length.
func Sanitize(text string) string {
	var builder strings.Builder
	count := 0
	for _, r := range text {
		if count == maxTextLength {
			builder.WriteString("…")
			break
		}
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			r = ' '
		}
		builder.WriteRune(r)
		count++
	}
	return builder.String()
}
