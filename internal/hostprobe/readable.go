package hostprobe

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"
)

// ReadCheck is whether one path a requirement names can be read.
type ReadCheck struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

func probeReadable(env Env, options Options, timeout time.Duration) []ReadCheck {
	var checks []ReadCheck
	for _, given := range options.Requirements.Readable {
		path := absolute(options.WorkingDirectory, given)
		check := ReadCheck{Path: Sanitize(path), Status: StatusOK}
		_, timedOut, err := withTimeout(timeout, func() (struct{}, error) { return struct{}{}, env.ReadCheck(path) })
		switch {
		case timedOut:
			check.Status, check.Detail = StatusTimedOut, fmt.Sprintf("no answer within %s", timeout)
		case errors.Is(err, fs.ErrNotExist):
			check.Status, check.Detail = StatusMissing, Sanitize(err.Error())
		case err != nil:
			check.Status, check.Detail = StatusFailed, Sanitize(err.Error())
		}
		checks = append(checks, check)
	}
	return checks
}

// readCheck tests path as a job's wrapper tests its --require-readable
// paths: readable, and for a directory also searchable.
func readCheck(path string) error {
	const readable, searchable = 0x4, 0x1
	if err := syscall.Access(path, readable); err != nil {
		return &fs.PathError{Op: "read", Path: path, Err: err}
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := syscall.Access(path, searchable); err != nil {
			return &fs.PathError{Op: "search", Path: path, Err: err}
		}
	}
	return nil
}

// verdict is the outcome of requiring given, the check's path as given.
func (check ReadCheck) verdict(given string) Verdict {
	verdict := Verdict{Kind: RequireReadable, Path: Sanitize(given)}
	switch check.Status {
	case StatusOK:
		verdict.Have, verdict.Met = "readable", true
	case StatusMissing:
		verdict.Have = "missing: " + check.Detail
	case StatusTimedOut:
		verdict.Have = "timed out: " + check.Detail
	default:
		verdict.Have = "not readable: " + check.Detail
	}
	return verdict
}

// Unreadable is a report of paths, absolute ones, that a job found not
// readable at the time at without a probe, as its wrapper's own check does,
// so that StillUnmet asks for them until a probe reads them.
func Unreadable(at time.Time, paths []string) Probed {
	probed := Probed{Report: Report{SchemaVersion: SchemaVersion, ProbedAt: at, Requirements: []Verdict{}}}
	for _, path := range paths {
		probed.Report.Requirements = append(probed.Report.Requirements, ReadCheck{Path: path, Status: StatusFailed}.verdict(path))
	}
	return probed
}
