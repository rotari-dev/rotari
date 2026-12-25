package runlineage

// How a later run's job continues a job of the run being followed.
const (
	MatchedByOrigin = "origin"
	MatchedByName   = "name"
)

// LatestJob is one job of a run followed to the newest run that has it.
type LatestJob struct {
	Name        string `json:"name"`
	JobID       string `json:"job_id"`
	LatestRunID string `json:"latest_run_id"`
	LatestJobID string `json:"latest_job_id"`
	// Status is the job's resolved status in LatestRunID.
	Status  string `json:"status"`
	Carried bool   `json:"carried,omitempty"`
	// MatchedBy says how the job in LatestRunID continues the job:
	// MatchedByOrigin when retry, copy, or run's matching of an unchanged
	// definition recorded that it came from the job, MatchedByName when no
	// such origin ties it to the job but it has the job's name (or,
	// unnamed, its ID), and "" when no later run has the job.
	MatchedBy string `json:"matched_by,omitempty"`
	// FailedLater reports that a later run failed or blocked the job itself,
	// whatever newer runs carried on or did with it.
	FailedLater bool `json:"-"`
}

// LatestResult follows a run's jobs to the newest runs that have them.
type LatestResult struct {
	RunID string `json:"run_id"`
	// LatestRunID is the newest run that has any of the jobs: RunID when
	// no later run continues them.
	LatestRunID string `json:"latest_run_id"`
	// LaterRuns lists the later runs that continue any of the jobs, in
	// start order.
	LaterRuns []string `json:"later_runs"`
	// Counts tallies each job's status in its newest run.
	Counts Counts      `json:"counts"`
	Jobs   []LatestJob `json:"jobs"`
}

// Latest follows each job of start through later, the project's runs that
// started after it in start order, to the newest run that has it. A later
// job continues a job when its origin is the job or one of its followers.
// A later job that no origin ties to them continues the one job with the
// same name, or the same ID when unnamed, so a job added again under its
// name, or rerun from an older run, is followed too.
func Latest(start Run, later []Run) LatestResult {
	result := LatestResult{RunID: start.ID, LatestRunID: start.ID, LaterRuns: []string{}, Jobs: make([]LatestJob, 0, len(start.Jobs))}
	followers := make(map[string]int, len(start.Jobs))
	byKey := make(map[string]int, len(start.Jobs))
	remember := func(key string, index int) {
		if existing, ok := byKey[key]; ok && existing != index {
			byKey[key] = -1
			return
		}
		byKey[key] = index
	}
	for index, job := range start.Jobs {
		result.Jobs = append(result.Jobs, LatestJob{
			Name: displayName(job.Spec), JobID: job.Spec.ID, LatestRunID: start.ID, LatestJobID: job.Spec.ID,
			Status: job.Status, Carried: job.Carried,
		})
		followers[start.ID+"\x00"+job.Spec.ID] = index
		remember(jobKey(job.Spec), index)
	}
	for _, run := range later {
		// Origins are matched first, so a job the run continues by origin is
		// not also taken over by another job that reuses its name.
		matches := make(map[int]int, len(run.Jobs))
		matchedBy := make(map[int]string, len(run.Jobs))
		for position, job := range run.Jobs {
			if job.Origin == nil {
				continue
			}
			if followed, ok := followers[job.Origin.RunID+"\x00"+job.Origin.JobID]; ok {
				matches[position], matchedBy[position] = followed, MatchedByOrigin
			}
		}
		taken := make(map[int]bool, len(matches))
		for _, index := range matches {
			taken[index] = true
		}
		for position, job := range run.Jobs {
			if _, ok := matches[position]; ok {
				continue
			}
			if followed, ok := byKey[jobKey(job.Spec)]; ok && followed >= 0 && !taken[followed] {
				matches[position], matchedBy[position] = followed, MatchedByName
				taken[followed] = true
			}
		}
		for position, job := range run.Jobs {
			index, ok := matches[position]
			if !ok {
				continue
			}
			followers[run.ID+"\x00"+job.Spec.ID] = index
			remember(jobKey(job.Spec), index)
			latest := &result.Jobs[index]
			latest.LatestRunID, latest.LatestJobID = run.ID, job.Spec.ID
			latest.Status, latest.Carried, latest.MatchedBy = job.Status, job.Carried, matchedBy[position]
			if !job.Carried && (job.Status == StatusFailed || job.Status == StatusBlocked) {
				latest.FailedLater = true
			}
		}
		if len(matches) > 0 {
			result.LaterRuns = append(result.LaterRuns, run.ID)
			result.LatestRunID = run.ID
		}
	}
	for _, job := range result.Jobs {
		result.Counts.add(job.Status)
	}
	return result
}
