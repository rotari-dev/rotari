# Plan: Host history across runs

Created: 2026-12-23 (before implementation)
Status: done. Accepted 2026-12-23 (D1–D7 with the user); phases 1 (CLI-62), 2 (MCP-24), and 3 (WEB-95) implemented; done.

## Purpose

On a cluster without a monitoring service that users can read (no
Prometheus, or only a Grafana behind SSO), a user or an agent has no record
of which nodes have been failing their jobs. Rotari already records much of
that record, but only one run at a time:

- every executed attempt records its hosts, start and finish, and its result,
  and `model.FailureCause` / the local diagnosis rules name why it failed,
  including node-side causes (`Slurm node failure`, `Required path not
  readable on the node`, `Probe requirement not met on the node`,
  `CUDA/GPU unavailable`);
- `rotari lineage RUN` prints "Failures by node"
  (`runlineage.NodeFailures`, [failures-by-node](../2026-12-17-failures-by-node/plan.md)),
  which flags a host where jobs failed within 60 s while the run's jobs ran
  on other hosts;
- attempts that ran `rotari probe` keep its reports under `probes/`
  (`jobstatus.ReadProbes`, [device-probe](../2026-12-22-device-probe/plan.md)),
  with the driver, CUDA version, host memory, and disks the job saw.

This plan gathers those facts per host, across runs, projects, and state
directories, over a time window, so that "which nodes should my next
submission avoid, and on what evidence?" has an answer from the CLI (and so
from agents, which do not use the Web UI) as well as from the Web UI.

## Scope

- A command, `rotari host-report` (D1), that lists, per host seen in
  the window: attempts counted, failed, failed quickly, succeeded, still
  running; failures by cause; when the host was last seen, last failed,
  and last succeeded; the runs where `NodeFailures` flagged it; and, when an
  attempt on it saved a probe report, the node-level facts of the newest
  report with its time.
- `--json` with the same data, and the same data through MCP and the Python
  client. A Web page in a later phase.

## Non-goals

- Running `rotari probe` on jobs that did not ask for it. Probing costs
  seconds per job and needs the rotari binary on the node; it stays
  opt-in (`--require-*` or an explicit `rotari probe`). Probe facts are
  shown only where they exist.
- Saying what state a node is in now. Everything is observed by the user's
  own jobs, on the nodes they ran on, at the times they ran.
- Excluding nodes automatically, or changing retry, scheduling, or `lineage`.
- External monitoring (Prometheus, Grafana, ClusterCockpit). A later plan may
  link a host to such a service; this one reads only rotari's own records.
- New node-versus-job classification rules. The first version reuses the
  per-run comparison of `NodeFailures` and the existing failure causes.

## Findings (verified 2026-12-23 on `main` at `1c871ae2`)

- `joblist.CollectAcross` already reads every known state directory (as
  `rotari jobs` does), and its rows carry `Hosts`, `jobstatus.RunTime`, and,
  through `joblist.AnnotateFailures`, the failure cause from
  `runlineage.Failure`. It lists one row per job (the shown attempt), not
  every attempt.
- `runview.LoadRun` loads a run as `runlineage.Run`, the input of
  `runlineage.NodeFailures`. `NodeFailures` counts each job's latest attempt
  on its single host, skips carried and cancelled results, and returns
  nothing for a run whose jobs all ran on one host.
- `usage` scans attempts across state directories with `--since`, but
  records no hosts.
- No command named `hosts` or `nodes` exists.
- The wrapper runs a probe only for `--require-gpus` or `--require-free`
  (`executor.JobPrestart`).

## Decisions

- **D1. Name.** Accepted 2026-12-23: `rotari host-report`. Not `hosts` or
  `nodes`: the user found them too general, reading as a list of hosts
  registered with rotari, a concept rotari does not have. The name says that
  it gathers what jobs observed. `host-history` was weaker on gathering,
  `host-failures` narrower than what it shows, and a name with `health`
  would read as a judgment of the node's current state.
- **D2. What is counted.** Accepted 2026-12-23: every executed attempt in the window,
  on its single host, not only each job's latest attempt, since a job that
  failed on one host and succeeded on another after a retry is evidence
  about both hosts. Carried results, cancelled attempts, and attempts on
  several hosts or with no recorded host are left out, as in
  `NodeFailures`. (Rejected alternative: the latest attempt per job, as
  `jobs` shows.)
- **D3. Which hosts are flagged.** Accepted 2026-12-23: a host is flagged only through
  the existing per-run rule. The command runs `NodeFailures` on each run in
  the window and reports, per host, the runs that flagged it and the newest
  such time. A cross-run threshold of its own (for example "quick failures
  in three projects") is left for later, once real data shows a need.
  The wording stays "Possible node issue", with counts, window, and the last
  success on the host, so a node that has since recovered is visible.
- **D4. Window and scope.** Accepted 2026-12-23: `--since` with default 7d, all known
  state directories by default, `--basedir DIR` for one, and an optional
  `PROJECT`, as `rotari jobs`. A state directory or run that cannot be read
  is reported as a problem, not skipped silently. The default window is
  shorter than `usage`'s 30d so that failures from before a node was fixed
  weigh less; a longer `--since` looks further back.
- **D5. Probe facts shown per host.** Accepted 2026-12-23. A probe report
  mixes facts of the node, the same whichever job measures them, with facts
  of the job's allocation, which depend on what the job asked for.
  - Node facts are shown with their value, from the newest report in the
    window, each with its report's time: driver version, the driver's CUDA
    version, host memory total, and local (not shared) disks' free space.
  - Allocation facts (usable GPUs narrowed by `CUDA_VISIBLE_DEVICES`, cgroup
    memory limit, CPU affinity and quota) are not shown as values: listing
    "GPUs 1" for an eight-GPU node probed by a one-GPU job would compare
    requests, not nodes. Only one is counted per host: reports where fewer
    GPUs were usable than the attempt was allocated (the same comparison
    as the run page's marked GPUs cell), since that points at the node.
    A job stopped by `--require-gpus` for this also counts as an
    `unmet_requirement` failure. As implemented, the two counts are
    independent: an attempt that saw fewer GPUs counts there whether or not
    it then failed, and the docs say so.
  - Shared file systems (probe scope `shared`) are left out: every node
    sees the same free space, so a per-host value would suggest a
    difference that is not there.
- **D6. Order and length.** Accepted 2026-12-23, revised the same day
  (see phase 1): flagged hosts with no success since first, then by quick
  failures, then failures; text shows at most 20 hosts unless `--all`; JSON
  lists every host. The limit is above `lineage`'s ten because a
  window spans many runs and so more hosts.
- **D7. Where the aggregation lives.** Accepted 2026-12-23: a new package,
  `internal/hostreport`, that takes loaded runs and returns per-host
  records, calling `runlineage.NodeFailures` rather than restating its rule.
  The CLI, MCP, Python client, and Web UI render its result. Whether the run
  collection reuses `joblist` or walks runs through `runview.LoadRun`
  directly is decided when implementing, after measuring on a real state
  directory.

## Phases

### Phase 1: shared aggregation, CLI text and JSON

Implemented on 2026-12-23 as CLI-62. As built:

- Runs are read with `runview.LoadRun` (for `NodeFailures` and the latest
  attempt's resolved outcome) and `jobstatus.ListAttempts` (for every
  attempt's own hosts, result, probe reports, and allocated GPUs), not from
  `joblist` rows, which hold one row per job. A run that finished before the
  window is skipped from its summary's head, as `joblist` does.
- An attempt is in the window when its finish (or, for a running one, now)
  is at or after `--since`'s start.
- `host-report` is an aggregate listing like `jobs` and `usage` in
  configuration (`jobHistoryListing` in `cmd/rotari/config.go`): implicit
  basedir and project defaults are ignored, and `PROJECT` narrows it. The
  check that a given project exists in some state directory moved from
  `jobs` into `requireProjectInBaseDirs`, which both use.
- The rule that a probe saw fewer GPUs than allocated is
  `jobstatus.FewestGPUsSeen`; the Web run page's GPUs cell still applies the
  same comparison in its own script.
- An attempt whose run time is unknown (an older wrapper recorded no start
  and Slurm gave no elapsed time) is left out even when its host is known,
  as `NodeFailures` leaves it out. Three such failures on kg2103 on
  2026-12-01 are therefore not counted; the user chose on 2026-12-23 to keep
  this rule rather than count them as failures of unknown length.
- Measured on the user's state on 2026-12-23: `--since 30d` read 52 state
  directories, 606 runs, and 55 hosts in 17 s wall time, with no unreadable
  run. No index or cache for now.

D6 revised with the user on 2026-12-23 after phase 1 ran on that real
state: there the original order put hosts flagged once and succeeding many
times since (such as 112 successes after the flag) above a host whose 16
attempts all failed quickly and that no run flagged (why its runs did not
flag it was not examined). Now a flagged host where an attempt succeeded
after its last failure in a flagging run is marked `succeeded_after_flag`,
gets no `--exclude` line in the text, and is ordered by its failures like
any other host; only flagged hosts without such a success come first.
Attempt times are recorded to the second, so a success in the same second
as the failure is not after it.

- `internal/hostreport` (D7) with unit tests: counting rules (carried, cancelled,
  multi-host, no host), cross-run flags from `NodeFailures`, last success
  after a flag, probe facts filtered to node facts, fewer-GPUs-than-allocated counts, unreadable runs as
  problems.
- `cmd/rotari` command, `cli_spec.go` entry, help, completion, generated CLI
  reference and Python CLI schema.
- Contract row (next free `CLI-` ID) and a conformance test through the
  binary: runs whose jobs fail quickly on one recorded host and succeed on
  another, across two projects, give the flagged host in text and JSON; a
  probe report in one attempt shows its node facts and not its allocation's,
  and one that saw fewer GPUs than allocated is counted.
- Docs: a section in [docs/INSPECT.md](../../docs/INSPECT.md) next to
  "Failures by node", stating that the data is observed by the user's own
  jobs and is not the node's current state; agent guide mention; release
  note fragment.
- Measure the run time on a real state directory with months of runs before
  deciding whether an index or cache is needed.

### Phase 2: agents

- MCP tool and Python client method returning the JSON of phase 1.
- `lineage`'s node suggestion may point to the command for the host's
  history (text only; decided then).

As built: the agent tool `rotari_host_report` (input `basedir_ref`,
`project`, `since`) returns the report with each flag's state directory as
`basedir_ref` and its name, and hides state directory paths in problems and
in probe facts' disk paths (MCP-24). The listener's cli tool `host_report`
runs the command (`since`, and `all` for text only), and the Python
client's `host_report()` returns the JSON and refuses `all`. The agent
server's instructions point to `rotari_host_report` after a run summary.
`lineage`'s text does not point to `host-report`: each suggestion line
already names the node and its option, and a second pointer per node would
lengthen every flagged run's text; the agent instructions and
docs/INSPECT.md carry the pointer instead. Revisit if people miss it.

### Phase 3: Web UI

- A Hosts page listing the same records, linked from the run page's Failure
  causes and the job table's host cells. Its layout is planned separately
  when phase 2 is done.

Layout (planned 2026-12-23 after phase 2):

- It follows the Usage page, the existing cross-state-directory report:
  `GET /api/hosts` answers what `rotari host-report --json` prints for
  `since` (default `7d`), `basedir` (a registered state directory's ID, or
  every one), and `project`, and the application's `/hosts/` view lays it
  out without working out any figure of its own. Live server only, read-only
  included; a static export (demo included) has no Hosts page and hides the
  sidebar link, because the report is computed by the server and a demo
  records none.
- Sidebar: **Hosts** after **Usage**, on the application pages and on
  Recent jobs.
- Controls: Window (1, 7, or 30 days), State directory, Project, and a host
  filter (`host=`, exact names, applied on the page to the rows the API
  returned). The choices are the URL's query parameters, as on Usage.
- Above the table: "What jobs saw on each host when they ran there, not the
  host's current state.", the run and host counts and window, and any
  problems the API returned (a state directory, project, or run that could
  not be read) or registered state directories that are gone.
- One row per host, in the report's order (still-flagged hosts first, then
  quick failures, then failures), all hosts: Host; Attempts; Failed (with
  "N within 60s"); Succeeded; Running; Causes (cause × count); Possible
  node issue (number of flagging runs, the newest as a link to its run page,
  and either the Slurm `--exclude` option with a copy button or "a job
  succeeded here since TIME"); Probe (driver, CUDA, memory, local disks'
  free space, and "fewer GPUs usable than allocated in N"); Last seen.
  A still-flagged row is marked. The table keeps the report's order, as
  Usage's table keeps its own.
- The page shows the CLI command for the same choices, as Usage does.
- Links in: each node line under a run page's Failure causes, and each host
  in the job table's Hosts cell, open `/hosts/?host=NAME`.
- No cache: one request reads the runs again. The real-data measurement
  (17 s for 30 days over 52 state directories) is below what Usage's
  one-minute cache was made for, and the page shows a loading mark; add one
  if people find it slow.
- Contract: a WEB-n row that `/api/hosts` answers what `host-report --json`
  prints, with a conformance test in `conformance/05-web/`, and a node test
  of the page under `internal/webui`.

As built: as laid out, under WEB-95. The CLI, the MCP agent tool, and
`/api/hosts` now share `hostreport.Gather` and its `Output` (the report and
problem texts, and the error when no state directory could be read), so
the rule that none readable is a failure lives in one place; the MCP tool's
error for it now hides the state directory path as its other text does.
`/api/hosts` answers 400 for a request the CLI would refuse and 500 when no
state directory could be read. The Project control is a text box, not
Usage's picker, since the report is not scoped to a run. The host filter
takes names separated by commas or spaces.

## Tests and validation for completion

- Unit tests of the package for each rule in D2, D3, and D5.
- Conformance test(s) under the new contract ID, kept in sync with the
  status table in [contracts/README.md](../../contracts/README.md).
- A run on a real state directory, recording the host count, run count, and
  wall time in the work log.
