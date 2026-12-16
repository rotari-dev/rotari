package executor

import (
	"strings"
	"time"
	"unicode"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

type SchedulerStatus struct {
	State string `json:"state"`
	// Reason is the scheduler's latest reason for not starting the job, from
	// the queue query that reported State: Slurm's %r or PBS's comment.
	Reason    string               `json:"reason,omitempty"`
	UpdatedAt string               `json:"updated_at"`
	Slurm     *model.SlurmEvidence `json:"slurm,omitempty"`
}

// schedulerReasonLimit bounds a recorded reason in runes. Slurm's reasons are
// single words; PBS comments are sentences.
const schedulerReasonLimit = 200

// schedulerReasonText makes a scheduler's reason, which is outside text, one
// line: control characters become spaces, runs of space collapse, and long
// text is cut. Slurm's "None" for a job with no reason is "".
func schedulerReasonText(text string) string {
	text = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)), " ")
	if text == "None" || text == "(null)" {
		return ""
	}
	if runes := []rune(text); len(runes) > schedulerReasonLimit {
		text = string(runes[:schedulerReasonLimit]) + "…"
	}
	return text
}

func WriteSchedulerStatus(store state.Store, jobDir, value string, now time.Time) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return
	}
	status := readSchedulerSnapshot(store, jobDir)
	status.State = value
	writeSchedulerSnapshot(store, jobDir, status, now)
}

func writeSchedulerSnapshot(store state.Store, jobDir string, status SchedulerStatus, now time.Time) {
	path, err := state.ValidatedStateFile(jobDir, "scheduler_status.json")
	if err != nil {
		return
	}
	status.UpdatedAt = now.UTC().Format(time.RFC3339)
	_ = store.WriteJSON(path, status)
}

func LoadSchedulerStatus(store state.Store, jobDir string) string {
	return readSchedulerSnapshot(store, jobDir).State
}

func readSchedulerSnapshot(store state.Store, jobDir string) SchedulerStatus {
	path, err := state.ValidatedStateFile(jobDir, "scheduler_status.json")
	if err != nil {
		return SchedulerStatus{}
	}
	var status SchedulerStatus
	if store.ReadJSON(path, &status) != nil {
		return SchedulerStatus{}
	}
	status.State = strings.ToLower(strings.TrimSpace(status.State))
	status.Reason = schedulerReasonText(status.Reason)
	return status
}

// ReadSchedulerSnapshot reads only saved observations. Immediately after
// submission, and on older runs, the Slurm ID may be in job.json alone.
func ReadSchedulerSnapshot(store state.Store, jobDir string) SchedulerStatus {
	status := readSchedulerSnapshot(store, jobDir)
	if status.Slurm == nil {
		path, err := state.ValidatedStateFile(jobDir, "job.json")
		if err == nil {
			var metadata struct {
				JobID string `json:"slurm_job_id"`
			}
			if store.ReadJSON(path, &metadata) == nil && metadata.JobID != "" {
				status.Slurm = &model.SlurmEvidence{JobID: metadata.JobID}
			}
		}
	}
	return status
}

// schedulerTracker keeps the short query history and the current snapshot.
// Slurm also records which observation came from which command.
type schedulerTracker struct {
	*schedulerEventLog
	dir      string
	snapshot SchedulerStatus
}

// queried records one query's answer. Only an answered queue query replaces
// the reason, so a failed query keeps the last one with the last state.
func (t *schedulerTracker) queried(query, value, reason string, err error, active bool) {
	t.observe(query, value, err)
	if query == "queue" && err == nil {
		t.snapshot.Reason = reason
	}
	evidence := t.snapshot.Slurm
	if evidence == nil {
		if active {
			writeSchedulerSnapshot(t.store, t.dir, SchedulerStatus{State: value, Reason: t.snapshot.Reason}, t.now())
		}
		return
	}
	observation := model.SchedulerObservation{State: value}
	switch {
	case err != nil:
		observation.State, observation.Error = "unavailable", limitSchedulerEventText(err.Error())
	case value == "":
		observation.State = "missing"
	}
	slot := &evidence.Squeue
	if query == "accounting" {
		slot = &evidence.Sacct
	}
	if !active && *slot != nil && **slot == observation && (value == "" || t.snapshot.State == value) {
		return
	}
	*slot = &observation
	if value != "" {
		t.snapshot.State = value
	}
	writeSchedulerSnapshot(t.store, t.dir, t.snapshot, t.now())
}

func (t *schedulerTracker) finish(source string, result model.JobResult) model.JobResult {
	if source == "cancel_marker" {
		t.snapshot.State = model.StatusCancelled
		if t.snapshot.Slurm != nil {
			t.snapshot.Slurm.Source = source
		}
		writeSchedulerSnapshot(t.store, t.dir, t.snapshot, t.now())
	}
	if evidence := t.snapshot.Slurm; evidence != nil {
		result.Slurm = evidence
		switch source {
		case "wrapper":
			evidence.WrapperExitCode = &result.ExitCode
			evidence.Source = source
			writeSchedulerSnapshot(t.store, t.dir, t.snapshot, t.now())
		case "accounting":
			evidence.Source = "sacct"
			writeSchedulerSnapshot(t.store, t.dir, t.snapshot, t.now())
		case "queue":
			evidence.Source = "squeue"
			writeSchedulerSnapshot(t.store, t.dir, t.snapshot, t.now())
			t.write(SchedulerEvent{Query: "result", State: source, Error: limitSchedulerEventText(result.Error)})
			return result
		case "unavailable":
			result.OutcomeUnknown = true
			t.snapshot.State = model.StatusUnknown
			writeSchedulerSnapshot(t.store, t.dir, t.snapshot, t.now())
			t.write(SchedulerEvent{Query: "result", State: source, Error: limitSchedulerEventText(result.Error)})
			return result
		}
	}
	t.result(source, result.ExitCode, result.Error)
	return result
}

func SchedulerStateTerminal(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "finished", "completed", "complete", "success", "succeeded", "failed", "cancelled", "canceled", "timeout", "out_of_memory", "oom", "unknown", "boot_fail", "deadline", "node_fail", "preempted":
		return true
	default:
		return false
	}
}

func SchedulerStateExitCode(value string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "completed", "complete", "success", "succeeded", "finished":
		return 0, true
	case "failed", "cancelled", "canceled", "timeout", "out_of_memory", "oom", "unknown", "boot_fail", "deadline", "node_fail", "preempted":
		return 1, true
	default:
		return 0, false
	}
}
