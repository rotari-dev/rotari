package state

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// AttemptProbesDirName is the directory under an attempt's job directory
// where rotari probe, run inside the attempt, saves its reports, one file
// each.
const AttemptProbesDirName = "probes"

// MaxAttemptProbes bounds how many probe reports an attempt keeps and a
// reader reads; MaxAttemptProbeBytes bounds each.
const (
	MaxAttemptProbes     = 20
	MaxAttemptProbeBytes = 256 << 10
)

// AttemptProbeFile is one saved probe report, or why it cannot be read.
type AttemptProbeFile struct {
	Name string
	Data []byte
	Err  error
}

// WriteAttemptProbe saves data, one probe report taken at the given time by
// process pid, in attemptDir's probes directory, and returns its path. The
// file is written under a temporary name and renamed, so a reader never sees
// part of it. attemptDir must be an attempt's job directory: one holding its
// command.json. An attempt keeps at most MaxAttemptProbes reports.
func WriteAttemptProbe(attemptDir string, at time.Time, pid int, data []byte) (string, error) {
	if err := ValidateStatePath(attemptDir); err != nil {
		return "", err
	}
	info, err := os.Stat(attemptDir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", attemptDir)
	}
	if _, err := os.Stat(filepath.Join(attemptDir, "command.json")); err != nil {
		return "", fmt.Errorf("%s is not an attempt directory: it holds no command.json", attemptDir)
	}
	if len(data) > MaxAttemptProbeBytes {
		return "", fmt.Errorf("the report is %d bytes, more than the %d an attempt keeps", len(data), MaxAttemptProbeBytes)
	}
	// Files and directories follow the attempt directory's privacy.
	directoryMode, fileMode := os.FileMode(0o755), os.FileMode(0o644)
	if info.Mode().Perm()&0o077 == 0 {
		directoryMode, fileMode = 0o700, 0o600
	}
	dir := filepath.Join(attemptDir, AttemptProbesDirName)
	if err := os.MkdirAll(dir, directoryMode); err != nil {
		return "", err
	}
	names, err := probeFileNames(dir)
	if err != nil {
		return "", err
	}
	if len(names) >= MaxAttemptProbes {
		return "", fmt.Errorf("the attempt already holds %d probe reports, the most it keeps", len(names))
	}
	path := filepath.Join(dir, at.UTC().Format("20060102T150405.000000000Z")+"-"+strconv.Itoa(pid)+".json")
	temporary, err := os.CreateTemp(dir, ".rotari-tmp-")
	if err != nil {
		return "", err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(fileMode); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return "", err
	}
	return path, nil
}

// ReadAttemptProbes reads the probe reports saved in attemptDir, oldest
// first: none when the attempt saved none. A file that cannot be read, or is
// larger than MaxAttemptProbeBytes, is listed with its error; files past
// MaxAttemptProbes are reported as one error entry.
func ReadAttemptProbes(attemptDir string) ([]AttemptProbeFile, error) {
	if err := ValidateStatePath(attemptDir); err != nil {
		return nil, err
	}
	dir := filepath.Join(attemptDir, AttemptProbesDirName)
	names, err := probeFileNames(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []AttemptProbeFile
	for index, name := range names {
		if index == MaxAttemptProbes {
			files = append(files, AttemptProbeFile{Name: name, Err: fmt.Errorf("%d more probe files than the %d an attempt keeps are not read", len(names)-index, MaxAttemptProbes)})
			break
		}
		data, err := readBounded(filepath.Join(dir, name), MaxAttemptProbeBytes)
		files = append(files, AttemptProbeFile{Name: name, Data: data, Err: err})
	}
	return files, nil
}

// probeFileNames lists the report files in dir in name order, which is the
// order they were taken in; temporary files are left out.
func probeFileNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".json") {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

func readBounded(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, limit)
	}
	return data, nil
}
