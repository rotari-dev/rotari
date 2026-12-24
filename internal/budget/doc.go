// Package budget limits how much a project, a state directory, or everything
// under a master directory may use: GPU-hours, CPU core-hours, wall time, and
// attempts, in all or in a rolling window. It parses the `[budget.LEVEL]`
// config tables, measures attempts as `rotari usage` does, decides whether a
// job may start, and keeps the use of deleted runs.
package budget
