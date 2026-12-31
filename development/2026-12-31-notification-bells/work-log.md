# Work log

## Notification bells for basedirs and projects, kept on the server

- **Commit:** `c9b5b187`, 2026-12-31 21:14:00.000 +09:00
- **Change:** `internal/notificationlog/muted.go` keeps the bells that are off in
  `<masterdir>/notifications/muted.json` and owns the rule of what they cover.
  `internal/notifydelivery` asks it before every Webhook and command, and the inbox,
  desktop notifications, and `rotari notifications` leave out what it mutes. The sidebar
  and the Scheduled page switch bells through `POST /api/notifications/bells`. The
  browser's own selection and the `notify` of scheduled queues and probes are gone.
- **Reason:** the user wanted to silence one project, and one setting instead of a
  separate one for schedules. The basedir bell only chose what a browser showed, and a
  restart forgot it.
- **Plan impact:** all phases are complete.
- **Validation:** on macOS with Node 24, every package's tests passed. In the one full run,
  four conformance packages reached the 15-minute limit and a flag-pair test and
  `TestTerminalRunsCommandsAndResizes` failed under that load; the tests of all five
  conformance packages concerned then passed one per process, and the terminal test passed
  alone. The race detector passed on every package outside `conformance/` and on
  `conformance/05-web`. `go vet` and the type check passed. In Chrome, bells switched and
  survived a reload. Not run: the other conformance packages under the race detector, and
  Linux.
- **Remaining:** CI for this commit.
