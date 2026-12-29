# Work log: HTCondor executor for pools with a shared filesystem

## 2026-12-29 12:36:51 +09:00 — `526e1940` Run jobs on HTCondor pools with a shared filesystem

- **Change:** a `condor` executor (`internal/executor/condor.go`): submit,
  poll, cancel, suspend, resume, and reattach through the `condor_*` commands,
  at the schedd recorded in `job.json`; `--condor-options`, `-concurrency`,
  `-submit-interval`, and `-submit-retry-limit`; pending limits, usage limits,
  CPU and GPU counts, diagnosis rules, `probe-hosts --hosts`, the Web UI's
  probe form, MCP, and the Python client. An attempt's command starts at most
  once (RUN-58). User guides, contracts, conformance tests with fake
  `condor_*` commands, the container test's `condor` case with its CI job, and
  a release note fragment follow.
- **Reason:** the user took the [plan](plan.md)'s recommendations and asked for
  every phase at once, leaving a real pool to whoever has one.
- **Plan impact:** options are submit commands only, not `condor_submit`
  arguments (C4), and `requirements` also forbids a second start (C2). The
  plan records what phase 0 found.
- **Found while testing:** when `periodic_remove` acted before rotari's own
  removal, the attempt recorded HTCondor's expression instead of the eviction
  or hold. `LastJobStatus` now tells them apart.
- **Validation:** on HTCondor 26.0.3, the `htcondor/mini` image run as one
  unprivileged user's pool of one machine: the `TestSchedulerContainer*` tests
  through a stand-in for `docker exec`, and by hand `suspend`, `resume`,
  `continue` after killing the coordinator, holds before and after the start,
  `cancel`, odd names and environment values, and a `probe-hosts` round. Every
  Go package's tests, `-race` on `cmd` and `internal`, `go vet`, the Web UI
  type check, the Python tests (150), the generators' checks, and pre-commit.
- **Not validated:** `scripts/scheduler-integration.sh condor` itself and its
  CI job, since Docker was not used; a pool of several hosts, differing
  `FILESYSTEM_DOMAIN`s, negotiated preemption, GPU slots, and other versions.
- **Remaining:** one array run, one eviction, and one `continue` on a real
  pool, before the guide drops its "not tested" note.
