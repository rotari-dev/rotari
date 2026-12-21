# Work log: Safe retries and experiment recovery

## 2026-12-21 07:21:23 +09:00 — `6c8a687a` Recover the selected result and replay a lost reply

- **Change:** `change -r` and `remove -r` rebuild origins from settled
  results. CLI and MCP previews identify the producing attempts and bind
  them to the revision. A command replacement mixed with edits needs `--`.
  Guarded async starts record the request and run ID across completion.
- **Reason:** E-671 and E-687 carried older failures despite the correct
  counts. An unquoted option could also replace a command. A lost start
  reply should not make the next chat guess whether to submit again.
- **Plan impact:** phases 1 and 2 and the request-replay part of phase 3.
  The operator verified the pre-cancellation successes and withdrew the
  lineage report; no change to `lineage --latest`.
- **Validation:** the pre-fix reproduction carried exit 137 instead of 0;
  replay initially failed on a stale revision. The new binary tests passed,
  as did `go test ./conformance/...`, `scripts/check.sh` (including race),
  pre-commit and the release note check. Rechecked the CLI/MCP replay,
  queue race, concurrent snapshot (plain, array and matrix), cancellation,
  listener restart, local takeover and unknown-execution tests after
  incorporating the independent supervisor reply fix. All passed.
- **Remaining:** the repository and available session history contain the
  E-735 report but not the two requests, revisions or scheduler IDs. Neither
  the named session directory nor the sibling experiment's session directory
  was available here. Do not classify it as a replay. A listener restart
  alone preserved the run locally; that does not reproduce the site's
  service manager stopping a process group.

## 2026-12-21 07:59:11 +09:00 — `9a1104ea` Hand off an evaluation without repeating it

- **Change:** `rotari experiment` previews one explicit goal and accepts a
  reviewed plan with its revision. `internal/experiment` checks the files
  and summary; `projectrun` and the supervisor reserve missing evaluations
  through open accepted plans. Ordinary run selection, the next queue and
  historical verdicts stay separate. Added RUN-50/51, CLI and agent
  guidance, generated CLI metadata, and binary and evidence tests.
- **Reason:** a second chat may have no receipt to replay. It needs to
  distinguish a verified result from an outstanding evaluation or a
  conflicting writer without blocking unrelated work.
- **Plan impact:** phase 3 covers independent requests in the same project
  through the opt-in phase 4 pilot. An operator still reviews each apply;
  there is no unattended controller or project-wide exclusion.
- **Validation:** `TestGuardedStartSurvivesLostSchedulerReply` counted
  one fake Slurm submission across two clients, a discarded response,
  coordinator loss before native ID publication, refused takeover and
  replay. `TestExperimentRecovery` produced identical previews for a
  synthetic 13-target goal: nine reuse, two monitor, one evaluate and
  one hold. Only `eval-11` executed on apply, once even after replay.
  Changed limits, reservations, checkpoint, summary and approval were
  refused. A matching ordinary output glob blocked only the overlapping
  target. Recovery initially exposed an incomplete fake scheduler probe;
  with ID-bearing responses and a wait for reattachment, takeover and
  cancellation kept the submission count unchanged. Both binary tests
  and `TestEvaluationEvidence` passed twice. Affected packages,
  `go test ./conformance`, pre-commit, generated reference and metadata
  checks, Ruff and `scripts/check.sh` (vet, Web type check, release notes,
  all Go packages and race) passed. Python: 89 passed with the built CLI.
- **Remaining:** obtain the original E-735 requests and service restart
  records. Compare the validator with real evaluation outputs and review
  site policy including R-53/R-54 before automation. The isolated tests
  did not exercise a real Slurm cluster or use GPUs. Ordinary starts and
  writers outside the project are not fenced by these reservations.

## 2026-12-21 08:56:22 +09:00 — `1feac63d` Keep recovery on the ordinary retry path

- **Change:** removed the unreleased `experiment` command, validator,
  reservations and approval path, including supervisor and saved-plan
  fields. Removed the pilot tests, RUN-50/51, user and agent instructions
  and unreleased announcement. Regenerated CLI and Python metadata.
- **Reason:** the pilot required evaluation-only jobs, known digests and a
  custom summary. The synthetic trial did not establish that operators or
  agents would save work by adopting that format.
- **Plan impact:** withdrew phase 4 and its phase 3 reservations. Retained
  retry provenance, explicit command edits, guarded async replay and the
  independent lost-scheduler-reply test for RUN-49 and ADOPT-5.
- **Validation:** the binary rejected `experiment` as an unknown subcommand.
  Help, guide and schema no longer advertise it. The focused CLI/MCP tests,
  affected packages, `go test ./conformance`, pre-commit and `scripts/check.sh`
  (including race) passed. Python: 89 passed with the rebuilt CLI. Ruff,
  regenerated metadata comparison, reference checks and a strict MkDocs
  build in an isolated Python 3.12 environment passed.
- **Remaining:** independent starts can still overlap. The original E-735
  requests and site restart records remain unavailable.

## 2026-12-21 10:30:56 +09:00 — `32c8c907` Spot a retry another session already started

- **Change:** `projectrun` compares selected source run/job pairs with
  active runs' accepted execution lists and checks each matching job's
  final result. CLI and MCP previews and starts identify the other run and
  the source jobs. Updated the recovery and agent guides and added RUN-52.
- **Reason:** two sessions can independently retry the same failure. An
  identical command alone is not evidence of a duplicate, and output
  declarations should not be necessary to notice one.
- **Plan impact:** phase 3 now distinguishes a replay (return the existing
  run) from an independent overlapping start (warn, but allow it). No new
  saved state or reservation is required.
- **Validation:** before the change, the CLI preview and concurrent starts
  reported no overlap. Focused tests passed for both MCP profiles, plain
  jobs, arrays, matrices, carried results, pending retries and guarded
  replay. An isolated Python client trial confirmed the warning appeared
  only during the overlap, including a synchronous retry after `change -r`
  and an async JSON receipt. Package tests, `go test ./conformance`, release
  notes and pre-commit passed. The first race run failed only the known
  [coordinator notification deadline test](../ISSUES.md); its isolated
  rerun and the complete `scripts/check.sh` rerun passed. Rechecked focused
  tests and documentation links on the concurrent README merge.
- **Remaining:** this is a warning, not a lock. The original E-735 source
  IDs are still unknown; the local trial does not reconstruct that incident.

## 2026-12-21 13:21:08 +09:00 — `1020d7a4` Warn about a rerun an interrupted run may still be running

- **Change:** RUN-52's overlap check also reads interrupted runs that are
  not unlocked. A matching job counts unless it has a final result or
  `jobstatus` reports `Attempt.Undispatched`. The warning says the run may
  still be rerunning the jobs and names `rotari continue -r RUN --dry-run`.
  Updated RUN-52, the recovery, MCP and agent guides, ARCHITECTURE and the
  unreleased overlapping-reruns fragment.
- **Reason:** in a review on the same day, the operator chose to cover the
  coordinator-loss case: an interrupted run's jobs can keep running in the
  scheduler, and a second session retrying the same source job only saw
  the generic unresolved-run warning.
- **Plan impact:** phase 3's independent-start warning now covers active
  and interrupted runs. Still a warning, not a lock; plan revision and
  selection are unchanged.
- **Validation:** `TestRetryWarnsAboutAnInterruptedRerunInCLIAndMCP` kills
  the coordinator with SIGKILL while the rerun's job runs, then checks
  CLI text and JSON previews, the MCP CLI profile, and MCP preview and
  start. It failed on `3b606d15` with no warning and passed after the
  change. The unit test covers a final task, a dispatched unfinished task
  and a never-dispatched pending task. `scripts/check.sh` (vet, Web type
  check, release notes, all Go packages including conformance, race)
  passed before the rebase onto `c6c3bf08`; the README status-table
  conflict with RUN-53 was resolved by keeping both rows' updates, then
  the focused package and conformance tests passed again.
- **Remaining:** the warning does not probe schedulers, so a job of an
  interrupted run that has already ended outside rotari is still named
  until the run is continued or unlocked. Simultaneous starts that plan
  before either is accepted were not examined.
