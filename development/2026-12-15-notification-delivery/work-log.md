# Work log: Notification Delivery

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-15 18:28 +09:00 — `15bbb325` Move notification delivery into internal/notifydelivery

The user decided D1, D2, D2b, and D4 on 2026-12-15 (recorded in the plan).

- **Change:** D1. `cmd/rotari/notify_command.go`, `webhook.go`,
  `webhook_batch.go`, and the interrupted-run delivery in
  `coordinator_stop.go` move into the new `internal/notifydelivery`
  (`command.go`, `webhook.go`, `webhook_format.go`, `settings.go`,
  `manager.go`, `interrupted.go`); `cmd/rotari` keeps one
  `runNotifications` manager. Tests move with the code;
  `TestWebhookURLVariableMatchesDelivery` keeps the environment's literal
  variable name in step. `docs/ARCHITECTURE.md` gains the package row and
  graph edge; contract links point at the new paths.
- **Reason:** delivery must be reachable from a detached child and from
  `internal/runwatch`, not only from the command package.
- **Plan impact:** none; D1 as decided.
- **Validation:** `go build ./...`, `go vet ./...`;
  `go test ./internal/notifydelivery/ ./internal/doclinks/ ./internal/archtest/`
  passed; `go test ./cmd/rotari/` passed except jsdom tests that needed
  `NODE_PATH` (environment only; they passed in later runs with it set).
- **Remaining:** D2, D2b, D4.

## 2026-12-15 19:02 +09:00 — `9338d85d` Deliver run notifications from a masterdir coordinator list without waiting

- **Change:**
  - D2b: `internal/runwatch/coordinators.go` (list in
    `<masterdir>/coordinators/`, `Register`/`Remove`, `Claim` with O_EXCL
    files in `<run-id>.d/`, per-host `seen-*.json` observations, per-host
    `check-*` stamp written by rename, `Due`) and `check.go` (`Checker`:
    same host and PID namespace settle death by PID and start time, then
    inspect under the state read lock and report `run.interrupted`; other
    hosts report `run.unresponsive` after 6 minutes without heartbeat
    movement by the reader's clock and `run.responsive` when it moves).
    `projectrun.Runner.ListsCoordinator` marks the context
    (`coordinator.listed`) and registration rides on the existing
    `RegisterRun` hook, so `lifecycle.go` is unchanged. `cmd/rotari/
    coordinator_check.go` checks at start of every command except `__*`,
    completion, help, version, and commands inside a job; `rotari web` and
    both MCP server forms check every 30 s. `jobs`, `runs`, and `projects`
    no longer inspect projects; unlisted (older) runs keep the per-project
    reader detection.
  - D2: `internal/notifydelivery/detach.go` starts `rotari __notify` in its
    own session with the event on stdin; readers never wait.
  - D4: snapshot redaction (`notification.Redact`), private copy
    `notifications.private.toml` (0600), Web `/api/config?run_id=` and the
    static export redact snapshots; command log names the program only,
    output bounded to 256 KiB per run and the log rotated past 1 MiB;
    environment drops `ROTARI_WEB_AUTH_TOKEN` and `ROTARI_WEBHOOK_URL`;
    timeout over 10 minutes and NUL in argv rejected; webhook errors drop
    the URL; Web save rule moves to `notification.ApplyCommandSave`.
  - Warnings go through `notifydelivery.Warn` (run's `notify-command.log`
    plus stderr or `server.log`), the single point the run-journal work can
    redirect.
  - Messages: `run.unresponsive` says the coordinator's death is not
    established and names `ssh HOST ps -p PID` and the scheduler's job
    query (job ID restricted to a safe character set); the agent guide says
    not to unlock or resubmit on it alone.
  - Contracts NOT-4, NOT-6, NOT-8 changed; NOT-9, NOT-10, NOT-11 added;
    `contracts/README.md`, `docs/NOTIFICATIONS.md`, `docs/SECURITY.md`,
    `docs/MCP.md`, `docs/ARCHITECTURE.md` updated.
  - Tests: runwatch `TestCheckerReportsADeadLocalCoordinatorOnce`,
    `TestCheckerReportsAnUnresponsiveRemoteCoordinatorPerOccurrence`,
    `TestDueRateLimitsChecksPerHost`, `TestCheckerReportsAnUnreadableEntry`,
    `TestClaimAfterRemovalIsNotListed`; notification
    `TestRedactKeepsSettingsButNotSecrets`, `TestCommandSettingsLimits`,
    `TestApplyCommandSave`; notifydelivery
    `TestRunCommandWithholdsSecretsAndBoundsItsLog`,
    `TestLoadRunSettingsReadsThePrivateCopy`; conformance
    `TestKilledCoordinatorIsReportedOnceAcrossCheckers`,
    `TestReaderDoesNotWaitForTheNotificationCommand`,
    `TestJobsAndCommandLoopsDoNotCheckTheCoordinatorList`,
    `TestOtherHostCoordinatorGoesUnresponsiveThenResponsive`,
    `TestMCPServersReportKilledCoordinators` (stdio and `--listen`), and
    rewritten `TestReaderReportsKilledCoordinatorOnce` and extended
    `TestWebSetsButNeverRevealsTheNotificationCommand`.
- **Reason:** the five ISSUES items on synchronous, per-log, leaking, and
  unseen notification delivery and on `jobs` inspecting every project.
- **Plan impact:** per-host first-seen records live beside the entry
  (`seen-<hostkey>.json`) rather than inside it, so concurrent hosts do not
  lose each other's updates; recorded in the plan's implementation notes.
- **Validation:** all under `taskset -c 20-23 nice -n 19`, `-p 4`:
  `go test ./conformance/ ./conformance/02-lifecycle/ ./conformance/04-coordination/ ./conformance/05-web/`
  passed except one assertion in
  `TestWebSetsButNeverRevealsTheNotificationCommand` that looked for
  `<redacted>` in JSON (escaped as `<`); fixed and rerun: passed.
  `go test ./cmd/rotari/ ./conformance/03-interfaces/ ./internal/...`
  (with `NODE_PATH`): 56 packages passed. `go vet` on cmd, internal, and
  conformance passed; `gofmt` clean on changed files. Fail-before on a
  scratch workspace at `b112dd76` with the new tests copied in:
  `TestReaderReportsKilledCoordinatorOnce` (run, status, add),
  `TestKilledCoordinatorIsReportedOnceAcrossCheckers`,
  `TestReaderDoesNotWaitForTheNotificationCommand` (waited 20 s),
  `TestJobsAndCommandLoopsDoNotCheckTheCoordinatorList`, and
  `TestWebSetsButNeverRevealsTheNotificationCommand` (argv and URL in the
  snapshot) all failed.
- **Remaining:** browser tests were not run here. Delivery warnings still go
  to `notify-command.log`/stderr/`server.log` until the run-journal track
  points `Warn` at the journal. The `rotari bug-report` check was not run.

## 2026-12-15 20:55 +09:00 — Fix two races in the coordinator list found by CI

- **Found by:** [Go CI](https://github.com/rotari-dev/rotari/actions/runs/49524644945)
  and [Scheduler integration](https://github.com/rotari-dev/rotari/actions/runs/49524645075)
  for `05fb8793`. The pbs job failed
  `TestCheckerReportsADeadLocalCoordinatorOnce` (`run.interrupted` delivered
  twice; `remove coordinator claims: ... directory not empty`) and
  `TestCLIFlagPairPreviews/run/match-by+sge-submit-retry-limit`
  (`preview mutated fixture`).
- **Cause 1:** `List.Remove` deleted the claim directory in place with
  `RemoveAll`. It deleted the `interrupted` claim while the directory still
  stood, so a checker that had read the entry earlier took the same O_EXCL
  claim again and reported the run a second time; that new file left the
  directory not empty. `Remove` now renames the directory to a hidden
  `.removed-*` name (which `Entries` skips) in one step and deletes it there.
  A claim after the rename finds no directory (`ErrNotListed`).
- **Cause 2:** `List.Due` rewrote the check stamp through a temporary file
  and a rename on every due check. The pair test snapshots the whole root,
  master directory included, while four previews run in parallel, and its
  run took longer than `Interval`, so a due check could leave a
  `.check-*` temporary file in the snapshot. That the snapshot saw this file
  is inferred, not observed: the test prints only the invocation. Its
  content never changes, so `Due` now makes the stamp once with O_EXCL and
  afterwards only sets its time. Under parallel use the old `Due` also
  failed with `chtimes ...: no such file or directory`.
- **Tests:** `TestDueOnlyRetimesItsStamp` and
  `TestRemoveRacingClaimsNeverClaimsTwice` are new. With the old
  `coordinators.go`, they and `TestCheckerReportsADeadLocalCoordinatorOnce`
  failed under `-count=20`, with the same messages as CI. With the fix,
  `go test -race -count=5 ./internal/runwatch/` passed. These also passed:
  `TestCLIFlagPairPreview*` (58 s), and the coordinator, notification,
  interruption, and unresponsive tests in `cmd/rotari`,
  `internal/notifydelivery`, and `conformance/...`.
- **Not ours:** the macOS leg's `TestTerminalFoldInBrowser` timed out
  waiting for output. That is the open macOS terminal-browser item in
  `development/ISSUES.md`, which now records it.

## 2026-12-15 21:25 +09:00 — Let the RES-9/RES-10 Web walk outlast a coordinator leaving the list

- **Found by:** [Scheduler integration](https://github.com/rotari-dev/rotari/actions/runs/49534311208)
  for `a27d544b`, sge job: `TestWebAPIRejectsUnsafePathElements/POST_/api/clear-run`
  failed with `readdirent .../master/coordinators/.removed-2491076187: no such
  file or directory`.
- **Cause:** `assertNoEscape` walks the whole test root while the run it
  cancelled is still ending. That run's coordinator leaves the master
  directory's list as it ends. The walk listed the claim directory and then
  found it gone. In-place `RemoveAll` of `<run-id>.d` had the same window;
  the rename in `a27d544b` added a second entry that can disappear.
- **Change:** the walk no longer fails on an entry that disappears while it
  is walked, other than the root. It still checks every name for `escape`,
  including names whose reading failed. The test's purpose, that no unsafe
  value reaches the filesystem, is unchanged. `snapshotTree` in
  `04-coordination`, which must fail on any change, is left as it is.
- **Validation:** `go test -count=3 -run TestWebAPIRejectsUnsafePathElements
  ./conformance/06-selectors/` passed; `go vet` clean.
