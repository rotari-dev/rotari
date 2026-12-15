package model

// dependencyIndex maps each value a dependency may name, once QueueToJobs
// has expanded stage, matrix, and array names, to the IDs of the jobs it
// stands for: a job's name, a plain job's ID, or an array's ID, which stands
// for all its tasks as the array's name does. A task's own ID is not a key
// (ValidateStageNames refuses one as a dependency), except as the name
// QueueToJobs gives an unnamed member of a stage. A name never equals
// another job's ID (ValidateStageNames), so each key has one reading.
type dependencyIndex map[string][]string

func newDependencyIndex(jobs []JobSpec) dependencyIndex {
	index := make(dependencyIndex, 2*len(jobs))
	add := func(key, id string) {
		index[key] = appendUnique(index[key], id)
	}
	for _, job := range jobs {
		if job.Name != "" {
			add(job.Name, job.ID)
		}
		if job.ArrayGroup != "" {
			add(job.ArrayGroup, job.ID)
		} else {
			add(job.ID, job.ID)
		}
	}
	return index
}

// resolve returns the IDs of the jobs references stand for, each once, and
// the references that stand for no job.
func (index dependencyIndex) resolve(references []string) (ids, unknown []string) {
	for _, reference := range references {
		matched, ok := index[reference]
		if !ok {
			unknown = append(unknown, reference)
			continue
		}
		for _, id := range matched {
			ids = appendUnique(ids, id)
		}
	}
	return ids, unknown
}

// ResolvePrerequisites sets each job's Prerequisites and
// FinishedPrerequisites from its DependsOn and DependsOnFinished, among jobs.
// QueueToJobs calls it; jobs built another way need it before anything
// follows their dependencies. A reference that stands for no job is left
// out; ValidateDependencies reports it.
func ResolvePrerequisites(jobs []JobSpec) {
	index := newDependencyIndex(jobs)
	for position := range jobs {
		jobs[position].Prerequisites, _ = index.resolve(jobs[position].DependsOn)
		jobs[position].FinishedPrerequisites, _ = index.resolve(jobs[position].DependsOnFinished)
	}
}

// AllPrerequisites returns the IDs in Prerequisites followed by those in
// FinishedPrerequisites.
func (job JobSpec) AllPrerequisites() []string {
	return concatNames(job.Prerequisites, job.FinishedPrerequisites)
}

// Label names the job for messages: its name, or its ID when it has none.
func (job JobSpec) Label() string {
	if job.Name != "" {
		return job.Name
	}
	return job.ID
}

// NameDependencyIDs returns references for display, each that is the ID of
// a named job among commands followed by the job's name, as in
// "a1b2c3d4e (prepare)". Other references are unchanged.
func NameDependencyIDs(references []string, commands []QueuedCommand) []string {
	if len(references) == 0 {
		return references
	}
	names := make(map[string]string, len(commands))
	for _, command := range commands {
		if command.Name != "" {
			names[command.ID] = command.Name
		}
	}
	named := make([]string, len(references))
	for index, reference := range references {
		named[index] = reference
		if name, ok := names[reference]; ok {
			named[index] = reference + " (" + name + ")"
		}
	}
	return named
}
