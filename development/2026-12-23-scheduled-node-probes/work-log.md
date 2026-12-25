# Work log: scheduled node probes

## 2026-12-24 11:07:12 +09:00 — `903bf46b` Add rotari probe-hosts

- **Change:** `rotari probe-hosts` (phase 1, Slurm). `executor.SlurmNodes`
  lists a partition's or named nodes' states with `sinfo --Node`. The new
  `internal/probehosts` package plans one `rotari probe` job per usable
  host (`Prepare`), pinned with `--nodelist` and given `--nodes=1`,
  `--time=5`, `--deadline=now+(pending limit + time limit)`, one task, one
  CPU, 1G of memory, and a GPU only for GPU checks, each replaceable by the
  user's `--executor-option` except the options it owns. `Start` takes the
  lease `projects/probe-hosts/probe-hosts.lock`, refuses a non-empty
  queue, writes the project's `[concurrency.project] total` to its own
  `config.toml` (`EnsureLimit`), and runs `rotari add` per host and
  `rotari run --async` as subprocesses. `queueops.DuplicateCommandWarning`
  is exported so the expected duplicate-command warning is not passed on.
  Contract CLI-63 with its README row and the overview's boundary list,
  `TestProbeHostsSubmitsOneProbePerUsableHost` and
  `TestProbeHostsRefusesWhatItCannotHonor` with fake `sinfo`, `sbatch`,
  `squeue`, and `sacct`, unit tests, the flag-pair inventory and its doc,
  the archtest boundary, `docs/RUNNING.md`, `docs/INSPECT.md`,
  `docs/ARCHITECTURE.md`, the regenerated CLI reference, environment
  variables, goldens, and Python CLI metadata, and
  `changes/unreleased/probe-hosts.md`.
- **Reason:** the [plan](plan.md), decisions A–I and D2, decided with the
  user on 2026-12-23; the user asked to start phase 1 on 2026-12-24.
- **Plan impact:** the option is `--probe-concurrency`, not the plan's
  `--concurrency`: a configurable option named `concurrency` shares its
  config key with the `[concurrency]` table, so the `config.toml` written
  by the first round broke the second. The pending limit is Slurm's
  `--deadline`, and a removed probe ends failed in state `DEADLINE` with no
  node. MCP and the Python client are left out of phase 1. Recorded under
  "As built: phase 1" in the plan, and the plan's garbled F sentence fixed.
- **Validation:** `scripts/check.sh` with 40-minute package timeouts
  (vet, typecheck, release notes, `go test ./...`, `go test -race ./...`)
  passed; Python client tests (91) passed. A manual round with fake Slurm
  commands skipped drained and down hosts, wrote `config.toml`, listed the
  skipped hosts in the run note, and a second round submitted every job
  again. On this machine's Slurm 19.05, `sinfo` was read and
  `sbatch --test-only` accepted the job options; no real job was
  submitted.
- **Remaining:** a real round on a Slurm partition (needs the rotari binary
  at a path the nodes run); phases 2 (PBS), 3 (config file, scheduler in
  `rotari web`, Web UI), and 4 (`host-report` marks scheduled probes);
  whether agents get a tool to start rounds.

## 2026-12-24 13:09:33 +09:00 — `2c8e92e5` Record the first real probe-hosts round in its plan

- **Change:** the plan's "As built: phase 1" records the first round on a
  real Slurm 19.05 cluster.
- **Reason:** the user approved submitting two probe jobs to partition
  `test` (ks000, ks001) on 2026-12-24.
- **Plan impact:** none to the design. Two open points recorded: a probe
  removed by its deadline has not been seen on the real cluster, and the
  probes record full host names (`ks000.cslab.kecl.ntt.co.jp`) while Slurm
  and `--hosts` use short ones.
- **Validation:** run `20261224-040709-cf0f7585` probed both nodes
  successfully; `scontrol` showed the 5-minute limit and a deadline 15
  minutes after submission; `host-report` showed memory and `/tmp` from
  the probes. With `--probe-concurrency 1` (run
  `20261224-040826-aa46e9a4`) `squeue` showed one job at a time and both
  succeeded. The binary and state directory used are in
  `/data/store5/2026/kamo/rotari-probe-trial`, outside the repository.
- **Remaining:** phases 2–4.

## 2026-12-24 13:58:23 +09:00 — `c4db172b` Run scheduled host probes inside rotari web

- **Change:** phase 3. `internal/probehosts` gains `schedule.go`
  (`probe-hosts.toml`: `Parse`, `Load`, `Save`, `Template`, `Marshal`,
  `OwnComments`, the owner and mode check) and `scheduler.go`
  (`Scheduler`, `schedules.json` records, `Inspect`, `SaveSpecs`); `Start`
  and the scheduler share `holdSubmitLock` and `submit`, and scheduled
  rounds are tagged `schedule=NAME` and noted. `rotari web
  --allow-probe-hosts` (a `webTrustedOptions` entry, compared by
  `--detach`, refused with `--static-dir`) runs one scheduler per server
  (`startProbeHostsScheduler`). `rotari config --probe-hosts` writes the
  template. `/api/probe-hosts` (`internal/webui/probe_hosts.go`) lists and
  saves schedules, and `web_app_probe_hosts.js` draws the Host report
  page's Scheduled probes section. Contracts CLI-64 and WEB-96 with
  README rows, `TestConfigWritesTheProbeHostsTemplate`,
  `TestWebSubmitsScheduledProbes` (fake Slurm, a submitted round, a
  skipped round while it runs, nothing without the option), webui API and
  page tests, the webdetach test, flag-pair inventory, samples, and doc,
  regenerated CLI reference, environment variables, goldens, and Python
  CLI metadata, `docs/RUNNING.md`, `docs/WEB.md`, `docs/ARCHITECTURE.md`,
  the overview, and `changes/unreleased/scheduled-probes.md`.
- **Reason:** the [plan](plan.md)'s phase 3; the user approved continuing
  with it on 2026-12-24, before phase 2.
- **Plan impact:** recorded under "As built: phase 3": the file-only trust
  check (the full `trustedfile` check would refuse every state directory
  on this machine), name rules, the interval floor, skipped rounds counting
  as the last, interrupted runs blocking, errors retried after 10 minutes,
  saves over a revision with a comment-drop confirmation. The conformance
  test found that saving into a state directory nothing had written yet
  failed; `Save` now creates it.
- **Validation:** `scripts/check.sh` with 40-minute package timeouts (vet,
  typecheck, release notes, `go test ./...`, `go test -race ./...`)
  passed after adding the `pairweb` sample for the new flag, which the
  first full run caught; Python client tests (91) passed;
  `TestWebSubmitsScheduledProbes` passed three times in a row. Not run on
  the real cluster.
- **Remaining:** phases 2 (PBS) and 4; whether MCP or the Python client
  start or edit schedules; matching full and short host names.

## 2026-12-24 — `13a65525` Name Slurm nodes by their Slurm name in per-host views

- **Change:** `jobstatus.Execution` names the host of an attempt whose
  wrapper ran on one Slurm node by its `SLURMD_NODENAME` rather than its
  hostname, and `jobstatus.Hostname` gives the hostname when it differs.
  `runlineage.Execution` carries it; `host-report` collects it into each
  host's `hostnames` (CLI text `name (hostname):`, MCP
  `rotari_host_report`, the Web Host report page, whose filter matches
  either name). `--filter-host` (`AttemptAttributes` and result hosts)
  also matches the Slurm name, so lineage's `retry:` and `resubmit:`
  hints select the jobs they name. Contract CLI-65 with its README row,
  CLI-62 wording, `TestSlurmNodesGoByTheirSlurmNames`, unit and Web page
  tests, `docs/INSPECT.md`, `docs/WEB.md`, the regenerated CLI reference
  and Python CLI metadata (the `--filter-host` description), and
  `changes/unreleased/slurm-node-names.md`. Failure groups (RES-40) and
  the jobs' HOSTS column keep the recorded hostnames.
- **Reason:** the real-cluster trial showed probes and wrappers recording
  `ks000.cslab.kecl.ntt.co.jp` while Slurm, `--exclude`, and schedules use
  `ks000`, so one node appeared under two names. Of the options offered,
  the user chose on 2026-12-24 to name Slurm jobs' hosts by the Slurm node
  name, show the hostname beside it, and match either in the filter.
- **Plan impact:** the phase 3 "Open" item on full and short host names is
  marked resolved in the [plan](plan.md).
- **Validation:** `scripts/check.sh` with 40-minute package timeouts (vet,
  typecheck, release notes, `go test ./...`, `go test -race ./...`)
  passed; prettier on the changed asset passed. Not rerun on the real
  cluster.
- **Remaining:** phases 2 (PBS) and 4; MCP or Python access to schedules.

## 2026-12-24 — `348194b2` Several partitions, excluded hosts, and the schedule form

- **Change:** `probe-hosts --partition` takes a comma-separated list; a
  node in more than one partition is probed in the first one listed, with
  that partition's `--partition`. `--exclude-hosts` (and a schedule's
  `exclude_hosts`) skips hosts, and an excluded host the round does not
  list is an error. The Web node-health page shows Scheduled probes above
  Failures over time, folded behind a +/− button with a count, with one
  Add schedule form: a state-directory pulldown, an Executor select
  (Slurm only for now), "Schedule name", "Also report" (was Paths), and a
  description with an example under each field.
- **Reason:** the user asked for several partitions with the first winning,
  host exclusion, and a form that explains itself and looks tidier.
- **Validation:** `scripts/check.sh` passed after `ee820a19`.

## 2026-12-24 — `e4650b38`, `ee820a19` Only state directories with schedules

- **Change:** the Scheduled probes section lists only state directories
  that have schedules or a problem, else "No schedules yet."; `ee820a19`
  adds the new test to the CLI-63 row of `contracts/README.md`, which
  `TestContractStatus` required.
- **Reason:** the user asked not to list directories without schedules.

## 2026-12-24 — `a166d856` Name probe jobs after their host

- **Change:** probe-hosts adds each job as `probe-HOST`, so Slurm shows
  `probe-gpu01 (rotari show …)`.
- **Reason:** the user wanted Slurm's job list to say which jobs are probes.

## 2026-12-24 — `2015f057` Icons in the pulldown, scroll back on close

- **Change:** the form's state-directory pulldown shows each directory's
  identicon, and Save or Cancel scrolls back to Scheduled probes.
- **Reason:** user request; closing the form left the page scrolled below
  the section.
- **Validation:** `scripts/check.sh` passed on main `2015f057`.
- **Remaining:** probe-hosts on PBS, LSF, SGE, ssh, and local is planned in
  [the executors plan](../2026-12-24-probe-hosts-executors/plan.md), which
  replaces this plan's phase 2.

## 2026-12-24 23:18 +0900 — `a4150356` Scheduling other jobs deferred

- **Change:** `docs/TOOL_COMPARISON.md` and `docs/FAQ.md` said rotari has no
  scheduler; they now say that only its own host probes run on a schedule,
  when turned on, and that it does not schedule users' jobs. The plan gains
  "Scheduling other jobs: deferred". No code changed.
- **Reason:** the user asked whether the scheduler could be generalized, has
  no other use for it now, and chose to release probe-hosts while leaving
  room for that.
- **Plan impact:** `probe-hosts.toml` and `--allow-probe-hosts` keep their
  names; a general scheduler would get its own file and permission.
- **Validation:** the diff was read and the linked heading in
  `docs/RUNNING.md` checked; no tests were run, as only documents changed.
- **Remaining:** unchanged: phase 4, and MCP or Python access to schedules.

## 2026-12-26 — `ktpkmvqw` (change ID) `--allow-probe-hosts` merged into `--allow-exec`

- **Change:** `rotari web --allow-probe-hosts` and
  `ROTARI_WEB_ALLOW_PROBE_HOSTS` are removed; the scheduler runs with
  `--allow-exec`, on by default. On a host without the scheduler's commands
  a due round is no longer recorded as failed: it stays due for a server on
  a host that has them, and the Host report page says why.
- **Reason:** the user found the option unnecessary; no release had it, and
  `--allow-exec` already allows more than a probe with fixed checks.
- **Plan impact:** replaces decision H; a general scheduler would also use
  `--allow-exec`. See "Permission merged into `--allow-exec`" in the plan.
- **Note:** a `probe-hosts.toml` written before this has the old header, so
  the first save from the page asks before dropping its comments.
- **Validation:** `TestWebSubmitsScheduledProbes` now covers
  `--allow-exec=false`, a server without `sinfo`, and the default; the Go
  suites, Python tests, vet, the type check, and the generated-file checks
  passed. Not tried on a real cluster.
- **Remaining:** unchanged: phase 4, and MCP or Python access to schedules.
