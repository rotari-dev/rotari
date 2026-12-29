package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type SchedulerJob struct {
	Name         string `json:"name"`
	JobID        string `json:"job_id"`
	EndsAt       string `json:"ends_at,omitempty"`
	EndTimeError string `json:"end_time_error,omitempty"`
}

// DetectSchedulerJob reads the allocation enclosing the coordinator, not the
// executor selected for its jobs. JOB_ID alone is not specific to SGE.
func DetectSchedulerJob(getenv func(string) string) *SchedulerJob {
	for _, scheduler := range []struct{ name, variable string }{
		{"Slurm", "SLURM_JOB_ID"}, {"PBS", "PBS_JOBID"}, {"LSF", "LSB_JOBID"}, {"SGE", "JOB_ID"},
	} {
		id := strings.TrimSpace(getenv(scheduler.variable))
		if id == "" || scheduler.name == "SGE" && strings.TrimSpace(getenv("SGE_ROOT")) == "" {
			continue
		}
		job := &SchedulerJob{Name: scheduler.name, JobID: id}
		if scheduler.name == "Slurm" {
			if value := strings.TrimSpace(getenv("SLURM_JOB_END_TIME")); value != "" {
				end, err := strconv.ParseInt(value, 10, 64)
				endsAt := time.Unix(end, 0).UTC()
				if err != nil || end <= 0 || endsAt.Year() > 9999 {
					job.EndTimeError = fmt.Sprintf("invalid SLURM_JOB_END_TIME %q; end time unknown", value)
				} else {
					job.EndsAt = endsAt.Format(time.RFC3339)
				}
			}
		}
		return job
	}
	// HTCondor names the job's slot in a variable, but its ID only in a file.
	if strings.TrimSpace(getenv("_CONDOR_JOB_AD")) != "" {
		slot := strings.TrimSpace(getenv("_CONDOR_SLOT"))
		if slot == "" {
			slot = "an unnamed slot"
		}
		return &SchedulerJob{Name: "HTCondor", JobID: "in " + slot}
	}
	return nil
}

func (job *SchedulerJob) Label() string {
	if job == nil {
		return ""
	}
	label := job.Name + " job " + job.JobID
	if job.EndsAt != "" {
		label += " (ends " + FormatDisplayTimestamp(job.EndsAt) + ")"
	} else if job.EndTimeError != "" {
		label += " (" + job.EndTimeError + ")"
	}
	return label
}

func (job *SchedulerJob) Warnings() []string {
	if job == nil {
		return nil
	}
	return []string{"this run's coordinator starts inside " + job.Label() +
		"; it stops when that job ends, and unsubmitted jobs stay pending in the run. Start the run from a login node, or give the job time for the whole run."}
}

// CoordinatorStop records a received signal, not proof of process death or
// of the scheduler's reason for sending it.
type CoordinatorStop struct {
	StoppedBy string        `json:"stopped_by"`
	At        string        `json:"at"`
	Host      string        `json:"host"`
	Scheduler *SchedulerJob `json:"scheduler,omitempty"`
}

type RunInterruption struct {
	Stop *CoordinatorStop `json:"stop,omitempty"`
	// Crash is the first line of the Go runtime's crash report that ends the
	// coordinator's log, with its signal line, when no stop was recorded.
	Crash          string `json:"crash,omitempty"`
	NeverSubmitted *int   `json:"never_submitted,omitempty"`
	Running        *int   `json:"running,omitempty"`
	Unknown        *int   `json:"unknown,omitempty"`
	Message        string `json:"message"`
	Recovery       string `json:"recovery"`
}
