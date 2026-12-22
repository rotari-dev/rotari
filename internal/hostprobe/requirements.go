package hostprobe

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Requirements are the conditions a probe checks. A nil count is not
// required.
type Requirements struct {
	GPUs     *int
	CUDA     *CUDAVersion
	CPUs     *int
	Memory   *uint64
	Free     []FreeRequirement
	Writable []string
}

// FreeRequirement asks that Dir be writable with at least Bytes free.
type FreeRequirement struct {
	Dir   string
	Bytes uint64
}

// Requirement kinds.
const (
	RequireGPUs     = "gpus"
	RequireCUDA     = "cuda"
	RequireCPUs     = "cpus"
	RequireMemory   = "memory"
	RequireFree     = "free"
	RequireWritable = "writable"
)

// RequirementNotMetPrefix starts the stderr line rotari probe prints for
// each requirement that is not met; a local diagnosis rule matches it.
const RequirementNotMetPrefix = "rotari probe: requirement not met:"

// Verdict is one requirement's outcome.
type Verdict struct {
	Kind string `json:"kind"`
	// Path is the directory of a free or writable requirement, as given.
	Path string `json:"path,omitempty"`
	// Want is the required amount, such as "1" or "50 GiB".
	Want string `json:"want,omitempty"`
	// Have says what was found, such as "0 usable" or "unknown: ...".
	Have string `json:"have"`
	Met  bool   `json:"met"`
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
	return verdicts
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

// ParseSize reads a size such as 50G: a whole number of bytes, or with K, M,
// G, T, or P for powers of 1024, optionally followed by B or iB, in any case.
func ParseSize(text string) (uint64, error) {
	original := text
	text = strings.TrimSpace(text)
	upper := strings.ToUpper(text)
	upper = strings.TrimSuffix(upper, "IB")
	upper = strings.TrimSuffix(upper, "B")
	shift := 0
	if upper != "" {
		switch upper[len(upper)-1] {
		case 'K':
			shift = 10
		case 'M':
			shift = 20
		case 'G':
			shift = 30
		case 'T':
			shift = 40
		case 'P':
			shift = 50
		}
		if shift != 0 {
			upper = upper[:len(upper)-1]
		}
	}
	if upper == "" || strings.IndexFunc(upper, func(r rune) bool { return !unicode.IsDigit(r) }) >= 0 {
		return 0, fmt.Errorf("invalid size %q: want a whole number with an optional K, M, G, T, or P suffix, such as 50G", original)
	}
	value, err := strconv.ParseUint(upper, 10, 64)
	if err != nil || value > math.MaxUint64>>shift {
		return 0, fmt.Errorf("invalid size %q: too large", original)
	}
	return value << shift, nil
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

// ParseFreeRequirement reads DIR=SIZE, splitting at the last =, so that a
// directory may hold one.
func ParseFreeRequirement(text string) (FreeRequirement, error) {
	index := strings.LastIndex(text, "=")
	if index < 0 {
		return FreeRequirement{}, fmt.Errorf("invalid %q: want DIR=SIZE, such as /scratch=50G", text)
	}
	dir := text[:index]
	if err := CheckDir(dir); err != nil {
		return FreeRequirement{}, err
	}
	bytes, err := ParseSize(text[index+1:])
	if err != nil {
		return FreeRequirement{}, err
	}
	return FreeRequirement{Dir: dir, Bytes: bytes}, nil
}

// CheckDir refuses a directory that is empty or holds a NUL or newline.
// Directories are used as given: ~ and $VAR are not expanded.
func CheckDir(dir string) error {
	switch {
	case dir == "":
		return errors.New("empty directory")
	case strings.ContainsAny(dir, "\x00\n\r"):
		return fmt.Errorf("directory %q holds a NUL or newline", dir)
	}
	return nil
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
