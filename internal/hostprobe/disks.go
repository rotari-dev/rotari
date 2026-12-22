package hostprobe

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// errUnsupported marks a fact this platform does not provide.
var errUnsupported = errors.New("not supported on this platform")

// WriteCheckPrefix starts the name of the file a write check creates, so a
// file left by a killed probe is recognizable.
const WriteCheckPrefix = ".rotari-probe-"

// FSStat is what statfs reports about a directory's file system.
type FSStat struct {
	Type       string
	FreeBytes  uint64
	TotalBytes uint64
	FreeInodes uint64
	ReadOnly   bool
}

// diskTarget is a directory to probe, why, and whether to write there.
type diskTarget struct {
	path  string
	roles []string
	write bool
}

// diskTargets lists the working directory, TMPDIR (or /tmp), each path, and
// each directory a requirement names, once each. Only directories that were
// named (paths and requirements) are write-checked.
func diskTargets(env Env, options Options) []diskTarget {
	var targets []diskTarget
	add := func(dir, role string, write bool) {
		dir = absolute(options.WorkingDirectory, dir)
		for index := range targets {
			if targets[index].path == dir {
				if !slices.Contains(targets[index].roles, role) {
					targets[index].roles = append(targets[index].roles, role)
				}
				targets[index].write = targets[index].write || write
				return
			}
		}
		targets = append(targets, diskTarget{path: dir, roles: []string{role}, write: write})
	}
	add(options.WorkingDirectory, RoleWorkingDirectory, false)
	tmp, ok := env.LookupEnv("TMPDIR")
	if !ok || tmp == "" {
		tmp = "/tmp"
	}
	add(tmp, RoleTMPDIR, false)
	for _, dir := range options.Paths {
		add(dir, RolePath, true)
	}
	for _, free := range options.Requirements.Free {
		add(free.Dir, RoleRequireFree, true)
	}
	for _, dir := range options.Requirements.Writable {
		add(dir, RoleRequireWritable, true)
	}
	return targets
}

// absolute reads dir against the working directory.
func absolute(workingDirectory, dir string) string {
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return filepath.Join(workingDirectory, dir)
}

func probeDisks(env Env, options Options, timeout time.Duration) []Disk {
	disks := []Disk{}
	for _, target := range diskTargets(env, options) {
		disks = append(disks, probeDisk(env, target, timeout))
	}
	return disks
}

func probeDisk(env Env, target diskTarget, timeout time.Duration) Disk {
	disk := Disk{Path: Sanitize(target.path), Roles: target.roles, Status: StatusOK}
	stat, timedOut, err := withTimeout(timeout, func() (FSStat, error) { return env.Statfs(target.path) })
	switch {
	case timedOut:
		disk.Status, disk.Detail = StatusTimedOut, fmt.Sprintf("no answer within %s", timeout)
	case errors.Is(err, fs.ErrNotExist):
		disk.Status, disk.Detail = StatusMissing, Sanitize(err.Error())
	case errors.Is(err, errUnsupported):
		disk.Status, disk.Detail = StatusUnsupported, err.Error()
	case err != nil:
		disk.Status, disk.Detail = StatusFailed, Sanitize(err.Error())
	default:
		disk.FSType = Sanitize(stat.Type)
		disk.FreeBytes, disk.TotalBytes, disk.FreeInodes = &stat.FreeBytes, &stat.TotalBytes, &stat.FreeInodes
		disk.ReadOnly = &stat.ReadOnly
	}
	if !target.write {
		return disk
	}
	disk.Write = &WriteCheck{Status: StatusOK}
	if disk.Status != StatusOK {
		// A directory that did not answer statfs would not answer a write
		// either; one that is missing cannot be written.
		disk.Write.Status, disk.Write.Detail = StatusSkipped, "the directory could not be read"
		return disk
	}
	_, timedOut, err = withTimeout(timeout, func() (struct{}, error) { return struct{}{}, env.WriteCheck(target.path) })
	switch {
	case timedOut:
		disk.Write.Status, disk.Write.Detail = StatusTimedOut, fmt.Sprintf("no answer within %s", timeout)
	case err != nil:
		disk.Write.Status, disk.Write.Detail = StatusFailed, Sanitize(err.Error())
	}
	return disk
}

// writeCheck creates, writes, syncs, and removes a small file in dir.
func writeCheck(dir string) error {
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	name := filepath.Join(dir, fmt.Sprintf("%s%d-%s", WriteCheckPrefix, os.Getpid(), hex.EncodeToString(suffix)))
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	_, writeErr := file.WriteString("rotari probe write check\n")
	syncErr := file.Sync()
	closeErr := file.Close()
	removeErr := os.Remove(name)
	switch {
	case writeErr != nil:
		return fmt.Errorf("write: %w", writeErr)
	case syncErr != nil:
		return fmt.Errorf("sync: %w", syncErr)
	case closeErr != nil:
		return fmt.Errorf("close: %w", closeErr)
	case removeErr != nil:
		return fmt.Errorf("remove: %w", removeErr)
	}
	return nil
}
