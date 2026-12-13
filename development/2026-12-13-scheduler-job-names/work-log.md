# Work log: Name Single Scheduler Jobs After the Rotari Job

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-13 22:31 +09:00 — `d6a11caf` Name single scheduler jobs after the job

The plan itself was committed earlier as `de908b1e`, with D1–D4 open; the
user accepted all four recommendations on 2026-12-13.

- **Change:** `schedulerJobName`
  (`internal/executor/scheduler_shared.go`) names a job with its own name
  `JOB_NAME (rotari show ATTEMPT_ID)`. When that would pass 96 bytes, the
  name is shortened at a UTF-8 boundary and marked with `...`, and the
  attempt suffix is kept. A job without a name, or whose name is its job ID,
  keeps `rotari show ATTEMPT_ID (COMMAND)`. The new `schedulerNameOf`
  replaces control characters with `_`. `schedulerArrayName` now uses the
  same replacement, so native array names change only for names with
  control characters. `pbsJobName` (`pbs.go`) uses the job name instead of
  the ID when there is one. `sgeJobName` (`sge.go`) prefixes `r_` to a name
  starting with a digit, within the 96 bytes. LSF needed no change:
  `lsfJobName` already replaces `[ ]`. New unit tests in
  `internal/executor/scheduler_job_name_test.go` cover named and unnamed
  jobs, a job named by its ID, an array task submitted alone, control
  characters, LSF brackets, SGE (including a digit start and a 200-digit
  name), PBS named and unnamed, and a long multibyte name. `docs/EXECUTORS.md`
  describes the new form, the unchanged unnamed form, a wider `squeue`
  format, the PBS and SGE rules, the `-J` / `-N` executor-option override,
  and the change from earlier versions. The plan's status and validation
  note were updated.
- **Reason:** plan decisions D1 (name first, attempt kept), D3 (PBS), and
  D4 (SGE digit start). D2 left native arrays as they were. The control
  character replacement was not in the plan: job names may hold any text,
  and it is now passed to schedulers for every named job.
- **Plan impact:** the plan is implemented. No contract row was added: the
  name is seen only through a scheduler, not through the binary or Web API.
- **Validation:** `go test ./internal/executor` passed. Its first run failed
  on a wrong expectation in the new test (PBS keeps 8 characters of the
  name after `rotari-`, not 9), which was corrected. `go vet ./...` and
  `go test -timeout 15m ./...` (pinned to 8 CPUs) passed. The existing
  Slurm, LSF, and SGE submission tests, which use unnamed jobs, pass
  unchanged. `scripts/check.sh` was not run as a whole: its `npm run
  typecheck` step fails here because `tsc` is not installed, and this change
  touches no TypeScript. The scheduler integration workflow against real
  Slurm, LSF, PBS, and SGE was not run; its jobs are unnamed, so it would
  not exercise the new form anyway.
- **Remaining:** a run against a real scheduler with a named job, for
  example by the user on their Slurm cluster, to see the name in `squeue`.
