package model

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// ProbeRequirementNotMetPrefix starts the stderr line rotari probe prints
// for each requirement not met or not determinable, followed by a space and
// the requirement with what was found. A job's wrapper takes the first such
// line as the error of an unmet_requirement failure.
const ProbeRequirementNotMetPrefix = "rotari probe: requirement not met:"

// MaxRequireCount bounds a required count of GPUs or CPUs, as rotari probe
// and add --require-gpus take it.
const MaxRequireCount = 100000

// FreeRequirement asks that Dir be writable with at least Bytes free.
type FreeRequirement struct {
	Dir   string
	Bytes uint64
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

// ParseFreeRequirement reads DIR=SIZE, splitting at the last =, so that a
// directory may hold one.
func ParseFreeRequirement(text string) (FreeRequirement, error) {
	index := strings.LastIndex(text, "=")
	if index < 0 {
		return FreeRequirement{}, fmt.Errorf("invalid %q: want DIR=SIZE, such as /scratch=50G", text)
	}
	dir := text[:index]
	if err := CheckRequirementDir(dir); err != nil {
		return FreeRequirement{}, err
	}
	bytes, err := ParseSize(text[index+1:])
	if err != nil {
		return FreeRequirement{}, err
	}
	return FreeRequirement{Dir: dir, Bytes: bytes}, nil
}

// CheckRequirementDir refuses a directory that is empty or holds a NUL or newline.
// Directories are used as given: ~ and $VAR are not expanded.
func CheckRequirementDir(dir string) error {
	switch {
	case dir == "":
		return errors.New("empty directory")
	case strings.ContainsAny(dir, "\x00\n\r"):
		return fmt.Errorf("directory %q holds a NUL or newline", dir)
	}
	return nil
}

// ValidateProbeRequirements checks add --require-gpus and --require-free as
// a job keeps them: a count from 0 to MaxRequireCount, and DIR=SIZE entries
// (ParseFreeRequirement) naming each directory once. rotari probe checks them
// again on the node.
func ValidateProbeRequirements(gpus *int, free []string) error {
	if gpus != nil && (*gpus < 0 || *gpus > MaxRequireCount) {
		return fmt.Errorf("invalid required GPU count %d: want a whole number from 0 to %d", *gpus, MaxRequireCount)
	}
	seen := map[string]bool{}
	for _, entry := range free {
		requirement, err := ParseFreeRequirement(entry)
		if err != nil {
			return fmt.Errorf("invalid required free space: %w", err)
		}
		if seen[requirement.Dir] {
			return fmt.Errorf("invalid required free space: directory %q is named more than once", requirement.Dir)
		}
		seen[requirement.Dir] = true
	}
	return nil
}
