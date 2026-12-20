// Package experiment checks the evidence for independent evaluation targets.
// Its decisions are not attempt results and never change recorded verdicts.
package experiment

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/pathglob"
	"github.com/rotari-dev/rotari/internal/state"
)

const (
	Reuse    = "reuse"
	Monitor  = "monitor"
	Evaluate = "evaluate"
	Hold     = "hold"
)

type Goal struct {
	SourceRunID string   `json:"source_run_id"`
	Targets     []Target `json:"targets"`
}

type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type Target struct {
	Name       string `json:"target"`
	JobID      string `json:"job_id"`
	Input      File   `json:"input"`
	Checkpoint File   `json:"checkpoint"`
	Evaluation File   `json:"evaluation"`
	Summary    string `json:"summary"`
}

type identity struct {
	Name       string `json:"target"`
	Input      string `json:"input_sha256"`
	Checkpoint string `json:"checkpoint_sha256"`
	Evaluation string `json:"evaluation_sha256"`
}

func (t Target) identity() identity {
	return identity{t.Name, t.Input.SHA256, t.Checkpoint.SHA256, t.Evaluation.SHA256}
}

type Row struct {
	Target
	Decision       string `json:"decision"`
	Reason         string `json:"reason"`
	RunID          string `json:"run_id,omitempty"`
	AttemptID      string `json:"attempt_id,omitempty"`
	SummarySHA256  string `json:"summary_sha256,omitempty"`
	ObservedSHA256 string `json:"observed_sha256,omitempty"`
	Executor       string `json:"executor"`
	Memory         string `json:"memory,omitempty"`
}

type Plan struct {
	SchemaVersion int      `json:"schema_version"`
	Validator     string   `json:"validator"`
	Project       string   `json:"project"`
	SourceRunID   string   `json:"source_run_id"`
	Revision      string   `json:"revision"`
	RunID         string   `json:"run_id,omitempty"`
	Satisfied     bool     `json:"satisfied"`
	Rows          []Row    `json:"rows"`
	Warnings      []string `json:"warnings,omitempty"`
}

type Request struct {
	GoalPath string `json:"goal_path"`
	Approved *Plan  `json:"approved,omitempty"`
}

func (p Plan) NeedsRun() bool {
	return slices.ContainsFunc(p.Rows, func(row Row) bool { return row.Decision == Evaluate })
}

// Summarize names a single run to follow only when it accounts for all
// outstanding work. A hold is not a completed goal.
func (p *Plan) Summarize() {
	p.Satisfied, p.RunID = true, ""
	for _, row := range p.Rows {
		if row.Decision == Reuse {
			continue
		}
		p.Satisfied = false
		if row.Decision != Monitor || p.RunID != "" && p.RunID != row.RunID {
			p.RunID = ""
			return
		}
		p.RunID = row.RunID
	}
}

// Check also compares the reviewed rows: editing the preview must not turn
// an approval of one set of evaluations into approval of another.
func (p Plan) Check(approved Plan, revision string) error {
	if revision == "" || approved.Revision != revision {
		return errors.New("experiment needs --if-revision from the approved JSON preview")
	}
	if p.SchemaVersion == approved.SchemaVersion && p.Revision == revision && p.Validator == approved.Validator && p.Project == approved.Project &&
		p.RunID == approved.RunID && p.Satisfied == approved.Satisfied &&
		p.SourceRunID == approved.SourceRunID && slices.Equal(p.Rows, approved.Rows) && slices.Equal(p.Warnings, approved.Warnings) {
		return nil
	}
	var changes []string
	for i, row := range p.Rows {
		if i >= len(approved.Rows) || approved.Rows[i] != row {
			changes = append(changes, fmt.Sprintf("%q: %s (%s)", row.Name, row.Decision, row.Reason))
		}
	}
	for _, row := range approved.Rows[min(len(p.Rows), len(approved.Rows)):] {
		changes = append(changes, fmt.Sprintf("%q: removed", row.Name))
	}
	if len(changes) == 0 {
		changes = append(changes, "project, source, policy or execution settings")
	}
	return fmt.Errorf("experiment changed since approval; preview again: %s", strings.Join(changes, "; "))
}

func readJSON(path string, dst any) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return fmt.Errorf("experiment JSON must be a regular file of at most 16 MiB: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("unexpected data after JSON in %s", path)
	}
	return nil
}

func ReadApproval(path string) (*Plan, error) {
	var plan Plan
	if err := readJSON(path, &plan); err != nil {
		return nil, err
	}
	if plan.SchemaVersion != 1 || plan.Revision == "" || len(plan.Rows) == 0 {
		return nil, errors.New("expected a version 1 experiment JSON preview with a revision and rows")
	}
	return &plan, nil
}

func ReadGoal(path string) (Goal, error) {
	var goal Goal
	if err := readJSON(path, &goal); err != nil {
		return Goal{}, err
	}
	if !state.IsValidPathElement(goal.SourceRunID) || goal.SourceRunID == "latest" || len(goal.Targets) == 0 {
		return Goal{}, errors.New("an experiment needs an exact source_run_id and at least one target")
	}
	names, jobs, outputs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, t := range goal.Targets {
		if strings.TrimSpace(t.Name) == "" || !state.IsValidPathElement(t.JobID) ||
			names[t.Name] || jobs[t.JobID] || outputs[t.Summary] {
			return Goal{}, fmt.Errorf("target %q needs a unique target, job_id and summary", t.Name)
		}
		names[t.Name], jobs[t.JobID], outputs[t.Summary] = true, true, true
		if !filepath.IsAbs(t.Summary) || filepath.Clean(t.Summary) != t.Summary ||
			pathglob.HasMeta(t.Summary) || strings.ContainsAny(t.Summary, `\$`) {
			return Goal{}, fmt.Errorf("target %q needs a literal absolute summary path", t.Name)
		}
		parent, err := filepath.EvalSymlinks(filepath.Dir(t.Summary))
		if err != nil {
			return Goal{}, fmt.Errorf("target %q summary directory: %w", t.Name, err)
		}
		if parent != filepath.Dir(t.Summary) {
			return Goal{}, fmt.Errorf("target %q needs a canonical summary directory", t.Name)
		}
		for _, file := range []File{t.Input, t.Checkpoint, t.Evaluation} {
			hash, err := hex.DecodeString(file.SHA256)
			if !filepath.IsAbs(file.Path) || err != nil || len(hash) != sha256.Size || strings.ToLower(file.SHA256) != file.SHA256 {
				return Goal{}, fmt.Errorf("target %q: input, checkpoint and evaluation each need an absolute path and lowercase SHA-256", t.Name)
			}
		}
	}
	return goal, nil
}

// Reservation describes a writer from an open run, including one whose
// coordinator was lost. An ordinary job has no declared evaluation identity.
type Reservation struct {
	Target
	RunID       string
	Interrupted bool
}

// Hash large checkpoints once per invocation, outside the project lock.
// Decide checks that the files still identify those observations under lock.
type Evidence map[string]observation

type observation struct {
	info   os.FileInfo
	digest string
}

func Inspect(goalPath string) (Evidence, error) {
	goal, err := ReadGoal(goalPath)
	if err != nil {
		return nil, err
	}
	evidence := make(Evidence)
	for _, target := range goal.Targets {
		for _, file := range []File{target.Input, target.Checkpoint, target.Evaluation} {
			if _, ok := evidence[file.Path]; ok {
				continue
			}
			info, err := os.Stat(file.Path)
			if errors.Is(err, os.ErrNotExist) {
				evidence[file.Path] = observation{}
				continue
			}
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("expected a regular evidence file: %s", file.Path)
			}
			digest, err := fileDigest(file.Path)
			if err != nil {
				return nil, err
			}
			evidence[file.Path] = observation{info, digest}
		}
	}
	return evidence, nil
}

func (t Target) Decide(active []Reservation, evidence Evidence) (Row, error) {
	row := Row{Target: t, Decision: Hold}
	for i, file := range []File{t.Input, t.Checkpoint, t.Evaluation} {
		name := [...]string{"input", "checkpoint", "evaluation"}[i]
		seen, ok := evidence[file.Path]
		now, err := os.Stat(file.Path)
		if errors.Is(err, os.ErrNotExist) && ok && seen.info == nil {
			row.Reason = name + " missing"
			return row, nil
		}
		if err != nil {
			return Row{}, err
		}
		if !ok || seen.info == nil || !os.SameFile(now, seen.info) ||
			now.Size() != seen.info.Size() || !now.ModTime().Equal(seen.info.ModTime()) {
			return Row{}, fmt.Errorf("%s changed during inspection; preview again", name)
		}
		if seen.digest != file.SHA256 {
			row.Reason, row.ObservedSHA256 = name+" digest mismatch", seen.digest
			return row, nil
		}
	}
	for _, work := range active {
		same := t.identity() == work.identity()
		if !same && t.Summary != work.Summary && t.JobID != work.JobID {
			continue
		}
		row.RunID = work.RunID
		switch {
		case work.Interrupted:
			row.Reason = "interrupted writer; reconcile the original run"
		case !same || t.Summary != work.Summary:
			row.Reason = "conflicting active work or output"
		default:
			row.Decision, row.Reason = Monitor, "matching evaluation already reserved"
			continue
		}
		row.Decision = Hold
		return row, nil
	}
	if row.Decision == Monitor {
		return row, nil
	}
	info, err := os.Lstat(t.Summary)
	if errors.Is(err, os.ErrNotExist) {
		row.Decision, row.Reason = Evaluate, "verified inputs; summary missing"
		return row, nil
	}
	if err != nil {
		return Row{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		row.Reason = "summary is not a regular file of at most 1 MiB"
		return row, nil
	}
	data, err := os.ReadFile(t.Summary)
	if err != nil {
		return Row{}, err
	}
	row.SummarySHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	var summary struct {
		identity
		Complete  bool     `json:"complete"`
		Score     *float64 `json:"score"`
		AttemptID string   `json:"attempt_id"`
	}
	if err := json.Unmarshal(data, &summary); err != nil || !summary.Complete || summary.Score == nil {
		row.Reason = "invalid or incomplete summary"
		return row, nil
	}
	if summary.identity != t.identity() {
		row.Reason = "summary identity mismatch"
		return row, nil
	}
	if summary.AttemptID != "" {
		attempt, err := state.DecodeAttemptID(summary.AttemptID)
		if err != nil {
			row.Reason = "invalid summary attempt ID"
			return row, nil
		}
		row.RunID, row.AttemptID = attempt.RunID, summary.AttemptID
	}
	row.Decision, row.Reason = Reuse, "verified complete evaluation"
	return row, nil
}

func fileDigest(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
