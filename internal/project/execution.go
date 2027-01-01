package project

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

type ExecutionAssessment struct {
	Stopped    int                       `json:"stopped"`
	Active     int                       `json:"active"`
	Unknown    int                       `json:"unknown"`
	Executions []model.RecoveryExecution `json:"executions"`
	// NeverSubmitted identifies expanded jobs with positive undispatched
	// evidence. It does not relax the separate recovery authorization.
	NeverSubmitted []string `json:"never_submitted,omitempty"`
}

const (
	recoveryEvidenceFileLimit    = 16 << 20
	recoveryEvidenceByteLimit    = 64 << 20
	recoveryEvidenceEntryLimit   = 100000
	recoveryObservationFreshness = 30 * time.Second
)

var recoveryEvidenceFiles = map[string]bool{
	"commands.json": true, "summary.json": true, "carried.json": true, state.RunCoordinatorOwnershipFileName: true,
	"context.json": true, "job.json": true, "command.json": true,
	"run_options.json": true, "environment.json": true, "environment.key": true, state.SavedEnvironmentFileName: true,
	"status": true, "status.json": true, "scheduler_status.json": true,
	"pid": true, "cancelled": true, "submitted_at": true, "finished_at": true,
	state.RunClientStatusFileName: true,
}

// RecoveryRevision fingerprints the selected run's lifecycle, ownership, and
// execution evidence for a preview/apply continuation workflow.
func RecoveryRevision(paths state.ProjectPaths, runID string) (string, error) {
	return recoveryRevision(paths, runID)
}

// recoveryRevision binds a preview to the selected lifecycle, ownership and
// execution evidence. Legacy projects additionally retain their project-wide
// revision; concurrent runs ignore unrelated queue and sibling changes.
func recoveryRevision(paths state.ProjectPaths, runID string) (string, error) {
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	if meta.Phase == model.ConcurrentProjectPhase {
		lifecycle, present := meta.Runs[runID]
		if err := json.NewEncoder(hash).Encode(struct {
			Format    string
			RunID     string
			Present   bool
			Lifecycle model.RunLifecycle
		}{meta.Phase, runID, present, lifecycle}); err != nil {
			return "", fmt.Errorf("fingerprint run lifecycle: %w", err)
		}
	} else {
		revision, err := Revision(paths)
		if err != nil {
			return "", err
		}
		hash.Write([]byte(revision))
	}
	lockPath, err := state.RunLockPath(paths, runID)
	if err != nil {
		return "", err
	}
	total := 0
	if err := hashRecoveryFile(hash, lockPath, &total); err != nil {
		return "", err
	}
	runIDs, err := recoveryRunIDs(paths, runID)
	if err != nil {
		return "", err
	}
	entries := 0
	for _, id := range runIDs {
		runDir, err := state.SafeJoin(paths.RunsDir, id)
		if err != nil {
			return "", err
		}
		_, _ = hash.Write([]byte("run:" + id + "\n"))
		if _, err := os.Lstat(runDir); errors.Is(err, os.ErrNotExist) {
			_, _ = hash.Write([]byte("missing-dir:" + filepath.ToSlash(runDir) + "\n"))
			continue
		} else if err != nil {
			return "", fmt.Errorf("fingerprint execution evidence: %w", err)
		}
		err = filepath.WalkDir(runDir, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			entries++
			if entries > recoveryEvidenceEntryLimit {
				return fmt.Errorf("recovery evidence exceeds the %d-entry limit", recoveryEvidenceEntryLimit)
			}
			rel, err := filepath.Rel(runDir, path)
			if err != nil {
				return err
			}
			if entry.IsDir() && rel == state.NoteDocumentsDirName {
				// Documents of the run's notes say nothing of its execution, and
				// one may be added at any time.
				return filepath.SkipDir
			}
			if entry.IsDir() {
				_, _ = hash.Write([]byte("dir:" + filepath.ToSlash(rel) + "\n"))
				return nil
			}
			if !recoveryEvidenceFiles[entry.Name()] {
				return nil
			}
			return hashRecoveryFile(hash, path, &total)
		})
		if err != nil {
			return "", fmt.Errorf("fingerprint execution evidence: %w", err)
		}
	}
	return hex.EncodeToString(hash.Sum(nil))[:16], nil
}

func recoveryRunIDs(paths state.ProjectPaths, runID string) ([]string, error) {
	runIDs := []string{runID}
	seen := map[string]bool{runID: true}
	for i := 0; i < len(runIDs); i++ {
		runDir, err := state.SafeJoin(paths.RunsDir, runIDs[i])
		if err != nil {
			return nil, err
		}
		files, err := state.LoadRunSnapshot(runDir)
		if err != nil {
			return nil, err
		}
		if files.CommandsErr != nil {
			continue
		}
		for _, job := range model.QueueToJobs(files.Commands.Commands) {
			origin := repairJobOrigin(files.Commands, job)
			if origin == nil {
				continue
			}
			if !state.IsValidPathElement(origin.RunID) {
				return nil, fmt.Errorf("invalid carried origin run ID %q", origin.RunID)
			}
			if !seen[origin.RunID] {
				seen[origin.RunID] = true
				runIDs = append(runIDs, origin.RunID)
			}
		}
	}
	sort.Strings(runIDs)
	return runIDs, nil
}

func hashRecoveryFile(hash interface{ Write([]byte) (int, error) }, path string, total *int) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		_, _ = hash.Write([]byte("missing:" + filepath.ToSlash(path) + "\n"))
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(data) > recoveryEvidenceFileLimit {
		return fmt.Errorf("%s exceeds the %d-byte recovery evidence limit", path, recoveryEvidenceFileLimit)
	}
	*total += len(data)
	if *total > recoveryEvidenceByteLimit {
		return fmt.Errorf("recovery evidence exceeds the %d-byte limit", recoveryEvidenceByteLimit)
	}
	_, _ = hash.Write([]byte("file:" + filepath.ToSlash(path) + "\n"))
	_, _ = hash.Write([]byte(fmt.Sprintf("%d\n", len(data))))
	_, _ = hash.Write(data)
	return nil
}

func expireStaleExecutionEvidence(executions []model.RecoveryExecution, now time.Time) {
	const staleReason = "execution observation is missing or older than 30 seconds and cannot authorize recovery"
	for i := range executions {
		observed, err := time.Parse(time.RFC3339Nano, executions[i].ObservedAt)
		if err == nil && now.Sub(observed) <= recoveryObservationFreshness && !observed.After(now) {
			continue
		}
		if executions[i].State == "active" {
			executions[i].PossiblyActive = true
		}
		executions[i].State = "unknown"
		executions[i].Conflict = executions[i].Conflict || executions[i].RecordedTerminal
		if !strings.Contains(executions[i].Reason, staleReason) {
			if executions[i].Reason != "" {
				executions[i].Reason += "; "
			}
			executions[i].Reason += staleReason
		}
	}
}

// AssessExecutions reads all relevant attempts, not only attempts that already
// have a command file or a final result. It never changes run or outcome files.
func AssessExecutions(paths state.ProjectPaths, runID string) (ExecutionAssessment, error) {
	return AssessExecutionsIn(paths, runID, nil)
}

// AssessExecutionsIn is AssessExecutions with the schedulers' commands run in
// environment, and found on its PATH, instead of this process's; nil is this
// process's.
func AssessExecutionsIn(paths state.ProjectPaths, runID string, environment []string) (ExecutionAssessment, error) {
	return assessExecutions(context.Background(), paths, runID, environment)
}

func AssessExecutionsContext(ctx context.Context, paths state.ProjectPaths, runID string) (ExecutionAssessment, error) {
	return assessExecutions(ctx, paths, runID, nil)
}

func assessExecutions(ctx context.Context, paths state.ProjectPaths, runID string, environment []string) (ExecutionAssessment, error) {
	assessment := ExecutionAssessment{Executions: []model.RecoveryExecution{}}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return assessment, err
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return assessment, err
	}
	for _, fileErr := range []error{files.SummaryErr, files.CarriedErr} {
		if fileErr != nil && !errors.Is(fileErr, os.ErrNotExist) {
			return assessment, fmt.Errorf("read execution outcome inventory: %w", fileErr)
		}
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	inventory := repairInventory{paths: paths, store: store, seen: make(map[string]bool), observationOnly: true, recorded: make(map[string]bool)}
	addUnknown := func(id, reason string) {
		inventory.executions = append(inventory.executions, model.RecoveryExecution{RunID: runID, JobID: id, Backend: "unknown", State: "unknown", Source: "inventory", Reason: reason, ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), Scope: "execution inventory is incomplete; no termination conclusion"})
	}
	if files.CommandsErr != nil {
		if !errors.Is(files.CommandsErr, os.ErrNotExist) {
			return assessment, fmt.Errorf("read execution command snapshot: %w", files.CommandsErr)
		}
		addUnknown("", "command snapshot is missing; execution inventory cannot be established")
	} else {
		results := jobstatus.RecordedResults(files)
		marks := model.QueueMarkedStatusByJobID(files.Commands)
		jobs := model.QueueToJobs(files.Commands.Commands)
		if len(jobs) == 0 {
			addUnknown("", "command snapshot has no expanded execution units")
		}
		seen := make(map[string]bool)
		for _, job := range jobs {
			if seen[job.ID] {
				addUnknown(job.ID, "command snapshot duplicates an execution unit")
				continue
			}
			seen[job.ID] = true
			result, recorded := results[job.ID]
			if recorded {
				inventory.recorded[runID+"/"+job.ID] = true
			}
			origin := repairJobOrigin(files.Commands, job)
			if !recorded {
				attemptID, dir, err := state.LatestAttempt(runDir, job.ID)
				if err != nil {
					return assessment, err
				}
				if origin == nil && attemptID == "" {
					if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
						assessment.NeverSubmitted = append(assessment.NeverSubmitted, job.ID)
						continue
					} else if err != nil {
						return assessment, fmt.Errorf("inspect undispatched job %s: %w", job.ID, err)
					}
				}
				attempt := jobstatus.ReadAttempt(store, dir)
				if origin == nil && attempt.Undispatched {
					assessment.NeverSubmitted = append(assessment.NeverSubmitted, job.ID)
				}
				result, _ = attempt.Result(job)
				result.ID, result.AttemptID = job.ID, attemptID
			}
			err := inventory.job(runID, job, result, origin, marks[job.ID], true, make(map[string]bool))
			if err != nil {
				var incomplete incompleteRepair
				if !errors.As(err, &incomplete) {
					return assessment, err
				}
				addUnknown(job.ID, incomplete.Error())
			}
		}
		if err := inventory.validateDirectories(runID, seen); err != nil {
			var incomplete incompleteRepair
			if !errors.As(err, &incomplete) {
				return assessment, err
			}
			addUnknown("", incomplete.Error())
		}
	}
	var toProbe []model.RecoveryExecution
	for _, execution := range inventory.executions {
		if execution.Source == "inventory" {
			assessment.Executions = append(assessment.Executions, execution)
		} else {
			toProbe = append(toProbe, execution)
		}
	}
	assessment.Executions = append(assessment.Executions, probeRecoveryExecutionsContext(ctx, store, paths, toProbe, environment)...)
	for _, execution := range assessment.Executions {
		switch execution.State {
		case "stopped":
			assessment.Stopped++
		case "active":
			assessment.Active++
		default:
			assessment.Unknown++
		}
	}
	return assessment, nil
}
