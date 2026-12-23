# Work log: per-host history of job outcomes

## 2026-12-23 16:36:19 +09:00 — `5a5a21e1` Add rotari host-report, per-host job outcomes across runs

First committed in the `rotari-host-report` workspace, then rebased onto
`main` (`61945c72`) with phase 2 before it was integrated.

- **Change:** the new `internal/hostreport` package gathers the runs of the
  known state directories (`Collect`) and counts each executed attempt once
  on its single host (`Build`): failed, failed within 60 seconds,
  succeeded, and running, with failures by cause (`runlineage.Failure`).
  A host is flagged only where a run's `runlineage.NodeFailures` suggested
  it, with the newest flag's Slurm `--exclude` option, and is marked
  `succeeded_after_flag` when an attempt succeeded there after its last
  flagged failure. The newest `rotari probe` report gives the node's facts
  (driver, its CUDA version, memory, disks on non-shared file systems), and
  attempts that saw fewer usable GPUs than allocated are counted
  (`jobstatus.FewestGPUsSeen`, `hostprobe.SharedFileSystem`). The new
  command `rotari host-report [PROJECT]` (`--basedir`, `--project-name`,
  `--since`, default 7d, `--all`, `--json`) prints it; `jobs`, `usage`, and
  `host-report` share `jobHistoryListing` and `requireProjectInBaseDirs`.
  Contract CLI-62 with its README row, `TestHostReportGathersAttemptsPerHostAcrossRuns`
  and `TestHostReportShowsTheNodeFactsOfProbeReports`, the flag-pair
  inventory and its doc, the archtest boundary, `docs/INSPECT.md`, the
  failures guide, the regenerated CLI reference, goldens, and Python CLI
  metadata, and `changes/unreleased/host-report.md`.
- **Reason:** the [plan](plan.md), D1–D7, decided with the user on
  2026-12-23: what each host did to jobs across runs, from rotari's own
  records, without a monitoring service, for people and agents.
- **Plan impact:** D6 was revised while building: a flagged host where a
  job succeeded after the flag is ordered like any other host and gets no
  exclude line. The rule that leaves out attempts with no known run time
  was kept at the user's word, though it hides some failures (the 2026-12-01
  kg2103 ones).
- **Validation:** unit tests of `internal/hostreport` and
  `jobstatus.FewestGPUsSeen`, the conformance tests, and the full
  `scripts/check.sh`. Under load, two Web tests and
  `conformance/03-interfaces/pairedits` timed out in the race run; the two
  passed alone under `-race` (count 2), and pairedits passed under `-race`
  with a 40-minute timeout. A real run over 30 days read 52 state
  directories, 606 runs, and 55 hosts in 17 s.
- **Remaining:** phases 2 and 3.

## 2026-12-23 17:38:56 +09:00 — `0e7db83e` Offer host-report through MCP and the Python client

First committed in the `rotari-host-report-2` workspace on top of phase 1,
then rebased onto `main` (`61945c72`) with it.

- **Change:** `internal/mcp/host_report.go` adds the agent tool
  `rotari_host_report` (`basedir_ref`, `project`, `since`), which names
  each flag's state directory by `basedir_ref` and hides state directory
  paths in problems and in probe facts' disk paths; the agent instructions
  point to it. The listener's cli tool `host_report` (`since`, and `all`
  for text only) runs the command. The Python client's `host_report()`
  returns the JSON and refuses `all`. Contract MCP-24 and its README row;
  CLI-62, MCP-11, and `rotari mcp`'s help list the new tools; the expected
  tool lists of the listener conformance tests gained `host_report`.
  `docs/MCP.md` and `docs/PYTHON_CLIENT.md` gained rows and text; the
  release note now names MCP and Python.
- **Reason:** the plan's phase 2: agents and scripts get the same report.
- **Plan impact:** `lineage`'s text does not point to `host-report`; the
  plan records why. The output type lists the host's fields instead of
  embedding `hostreport.Host`, because the MCP schema inference left the
  embedded fields out and refused the result.
- **Validation:** `internal/mcp`, `cmd/rotari`, the conformance packages,
  the Python tests with the built binary (91 passed), and the full
  `scripts/check.sh` with 40-minute package timeouts passed before the
  rebase; after it, `go vet`, the release note check, `internal/hostreport`,
  `internal/mcp`, `internal/archtest`, `internal/webui`, `conformance`, and
  the host-report, MCP, and flag-pair tests of `conformance/03-interfaces`.
- **Remaining:** phase 3, the Web UI's Hosts page.
