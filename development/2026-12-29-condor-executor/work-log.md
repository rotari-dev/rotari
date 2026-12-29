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

## 2026-12-29 13:53:46 +09:00 — Ask the schedd of a host without a domain as the default one

- **Change:** `condorScheddArguments` leaves out `-name` when the recorded
  schedd is this host's own bare hostname. RUN-58 and the user guide say so.
- **Reason:** the first CI run of `scripts/scheduler-integration.sh condor`
  ([Scheduler integration](https://github.com/rotari-dev/rotari/actions/runs/52446000008))
  failed three tests with `unknown host 8dca3e1f0d76`: the container's
  hostname has no domain. The private pool used before had a full hostname.
- **Plan impact:** jobs of a schedd with a bare hostname can be followed only
  from its own host (C6).
- **Validation:** with the private pool's schedd renamed to that hostname, the
  cancel test failed as in CI before the change, and it and the other two
  passed after it; the whole container suite passed on a pool with a bare
  hostname and the schedd `kamo@HOST`.
- **Remaining:** the CI job's result with this change.
