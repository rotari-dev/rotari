package jobstatus

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rotari-dev/rotari/internal/artifact"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// Artifacts returns the artifact candidates recorded for the attempt that
// origin names under runsDir. A job carried into origin's run is read from
// the attempt that produced its result, as FilterJob reads it. ok is false
// when that attempt has no record, as in state written before discovery
// existed or for an attempt that never started: discovery information is
// unavailable, which does not mean the job had no associated files. A record
// that exists but cannot be read, or a carry that cannot be followed to it,
// is an error.
func Artifacts(store state.Store, runsDir string, origin model.JobOrigin) (record artifact.Record, ok bool, err error) {
	attemptDir, _, err := locateAttempt(runsDir, origin, 0)
	if err != nil || attemptDir == "" {
		return artifact.Record{}, false, err
	}
	return readArtifacts(store, attemptDir)
}

func readArtifacts(store state.Store, attemptDir string) (record artifact.Record, ok bool, err error) {
	path := filepath.Join(attemptDir, state.ArtifactsFileName)
	if err := store.ReadJSON(path, &record); errors.Is(err, os.ErrNotExist) {
		return artifact.Record{}, false, nil
	} else if err != nil {
		return artifact.Record{}, false, fmt.Errorf("%s: %w", path, err)
	}
	return record, true, nil
}

// Types an ArtifactEntry observes at its path on the viewing host.
const (
	ArtifactFile      = "file"
	ArtifactDirectory = "directory"
	ArtifactOther     = "other"
	ArtifactMissing   = "missing"
	// ArtifactUnknown is a relative path with an unknown or ambiguous base.
	ArtifactUnknown = "unknown"
)

// ArtifactListing is an attempt's artifact candidates as the CLI, JSON, and
// Web UI show them.
type ArtifactListing struct {
	// Recorded is false when the attempt has no record: discovery
	// information is unavailable, unlike a record with no candidates.
	Recorded bool `json:"recorded"`
	// Error is why the attempt's record could not be read; Recorded is then
	// false, though the attempt may have one.
	Error   string `json:"error,omitempty"`
	Version int    `json:"version,omitempty"`
	// WorkingDirectory is the directory relative references were resolved
	// on, when the record names it.
	WorkingDirectory string `json:"working_directory,omitempty"`
	// WorkingDirectoryType is what the viewing host finds at an absolute
	// WorkingDirectory now, as Type is for an entry.
	WorkingDirectoryType string                `json:"working_directory_type,omitempty"`
	Entries              []ArtifactEntry       `json:"entries,omitempty"`
	Diagnostics          []artifact.Diagnostic `json:"diagnostics,omitempty"`
	// Written is the files the attempt wrote in its run's watched
	// directories, when the run watched any; it is independent of the
	// candidates above.
	Written *WrittenListing `json:"written,omitempty"`
}

// WrittenListing is the files an attempt wrote in its run's watched
// directories (run --watch-dir), each with what the viewing host finds at
// it now, and the other jobs' attempts that wrote some of them.
type WrittenListing struct {
	Entries []WrittenEntry `json:"entries"`
	// LimitReached means the wrapper stopped listing at state.WrittenLimit
	// files.
	LimitReached           bool                   `json:"limit_reached,omitempty"`
	Overlaps               []model.WrittenOverlap `json:"overlaps,omitempty"`
	OverlapsOmitted        int                    `json:"overlaps_omitted,omitempty"`
	MissingWritten         []string               `json:"missing_written,omitempty"`
	RequiredWrittenMissing []string               `json:"required_written_missing,omitempty"`
	// Error is why the listing, or the comparison with other attempts,
	// failed.
	Error string `json:"error,omitempty"`
}

// WrittenEntry is one file an attempt wrote. Overlaps indexes the
// listing's Overlaps that name it.
type WrittenEntry struct {
	Path        string `json:"path"`
	DisplayPath string `json:"display_path"`
	Type        string `json:"type"`
	Overlaps    []int  `json:"overlaps,omitempty"`
}

// ArtifactEntry is one candidate with what the viewing host finds at its
// path now. A missing path may exist on another host, such as an SSH job's.
type ArtifactEntry struct {
	Path string `json:"path"`
	// DisplayPath is Path relative to the listing's working directory when
	// under it, and Path otherwise.
	DisplayPath string `json:"display_path"`
	Basis       string `json:"basis"`
	Type        string `json:"type"`
	// Origin is a one-line account of where the candidate was found.
	Origin  string            `json:"origin"`
	Sources []artifact.Source `json:"sources"`
}

// ListArtifacts returns the listing of the attempt origin names, read like
// Artifacts, with each path observed now. It follows symlinks and never
// opens a path.
func ListArtifacts(store state.Store, runsDir string, origin model.JobOrigin) ArtifactListing {
	attemptDir, _, err := locateAttempt(runsDir, origin, 0)
	if err != nil {
		return ArtifactListing{Error: err.Error()}
	}
	if attemptDir == "" {
		return ArtifactListing{}
	}
	record, ok, err := readArtifacts(store, attemptDir)
	if err != nil {
		return ArtifactListing{Error: err.Error()}
	}
	if !ok {
		return ArtifactListing{Written: listWritten(store, attemptDir, "")}
	}
	listing := ArtifactListing{Recorded: true, Version: record.Version, WorkingDirectory: record.WorkingDirectory, Diagnostics: record.Diagnostics,
		Written: listWritten(store, attemptDir, record.WorkingDirectory)}
	if filepath.IsAbs(record.WorkingDirectory) {
		listing.WorkingDirectoryType = observeArtifact(artifact.Candidate{Path: record.WorkingDirectory, Basis: artifact.BasisAbsolute})
	}
	loadCommand := sync.OnceValue(func() []string {
		var job model.JobSpec
		if err := store.ReadJSON(filepath.Join(attemptDir, "command.json"), &job); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				listing.Diagnostics = append(listing.Diagnostics, artifact.Diagnostic{Source: "command.json", Message: err.Error()})
			}
			return nil
		}
		return job.Command
	})
	for _, candidate := range record.Candidates {
		entry := ArtifactEntry{
			Path: candidate.Path, DisplayPath: displayArtifactPath(record.WorkingDirectory, candidate.Path),
			Basis: candidate.Basis, Type: observeArtifact(candidate),
			Origin: artifact.Describe(candidate.Sources), Sources: candidate.Sources,
		}
		if entry.Type == ArtifactMissing {
			listing.checkScriptArgument(&entry, candidate.ScriptRelativePath(record.WorkingDirectory, loadCommand))
		}
		listing.Entries = append(listing.Entries, entry)
	}
	return listing
}

func (listing *ArtifactListing) checkScriptArgument(entry *ArtifactEntry, other string) {
	if other == "" || other == entry.Path {
		return
	}
	info, err := os.Stat(other)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			listing.Diagnostics = append(listing.Diagnostics, artifact.Diagnostic{Source: other, Message: err.Error()})
		}
		return
	}
	if info.Mode().IsRegular() {
		entry.Type = ArtifactUnknown
		entry.Origin += "; possible script-relative file: " + displayArtifactPath(listing.WorkingDirectory, other)
	}
}

func observeArtifact(candidate artifact.Candidate) string {
	if candidate.Basis == artifact.BasisUnresolved {
		return ArtifactUnknown
	}
	info, err := os.Stat(candidate.Path)
	switch {
	case err != nil:
		return ArtifactMissing
	case info.Mode().IsRegular():
		return ArtifactFile
	case info.IsDir():
		return ArtifactDirectory
	}
	return ArtifactOther
}

// displayArtifactPath writes a path under the working directory relative to
// it, and any other path as it is.
func displayArtifactPath(workingDirectory, path string) string {
	if workingDirectory == "" || !filepath.IsAbs(path) {
		return path
	}
	relative, err := filepath.Rel(workingDirectory, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return relative
}

// listWritten reads an attempt's written files and saved warnings, returning
// nil only when neither a listing nor a warning is available.
func listWritten(store state.Store, attemptDir, workingDirectory string) *WrittenListing {
	paths, limitReached, ok, listingErr := written.ReadListing(filepath.Join(attemptDir, state.WrittenFileName))
	listing := &WrittenListing{Entries: make([]WrittenEntry, 0, len(paths)), LimitReached: limitReached}
	var result model.JobResult
	resultErr := store.ReadJSON(filepath.Join(attemptDir, state.FinalResultFileName), &result)
	if resultErr == nil {
		listing.Overlaps, listing.Error, listing.MissingWritten = result.WrittenOverlaps, result.WrittenError, result.MissingWritten
		listing.OverlapsOmitted = result.WrittenOverlapsOmitted
		listing.RequiredWrittenMissing = result.RequiredWrittenMissing
	} else if !errors.Is(resultErr, os.ErrNotExist) {
		listing.Error = resultErr.Error()
	}
	var outputCheck model.OutputCheck
	err := store.ReadJSON(filepath.Join(attemptDir, model.OutputCheckFileName), &outputCheck)
	if errors.Is(err, os.ErrNotExist) && errors.Is(resultErr, os.ErrNotExist) && searchedDeclaredOutputs(attemptDir) {
		// A run whose coordinator stopped left the attempt unjudged;
		// ReadAttempt judges it as the run would have.
		if judged := ReadAttempt(store, attemptDir).outputCheck; judged != nil {
			outputCheck, err = *judged, nil
		}
	}
	if err == nil {
		listing.MissingWritten = append([]string(nil), outputCheck.MissingExpected...)
		listing.RequiredWrittenMissing = append([]string(nil), outputCheck.MissingRequired...)
		if outputCheck.Error != "" {
			listing.Error = outputCheck.Error
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		if listing.Error != "" {
			listing.Error += "; "
		}
		listing.Error += err.Error()
	}
	if listingErr != nil {
		if listing.Error != "" {
			listing.Error += "; "
		}
		listing.Error += listingErr.Error()
	}
	if !ok && listing.Error == "" && len(listing.MissingWritten) == 0 && len(listing.RequiredWrittenMissing) == 0 {
		return nil
	}
	named := map[string][]int{}
	for index, overlap := range listing.Overlaps {
		for _, path := range overlap.Paths {
			named[path] = append(named[path], index)
		}
	}
	for _, path := range paths {
		listing.Entries = append(listing.Entries, WrittenEntry{Path: path, DisplayPath: displayArtifactPath(workingDirectory, path),
			Type: observeArtifact(artifact.Candidate{Path: path, Basis: artifact.BasisAbsolute}), Overlaps: named[path]})
	}
	return listing
}
