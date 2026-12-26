# Changelog

What changed in each rotari release, newest first. The same notes are on each
[GitHub release](https://github.com/rotari-dev/rotari/releases). Releases up to
v0.1.36 have no notes; their GitHub releases link the commits they contain.

## v0.1.42 — 2026-12-26

### Added

- **CLI, Web UI, MCP, Python client:** `rotari host-report` and the Web Host report page now show, beside each of a host's newest failures, its load and available memory as that attempt finished, such as `at failure: load 182.4 (32 CPUs), memory 3.1 of 251.0 GiB available` (`node_at_finish` in JSON). They are that moment's values, not the host's current state, and decide no cause or `--exclude` suggestion.
- **CLI, Web UI, MCP, Python client:** `rotari host-report` and the Web Host report page now show what the newest probe with requirements found on each host, those not met first, such as `NOT MET writable /data: write timed out` (`probe.checked` in JSON). Before, a host whose probe had just failed showed only its driver, memory, and free space.
- **CLI, MCP, Python client, Web UI:** `rotari host-report` gathers, per host, how your jobs' attempts ended there across runs, projects, and state directories within `--since` (default 7d): failures by cause, the runs where `lineage` flagged the host as a possible node issue with the Slurm `--exclude` option, and the driver, CUDA version, memory, and local disks from `rotari probe` reports. Each cause shows when its newest failure was, the newest failures are listed with their run and job, and the Web UI draws them on a timeline, red where a run flagged the host. It needs no monitoring service; it reports what your jobs saw, not the hosts' current state. `--json`, the Python client's `host_report()`, and the MCP tools `rotari_host_report` and `host_report` give the same for scripts and agents, and the Web UI's **Host report** page shows it, with each host's failures a click away, linked from a run's node lines and a job's hosts.
- **CLI, Web UI, Python client, MCP:** A failed job now shows how busy its node was. Each attempt records the node's load average, CPU count, and available memory as it starts and finishes, and `rotari show -j` prints them for a failed one, such as `Node at failure: load 182.4 (32 CPUs), memory 3.1 of 251.6 GiB available`. The Web run page shows the values at the failure under the job's hosts, `rotari lineage` beside a possible node issue, and `rotari probe` reports the same of the node now. They are for you to weigh: no failure cause or `--exclude` suggestion changes. Linux only; `show --json` gives them as `node_at_start` and `node_at_finish`.
- **CLI, MCP, Python client:** `rotari add -e slurm --pending-limit 30m` gives up on a Slurm, PBS, LSF, or Grid Engine job the scheduler has not started 30 minutes after rotari submitted it: rotari cancels it, and it fails with a message saying so, on no host. Time spent waiting in rotari, such as for a concurrency limit, does not count. `rotari change --pending-limit` and `--clear-pending-limit` edit it, `rotari show` of the job prints it, and the MCP `add` and `change` tools take `pending_limit`.
- **CLI, Web UI, Python client:** You can now check a possible node issue on the spot. `rotari lineage` and `rotari host-report` print a `probe:` command beside a Slurm node they flag, ready to run: it submits one `rotari probe-hosts` job to that node, checking one usable GPU when the failed jobs had GPUs and that the directories they ran in can be written, and again whatever an earlier probe there found not met. A probe that passes takes the possible node issue mark off a host only when it met everything the marked jobs failed on; otherwise the mark stays and `host-report` says why. A `not checked:` line names the causes of the failures that the probe does not look at. `host-report --json` gives it for every Slurm node (`probe_target`). In the Web UI, **Probe now** on the Host report page, for flagged and other nodes alike, and beside a possible node issue on a run page shows the plan, submits it once you confirm, and links the run.
- **CLI, Web UI:** `rotari probe-hosts --partition` takes several partitions, comma-separated, such as `--partition gpu,cpu`: a node in more than one is probed once, submitted to the first that lists it. `--exclude-hosts HOST,...` leaves hosts out, and a scheduled probe takes the same as `partition = "gpu,cpu"` and `exclude_hosts = [...]`. On the Host report page, Scheduled probes now sits above Jobs over time, folded until opened with +; its Add schedule form picks the state directory and executor from lists, and describes each field with an example.
- **Web UI:** Scheduled probes take every executor `rotari probe-hosts` does: a schedule's `executor` may be `pbs`, `lsf`, or `sge` with a `queue`, or `ssh` or `local`, and the Host report page's schedule form offers them all, showing only the fields the chosen executor takes. A schedule without `executor` still means Slurm.
- **CLI, Python client:** `rotari probe-hosts` also probes hosts on PBS, LSF, and Grid Engine: `-e pbs --queue gpu` (or `--hosts`) lists the queue's hosts with their states, skips those not taking jobs, and pins one small job with a 5-minute limit to each; rotari cancels a probe the scheduler has not started within `--pending-limit`.
- **CLI, Python client:** `rotari probe-hosts` takes `--executor` and, without it, uses the configured executor, else `local`: `-e ssh --hosts ws01,ws02` probes each listed host over ssh, and `-e local` probes this host. Their jobs are stopped after 5 minutes, and `--pending-limit` is not for them. A Slurm round now needs `-e slurm` unless slurm is the configured executor.
- **CLI:** `rotari probe-hosts` checks Slurm hosts with `rotari probe` on demand: it submits one probe job per host named with `--hosts` or found in a `--partition` (skipping and listing down or drained nodes), named `probe-HOST` and pinned to that host with minimal requests, and starts them as a run in the `probe-hosts` project of the state directory. At most `--probe-concurrency` (default 2) run at once, and Slurm removes a probe that has not started within `--pending-limit` (default 10m), so a busy host is not waited for. `--require-gpus`, `--require-cuda`, `--require-free`, and `--require-writable` add checks; `--dry-run` shows the plan. `rotari host-report` then shows what the probes found.
- **CLI, Web UI, Python client:** **Probe now** in the Web UI is now on every host of the Host report page, not only Slurm nodes, and beside every possible node issue on a run page. A list beside it chooses how the probe is submitted: Slurm, PBS, LSF, Grid Engine, ssh, or local, which probes only the host the server runs on. It starts as the executor the host's jobs ran with. `host-report --json` and `lineage --json` give such hosts a `probe_target` too, marked `host_unconfirmed` and without a ready `command`, since the executor may know the host by another name.
- **CLI, Web UI, Python client:** `rotari probe` and `rotari probe-hosts` take `--require-cuda-init` (`require_cuda_init` in scheduled probes), which is met only when CUDA really starts on the node: `nvidia-smi` can list a good GPU while a faulty one keeps CUDA from starting. It needs `python3` on the node. Probe reports also give each GPU's PCI bus address, which the driver's error messages name. On a possible node issue, `rotari lineage`, `rotari host-report`, and the Web UI now quote a line of a failed job's log that shows a GPU or driver fault, even where the job ended for another reason (`gpu_fault` in JSON), and the suggested probe then checks that CUDA starts.
- **CLI, Web UI, Python client:** `rotari probe` and `rotari probe-hosts` take `--require-readable PATH` (`require_readable` in scheduled probes), the same check that `rotari add --require-readable` makes before a job. The probe suggested for a possible node issue uses it when jobs were stopped there by a path they could not read, and one that reads them all takes the mark off the host.
- **CLI, Web UI:** `rotari web` runs `rotari probe-hosts` rounds on a schedule from inside the Web server. Each state directory's `probe-hosts.toml` lists the schedules (targets, checks, `interval`, default 6h); `rotari config --probe-hosts` writes its commented template, and the Host report page's **Scheduled probes** section lists, adds, edits, deletes, and turns them on or off. A round is skipped while the previous one is still running, and only one server submits a state directory's rounds at a time. A server on a host without the scheduler's commands leaves rounds to one that has them. Nothing runs until you add a schedule; `--allow-exec`, on by default, covers it, and `--allow-exec=false` stops it.
- **CLI, Web UI, Python client, MCP:** Usage budgets: `[budget.project]` (or `global`, `basedir`, `run`) in the config bounds GPU-hours, CPU core-hours, wall hours, or attempts, in all, per window such as `[budget.project.per."7d"]`, or per value of a tag. Once one is used up, running jobs end, the others fail without starting (failure kind `budget`), including those still queued in Slurm, PBS, LSF, or SGE, and new runs are refused until you raise it. `rotari status` shows what is used, and deleting runs gives nothing back. An attempt with an unknown GPU or CPU count stops new starts under a budget of that count; give such jobs `--assume-gpus` or `--assume-cpus`.
- **CLI, Web UI:** `rotari version` says what the binary was installed from: release binary, Python package (pip), Homebrew, container image, or `go install`. `rotari bug-report`, the Web UI's **Settings** menu, and its Home page say it too. The FAQ lists how to update each.
- **Web UI:** The Web UI's sidebar has **Recently viewed**: the run and project pages you
  opened last, from any state directory, so you can go back to a run after looking
  at History search or another page. The list is kept in your browser.

### Changed

- **CLI, Web UI:** The Web Host report page's timeline, now titled Jobs over time, also draws each host's successes, low and green beneath its failures, so a host that recovered after a possible node issue, such as one a probe then passed on, shows it. `rotari host-report --json` gives their times as `success_marks`.
- **CLI, Web UI, MCP, Python client:** A run's Failures by node and `rotari host-report` no longer call a host a possible node issue, or suggest `--exclude` for it, because of failures that are the jobs' own: a quick failure does not count when a job failed with the same cause and exit code on a host where other jobs succeeded or ran longer. The same cause on several hosts where nothing worked still points at each of them, and Slurm jobs that failed at startup without logs always count.
- **CLI, Web UI, MCP, Python client:** A Slurm node now goes by its Slurm name (as `sinfo`, `--exclude`, and `--nodelist` use it) in a run's Failures by node and in `rotari host-report`, rather than its hostname, which can be a fully qualified name such as `gpu12.cluster.example`. A job whose wrapper never started, known only from Slurm, now counts on the same node as the others, and so does one run by an older rotari whose wrapper recorded only the hostname. `host-report` shows the hostname after the node's name when it differs (`hostnames` in JSON), the Web Host report page's host filter matches either name, and `--filter-host` also matches a job's Slurm node name.
- **Web UI:** `rotari web --allowed-host` on the command line now replaces the names set in the config or `ROTARI_WEB_ALLOWED_HOST`, as every other repeated option does. Before, it added to them. To keep the configured names, give them on the command line too.
- **Web UI:** The Web UI's Home shows the turning rotari mark while it first loads, as the
  other pages do, instead of a "Loading…" line in each panel.
- **Web UI:** Clicking a browser notification or Inbox entry about a single job opens its run
  page at that job's row and highlights it, instead of only opening the run page.
- **Web UI:** The Web UI's **Usage** and **Host report** pages show the turning rotari mark
  while their first report loads, instead of an empty page. While another report
  loads, after changing an option or pressing Refresh, the last one stays, dimmed.
- **Web UI:** The Table viewer and launched apps open as tabs inside the Web UI instead of
  separate browser tabs. The rotari page is the first tab, and moving through it
  leaves the others loaded. An app's tab has the app's own icon. A reload brings the tabs back, and `+` lists running
  apps, which you can stop there, and recently closed tabs.
  Right-click a tab for its actions. Ctrl- or Cmd-click still opens a browser tab; to make that
  the default, choose **Settings** > **Open viewers and apps in** > **Browser
  tabs**.

### Fixed

- **Web UI:** On the Web UI's Activity page, moving to another month selects its latest day with runs. Before, the day panel said "No runs on this day" of a day in the month you left. A day that cannot be loaded now says why and leaves the page as it was.
- **CLI:** When a usage budget lets only some tasks of a PBS or LSF array start, the others are no longer submitted to the scheduler, where they took an allocation only to exit at once.
- **CLI, Web UI, MCP:** `rotari cancel` no longer fails, leaving other jobs running, when a Slurm, PBS, SGE, or LSF job is waiting out its retry delay. A job that cannot be cancelled no longer keeps the request from the jobs after it: the others are cancelled, and the error names each job that was not.
- **CLI, Python client, MCP:** The `queue_revision` that `rotari check` and MCP's `rotari_check_project` report now always starts a run: after a start used one, the next check reports another, where a second guarded `retry` was refused before. `rotari_start_run` also takes it, which it always refused.
- Removing or replacing a config file at the moment rotari reads it no longer fails with `no such file or directory`; rotari looks for the file again.
- **Server:** When the supervisor of a run resumed with `rotari continue` crashes while submitting or waiting for jobs, `server.log` now records the error with the run's ID, as for other runs.
- **CLI, Server:** Recording which code a job runs from no longer takes git's index lock, so a `git add` or `git commit` in a job, or your own, no longer fails with "Unable to create '.git/index.lock': File exists" while other jobs of the run are being submitted.
- **CLI, Web UI:** A rotari installed with `go install github.com/rotari-dev/rotari/cmd/rotari@VERSION` reports that version instead of `rotari dev`, so it links its release notes and the Web UI's **Check for updates** can compare it.
- **CLI, Web UI, MCP, Python client:** `rotari host-report` no longer splits one Slurm node into two rows when older attempts recorded only its full hostname: they count on the node that newer attempts recorded with that hostname, and a suggested `--exclude` uses the node's Slurm name.
- **Web UI:** The Web UI's Recent jobs sorts its Elapsed column by time, so `42s` comes before `3m 05s` and `2h 07m`.
- **CLI, Web UI:** In `rotari jobs` and the Web UI's Recent jobs, a job that a later run failed again stays "failed again" after a newer run that only carries the failure on. Before, it went back to "still failing".
- **CLI, Web UI:** `rotari jobs` and the Web UI's Recent jobs name a run whose job list (`commands.json`) cannot be read, and list the rest. Before, the run's jobs were missing without a word.
- **MCP:** The agent tools' warnings, such as two jobs declaring the same output, no longer show absolute paths: a state directory reads `BASEDIR`, and other detected paths and hostnames are redacted.
- **CLI, Web UI, MCP, Python client:** A run's Failures by node and `rotari host-report` no longer suggest excluding a host whose jobs only stopped at a `--require-gpus` or `--require-free` requirement that no node could meet, because the job was allocated fewer GPUs or a shared file system is full.
- **CLI:** An array of one task, such as `--array 1-1`, now runs on PBS instead of failing as `qsub` refuses such an array.
- **CLI, Web UI:** `rotari probe-hosts --hosts` on Slurm, and a schedule that names `hosts`, now submit a host outside the default partition to a partition that has it. Before, `sbatch` refused the probe with `Requested node configuration is not available`, although `--dry-run` listed the host.
- **CLI, Web UI:** `rotari probe-hosts`, scheduled probes, and **Probe now** work with usage budgets: a probe records the GPUs and CPUs it takes, so it no longer keeps every later job from starting under a `gpu_hours` or `cpu_hours` budget, and a round that a budget or another error refuses leaves no jobs queued to block the next one.
- **CLI, MCP:** Repeating an asynchronous start with the same `--if-revision` now returns the run it started also with `--to-project`, and with `--smoke --then-run` once the real run has started. These failed with `project changed`.
- **CLI, Web UI, MCP:** A job that `rotari resubmit` runs again reads as `pending` until its next attempt starts, not as `failed`. While it waits for a slot, `wait -j` waits for it, `cancel --job-name` and filters reach it, and `rotari continue` runs it again if the run's coordinator stopped meanwhile.
- **Web UI, MCP:** The **Scheduled probes** form keeps what you typed when the section is folded, another schedule is saved, or a save fails, and a save that cannot reach the server says so. **Probe now** submits exactly the checks it showed. The MCP `change` tool's response names requested `require_gpus` and `require_free` changes.
- **CLI, Server:** In a repository where `git status` takes longer than a second, the tasks of an array are no longer submitted one `git status` at a time, and a process that git leaves running no longer holds up a run.
- **CLI, Web UI, MCP, Python client:** A Slurm job that `squeue` showed as ended, such as `NODE_FAIL`, keeps that result when Slurm then drops its record and `sacct` and the job's own status say nothing. Before, it became `unknown`, which is not counted as a failure and not retried automatically.
- **CLI, MCP:** After a smoke run fails and you fix the script, a new preview gives a new revision, so `run --smoke --async --if-revision` and MCP's `rotari_start_run` try the jobs again. They returned the failed trial before when the queue itself had not changed.
- **Web UI:** In a static export, pages of projects named `usage`, `hosts`, `projects`, `activity`, or `search` work, as do exports published below a directory with such a name or named `project`. A notification in a static demo opens its run instead of a missing page.
- **Web UI:** The Web UI's Usage page no longer cuts off the top of the focus outline around its window and state directory choices after you pick one.
- **Web UI:** The copy and send buttons of the command at the bottom of the Web UI's Usage page show their icons at full size again.

## v0.1.41 — 2026-12-22

### Added

- **CLI, Web UI, Python client, MCP:** New `rotari add --require-gpus N` and `--require-free DIR=SIZE` have the job's wrapper run `rotari probe` on the node before the command, so a job placed where it cannot use its GPUs or a full or missing scratch directory fails at once with `requirement not met on HOST: ...` instead of running. The failure kind `unmet_requirement` works with `--filter-failure-kind`, `--no-retry-on`, and `rotari lineage`, which names the hosts to exclude, except when the job asked for fewer GPUs than it requires or a shared file system is full: then it suggests requesting more or lowering the requirement. `change` replaces or clears them (`--clear-require-gpus`, `--clear-require-free`), and workflow manifests, executor profiles (`require-gpus`, `require-free`), Python `add()`/`change()`, MCP `add` and `change`, and the Web change API take them. The node needs the rotari binary that runs the run at the same path. The diagnosis of a job that could not use its GPU ("CUDA/GPU unavailable") now suggests `--require-gpus`.
- **MCP:** The agent MCP profile can now read and leave sticky notes on Web UI pages: `rotari_stickies_list`, `rotari_stickies_add`, and `rotari_stickies_append`, as the `cli` profile's `stickies_*` tools and `rotari stickies` do. They name state directories by `basedir_ref` and return no paths.
- **CLI, Web UI, MCP:** Each attempt now records the git or jj revision it started from, read as it
  is submitted, so code committed or edited while a run is going (by you or
  by an earlier job) no longer reaches later jobs unrecorded. `show -j`
  prints the attempt's own `Source:` and, when it differs, the revision the
  run recorded; `show -j --json` and the Web run page's attempts give it as
  `source`, and the Web job row flags an attempt that started from other
  code. The run also warns, once per new revision, naming the job and
  attempt, as in `job train attempt … started from git 2222… (clean), the
  run recorded git 1111… (clean) in /home/me/project`.
- **CLI, Server, Web UI, MCP:** A run's coordinator now keeps its own output in `coordinator.log` in the run directory instead of discarding it, so a coordinator that crashes leaves its Go crash report with the run. For an interrupted run with no recorded stop, `show`, its JSON (`interruption.crash`), the Web run page, MCP, and the ending of a synchronous `run` or `wait` name the crash, for example `it crashed: panic: ...`, and `rotari bug-report` includes the end of the log.
- **CLI, MCP:** A run whose coordinator stopped no longer goes quiet after its single `run.interrupted` notice. Until it is continued, released, or deleted, `status`, `show`, `lineage`, `wait`, `run`, `retry`, `add`, `change`, and `usage` print one warning naming every interrupted run of the state directory, whichever project they act on, with its unfinished job count and the `rotari continue … --dry-run` command for the oldest. MCP tools pass it on in `warnings`. This helps most when each experiment has its own project.
- **MCP:** The default `agent` MCP tool set has `rotari_note`, which adds a note to a run (`run_id`) or one job attempt (`attempt_id`), as `rotari note` does, so an agent can record what it concluded after reading a run's results. A note changes no result, so the tool needs no preview.
- **CLI, MCP:** `rotari retry` and `rotari run` warn at preview and start if another active run in the project is already rerunning the same job from the same saved run, or an interrupted run may still be rerunning it without its coordinator. The warning identifies the run to inspect, or to take over with `rotari continue`, without blocking intentional parallel work.
- **CLI, Web UI, MCP:** `rotari probe` inside a job saves its report in the attempt. `rotari show JOB` gives a `Probe:` verdict line and each report (so do `show --report` and the agent MCP's `rotari_get_job_info`), `show --json` and `/api/run` carry them as `probes` and `probe_verdict` in each attempt, and the Web run page gains a Probe column and a Probe button showing what the job saw; a GPUs cell is marked when the probe saw fewer GPUs than the attempt was allocated. Over SSH, and wherever the report cannot be saved, `rotari probe` warns and its exit code is unchanged.
- **CLI:** New `rotari probe` reports the CPUs, memory, NVIDIA GPUs, and disks a process can use on its node, and exits 1 when a requirement such as `--require-gpus 1`, `--require-cuda 12.1` (the driver supports that CUDA version), or `--require-free /scratch=50G` is not met. Put it in front of a job's command, as in `rotari probe --require-gpus 1 && python train.py`, so a job on a node where it cannot see its GPU or scratch space stops at once instead of running slowly for hours; the failure gets the diagnosis "Probe requirement not met on the node", grouped by host in `rotari lineage`. A shortfall every node shares, `--require-gpus` beyond `--allocated-gpus N` or `--require-free` on a full network file system, is noted as such.

### Changed

- **Web UI:** The Web UI's **Activity** page legend under the calendar now names only the selected day's projects; the month's other projects open with a **+N other projects this month** button. Clicking a project's name in the legend, in a lane of the day's timeline, or in **Where you worked** opens that project's page.
- **Web UI:** The Web **Activity** page shows a loading indicator while it waits for runs: the turning rotari mark until the first month appears, then "Loading…" in its toolbar, with the calendar dimmed, while another month loads. A month that fails to load now shows its error on the page instead of leaving the page unchanged.
- **Web UI:** The Web UI's **Activity** page marks each project with its patterned project icon, the same one it has in the sidebar and tables, in the calendar, its legend, and the day's lanes. Before, only the eight projects with the most running time in the month had their own colour and the rest were all grey, so they could not be told apart; now every project has its own mark, and keeps it from month to month.
- **CLI:** `rotari add`, with `--dry-run` too, shows the executor and executor options the jobs record (`executor=` and `executor_options=[...]`, and `executor` and `executor_options` with `--json`), so you can check what a profile or your config gives before adding.
- **CLI:** `change` now requires `--` before a replacement command when combining it with other edits. This prevents a split option value from silently replacing a job's command.
- **CLI, MCP:** `rotari change --run-id` now says that the queue holds all of the restored run's jobs, successful ones included, and `change` or `remove` on an empty queue says that `--run-id` would copy all of a run's jobs into the queue before the edit.
- **CLI, MCP, Python client:** `--run-id` and `--job-id` still take only IDs, but when a value is not found, the error now names the value and where rotari looked. If the value is a run name, the error lists the matching run IDs. If it is a job name, the error says to use `--job-name`. If the job ID is only in an older run, the error names that run for `--run-id`. Each hint also names the MCP argument. MCP `change` and `show` now take `job_name` as well as `job_id`.
- **CLI, Web UI:** Listings that read many runs, such as `rotari jobs`, `rotari runs`, the Web **Recent jobs**, run history, and **Usage** pages, no longer read the whole result file of each run they only need the times of. A run whose jobs record many written-file overlaps can have a result file of megabytes, and `rotari jobs` across every state directory took about a quarter of its former time on such a state.
- **CLI, MCP, Python client:** The machine `state` of `run`, `wait`, `show`, `lineage`, and `status` JSON now says what the run is doing in three cases that read differently before. A run whose coordinator stopped before it finished is `interrupted` instead of `unknown`, and `status --json` now says why in `interruption`, as `show --json` did. A smoke run whose checks failed is `failed`, agreeing with its exit code, instead of `succeeded`. When `wait --json` stops at `--timeout`, it reports the run's current state, usually `running`, with `timed_out: true` instead of `unknown`; its exit code is still 4. A run that finished while `status` or `wait --json` read it could also read as `unknown`; it now reads as running or finished.
- **MCP:** The MCP warning that jobs default to the `NONE` environment now comes once per MCP session for each project, with a note that it will not be repeated, instead of in every response that reports a run's environment (run and retry previews and starts, `continue`, `lineage`). Every response still reports `environment` and `environment_summary`, and a new session or another project gets the warning again.
- **Web UI:** The Web UI's **History search** and **Usage** menus of state directories, projects, and runs show each item's patterned icon in the list they open with the mouse or keyboard, not only on the chosen item. The list is used as before: the arrow keys, Home, End, Page Up, Page Down, or an item's first letters move, Enter, Space, or a click chooses, and Escape closes it. A touch still opens the browser's own list, without icons.
- **Web UI, CLI, Python client:** The Web **Recent jobs** page is one page across every registered state directory, under the sidebar's Views, with an icon of its own; state directories no longer have their own (their old `/_basedir/ID/jobs/` links open it with that one chosen). Choose one state directory, each shown with its icon, or all, and show running, failed, succeeded, or other jobs. Failed jobs show their cause and whether a later run fixed them, failed again, or is still running them, and can be grouped by cause with the hosts they ran on. The range bar shows the chosen state directories' runs. The page opens at once, with a loading mark until its jobs are listed. `rotari jobs --show running,failed` takes the same groups, `--json` adds `failure_cause` and `followup` to failed jobs, and a table of failed jobs alone adds CAUSE and SINCE. One state directory that cannot be read no longer fails `rotari jobs` or the page: it is named and the rest is listed.
- **CLI, Web UI, Python client:** `rotari runs` and the Web run pages now say what a released (`incomplete`) run left behind: `incomplete (released, 1 of 13 jobs unfinished)`, or `incomplete (released, retried by RUN_ID)` once a later run took its jobs. `runs --json` adds a `released` object with the release time, job counts, and the runs that retried it, and such a run's start time is shown instead of `-`. The lifecycle value and `--incomplete` filter are unchanged.
- **CLI:** A repeated option given on the command line, such as `add --executor-option`, `--env`, or `run --watch-dir`, now replaces the values configured for it instead of adding to them, as its environment variable already did. With `executor-option = ["--partition=gpu", "--gres=gpu:1"]` in `[add]`, `rotari add --executor-option=--partition=cpu` records only `--partition=cpu`. Executor profiles still append command-line options to their own.
- **CLI, MCP:** Run previews list the status and producing attempt of each carried job. Restoring a finished or ended run for editing now carries the results recorded by that run instead of reviving older origins.
- **CLI, MCP, Python client:** A `run` or `retry` preview's revision now covers the queue and the plan, not the project's other runs: `run --if-revision`, MCP `rotari_start_run`, and the real run of `run --smoke --then-run` no longer fail with `project changed` because another run of the project started or ended in between. A run's revision starts with `q`; `rotari check`, the Python client's `check()` and `rotari_check_project` report it as `queue_revision`, beside the project `revision` that edits such as `add`, `remove` and `delete` take. Passing one kind where the other is expected is refused with a message naming the kind the command takes.
- **Web UI:** In the Web UI sidebar, an expanded state directory lists its projects directly below its name, which opens its All projects page; the separate **All projects** row under each state directory is gone, and the state directory's name now carries that page's sticky-note dot and terminal-shell mark.
- **CLI:** On a terminal, the tables of `rotari show`, `jobs`, `runs`, and `projects` now fit the terminal's width. A table that is too wide truncates commands with `…` first, then shows finish times as the time of day for today and the date otherwise, then prints hosts once above the table when every job shares them or has none, and last truncates job names; IDs are never shortened. `runs` and `projects` show state directories under your home directory from `~`. `--wide`, `jobs --format`, and output to a pipe or file print the full table as before. Table columns now also count East Asian wide characters as two columns, so such names stay aligned.
- **CLI, Web UI:** `rotari web` now trusts the global config and a `--config FILE` for `allow-terminal`, `allow-exec`, `allowed-host`, and a control server's `host` and `auth-token` only when no other user can change them: the file and every directory leading to it must be owned by you or root and not writable by group or others (sticky directories excepted), as `launchers.toml` already must be. A file that fails is read like a project config for these options, with a warning naming the reason and the `chmod go-w` fix; its other options still apply.
- **Web UI:** A Web terminal shell opened from Activity, History search, or Usage no longer inherits `ROTARI_BASEDIR` and `ROTARI_PROJECT_NAME` from the environment `rotari web` started in, so `rotari` typed there no longer acts on that project unasked. Give `-b` and `-p`, or `cd` into a workspace. Other variables still pass on to every shell; the Environment variables guide now lists what a shell gets.
- **CLI, Web UI:** A job run with `--watch-dir` now lists at most the 10 most recent other jobs that wrote its files, and counts the rest in one line (`written_overlaps_omitted` in JSON). When many jobs write one shared file, the run's summary used to grow by megabytes and slowed every page that read it.

### Fixed

- **CLI, Web UI, MCP:** An asynchronous start that rotari refuses, such as `rotari run --async` after a competing start has already taken the queue, now always reports why instead of sometimes failing with `failed to contact server: EOF`. This also applies to `rotari continue --async`, continuing a run from the Web UI, and MCP run starts.
- **CLI, MCP:** Repeating an asynchronous run or retry with the same `--if-revision` request returns the run already accepted instead of failing with a stale-revision error. Reusing the revision with different inputs is refused.
- **CLI:** `rotari run --async --to-project NAME` and `rotari retry --async --to-project NAME` create the project `NAME` when it does not exist yet, as they do without `--async`, instead of failing with `server failed to start`.
- **CLI, Web UI, MCP:** `show`, `jobs`, the Web UI, and MCP `show` no longer report a job as failed while its run may still retry it, such as during its retry delay or the moment after its attempt exits. The job reads as `running` until the run records its final result, as `resubmit` and `cancel` already treated it.
- **CLI, Web UI, MCP:** Cancelling a job, or its whole run, while the job waits out its retry delay now takes effect within a second. Before, the job read as running and the run stayed active until the delay ended, which with `--retry-delay 1h` meant an hour.
- **CLI, Web UI, MCP:** `cancel --job-name`, `--stage`, `--matrix`, `--filter-state pending`, and the cancel of an array now select a job waiting out its retry delay, so the run does not retry it. Before, such a job read as finished, the selection skipped it or matched nothing, and the run started it again. A job blocked by a failed dependency is now finished rather than pending to these selections.
- **Server:** A crash while a job is being submitted or waited for is now written to the state directory's `server.log` with its run ID and stack, as a crash of the run itself already was. Before, it reached only the run's coordinator log.
- **CLI, Web UI, MCP:** A scheduler submission that rotari retries after a transient failure, such as an unreachable Slurm controller, is now one of the run's warnings, which `show`, the run's JSON, MCP, and the Web run page list. Before, a run started in the background or from the Web lost the retry message.
- **CLI:** `rotari info` no longer fails with nothing reported when one project's supervisors or runs cannot be read: it reports the other projects, names that project in an error and under `unreadable_projects` in `--json`, and exits non-zero.
- A `rotari run` started inside a job of a run that watches directories no longer records written files, or searches declared outputs, from the outer run's settings: each run sets `ROTARI_WATCHED_DIRS` to its own list, empty when it watches none.
- **Web UI:** Searching for jobs with a condition on the project or the run no longer lists one extra, empty job row per run.
- **CLI, Web UI, MCP:** `retry` and `copy` without a run ID, in a project whose runs are all still running or interrupted, no longer say the project has no previous run: they name the newest run and give the `rotari wait` command, or the `continue` and `unlock` commands that recover an interrupted run.
- **CLI, Web UI, MCP:** A notification command of a run started inside a rotari job no longer gets that job's variables, such as `ROTARI_ATTEMPT_ID`, `ROTARI_JOB_DIR`, and `ROTARI_LABEL_FILE`, so a `rotari` command it runs, or a label it writes, does not act on that job.
- **CLI, Web UI, MCP:** Cancelling a job that waits behind a full concurrency limit, such as `--local-concurrency 2` with ten long jobs, now marks it cancelled within seconds, and its dependents stop waiting, instead of leaving it `pending` until a slot frees.
- **CLI, Web UI, MCP:** `rotari resubmit` without new options or `--cancel` says why it skips each job more exactly: a job still waiting to be submitted is no longer called running, and a job that has not started its next attempt is no longer told to take new options it was not given.
- **CLI, Server, MCP, Python client:** `rotari run` and `retry` with `--run-id R --job-id X` now say that job ID `X` was not found in run `R` when it is not among that run's jobs. They used to say it was not found in the queue, although they looked only in run `R`.
- **Web UI:** On a run's page, Cancel selected, Suspend, Resume, and Select failed/unfinished work for jobs shown as `running (recorded)`, `suspended (recorded)`, or `waiting (recorded)`, and the Resubmit dialog no longer promises to resubmit a running or queued job that would be skipped unless you check "Stop running jobs first".
- An SGE job name made from a long job name starting with a digit keeps the whole `rotari show ATTEMPT_ID` at its end, and scheduler job names replace invisible format characters, such as a right-to-left override, with `_` as they do control characters.
- **CLI:** `rotari server status` and `rotari server shutdown` no longer give up on the whole state directory when one project's supervisors cannot be read: they name that project, still list or stop the others, and exit non-zero.
- **CLI, Web UI:** `rotari show`, `jobs`, and the Web UI's job lists no longer cut a long command in the middle of a multi-byte character, which printed a broken character before `...`. Commands are now shortened between characters, by the columns they take, so a command of Japanese or other wide characters is no longer cut at about a third of its width.
- **CLI, Web UI:** On Slurm clusters whose nodes report a fully qualified hostname, such as `gpu12.cluster.example`, the `--exclude` that `rotari lineage`, `show` failure groups, and the Web run page suggest for `unreadable_path` and `unmet_requirement` failures, and for hosts where jobs failed quickly, named that hostname, which `sbatch` rejects as an invalid node name. Jobs now record the node's name as Slurm knows it (`SLURMD_NODENAME`), and the suggestions and `resubmit:` / `retry:` commands exclude the node by that name. The host lists and `--filter-host` still use the hostname. Results recorded before this change keep suggesting the hostname.
- **CLI, Server:** A Slurm job whose own status file or accounting record arrives late, through an NFS cache or slurmdbd lag, now keeps its real exit code and hosts. Before, as soon as `squeue` reported it ended (such as `FAILED`), rotari recorded exit code 1 from that state. Rotari now waits up to 60 seconds for either record before falling back to the `squeue` state.
- **CLI, MCP:** An invalid `[smoke]` setting is reported with the config file it is in, as other config errors are.
- A later SSH job now prunes, after the 30-day retention, the remote state of an SSH job that ended before its process could be recorded, such as one whose `--require-readable` check failed at once; before, such directories were kept for good.
- **CLI, Web UI, MCP:** The hint for jobs that failed at startup without logs on one Slurm node no longer suggests a retry's `--executor-option=--exclude=NODE` when those jobs have their own executor options, which it does not reach; it says to add `--exclude=NODE` to the jobs' executor options, as the failures-by-node suggestion does.
- **CLI, MCP, Web UI, Python client:** `unlock` no longer needs `--assume-stopped` to release a run whose Slurm or PBS jobs have ended and been purged from the queue. When `squeue` answers `Invalid job id specified` (or `qstat` answers that the job is unknown or finished) and accounting has a terminal record, the job now counts as stopped. Before, every such job was `unknown`, so releasing an interrupted run always took an attestation. Other queue failures still leave the job unknown.
- **CLI, Web UI:** `usage`, `show --json`, and the Web run page no longer count a job of an interrupted run as running for ever. Its time ends at the coordinator's last heartbeat once no heartbeat has come for six minutes, and stays there after `unlock`. Before, it grew until the run was unlocked, and then ended at the unlock.
- **CLI, Web UI, MCP:** One run that cannot be read, such as one written by an unreleased build, no longer fails `rotari usage`, the Web **Usage** page, or duration estimates for every other run. It is left out and named, with its state directory and the reason, in a warning and in the JSON's `unreadable_runs`; `rotari run --dry-run` and a project's queue estimates say so too. Asking for that run alone with `--run-id` still fails with the reason.
- **Web UI:** On the run page, Cancel selected now also cancels jobs waiting in their executor's queue, such as Slurm jobs shown as `waiting (recorded)`, and is offered whenever a checked job can be cancelled, not only when one is running.
- **Web UI:** The Web change API refuses `expect_written` with `clear_expect_written`, and `require_written` with `clear_require_written`, as `rotari change` refuses the same pair, instead of setting the list.
- **CLI, Web UI:** `rotari web` with job control, the default, now reads `host` and `auth-token` only from the command line, the environment, the global config, or `--config FILE`, as it already did with the terminal or launchers on. A workspace, basedir, or project config can no longer choose the token or address of a server that controls jobs; its value is ignored with a warning, and a token is generated when none is set. Only a read-only server (`--allow-control=false`) still reads them from every config.
- **Web UI:** `rotari web` removes its launch directory on exit when the temporary directory is on NFS, instead of leaving an empty `rotari-web-launches-*` directory behind.
- A job on a host whose name contains a quote, a backslash, or a control character no longer leaves an unreadable `status.json`, which made its result unknown.

## v0.1.40 — 2026-12-19

### Added

- **CLI, Web UI, Python client:** `rotari change --set-executor-option=--mem=56G` sets one executor option in
  the selected jobs' own options and keeps the others: a `--mem=` word is
  replaced where it stands, and the option is appended when the job has none.
  It refuses, changing no job, a job that takes its options from the run, and
  an option given as a bare `--mem 32G`. `POST /api/change` takes the same
  options as `set_executor_options`. To raise memory for the failed jobs of
  a finished run, run `rotari change -r RUN_ID ... --set-executor-option=...`
  and then `rotari retry`. The help of `resubmit --executor-option` now says
  that sbatch uses the last of two values for one option, and the help of
  `--total-concurrency` and `--tag-concurrency` points to the
  `[concurrency.project]` and `[concurrency.basedir]` limits shared by runs.
- **CLI, Web UI, MCP, Python client:** `rotari continue` resumes an interrupted run under a replacement coordinator, reattaching supported active jobs without submitting them again. The Web Recover dialog, MCP tools, and Python client can preview and start the same handover; each generation is recorded in inbox notifications.

  The Web Recover dialog requires explicit acceptance when the coordinator's
  environment changed, matching the CLI, MCP, and Python client.

  When a run is interrupted, the CLI, Web run list and details, MCP, and
  notifications show how to preview and continue it before suggesting
  `unlock`. For registered runs, `rotari continue RUN_ID --dry-run` works
  without a project or state directory.
- **CLI, Python client:** `rotari lineage --latest RUN_ID` follows the jobs of one run through the
  project's later runs and shows each job's newest run, job ID there, and
  status, so a record that keeps the ID of the run it started does not read a
  job that a retry fixed as still failing. Jobs are followed through the
  origins that retries, copies, and runs record, and otherwise by name, so a
  job added again and run separately is followed too; the `MATCHED BY` column
  and `matched_by` in `--json` say which applied.
- **MCP:** The MCP `change` tool takes `set_executor_options`, which sets single executor
  options as `rotari change --set-executor-option` does, and `timeout`, so an
  agent can raise a job's memory or time limit before a retry without the CLI.
- **MCP:** The default `rotari mcp --listen` tool set now includes `continue`. Preview
  with `dry_run: true`, then continue an interrupted run on the listener's
  host without changing its run ID or resubmitting active jobs.
- **CLI, Server, Web UI, Python client, MCP:** `rotari resubmit --dry-run` and **Preview** in the Web dialog show what the
  active run would do, including commands and executor options, without
  stopping or submitting jobs. When starting from a saved run, `retry` and
  `run` warn about resubmit options they would drop. Use
  `--use-resubmit-options` to keep additions such as `--exclude=ks600` on
  the affected jobs only, without editing the queue.

### Changed

- **CLI:** `rotari lineage RUN_ID` prints the run's `Lifecycle:` line as `show` does:
  for an interrupted run, how its coordinator stopped (the signal, time, and
  host) or that no stop was recorded, how many jobs were never submitted, are
  running, or are unknown, and the commands that recover the run.
  `lineage --json` includes the same `interruption` object.
- **CLI, Web UI:** When jobs fail because a `--require-written` output is missing, their
  failure group in `lineage`, `show`, and the Web now suggests a fix: correct
  the command or pattern if the job should write the output, and otherwise
  change the declaration with `rotari change` (`--require-written` or
  `--clear-require-written`, with `--expect-written` to keep a warning)
  before `rotari retry`, since a retry alone checks the same declaration.
- **CLI:** An unknown option now names the options it most likely meant, for example
  `rotari status --project` answers `did you mean --project-name (-p)?`, and
  is still rejected. `add` and `change` report unknown options in the same
  words as other commands, with the pointer to `--help`, instead of Go's
  `flag provided but not defined`.

### Fixed

- **CLI, Web UI:** A job with `--require-written` outputs that finished after its run's
  coordinator stopped no longer shows as failed with `missing_written` when it
  wrote its outputs. `show`, `lineage`, the Web run, and `retry` now check its
  recorded outputs against its declarations when they read it, so it succeeds
  or fails as the coordinator would have judged it, and `retry` reruns only
  jobs that really missed an output.
- **Web UI:** Choosing a project in a relinked terminal window no longer leaves the opening
  tab on the previous project if it misses the window's navigation message.

## v0.1.39 — 2026-12-18

### Breaking

- **MCP:** Both MCP profiles ignore command defaults inherited from the server's
  environment and warn by name. Move defaults such as `ROTARI_RUN_SLURM_OPTIONS`
  and `ROTARI_WATCH_DIR` to the workspace config or supply tool arguments.
- **CLI, MCP, Python client, Web UI:** MCP jobs now default to `NONE`: standard `PATH`, job variables and rotari
  metadata, without inherited `HOME` or virtual environments. To restore
  inheritance from the MCP server, put `mode = "ALL"` under `[environment]`.
  The same section applies to CLI and Python runs, which still default to
  `ALL`. A declaration requires `mode`; use `pass` to select names and `set`
  for literal values. Web run snapshots hide `set` values.

### Added

- **CLI, Web UI, Python client:** `rotari change --set-env KEY=VALUE` adds or replaces named environment variables without dropping the job's other variables. `--env` remains a whole-environment replacement.
- **MCP:** The MCP `cli` profile can preview and revision-guarded apply a one-job queue edit, including adding environment keys or clearing required-written outputs.
- **CLI, MCP:** Run previews, receipts and `context.json` identify the job environment mode
  and its source without listing inherited values.
- **Web UI:** `rotari web` shows a small patterned icon before each state directory, project, and run name: in the sidebar, the page path, tables (Home, All projects, a project's runs, Recent jobs, Activity, Usage, the queue, and History search results), and the chosen item of the History search and Usage menus. The icon is drawn from the state directory's path, the project's state directory and name, or the run's state directory, project, and run ID, so each one gets the same icon on every page, and a same-named project or run elsewhere gets a different one.

### Changed

- **CLI:** `rotari bug-report` now includes the latest attempt ID and observed state for each job in cancellation records, making delayed-retry cancellations easier to diagnose.
- **CLI:** `rotari lineage` prints run summaries and failure causes before full run notes, so long notes no longer hide the results.
- **Web UI:** The run page's load average section names the host whose load it charts, the host the run's supervisor ran on, as `Load average (HOST)`, so it is not taken for a job's host.
- **CLI, MCP, Python client:** `run` and `retry` now say when they use a saved run instead of the next
  queue and how many jobs stay queued. `change --run-id` confirms that it
  edited only the queue, not the saved run.
- **CLI, Web UI, MCP, Python client:** Failed Slurm jobs can include `sacct` state and memory evidence in their diagnosis, including comparable peak and requested memory, without treating exit 137 alone as proof of out-of-memory.
- **Web UI:** `rotari web` now opens on a **Home** page that says which server answers (rotari version, binary, masterdir, host, process ID, and start time, also at `GET /api/server`) and lists every registered state directory with its path, number of projects, and runs of the last 7 days (running, all, failed, and the latest), below the runs running now. The rotari brand and a new **Home** link in the sidebar return to it, and the sidebar's Views links now have icons. A state directory's **All projects** page moved to `/projects/` (`/_basedir/ID/projects/`); links to `/_basedir/ID/` still open it. Static exports are unchanged.

### Fixed

- **CLI, Web UI, MCP:** Cancelling a job during a retry delay now prevents its next attempt from starting.
- **MCP, Server:** Runs started through MCP now register and share global concurrency limits
  in the server's `--masterdir`, even when `ROTARI_MASTERDIR` is unset or
  points elsewhere. This also applies to the full run after a smoke test.
- **MCP:** Agent-profile runs now honor configured execution settings such as retry
  counts, executor options, watched directories, and whole-array retries.
  Preview shows their sources and must be repeated if they change. Configured
  job selectors and actor are ignored with a warning.
- **Web UI:** While `rotari web` loads a page, it no longer titles every page **All projects**: the page shows a loading indicator until its contents arrive, and a page whose first load fails is titled **Could not load rotari state** above the server's message.

## v0.1.38 — 2026-12-17

### Breaking

- **CLI, Web UI, Python client, MCP:** A run no longer limits itself to 8 local jobs and 8 submitted jobs per executor
  unless told otherwise: without `--local-concurrency`, `--batch-concurrency`, or
  `--<executor>-concurrency` (or the same keys in `[run]` config), every ready
  job starts or is submitted at once. `0` also means no limit, and a negative
  value is an error, including a negative `--<executor>-concurrency`, which
  was silently ignored. `rotari status` shows `local=no limit`, `run --dry-run`
  estimates with `concurrency=none`, and the Web usage page estimates as if
  every queued job runs at once. To keep the old behavior, set
  `local-concurrency = 8` and `batch-concurrency = 8` under `[run]` in your
  config.

### Added

- **CLI, Python client, MCP:** Executor profiles: define an executor and its options once as a
  `[profiles.NAME]` table in a config file, such as
  `[profiles.large-gpu]` with `executor = "slurm"` and
  `executor-option = ["--partition=p1,p2", "--exclude=gpu12"]`, and add jobs
  with `rotari add --profile large-gpu` instead of copying the options. The job
  records the profile's executor and options in place of the configured
  `[add]` ones, with any `--executor-option` appended; later edits of the
  profile do not change it. `[add] profile` and `ROTARI_ADD_PROFILE` set a
  default profile, and `rotari change --profile NAME` moves queued jobs to
  one. The Python client and the MCP `add` tool take `profile` too. See
  "Executor profiles" in docs/CONFIGURATION.md.
- **CLI, Web UI, MCP, Python client:** `rotari lineage RUN_ID` prints `Failures by node:`, counting on each host where jobs failed how many failed, failed within 60 seconds, succeeded, and are running. A host where two or more jobs failed within 60 seconds while jobs ran on other hosts, such as a node that cannot see a file system, gets a suggestion to exclude it, with a `resubmit:` command while the run is going or a `retry:` preview once it has finished. `lineage --json`, `rotari_run_summary`, and the Web API carry the counts as `nodes`, and the Web run page shows the suggestion under Failure causes.
- **CLI, Web UI, Python client, MCP:** `rotari add --require-readable PATH` checks on the node, before the job's command starts, that a path such as a shared file system's directory can be read. On a node that cannot see it, the job fails at once without running its command, with the error `required path not readable on HOST: PATH`. Such failures have the failure kind `unreadable_path`, and `rotari lineage` lists their hosts and suggests excluding them, such as with `--executor-option=--exclude=HOST` on Slurm. A working directory the node cannot enter is now recorded the same way, with its host, instead of leaving the attempt without a status. `change`, workflow manifests (`require_readable`), the Python client, MCP `add`, and the Web change API take the paths too.
- **CLI, Web UI, Python client:** `rotari resubmit --executor-option` now gives the new options to jobs of the active run that have not been submitted yet, such as those waiting for a dependency, a free slot, or a retry delay: they are reported as `updated`, keep their place, and are submitted with the options appended (for Slurm, a later `--partition` wins), without being stopped or run an extra time. Jobs already submitted are still skipped, naming `--cancel` and, for Slurm, `scontrol update`. `rotari change`, which edits only the queue for the next run, now prints the `rotari resubmit` command that applies new executor options to an active run's unfinished jobs, and the Web UI shows that warning when a queued job is saved.
- **CLI, Web UI, Python client, MCP:** Concurrency limits across runs: `[concurrency.global]`,
  `[concurrency.basedir]`, and `[concurrency.project]` tables limit the jobs
  submitted or running at once of every run, of a basedir, or of a project,
  with keys `total`, an executor kind such as `slurm`, `batch`, and `tag.KEY`
  (`tag.idea = 10` allows 10 jobs per value of the tag `idea`), so a loop of
  several runs no longer has to count `squeue`. They are read only from the
  global, basedir, or project config, and the Web UI won't save one elsewhere.
  `[concurrency.run]` takes the same keys for one run, with the new
  `run`/`retry` options `--total-concurrency` and `--tag-concurrency KEY=N`. A
  held job shows a wait such as `global total limit (50/50)`, and
  `rotari status` lists the limits and counts under `Limits:`. Runs started
  by the MCP `agent` profile now honor these and `[concurrency.run]` limits.
  Runs started before a limit was set, or by older versions, are not counted.
  See "Shared concurrency limits" in docs/CONFIGURATION.md.

### Changed

- **CLI, MCP:** `rotari unlock --help`, the MCP `unlock` tool, and `rotari guide` now say
  what `--dry-run` prints (whether `unlock` may recover the run, whether it
  would finalize or release it, and the evidence about its coordinator and
  jobs) and to run it before `rotari unlock`.

### Fixed

- **CLI, Python client:** `rotari change --executor-option` accepts repeated values, and the Python client passes a list as separate options.

## v0.1.37 — 2026-12-17

### Breaking

- **CLI, Web UI:** `rotari web` now has the Web terminal (`--allow-terminal`) and command
  launching (`--allow-exec`) on by default, as it already requires sign-in.
  It says so when it starts, and with a generated token, how to serve without
  authentication. Turn either off with `--allow-terminal=false` or
  `--allow-exec=false`, in the environment, or in any config;
  `--allow-control=false` and `--static-dir` turn both off. Because the
  terminal is now on, `host` and `auth-token` in a workspace, basedir, or
  project config are ignored with a warning: set them on the command line, in
  the environment, or in the global config. A detached server started by an
  earlier version runs with different options; stop it with
  `rotari web --shutdown` before starting a new one.

### Added

- **Python client:** Edit, remove and copy queued work from Python, preview a queue reset, and
  query runs, jobs, status, lineage, usage and notifications as decoded JSON.
  The client can also list projects and state directories, inspect the current
  context, and list, add or append to Web UI sticky notes.
- **CLI, Web UI:** Releases now come with notes, on GitHub and in the documentation's Changelog.
  A release build links its own notes from the Web UI's Settings menu, and
  `rotari version` prints the link on a second line.

### Changed

- **Web UI:** Job notes in the Web UI are rendered as Markdown, like run notes. Raw HTML remains escaped, and links are limited to HTTP(S).
