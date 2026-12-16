# Work Log: Say Why a Submitted Job Is Waiting

## 2026-12-16 14:59:42 +09:00 — `fb9c650a` Record and classify scheduler wait reasons

- **Change:** `internal/executor` asks squeue for `%T|%r`
  (`parseSlurmQueueLine`) and reads PBS's `comment` from the `qstat -f` it
  already ran, joining wrapped lines (`parsePBSJobComment`); the reason is
  sanitized (`schedulerReasonText`: one line, control characters to spaces,
  200 runes, Slurm `None` dropped) and kept as `reason` in
  `scheduler_status.json` by `schedulerTracker.queried`, which replaces it
  only on an answered queue query. `SchedulerWaitKind` maps Slurm and PBS
  reasons to `model.WaitKind` (new `internal/model/wait.go`).
  `jobstatus.Attempt` exposes `SchedulerReason`/`SchedulerObservedAt`.
  `runview.WaitSnapshot.Reasons` now returns `Wait` values (reason text,
  kind, scheduler reason, observation time) and `Summary` adds counts by kind
  and each executor's occupied slots against its limit. `cmd/rotari`:
  `status`/`show --json` carry `wait` per job and `waits` per status run;
  human `status` groups one scheduler queue with its reasons; `show -j`
  appends `, observed TIME`. MCP and the Python client pass the JSON
  through. Contract CLI-44 and the `scheduler_status.json` note in
  `contracts/02`, `docs/INSPECT.md` (kind table and the 50-limit example),
  and the agent guide's `status --json` advice were updated.
- **Reason:** A user saw 21 of 50 Slurm jobs run and had to read `squeue` to
  tell rotari's limit from a busy partition; rotari recorded only `%T`, so
  every queued job read `Slurm queue (recorded)`. Plan decisions D1–D4 and
  the non-Web part of D5.
- **Plan impact:** D1 stores the reason at the snapshot's top level, not in
  the Slurm-only observation, and defers LSF (`pend_reason` may be missing on
  older LSF and would fail the state query). D2 added `scheduler_queue` for
  no recorded reason, maps `JobArrayTaskLimit` to `rotari_limit`, and per-job
  or minimum QOS limits to `scheduler_blocked`. The plan's claim that human
  `show -j` lacked the reason was wrong and was corrected.
- **Validation:** `go vet ./...`; `go test ./internal/... ./cmd/...` and
  `go test ./conformance/...` (all passed, under `taskset -c 0-5`);
  `go test -race` for `internal/executor`, `internal/runview`,
  `internal/jobstatus`, `cmd/rotari` (passed);
  `TestRunConcurrencyAndWaitReasons -v` passed with a fake squeue printing
  `PENDING|QOSMaxJobsPerUserLimit`. Not run: `npm run typecheck` and
  pre-commit (no TypeScript changed; both are broken on this machine), the
  full `scripts/check.sh` race run over every package, and any real Slurm or
  PBS cluster. After rebasing onto `6de7335e` (declared-output search),
  `go vet ./...` and `go test ./internal/... ./cmd/... ./conformance/...`
  passed again, except `internal/webui`, which hit the ten-minute package
  timeout in a JSDOM test under a load average near 25 and then passed alone
  (`-timeout 15m`, 408 s).
- **Remaining:** Web job list and job panel; LSF reasons.
