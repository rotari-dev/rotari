# Work log: Hosts and Times per Attempt

## 2026-12-09 05:11 — `90a09e4f` Show each attempt's own hosts and times

- **Change:** `jobstatus.ListAttempts` reads each attempt's facts from its
  own files (number, hosts and start from the wrapper's `status.json`,
  `submitted_at`, `finished_at`, its own result). `show JOB` replaces the
  bare `Attempts:` list with a table (`#`, attempt with the latest/selected
  marks, hosts, started, finished, status with a failure's exit code and
  kinds) and prints `Hosts:` for an older attempt from its own status file.
  `show --json` gains `attempts` (oldest first); `web.Attempt` gains
  `attempt_number`, `hosts`, and `started_at` (`/api/run`, newest first),
  and the Web attempt menu shows "#N id on hosts". Failure groups gained
  `hosts` (`runlineage.HostCount`; each job counted once per distinct host,
  most first) in text (`hosts: gpu12 ×5, …`, five at most), JSON, and the Web
  failure causes. `jobs --format %h` and `hosts` in `jobs --json`. Contract
  RES-31, CLI-4 extended, SEL-11's start-time rule stated. Docs: INSPECT
  (attempt table, `%h`), RECOVERING ("Finding a faulty node"), generated CLI
  reference and Python CLI.
- **Reason:** plan changes 1-4.
- **Plan impact:** the plan said the wrapper already records `started_at`;
  it did only while running: the finished status overwrote it. The wrapper
  now keeps the start in its finished record. As a consequence the
  `--filter-started-*` facts read the wrapper's start for finished attempts
  too (as `AttemptAttributes` already intended), and the conformance cases
  that damaged `submitted_at` now damage `started_at`, plus one case for
  older records without a start. An attempt with no recorded start shows
  `-`, not its submission time. The "elapsed" column of the plan was left
  out: start and finish are both in the row. The recipe in RECOVERING uses
  `copy --failed --filter-host` and `change --all --executor-option`,
  because `change` cannot select by host; the
  [resubmit](../2026-12-09-cancel-and-resubmit/plan.md) work will shorten it.
- **Validation:** `go test ./internal/... ./cmd/...` passed;
  `go test ./conformance/...` passed after raising the `show one job`
  read bound for `stat attempt` from 3 to 4 (the table reads the shown
  attempt's facts once more) and updating the damaged-start cases;
  new `TestEveryAttemptNamesItsOwnHosts`; the faulty-node recipe was run by
  hand against a fresh basedir.
- **Remaining:** none for this plan.
