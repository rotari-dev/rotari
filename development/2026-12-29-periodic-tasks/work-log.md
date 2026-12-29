# Work log: periodic tasks

## 2026-12-29 10:57:43 +09:00 — `e3167651` Show scheduled tasks on a page of their own

- **Change:** `internal/periodic` takes the loop, the due times, and the
  round's record out of `internal/probehosts`, whose `Kind` now submits the
  rounds. `cmd/rotari/scheduler.go` starts it for `rotari web` and for the
  hidden `rotari __scheduler`. The Web UI's Scheduled page replaces the Host
  report page's Scheduled probes section, the sidebar marks its link while a
  task fails, and `rotari web` and Stop server say how many tasks stop with
  the server. `/api/probe-hosts` gains `looked_at`. WEB-41, WEB-95, WEB-96,
  the archtest boundary, `docs/WEB.md`, `docs/RUNNING.md`,
  `docs/ARCHITECTURE.md`, and a release note fragment follow.
- **Reason:** steps 1 and 3 of the [plan](plan.md); the user approved moving
  the probe schedules and asked for the hidden command on 2026-12-29.
- **Plan impact:** the page lists every state directory in one table instead
  of having a state directory choice. Tests found that an export still linked
  the page, and that Stop server never asked while the task count went
  unanswered; the link is now removed and the count waits 2 seconds at most.
- **Validation:** every package's tests passed, run in parts, with
  `go vet`, the Web UI type check, and pre-commit. After the rebase and the
  last fixes, `internal/webui`, `conformance/05-web`, `conformance`,
  `internal/archtest`, `internal/doclinks`, `internal/periodic`, and
  `internal/probehosts` ran again. `-race` ran on `cmd/rotari`,
  `internal/webui`, `internal/periodic`, `internal/probehosts`,
  `internal/archtest`, and the schedule and shutdown tests of
  `conformance/05-web`, not on the other packages. The page was not seen in a
  browser: none is installed on this machine.
- **Remaining:** step 2, continuation of a cluster's interrupted runs
  ([plan](../2026-12-29-remote-continue/plan.md)).
