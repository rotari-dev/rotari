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
