# Work log: probe verdicts in host-report

## 2026-12-24 20:27 +09:00 — Phase 1 (bc44202b)

- **Change:** `probe.checked` in `host-report`, `/api/hosts`, and the agent
  tool (paths hidden) gives what the newest probe with requirements found; the
  text has a `probe checks` line and the Host report page shows it. CLI-62,
  `TestHostReportShowsWhatAProbeChecked`, and
  `changes/unreleased/host-report-probe-checks.md`.
- **Reason:** phase 1 of the [plan](plan.md).
- **Plan impact:** none; decision C as proposed.
- **Validation:** the full suite, plain and `-race`, passed on bc44202b.
- **Remaining:** decisions A and B.
