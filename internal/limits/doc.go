// Package limits owns the concurrency limits runs share: the global,
// basedir, and project tables of the `[concurrency]` config section, where
// each may be set, and each level's record of the attempts it counts.
//
// Every level has the same keys: total, executor kinds, batch, and tag.KEY.
// A level above the run may be set only in config files every run it
// counts reads: the global level in the global config, the basedir level
// there or in the basedir config, the project level there or in the
// project config. The nearest file wins key by key. The run level, which
// may be set anywhere, is counted by the run's dispatcher, not here.
//
// A level is counted in one record directory: the global level in
// `<masterdir>/limits/`, the basedir level in `<basedir>/limits/`, the
// project level in `<basedir>/projects/<project>/limits/`. Every run that
// had a level's limits when it started keeps one entry file there for each
// of its attempts that was submitted, or is being submitted, and has not
// ended. A run checks and registers under the levels' flock locks, widest
// first, so two runs cannot both take a level's last slot.
//
// The record is bookkeeping, never authority for job state. Entries of a
// coordinator that stopped stay counted, since its scheduler jobs may still
// run, until their attempt records a terminal status, their run is
// summarized or removed (seen from the host that registered them, since
// another host may not see the run directory), or `rotari unlock` recovers
// the run. The package knows nothing of the CLI, the Web UI, or executors.
package limits
