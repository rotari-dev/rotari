package jobstatus

import (
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// AttemptFacts is what one attempt of a job records about where and when it
// ran and how it ended, read from that attempt's own files only: the run's
// summary belongs to the latest attempt and is not used.
type AttemptFacts struct {
	ID string
	// Number counts the job's attempts in the run from 1.
	Number int
	// Hosts are the hosts the attempt's wrapper recorded, empty until it
	// started.
	Hosts []string
	// GPUs is the GPU count the attempt's wrapper recorded, nil when
	// unknown, and GPUsSource where the count came from (executor.GPUsFrom*).
	GPUs       *int
	GPUsSource string
	CPUs       *int
	CPUsSource string
	// NodeAtStart and NodeAtFinish are how busy the attempt's node was then
	// (executor.WrapperStatus), nil when not recorded.
	NodeAtStart  *model.NodeLoad
	NodeAtFinish *model.NodeLoad
	SubmittedAt  string
	StartedAt    string
	FinishedAt   string
	// Status is the attempt's display status, as an older attempt shows it.
	Status string
	// Result is the attempt's own outcome once it finished.
	Result  *model.JobResult
	Outcome Attempt
	// Label is the attempt's own label (ReadLabel), and LabelErr why its
	// label file cannot be read.
	Label    string
	LabelErr error
	// Source is the revision the attempt recorded as it was submitted
	// (state.LoadAttemptSource), nil when it recorded none, and SourceErr
	// why its file cannot be read.
	Source    *model.AttemptSource
	SourceErr error
	// Probes are the reports rotari probe saved in the attempt (ReadProbes),
	// and ProbesErr why its probes directory cannot be read.
	Probes    []AttemptProbe
	ProbesErr error
}

// ListAttempts reads every attempt of job in runDir, oldest first.
func ListAttempts(store state.Store, runDir string, job model.JobSpec) []AttemptFacts {
	ids := state.ListAttemptIDs(runDir, job.ID)
	facts := make([]AttemptFacts, 0, len(ids))
	for _, id := range ids {
		jobDir, err := state.SpecificAttemptJobDir(runDir, job.ID, id)
		if err != nil {
			continue
		}
		outcome := ReadAttempt(store, jobDir)
		fact := AttemptFacts{
			ID: id, Number: len(facts) + 1, Outcome: outcome,
			SubmittedAt: state.ReadAttemptTimestamp(jobDir, "submitted_at"),
			FinishedAt:  state.ReadAttemptTimestamp(jobDir, "finished_at"),
			Status:      ResolveJob(outcome, model.JobResult{}, false).DisplayStatus(job),
		}
		fact.Label, fact.LabelErr = ReadLabel(jobDir)
		if source, ok, err := state.LoadAttemptSource(jobDir); err != nil {
			fact.SourceErr = err
		} else if ok {
			fact.Source = &source
		}
		fact.Probes, fact.ProbesErr = ReadProbes(jobDir)
		if outcome.HasWrapper {
			fact.Hosts = outcome.Wrapper.Hosts
			fact.GPUs, fact.GPUsSource = outcome.Wrapper.GPUs, outcome.Wrapper.GPUsSource
			fact.CPUs, fact.CPUsSource = outcome.Wrapper.CPUs, outcome.Wrapper.CPUsSource
			fact.NodeAtStart, fact.NodeAtFinish = outcome.Wrapper.NodeAtStart, outcome.Wrapper.NodeAtFinish
			fact.StartedAt = outcome.Wrapper.StartedAt
			if fact.FinishedAt == "" && outcome.Finished() {
				fact.FinishedAt = outcome.Wrapper.FinishedAt
			}
		}
		if result, ok := outcome.Result(job); ok {
			result.AttemptID = id
			fact.Result = &result
		}
		facts = append(facts, fact)
	}
	return facts
}
