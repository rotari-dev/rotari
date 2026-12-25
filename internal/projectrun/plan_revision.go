package projectrun

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// ErrPlanChanged refuses a run whose plan differs from the preview whose
// revision it was given.
var ErrPlanChanged = errors.New("this run would execute other jobs than its preview")

// planRevisionSeparator joins the queue's revision and the plan's hash in a
// run preview's revision.
const planRevisionSeparator = "."

// queueGenerationSeparator joins the queue's revision and the generation of
// it that RunRevision.QueueOnly reports after a start took the earlier ones.
const queueGenerationSeparator = "-"

// RunRevision is what a run's --if-revision is compared with: the project's
// queue revision (project.QueueRevision) and the guarded starts the project
// has already accepted (RUN-49). Other runs of the project starting or
// ending change neither.
type RunRevision struct {
	// Queue is the queue's revision; QueueOnly is what `check` reports.
	Queue    string
	accepted map[string]model.AcceptedStart
	// tried are the guarded starts of the project's smoke runs. The smoke
	// project records them, at revisions of this project's previews.
	tried map[string]model.AcceptedStart
}

// LoadRunRevision reads the project's RunRevision. The caller holds the
// project's state lock; the smoke project's metadata is read without its
// own, so the two are never nested.
func LoadRunRevision(paths state.ProjectPaths) (RunRevision, error) {
	queue, err := project.QueueRevision(paths)
	if err != nil {
		return RunRevision{}, err
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return RunRevision{}, fmt.Errorf("failed to load metadata: %w", err)
	}
	smokePaths, err := state.ResolveProjectPaths(paths.BaseDir, paths.ProjectName+state.SmokeProjectSuffix)
	if err != nil {
		return RunRevision{}, err
	}
	smokeMeta, err := state.LoadMeta(smokePaths.MetaFile)
	if err != nil {
		return RunRevision{}, fmt.Errorf("failed to load metadata of project %q: %w", smokePaths.ProjectName, err)
	}
	return RunRevision{Queue: queue, accepted: meta.AcceptedStarts, tried: smokeMeta.AcceptedStarts}, nil
}

// Plan returns the revision a preview of planned reports: PlanRevision, or,
// when a guarded start, of the project or of a smoke run of it, has already
// been accepted with that revision, the next generation of it that has not.
// A fresh preview of a plan that an accepted start did not consume, such as
// a retry of a saved run or any smoke run, so names a new request rather
// than the accepted one, which a start with it would replay (RUN-49).
func (revision RunRevision) Plan(planned PlannedRun) string {
	return revision.next(planGenerations(revision.Queue, planned))
}

// QueueOnly returns the revision `check` reports as its queue_revision: the
// queue's, without a plan, or, when a guarded start has already been
// accepted with it, the next generation of it, as Plan does.
func (revision RunRevision) QueueOnly() string {
	return revision.next(queueGenerations(revision.Queue))
}

// planGenerations and queueGenerations give the revisions that Plan and
// QueueOnly report in turn, as starts take them.
func planGenerations(queueRevision string, planned PlannedRun) func(int) string {
	return func(generation int) string { return planRevision(queueRevision, planned, generation) }
}

func queueGenerations(queueRevision string) func(int) string {
	return func(generation int) string {
		if generation == 0 {
			return queueRevision
		}
		return queueRevision + queueGenerationSeparator + strconv.Itoa(generation)
	}
}

func (revision RunRevision) next(generations func(int) string) string {
	for generation := 0; ; generation++ {
		if candidate := generations(generation); !revision.taken(candidate) {
			return candidate
		}
	}
}

func (revision RunRevision) taken(candidate string) bool {
	_, accepted := revision.accepted[candidate]
	_, tried := revision.tried[candidate]
	return accepted || tried
}

// admits reports whether a start may take ifRevision of generations: it is
// the next one now or, when smoke runs have taken that since, was before
// them. The real run a smoke run starts comes at the revision that was
// tried, as does a repeated start of the smoke run.
func (revision RunRevision) admits(ifRevision string, generations func(int) string) bool {
	for generation := 0; ; generation++ {
		candidate := generations(generation)
		if candidate == ifRevision {
			_, accepted := revision.accepted[candidate]
			return !accepted
		}
		if !revision.taken(candidate) {
			return false
		}
	}
}

// PlanRevision is the revision a run preview reports, before any start was
// accepted with it: the queue's revision and, after a dot, a hash of the
// jobs the plan executes and carries, the carried results' origins and
// verdicts, any reused resubmit options and, when the plan depends on it,
// the run it builds from (see planDependsOnSource). Agent previews also
// bind execution settings and shared limits. A run given this revision
// starts only while these still hold, so a start whose options select other
// jobs than its preview fails instead of running them.
func PlanRevision(queueRevision string, planned PlannedRun) string {
	return planRevision(queueRevision, planned, 0)
}

// planDependsOnSource reports whether planned depends on the run it builds
// from beyond the queue: it copies that run's jobs, carries results, or
// selects jobs by earlier results or definitions. A plain run of the queue
// only matches its jobs' origins against the latest run, which another run
// of the project changes, and executes every job whichever run that is.
func planDependsOnSource(planned PlannedRun) bool {
	request := planned.Request
	return planned.SnapshotFromSource || len(planned.Plan.CarriedResults) > 0 || request.Selection != "" ||
		request.Filter.Changed || request.Filter.New || request.Filter.HasRunConditions()
}

func planRevision(queueRevision string, planned PlannedRun, generation int) string {
	executed := make([]string, 0, len(planned.Plan.Execute))
	for id, execute := range planned.Plan.Execute {
		if execute {
			executed = append(executed, id)
		}
	}
	carried := make([]string, 0, len(planned.Plan.CarriedResults))
	for id := range planned.Plan.CarriedResults {
		carried = append(carried, id)
	}
	sort.Strings(executed)
	sort.Strings(carried)
	source := ""
	if planDependsOnSource(planned) {
		source = planned.SourceRunID
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "source %s\nexecute %s\ncarry %s\n", source, strings.Join(executed, " "), strings.Join(carried, " "))
	for _, id := range carried {
		result := planned.Plan.CarriedResults[id]
		origin := planned.Plan.CarriedOrigins[id]
		if origin == nil {
			origin = planned.Queue.OriginOf(id)
		}
		var sourceRunID, sourceJobID string
		if origin != nil {
			sourceRunID, sourceJobID = origin.RunID, origin.JobID
		}
		fmt.Fprintf(hash, "carried-result %q %q %q %q %s %d %t %t\n",
			id, sourceRunID, sourceJobID, result.AttemptID, model.ResultStatus(result, true),
			result.ExitCode, result.OutcomeUnknown, result.Accepted)
	}
	for _, id := range executed {
		if options := planned.Plan.ResubmitOptions[id]; len(options) > 0 {
			fmt.Fprintf(hash, "resubmit %q %q\n", id, options)
		}
	}
	if planned.Request.OptionsRevision != "" {
		for _, limits := range planned.SharedLimits {
			fmt.Fprintf(hash, "%s %d %v %v\n", limits.Level, limits.Total, limits.Executors, limits.Tags)
		}
	}
	if generation > 0 {
		fmt.Fprintf(hash, "generation %d\n", generation)
	}
	revision := queueRevision + planRevisionSeparator + hex.EncodeToString(hash.Sum(nil))[:8]
	if options := planned.Request.OptionsRevision; options != "" {
		revision += planRevisionSeparator + options
	}
	return revision
}

// queuePart returns the queue's revision within a run's ifRevision: all of
// the queue revision `check` reports, or the part before the plan's hash.
func queuePart(ifRevision string) string {
	revision, _, _ := strings.Cut(ifRevision, planRevisionSeparator)
	return revision
}

// CheckRunPlanRevision refuses planned when ifRevision is a preview's revision
// with another plan. A revision without a plan, such as the queue revision
// `check` reports, guards only the queue, which CheckRunQueueRevision
// checked, whatever options the start has.
func CheckRunPlanRevision(ifRevision string, revision RunRevision, planned PlannedRun) error {
	if !strings.Contains(ifRevision, planRevisionSeparator) {
		return nil
	}
	if options := planned.Request.OptionsRevision; options != "" && !strings.HasSuffix(ifRevision, planRevisionSeparator+options) {
		return fmt.Errorf("%w or use different execution options; preview the run again", ErrPlanChanged)
	}
	if revision.admits(ifRevision, planGenerations(revision.Queue, planned)) {
		return nil
	}
	executed := make([]string, 0, len(planned.Plan.Execute))
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		if planned.Plan.Execute[job.ID] {
			label := job.ID
			if job.Name != "" {
				label += " " + job.Name
			}
			executed = append(executed, label)
		}
	}
	listed := executed
	if len(listed) > 10 {
		listed = listed[:10]
	}
	return fmt.Errorf("%w: it would execute %d job(s) (%s); preview it again with the same options and use that revision",
		ErrPlanChanged, len(executed), strings.Join(listed, ", "))
}

// CheckRunQueueRevision checks the queue part of a run's ifRevision under
// the state lock, before the run is planned, and returns the project's
// RunRevision; CheckRunPlanRevision checks the plan part after planning. A
// project revision, which edits take, is refused as such rather than
// compared, and so is a revision a guarded start was already accepted with.
func CheckRunQueueRevision(paths state.ProjectPaths, ifRevision string) (RunRevision, error) {
	revision, err := LoadRunRevision(paths)
	if err != nil {
		return RunRevision{}, err
	}
	if ifRevision == "" {
		return revision, nil
	}
	if accepted, ok := revision.accepted[ifRevision]; ok {
		// An asynchronous start with the same request replays the accepted
		// run before it is planned again; any other start would be a second
		// run from the same preview.
		return RunRevision{}, fmt.Errorf("%w: revision %s already started run %s; preview the run again to start another", project.ErrRevisionChanged, ifRevision, accepted.RunID)
	}
	planned := queuePart(ifRevision)
	if !project.IsQueueRevision(planned) {
		return RunRevision{}, fmt.Errorf("%w: %s is a project revision, which edits such as add and remove take; run and retry take the revision their own --dry-run prints, or the queue_revision check reports", project.ErrRevisionKind, ifRevision)
	}
	// A generation of the queue's own revision, without a plan.
	if planned == ifRevision && revision.admits(ifRevision, queueGenerations(revision.Queue)) {
		return revision, nil
	}
	if planned != revision.Queue {
		return RunRevision{}, fmt.Errorf("%w: the queue was planned on %s, now %s; preview the run again", project.ErrRevisionChanged, planned, revision.Queue)
	}
	return revision, nil
}

// StartAccepted reports whether a guarded start of paths' project was
// accepted with ifRevision. An asynchronous start repeated with it is for
// the supervisor to answer, which returns the accepted run or refuses other
// inputs (RUN-49): the queue or the runs it was planned from may have
// changed since, so a client must not plan it again first.
func StartAccepted(paths state.ProjectPaths, ifRevision string) (bool, error) {
	if ifRevision == "" {
		return false, nil
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return false, fmt.Errorf("failed to load metadata of project %q: %w", paths.ProjectName, err)
	}
	_, accepted := meta.AcceptedStarts[ifRevision]
	return accepted, nil
}
