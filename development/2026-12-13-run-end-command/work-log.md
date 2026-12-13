# Work log: Run a Local Command When a Run Ends

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-14 00:35 +09:00 — `913150c0` Run a local command when a run ends

The plan was committed earlier as `95a23ff1`, with D1–D5 open; the user
accepted all five recommendations on 2026-12-13.

- **Change:**
  - `internal/notification/config.go`: `CommandSettings` (channel filters,
    `Argv`, `Timeout`) on `Settings`, with no JSON form (`json:"-"`).
    `Parse` accepts `[command]` with `argv`, `timeout` (a Go duration,
    default 5m), and the usual filters. It rejects a section without a
    program, an empty program, a non-positive or unparsable timeout, unknown
    fields, and unknown keys. `Marshal` writes the section when set and a
    commented example otherwise, so `Template()` (used by `rotari config
    --notifications` and **Generate notification config**) carries it
    commented out. `tomlString` quotes arguments as TOML, which has no `\a`
    or `\x`.
  - New `cmd/rotari/notify_command.go`: `runNotificationCommand` runs argv in
    the run context's `CWD` with the JSON payload on stdin and `ROTARI_EVENT`,
    `ROTARI_PROJECT`, `ROTARI_RUN_ID`, `ROTARI_RUN_STATUS`, and
    `ROTARI_EXIT_CODE`. It runs in its own process group, killed at the
    timeout with `WaitDelay` 5s, and logs to `notify-command.log` in the run
    directory.
  - `cmd/rotari/webhook_batch.go`: a pending batch loads the run's full
    notification settings once and delivers to the command channel after the
    Webhook, through its own filters. A failure to find the run's directory
    is kept in `commandErr`, so it does not stop the Webhook.
    `loadRunWebhookSettings` stays, as a wrapper an existing test uses.
  - `internal/webui`: the GET response adds `command_set` and never the
    arguments, and a save copies the file's command back in. The
    notification form says whether a command is set and that only the file
    changes it.
  - Tests: `internal/notification/command_settings_test.go` (template,
    round trip with control characters, rejected mistakes); webui
    `TestWebNotificationConfigCannotSetOrRevealTheCommand`; conformance
    `TestNotificationCommandRunsWhenARunEnds` (runs once with batch,
    variables, and directory; failure logged; time-out killed and the run
    still exits 0 within 30s; filtered out) and
    `TestWebNeitherRevealsNorSetsTheNotificationCommand`.
  - Docs: contract NOT-8 and its status row, a "Command notifications"
    section in `docs/NOTIFICATIONS.md` with the `rotari wait` recipe for runs
    whose coordinator died, and a guide bullet telling agents not to add a
    command on their own.
  - `development/ISSUES.md`: two entries, below.
- **Reason:** plan decisions D1–D5.
- **Plan impact:** implemented. The plan's "Implemented" section records
  the differences:
  - The warning D3 planned for the coordinator's log goes to the
    coordinator's stderr, which nobody sees, so `notify-command.log` is the
    record. Webhook failures share the problem, which is now an
    `ISSUES.md` entry.
  - D5's read-only display became "set or not", without the arguments.
- **Validation:** `go vet ./...`, `gofmt` (one file reformatted
  afterwards), and `tsc -p internal/webui/tsconfig.json` (through the main
  checkout's `node_modules`) passed. `go test -race` passed on
  `./internal/notification`, `./internal/webui`, and `./cmd/rotari`.
  - A full `go test -timeout 15m ./...` (8 CPUs) failed only in
    `conformance/05-web` `TestTerminalShellListSaysTheLastCommand`, which
    measured `sleep 0.3` as 0.2986 s. That test covers Web terminal shells,
    which this change does not touch, and it passed 10 of 10 runs alone; it
    is recorded in `ISSUES.md`.
  - After `gofmt`, `./conformance/05-web`, `./conformance/02-lifecycle`, and
    `./conformance` passed. `./cmd/rotari` failed in that rerun, which was
    started without `NODE_PATH` and whose output did not name the test. It
    passed twice with `NODE_PATH` set, as it did in the full run.
  - The generated template was checked with `rotari config --notifications
    --output -`.
  - `scripts/check.sh` was not run as a whole (`npm` is broken here); its
    steps were run as above.
- **Remaining:** the `ISSUES.md` entries "A run coordinator's notification
  warnings reach no one" and "`TestTerminalShellListSaysTheLastCommand` can
  measure `sleep 0.3` as shorter than 0.3 s". A try on the user's cluster
  login node, where the coordinator runs.
