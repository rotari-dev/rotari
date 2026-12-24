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

## 2026-12-23 18:37:02 +09:00 — `2b6fa2f2` Show host-report on a Hosts page of the Web UI

Committed in the `rotari-host-report-3` workspace on `main` (`d99fb9f3`).

- **Change:** `GET /api/hosts` (`internal/webui/hosts.go`) answers what
  `rotari host-report --json` prints for `since`, `basedir` (a registered
  state directory's ID), and `project`; it refuses an unknown or repeated
  parameter, an invalid window or project name, a project no selected
  state directory has, and an unknown or gone state directory with 400, and
  answers 500 when none could be read. The application's `/hosts/` view
  (`assets/web_app_hosts.js`) lays the report out in its order: counts,
  causes, the flagging runs with the newest linked and the Slurm option to
  copy (or when a job succeeded there since), and the newest probe facts;
  the Window, State directory, Project, and host filter are the URL's
  parameters, and the page gives the `rotari host-report` command. A
  **Hosts** sidebar link sits after Usage on application pages and Recent
  jobs, live server only. A run page's node lines under Failure causes and
  a job's Hosts cell link to `/hosts/?host=NAME`. A shell opened from Hosts
  belongs to no project, as from Usage. The CLI, the MCP agent tool, and
  the API now share `hostreport.Gather` and `Output`, which also makes the
  MCP tool hide the state directory path in its "no state directory could
  be read" error. Contract WEB-95 and its README row; `TestHostsPage`
  (`internal/webui`) and `TestHostsAPIMatchesTheCLI` (`conformance/05-web`);
  `TestWebHTMLRendersState` now expects the Hosts link after Usage.
  `docs/WEB.md`, `docs/INSPECT.md`, `docs/ARCHITECTURE.md`, and the release
  note (now also `web`).
- **Reason:** the plan's phase 3, laid out in the plan after phase 2.
- **Plan impact:** as laid out, except that the table keeps the report's
  order instead of sorting (as Usage's table does), and Project is a text
  box. No cache: on real data `/api/hosts` answered in 4.7 s for 7 days
  (52 hosts) and 5.3 s for 30 days (55 hosts).
- **Validation:** `scripts/check.sh` with 40-minute package timeouts: vet,
  typecheck, release notes, and `go test` passed except
  `TestWebHTMLRendersState`, whose sidebar check stopped at Usage; after
  extending it, `internal/webui` and `go test -race ./...` passed. Prettier
  reformatted the new script and the bootstrap edit.
- **Remaining:** none for this plan.

## 2026-12-24 11:46:43 +09:00 — `644ae2cf` Show when and where host-report's failures happened

- **Change:** each `Cause` names its newest failure (`last`), and each host
  lists its 20 newest failures (`recent_failures`: time, state directory,
  project, run, job, attempt, cause, elapsed); `Attempt` carries the job
  name. The text adds `last failed`, each cause's newest time, and the
  three newest failures, and colors a host still flagged red on a terminal
  (`Host.FlaggedNow`, now exported). MCP maps the new entries to
  `basedir_ref`. The Web page is titled **Host report** (sidebar too),
  shows the newest failure times, links each cause's newest failure to its
  job, and lists a host's failures behind ▸. `/api/hosts` uses the Usage
  page's one-minute cache (`usageCache.load`) with `refresh=true`, and the
  page's Refresh sends it. The Usage and Host report pages get 4px of top
  padding: `#app`'s `overflow-x: auto` clipped the top of the focus outline
  of their first controls. Contracts CLI-62, MCP-24, WEB-95; docs; the
  host-report fragment and `usage-controls-focus-outline.md`.
- **Reason:** the user found it hard to tell when the errors happened, and
  asked for all three options (times, per-cause times and runs, a failure
  list), a cache, the heading "Host report", red flagged hosts in the CLI,
  and the clipped outline fixed, on 2026-12-24.
- **Plan impact:** reverses phase 3's "No cache".
- **Validation:** see `0a3816bc`.
- **Remaining:** none.

## 2026-12-24 11:55:48 +09:00 — `0a3816bc` Check host-report's newest failures without assuming the test's time zone

- **Change:** the conformance test checks the newest-failure line without
  formatting its time in the test process's zone.
- **Reason:** `TestHostReportGathersAttemptsPerHostAcrossRuns` failed after
  `644ae2cf` was integrated at the user's request: the rotari under test
  printed UTC while the test formatted JST.
- **Plan impact:** none.
- **Validation:** `scripts/check.sh` with 40-minute package timeouts,
  `go test -race ./...` included, passed.
- **Remaining:** none.

## 2026-12-24 12:02:49 +09:00 — `7f3d3bac` Draw host-report's failures on a timeline in the Web UI

- **Change:** `Failure.NodeIssue` is set where the failure's own run
  flagged its host (`runlineage.NodeFailures` suggestion); each host gives
  `failure_marks`, the time and `node_issue` of its 1000 newest failures.
  The Host report page draws **Failures over time**: one lane per listed
  host with failures over the report's window, red full-height marks for a
  possible node issue and amber half-height marks for other failures
  (`--s-bad`, `--s-warn`), marks on the same spot merged with a count; a
  host's name expands its failures in the table, where possible node issues
  get a red edge. The text suffixes them `; possible node issue`, red on a
  terminal. MCP leaves `failure_marks` out.
- **Reason:** the user asked for a timeline of errors like Recent jobs'
  bar, with possible node issues told apart; red for those and amber for
  the rest was chosen because yellow is hard to read on white and amber is
  the UI's warning color, with height as a second cue.
- **Plan impact:** none.
- **Validation:** `scripts/check.sh` with 40-minute package timeouts,
  `go test -race ./...` included, passed. Not seen in a browser: none is
  installed here.
- **Remaining:** the user's own look at the page.

## 2026-12-24 — Count older Slurm records on the node's name; successes on the timeline

- **Change:** `jobstatus.slurmNode` falls back to the single node of
  Slurm's accounting (`scheduler_status.json` `node_list`) when the
  wrapper recorded only its hostname and no `SLURMD_NODENAME`, so
  `Execution`, `Hostname`, and every per-host view count such an attempt
  on the Slurm name (CLI-65 wording, `TestSlurmNodesGoByTheirSlurmNames`
  extended). `hostreport.Host.SuccessMarks` (`success_marks`, the newest
  1000) feed the Web timeline, renamed Jobs over time, which draws
  successes low and green under the failures; MCP leaves them out as it
  does `failure_marks`. CLI-62, WEB-95 text, `docs/WEB.md`,
  `docs/INSPECT.md`, `changes/unreleased/host-success-marks.md`, and the
  unreleased `slurm-node-names.md` fragment.
- **Reason:** on the real cluster ks201 stayed a possible node issue after
  a probe passed there: the flagged failures of 2026-12-19/20 were from a
  wrapper older than the `SLURMD_NODENAME` record and counted on
  `ks201.cslab.kecl.ntt.co.jp`, the probe on `ks201`, so the success never
  followed the flag. The user approved counting them by the accounting
  node and asked that recovery be visible on the timeline, choosing (of
  the offered options) green marks for every success.
- **Plan impact:** none.
