# Web UI

<iframe src="https://www.youtube-nocookie.com/embed/UjoVz2AfFSw" title="Every project and past run in one Web UI" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

`rotari web` serves a UI for your runs: job state, logs, history across
projects, artifacts, and config. It is a separate process from `rotari run`:
stopping it never affects runs, only its [terminal](#terminal)'s shells and the
commands it [launched](#launching-commands).

```sh
rotari web   # http://127.0.0.1:<default port>
```

By default the server has job control, a [terminal](#terminal) panel
(`--allow-terminal`), and [launching](#launching-commands) of TensorBoard and
other viewers (`--allow-exec`). Since rotari v0.1.37 the terminal and
launching are on by default, as job control already was; `rotari web` says so
when it starts. Turn either off with `--allow-terminal=false` or
`--allow-exec=false`, or in the global config or the environment (see
[below](#setting-them-in-a-config-or-the-environment)).

With job control, the server requires a token. Unless you set one, it
generates one and prints a URL that signs you in with it, and how to serve
without one:

```text
Job control (on by default; --allow-control=false turns it off) requires authentication. Open this URL to sign in:
  http://127.0.0.1:8787/_auth/login?token=3f9c...
...
To serve without authentication, read-only, pass --allow-control=false, which turns off --allow-exec and --allow-terminal, on by default, too.
```

Open that URL; the token leaves the address bar once you are signed in.

On a remote machine, forward the port, then open the printed URL on your
machine. Forward the same port number, so the URL works as printed:

```sh
# on the remote machine
rotari web
# on your machine
ssh -L 8787:127.0.0.1:8787 user@remote
```

The [read-only demo](https://rotari-dev.github.io/rotari/_views/#page=../&open=../tableview/0/&name=Table%20viewer&open=../apps/0/&name=TensorBoard&show=page) needs no
installation.

## Choosing a mode

Each mode adds capability, and with it, risk. Pick the smallest one that does
what you need. The default has job control, the terminal, and launching.

| Mode | Command | What the browser can do | Token |
| --- | --- | --- | --- |
| Static export | `rotari web --static-dir DIR` | Browse a snapshot as plain files; nothing is served live. | n/a |
| Read-only | `rotari web --allow-control=false` | View everything the live server serves; control and file-write APIs return `403`. | Recommended beyond loopback |
| Control | `rotari web --allow-exec=false --allow-terminal=false` | Also copy, change, remove, cancel, and clear jobs, edit queues, and save config files and notification commands. | Always required |
| Terminal | `rotari web --allow-exec=false` | Also open a shell on this host, as you. | Always required |
| Launching (default) | `rotari web` | Also run registered commands and built-in services against artifacts. | Always required |

Job control does not start runs; only `rotari run` does. `--allow-exec` and
`--allow-terminal` need job control: `--allow-control=false` and
`--static-dir` turn them off when they are on only by default, and are
rejected with them given on the command line, in the environment, or in a
config.

The project overview counts running and interrupted runs independently.
A project may contain several active runs; each run page's cancel, resubmit
and recovery actions target that run, not its siblings. The runtime banner
lists all owners and supervisors and warns about unresolved interruptions.
The next queue stays shared. Deleting a settled run is allowed beside active
siblings, but deleting the whole project is disabled while any run is open.

Project and activity summaries show recorded interruption notices without
querying schedulers; open a run's detail for fresh remaining-work counts.
Runs started with the CLI's
[`--expect-written`](RUNNING.md#expected-outputs-in-ordinary-runs) show missing
write warnings in their job table and Artifacts view, without changing job
success. The same structured warnings are available through the run and
artifact APIs, including for carried results.

## Options

See the [CLI reference](CLI_REFERENCE.md#rotari-web) and
[Environment variables](ENVIRONMENT_VARIABLES.md).

### Stopping and detaching

At a terminal:

- **Ctrl-C** stops the server.
- **Ctrl-D** detaches it: it keeps running in the background, as with
  `--detach`. Stop it with `rotari web --shutdown`.
- **Closing the terminal**, SIGHUP, SIGTERM, or killing `rotari web` follows
  `--disconnect-action`: `stop` (default) or `detach`. In a config, set it under
  `[web]`; the top-level `disconnect-action` and `ROTARI_DISCONNECT_ACTION` are
  for runs.

There is one detached server per user and host. Running `rotari web` again at a
terminal with the same options attaches to it and shows its log; Ctrl-D or
closing the terminal then leaves it running, and Ctrl-C stops it. With different
options, it starts a second server.

Without a terminal, as from a script or a service, and with the default `stop`,
it serves in its own process and SIGTERM stops it.

### Setting them in a config or the environment

Each option except `--artifact-root` can also go in a config file, at the top
level or under `[web]`, or in its environment variable. For example, in
`~/.config/rotari/config.toml`:

```toml
[web]
allow-exec = false
terminal-max-shells = 16
```

`allow-terminal`, `allow-exec`, and `allowed-host` are read only from the
command line, the environment, the global config, or a file named with
`--config`; so are `host` and `auth-token` on a live server with job control,
the default, since whoever chooses the token chooses who can control jobs
(only a read-only server, `--allow-control=false`, reads them from every
config). A workspace (`.rotari.toml`), basedir, or project config may have been
written by someone else, so its values for them are ignored with a warning.

The global config and a `--config` file count only when no other user can
change them: the file and every directory leading to it must be owned by you
or root and not writable by group or others (sticky directories such as
`/tmp` excepted), the check `launchers.toml` also passes. A global or
`--config` file that fails it is read like a project config for these
options, with a warning that names the reason and the fix (for example
`chmod go-w ~/.config/rotari`); its other options still apply. Workspace,
basedir, and project configs stay untrusted whatever their permissions, since
their content can come from someone else; for a token per project, use
`--config FILE` or `ROTARI_WEB_AUTH_TOKEN`.

With `allow-terminal = true` or `allow-exec = true` in the global config or the
environment, `--static-dir` is rejected, as it is for `host` there; use
`--config FILE` with a file without them for the export. Set to `false`, they
do not conflict with it.

A workspace, basedir, or project config may still turn the terminal or
launching off (`allow-terminal = false`), since that only narrows the server,
but cannot turn them on, nor set `host` or `auth-token` while job control is
on.

Settings in the Web UI cannot change `auth-token` in a config file; edit the
file directly.

## Reaching the UI

- **Same machine:** open the sign-in URL `rotari web` prints. Every user of
  the host can reach a loopback port, so job control always requires the
  token; only `--allow-control=false` serves without one.
- **Remote machine:** keep the loopback binding, forward the printed port
  (8787 unless it is taken) with `ssh -L` to the same local port, and open the
  printed sign-in URL. Launched services use the same port.
- **Shared network:** set a token and put an HTTPS reverse proxy in front;
  sign-in is refused over plain HTTP except on a direct loopback connection.
  Allow its `Host` name with `--allowed-host`: without it, requests that change
  state, and with `--allow-exec` or `--allow-terminal` every request, are
  refused with `421`. The terminal needs WebSocket connections to
  `/_terminal/ws`.

The printed URL, `/_auth/login?token=TOKEN`, signs you in with the token; you
can also sign in on the form with the user name `rotari` and the token as the
password. The session lasts 12 hours. API clients send
`Authorization: Bearer TOKEN` or `X-Rotari-Token: TOKEN`. Whenever a token is
required, one is generated and printed, with its URL, unless you set it; set
`ROTARI_WEB_AUTH_TOKEN` to keep one token across restarts. Prefer it to
`--auth-token`, which shows in the process list. With a token you set, rotari
prints the URL with `TOKEN` in place of the token, which it never prints.

Every request that changes state must come from the Web UI's own page or an
API client: it needs an `Origin` equal to the server's own address, or, without
one, the `X-Rotari-Token` or bearer header, and a request to `/api/` must be
`Content-Type: application/json`. A page on another site therefore cannot
change anything, even in a browser that is signed in.

The token is authentication, not encryption. See
[Security model](SECURITY.md) before exposing the server, and
the [FAQ](FAQ.md#is-rotari-web-safe-to-expose-beyond-127001).

## What you can do

- **Home:** the server's address opens **Home**, which says which server
  answers (rotari version, what it was installed from, binary, masterdir, host, process ID, and start
  time) and lists every registered state directory with its path, its number
  of projects, and its runs of the last 7 days (running, all, failed, and the
  latest), below the runs running now in any of them. Click a state directory
  to open its **All projects**
  page, at `/projects/` (`/_basedir/ID/projects/` for another state
  directory; links to `/_basedir/ID/` still work). The **rotari** brand and
  **Home** in the sidebar come back to it (live server only).
- **Runs and jobs:** state, attempts, logs, and reports. A report is never
  [sent anywhere](FAQ.md#does-the-web-ui-send-run-details-to-an-ai-service).
  A job's [label](RUNNING.md#array-and-matrix-jobs) appears under its name,
  with a copy button, and each attempt's in the attempt menu.
  A [smoke run](RUNNING.md#smoke-runs) is labelled **smoke** in its project's
  run list and on its page, which gives each job's PASS or FAIL with its
  cause, fix, and missing `expect_written` patterns, and links to the real
  run `--then-run` started or says why none started.
- **Dependencies:** a run page draws the run's dependencies as a graph, when
  it has any. An array or a matrix is one box with a cell per task or
  combination, coloured by status, or a bar of statuses above 200 cells. A
  thin line waits for all of the other box, a thick one for matching jobs
  ([`--depends-on-task`](RUNNING.md#task-to-task-dependencies)), and a dashed one only for the finish.
  Point at a cell to light the jobs it waits for and those waiting for it; on
  a failed job this reaches everything the failure blocked, and on a blocked
  job it leads back to the failure. Click a cell for the job's actions.
- **Which code a run executed:** the **Source** column of a project's run list
  gives the jj change or git commit
  [recorded for the run](INSPECT.md#which-code-a-run-executed). Point at one
  to light the other runs of the same code, or sort by the column to put the
  runs of one change or commit together. Git runs with uncommitted changes
  are marked and never shown as the same code, since the commit does not say
  what they ran. Jobs carried from an earlier run are not covered.
  Open **Source history** above the list
  ([example](https://rotari-dev.github.io/rotari/project/tuning/)) to see
  those commits as a graph, as
  `git log --graph` or `jj log` draws it, with the runs beside each one. A jj
  change is one point with a line for each version that ran, and long
  stretches without runs are folded. It is read from the repository on the
  server's host, so a commit that was removed since, or a repository that is
  not there, is listed without its place. Commit descriptions show to
  everyone who can open the page; a static export leaves them out.
- **What a commit changed:** click a commit ID on a project or run page, or a
  change ID in **Source history**, to see its description and the diff of each
  file. It is read from the repository on the server's host, so it works for
  commits that were never pushed. For a jj change it shows the version that
  ran, even if it was rewritten since. Uncommitted git changes were not
  recorded and are not shown. Very long diffs are cut, and say so. Everyone
  who can open the page can read these diffs, but only for commits that the
  project's runs recorded or that lie between them; a static export has none.
- **Links to commits on GitHub and GitLab:** the **↗** beside a commit ID, and
  the link in the opened commit, open it on the website of the repository's
  remote. On `github.com` and `gitlab.com` this works by itself. For another
  host, such as your organization's GitLab, the opened commit and **Source
  history** ask whether it is **GitHub**, **GitLab**, or should have **No
  links**. The answer is kept in this browser for every repository on that
  host; change it in **Settings**. Gitea and Forgejo work as **GitHub**. Only
  commits that were on a remote at the last fetch or push have a link; the
  opened commit says why another has none. A jj commit that was rewritten
  before it was pushed links to the pushed version of its change, which may
  differ from the code that ran. An SSH host alias of `~/.ssh/config`, or a
  website on another host or port than the remote, gives a wrong address:
  choose **No links** for it.
- **Recently viewed:** the sidebar lists the run and project pages you opened
  last, from any state directory, so you can go back to a run after looking at
  **History search** or another page. The one before the current page is at the
  top. It shows five, or up to 30 with **Show all**. The list stays in this
  browser and is not sent to the server; another browser, or the same server at
  another address or port, has its own (live server only).
- **Several projects and state directories:** switch from the sidebar, where
  each state directory's name opens its All projects page and, expanded,
  lists its projects below it; or look
  across them with **Activity**, **Recent jobs**, and **History search** (live
  server only). `rotari gc` unregisters a state directory marked **missing**.
  With job control, the **+** by **Registered basedirs** creates an empty
  state directory on the server, as `rotari basedirs create PATH` does, and
  opens it. Give an absolute path, or one starting with `~/` for the home of
  the user running the server. A directory that is already a state
  directory is only registered; any other directory that is not empty is
  refused. An empty state directory's page says how to add its first
  project, and its stickies and shells work before it has one.
- **Recent jobs:** **Recent jobs** in the sidebar (`/jobs/`) lists running
  and recently finished jobs of every registered state directory on one page;
  a state directory's own address (`/_basedir/ID/jobs/`) opens it with that
  one chosen. Choose one **State directory** (each shown with its icon) or
  all, and which jobs to
  **Show**: running (also waiting, pending, suspended), failed (also
  blocked, cancelled), succeeded, and other. A failed job's **Cause** is
  the one its run page gives, and **Since** says whether a later run fixed
  it, failed it again, is running it again, or whether it is still failing,
  linking the newest run that has the job. **Group failed jobs by cause**
  puts them under their causes, with counts and the hosts they ran on. Pick
  when the jobs finished with **1h**, **6h**, **24h**, or by dragging on
  the bar of runs below them. The page opens at once and shows a loading
  mark until its jobs are listed. A state directory
  that is gone or cannot be read, or a run whose jobs cannot be read, is
  named above the table, and the others are listed.
- **Icons for names:** each state directory, project, and run has a small
  patterned icon before its name in the sidebar, the page path, tables,
  search results, and the **History search** and **Usage** menus, both
  on the chosen item and on each item of the list a menu opens with the
  mouse or keyboard (a touch opens the browser's own list, without icons).
  **Activity** marks projects with their icons too: each day of its
  calendar shows its busiest projects' icons. The legend below names the
  selected day's projects; a button opens the month's others. A
  state directory's icon is drawn from its path, a project's from its state
  directory and name, and a run's from its state directory, project, and
  run ID, so the same project name in two state directories, or the same
  run ID in two projects, gets different icons.
  Each one gets the same icon on every page, so it is easy to spot. A
  **Usage** row or project menu item that adds up same-named projects or
  runs of several state directories has no icon. The icon only helps the
  eye: two names can, rarely, get the same icon.
- **Usage:** **Usage** in the sidebar shows wall time, CPU core-hours, and
  GPU hours, as
  [`rotari usage`](INSPECT.md#aggregate-usage-by-tag) does (live server only,
  read-only included). Group by two of the tag keys, `project`, `script`,
  `stage`, `job-name`, `run-id`, or `job-id`, over the last 7, 30, or 90 days or any `--since`
  duration, in every state directory or one, and for one project or
  successful attempts only. The chart defaults to wall time and can switch
  to CPU core-hours or   GPU hours; each measure's bars split succeeded, failed,
  and other attempts. Project and Run are dropdowns; the Run picker appears
  when a project is selected, and is disabled until a state directory is
  chosen if that project exists in several. A run selection covers the whole
  run unless a narrower window is chosen. If changing state directory makes the selected
  project unavailable, the page resets to All projects and explains why.
  Unknown CPU/GPU counts and their wall time appear beside the bars but are not
  plotted as resource-hours. An attempt that cannot be measured is counted
  as unmeasured and named, with the reason, above the chart, as `rotari usage`
  warns. Expand a group to list its attempts, each linked
  to its run. Run/job groups are labelled with their names and link to the run.
  The choices are in the page's address, so
  a link shows the same table, and the page gives the `rotari usage` command
  for it. A project's page links to its usage. The server keeps what it read
  for a minute; **Refresh** reads it again.
- **Host report:** **Host report** in the sidebar is for finding faulty nodes, such as
  one with a broken GPU or a missing mount. It shows, per host, how job attempts
  ended there across runs, projects, and state directories, as
  [`rotari host-report`](INSPECT.md#hosts-across-runs-host-report) does
  (live server only, read-only included): attempts, failures (and those
  within 60 seconds) with when the newest was, successes, running attempts,
  failures by cause, each with its newest failure's time linked to that
  job, the
  runs whose failures by node flagged the host, with the newest linked and
  the Slurm `--exclude` option to copy (or when a job succeeded there since),
  and the newest `rotari probe` report's facts of the node. Choose the last
  1, 7, or 30 days, one state directory, or one project; type host names to
  keep only their rows. A Slurm node is named by its Slurm name, with the
  hostname its jobs recorded after it when that differs; either name keeps
  its row. A host still flagged comes first and is marked.
  **Jobs over time** above the table puts each listed host's failures
  on the window, one lane per host with failures: red, full height, where
  the failure's run flagged the host as a possible node issue, and amber,
  half height, for any other failure; its successes, such as a probe that
  passed, are green and low beneath them, so a host that recovered shows
  green after its red. Hover a mark for how many and when. A host's name
  there, or the ▸ before it in the table, lists its newest failures (up to
  20): when, the project, run, and job, linked, the cause, with the host's
  load and free memory at the failure where recorded, and how long it
  ran, those of a possible node issue marked red. It
  is what jobs saw on each host when they ran there, not the host's current
  state. A run page's node lines under Failure causes and a job's Hosts cell
  link to the host's row. The server keeps what it read for a minute;
  **Refresh** reads it again. The page gives the `rotari host-report`
  command for the same choices.
  **Probe now**, in the Probe column of each host, flagged or not, and
  beside a possible node issue on a run page, sends one
  [`rotari probe`](RUNNING.md#probing-hosts-probe-hosts) job to that node to
  see its state now, checking again what an earlier probe there found not met.
  A probe that passes clears a possible node issue only when it met what the
  jobs failed on. **not checked** under it names the causes of the failures
  that the probe does not look at, and **GPU fault in the log** a line of a
  failed job's log that shows a fault of the GPU or its driver. It first shows what it would check and submit and which
  state directory records it, submits once you confirm, and links the run;
  when that has finished, **Refresh** shows what it found. It needs job
  control, but not `--allow-exec`.
  The list beside the button chooses how the probe is submitted: Slurm, PBS,
  LSF, Grid Engine, ssh, or local. It starts as Slurm for a node whose Slurm
  name is known, else as the executor the host's jobs ran with. The host is
  then named as your jobs recorded it; a scheduler or ssh that knows it by
  another name refuses it or fails the probe. Local probes only the host the
  server runs on.
- **Scheduled:** **Scheduled** in the sidebar (live server, and samples in the demo) lists what
  `rotari web` runs at set times, in one table: your
  [scheduled queues](SCHEDULES.md), the
  [scheduled probes](RUNNING.md#scheduled-probes) of every state directory, and
  the clusters on which it
  [continues interrupted runs](RECOVERING.md#continue-runs-of-a-cluster-automatically).
  Each is on or off, with when it runs, last round, linked, next round, and why
  one was skipped or failed. With job control, turn one on or off, edit, or
  delete it. **Schedule a queue** picks a state directory and a project
  whose queue to run on a schedule, as **Schedule…** above the queue on that
  project's page does, and the page of the project its rounds run in shows the schedule
  too, with the same buttons. **Add node probe** opens a
  form that picks the state directory to keep the schedule in and the
  executor, Slurm, PBS, LSF, Grid Engine, ssh, or local, and shows only
  the fields that executor takes, with a description under each. The sidebar
  marks the link with a warning sign while a schedule fails or is skipped.
  A cluster's row gives the runs continued, and those left and why; the mark
  counts a cluster that failed or left a run.
  Tasks run only while the server does: the page says when it last looked for
  due ones, and stopping the server says how many it leaves. `rotari web
  --detach` keeps it, and them, running. A server started with
  `--allow-exec=false` or `--allow-control=false` keeps the schedules but runs
  none, and the page says so.
- **How busy the node was:** a failed job's Hosts cell on a run page gives its
  node's load and available memory at the failure, with the start in its
  tooltip, as [`rotari show`](INSPECT.md) prints them.
- **Why jobs wait:** On an active run's page, a `Waiting` card counts the
  jobs that have not started by kind (rotari limit, dependency, busy cluster,
  account limit, blocked in scheduler, ...) and shows each executor's
  occupied slots against its limit, such as `slurm 50/50 slots`. Each waiting
  job's status gives the reason `rotari status` shows, such as
  `Slurm queue: Resources (recorded)`; its tooltip gives the kind and when the
  scheduler last reported it. See
  [Why are only a few jobs running?](INSPECT.md#why-are-only-a-few-jobs-running)
  for the kinds.
- **Run usage:** A run page can show CPU counts, CPU core-hours, and GPU hours
  in its job table. The count column appears automatically when values differ;
  hour columns start hidden and can be enabled in Columns. The displayed
  hours follow the selected attempt; retried jobs also show their total for
  the run. The run summary shows totals, and how many attempts could not be
  measured, whose job rows give the reason; it links to Usage for that run.
  Hours marked `~` are measured up to the run's end because the attempt
  recorded no end of its own.
- **Probe reports:** when a job ran
  [`rotari probe`](RUNNING.md#saved-probe-reports), the run page's job table
  gains a **Probe** column with the shown attempt's verdict: `ok`, or `✗`
  and the requirements its latest failing probe did not meet, and each row a
  **Probe** button opening "What the job saw", every report of the attempt
  in order with its failed requirements first, disabled for a job without a
  report. A run where no job probed has neither. When a
  probe saw fewer usable GPUs than the attempt was allocated, the GPUs cell
  is marked, such as `1 (slurm) ⚠ seen 0`.
- **Duration estimates:** a project's queue gives each job its estimated
  duration from the last 90 days of successful history of its state
  directory, with the
  range, sample count, and how the job was matched, and below it about how
  long the queue takes if every job runs, as
  [`rotari run --dry-run`](CLI_REFERENCE.md#rotari-run) estimates. A run skips jobs whose
  result it can carry, so it may take less.
- **Control:** change jobs, and create or append to a queue, which a separate
  `rotari run` executes. Saving new executor options for jobs that an
  active run has not finished shows the `rotari resubmit` command that
  gives them to that run too. For an interrupted run, the run list and
  detail page show the `rotari continue --dry-run` and `rotari continue`
  commands for that run. **Recover…** offers to continue the same run when
  the preview allows it, or to release it with `rotari unlock`. When the coordinator
  environment differs, the dialog requires explicit acceptance before
  continuing. See
  [Operations](OPERATIONS.md#shared-filesystem-use).
- **Job control on a running run:** select jobs on the run page to cancel,
  suspend, or resume them, or to resubmit them. **Cancel selected** cancels
  the checked jobs that have not finished, including those waiting in their
  executor's queue (`waiting (recorded)`). **Resubmit selected**, or a
  job row's **Resubmit** button, opens a dialog. It lists which jobs will be
  resubmitted and which are skipped, and why. It also takes executor options
  (one per line) and has a **Stop running jobs first** checkbox, which
  changes the button to **Stop and resubmit**. With options, jobs not
  submitted yet are updated in place, without a stop. Choose **Preview** to
  replace the initial status-based estimate with the active run's decisions,
  commands and effective options. Preview never stops jobs. Resubmitting
  does not edit the queue; to keep the additions after the run, see
  [Keep a resubmit exclusion on retry](RECOVERING.md#keep-a-resubmit-exclusion-on-retry).
  The dialog does what
  [`rotari resubmit`](RECOVERING.md#resubmit-jobs-of-the-active-run) does,
  and needs a server started with job control.
- **Files:** [artifacts](#artifacts), [tables](#viewing-tables), and
  [your editor](#opening-files-in-your-editor).
- **Config:** see [Configuration](CONFIGURATION.md).
- **Notifications:** see
  [Notifications](NOTIFICATIONS.md#browser-notifications).
- **Notes:** Markdown to read on a page, such as what a sweep showed. See
  [Notes and stickies](#notes-and-stickies).
- **Stickies:** notes on a page, kept in the state directory, so every browser
  sees them. They are separate from [notes](#notes-and-stickies) and change nothing about runs. A
  read-only server cannot change them, and a static export has none.
  Each note shows when it was last updated: when its text or colour last
  changed, not when it was moved or resized.
  The **Stickies** button counts the notes of every state directory the
  sidebar lists, and its menu lists them all, the most recently updated
  first, each under its state directory's name. The sidebar marks the links of pages that have notes in
  every state directory; a collapsed state directory's row is marked only for
  notes on its All projects page. **Hide on this page** hides the notes of the page
  you are on, in this state directory only.
  While the menu is open, it stays above the floating notes. Deleting a note
  in one browser remains deleted even if another open browser still has an
  older copy; after that browser's next successful save, its page removes the
  note too. A save that leaves out `created_at` keeps the original time of an
  existing note.
  `rotari stickies add --notify` also puts an explicit message in the inbox;
  see [Notifications](NOTIFICATIONS.md#sticky-messages-from-the-cli).
  `rotari stickies list` lists them from the command line, the most recently
  updated first (`--all-basedirs` lists those of every state directory), and `rotari
  stickies add -p NAME "TEXT"` puts one on a project's page (`--page` picks
  any page; with neither, the state directory's All projects page), so an agent or a script can leave
  a word for whoever opens it. `rotari stickies append ID "TEXT"` adds a line
  to a note, `update ID "TEXT"` replaces its text, `show ID` prints it, and
  `remove ID` deletes it; `rotari stickies list` shows each note's ID (`--page` picks the
  page when the ID is on more than one). With `--json`, they
  print the note as saved, with its ID. An agent connected to the resident
  MCP listener uses the `stickies_*` tools ([MCP](MCP.md#cli-tools)).
  A note put or changed while the page is open shows up there within about
  10 seconds, once the page has nothing of its own left to save, or with the
  page's next save; saving the page never drops it, and moving a note does
  not undo a line added to it since. When the note was edited in the browser
  at the same time, the text in the state directory wins and the note shows
  it.
- **Explanations:** rest the pointer on a link in the sidebar, a button, a
  status, or a column heading, or move to it with the keyboard, and it says
  what it is for; a disabled button also says why it is disabled. Escape
  hides it. **Settings** > **Explain what the pointer is on** turns this off
  in this browser. Recent jobs and the Table viewer show only the browser's
  own tooltips.
- **Settings:** [Masterdir](#switching-masterdirs), theme, editor, **Stop server** (with job control), and the
  version and path of the running `rotari`, with **Check for updates**. A release build also links its own
  **Release notes** on GitHub, as the second line of `rotari version` does; the link asks nothing of the
  network until you follow it. **Installed from** says how that `rotari` was installed, which
  [decides how to update it](FAQ.md#how-do-i-update-rotari).
  The check asks GitHub for the latest release only when you click it, and
  says whether a newer one exists, with a link to its release notes. It does
  not download or install anything. The server makes the request, so it needs
  a route out (proxies follow `HTTPS_PROXY`); when it has none, the button
  says why the check failed. A network that sends GitHub's address to a
  sign-in page is named as a redirect to that page's host: sign in there in
  a browser, or point `HTTPS_PROXY` of `rotari web` at a proxy that reaches
  GitHub. `ROTARI_UPDATE_CHECK_URL` points it at another
  latest-release address in GitHub's format.

## Switching masterdirs

If you keep separate registries, start one server with the others you want to
use. For example:

```sh
ROTARI_MASTERDIR=/data/lab/master rotari web --add-masterdir /data/personal/master
```

Open **Settings → Masterdir** and choose a path. The check mark shows the
current registry. You can open a link in another tab or bookmark it. The
choice stays in the URL; it does not switch other tabs or change the CLI.
The server home page always opens the startup registry.

Repeat `--add-masterdir DIR` for more choices. Each additional registry opens
at its first available registered basedir in path order, not the server's
`--basedir`. If there are none, register one first, for example with
`ROTARI_MASTERDIR=/data/personal/master rotari basedirs create /data/personal/state`.
The sidebar, searches, usage, notifications and new basedir registrations
use the selected masterdir. If two registries list the same basedir, they
share its jobs and files.

Only add trusted registries: everyone with access to the server can switch
to any of them, including in read-only mode. This is not a separate sign-in.
Terminals and launches belong to the server; switching does not stop them or
change their environment. A **new** terminal in an additional registry
starts with `ROTARI_MASTERDIR` set to that directory.

## Terminal

<iframe src="https://www.youtube-nocookie.com/embed/nObEULGw63k" title="Shells that belong to your experiments" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

`rotari web --allow-terminal` adds a **Terminal** panel: tabs, up to four split
panes, a file Explorer, and, from its **Panel position** menu, a separate
browser window.

Anyone who can sign in gets a shell as you, on the host running `rotari web`.
It opens only on a direct `localhost` connection, such as an SSH forward, or
over HTTPS. See the [security model](SECURITY.md#the-web-terminal).

### Shells and projects

Shells belong to projects: a project's pages show that project's tabs. A state
directory also has shells of its own, for work across its projects, which its
projects' pages show under **Shared across projects**. Turn off **Link terminal
and project** to keep the terminal's project while you visit other pages.
When you turn it back on in a separate terminal window, the window follows
the current project page. Choosing a project in the window then moves both
the window and the page.

| Where you are | Where a new shell starts |
|---|---|
| A project's page | Where its latest run started |
| A run's page | Where that run started |
| Home (the startup state directory), Recent jobs, or a state directory's All projects | The workspace it belongs to, otherwise your home directory |
| Activity, History search, Usage, Host report, or Scheduled | Your home directory |

A state directory belongs to a workspace when it is named `.rotari-state` or
when the `.rotari.toml` beside it names it as `basedir`.

`ROTARI_BASEDIR` and `ROTARI_PROJECT_NAME` are set in a project's shells, so
`rotari show` needs no `-p`, wherever you `cd`. A state directory's own shells
have only `ROTARI_BASEDIR`. A shell opened from Activity, History search,
Usage, Host report, or Scheduled has neither, even if `rotari web` was started with them, so `rotari`
there uses the state directory and project of where you `cd`, or the options
you give. Every other variable of the environment `rotari web` started in,
other `ROTARI_*` defaults included, passes on to the shells, except the Web
token; see [Environment variables](ENVIRONMENT_VARIABLES.md#web-terminal-shells).

**All shells** lists every running shell, with its directory and command. Drag a
card to another project to move the shell there; a command already running keeps
the old project. Only bash and zsh with
[shell integration](#command-blocks-and-shell-integration) can move.

### Typing into a shell

Send buttons, **Recent directories**, **Commands**, and the Explorer type into
the focused pane without pressing Enter. Values are quoted if needed. Send
buttons type into whatever runs there, such as `vim`; the two lists type only at
a prompt. Text of several lines (up to 256 KiB) is sent only to a program that
takes pasted text as such, since elsewhere each line would run.

**Recent directories** and **Commands** are kept in memory only, until every
shell ends.

### Explorer

The tree follows the shell's directory while **Follow** is on. In a pane with
no shell, it shows where a new shell would start, as in the table above, and
moves with the pages you visit.

- Nothing overwrites a file or folder of the same name.
- Delete cannot be undone.
- A move to another file system is refused, and folders cannot be copied; use
  `mv` and `cp -r` in the shell.
- A folder downloads as a zip without its symbolic links. Folders cannot be
  uploaded.
- A name that is not valid UTF-8 offers no actions, and one with a control
  character cannot be sent to the terminal.
- A folder shows its first 2,000 entries.

### Links in output

Run IDs, job IDs, and paths that exist become links, as do `file://` (OSC 8)
links and web addresses. A name without a slash is a link only with a line
number, such as `train.py:12`. Job IDs are looked up in the project's last 20
runs and its queue. Right-click a path for more actions.

A relative path is taken from the directory of the prompt (OSC 7) its command
ran from, so after `cd sub && ls`, paths in `sub` are not found. Paths printed
by another host over `ssh` are not links when its shell reports its directory.

### Opening a program that listens on a port

When a program in a shell prints where it listens, such as
`http://127.0.0.1:8000`, the pane offers **Open**. It, or a click on the
address, opens the program in a [tab of the Web UI](#viewers-and-apps-in-tabs),
or in a browser tab with Ctrl or Cmd held, through the port `rotari web` already
uses:

```text
http://p8000.localhost:8787/
```

So over `ssh -L 8787:localhost:8787`, nothing else needs forwarding.

**Ports (N)** in the top bar, where N counts those running now, lists the ports
opened this way and those you add:

| Status | |
|---|---|
| running | Opens the program named beside it. |
| stopped | Nothing listens there. Start the program again and it opens at the same address. |
| unavailable | Another user's program has the port. It is never opened. |

**Add port** puts a port in the list, whether its program runs yet or not.
**Edit** gives it a name, and the path that **Open** goes to, such as `/lab`. A
path is kept as typed, so leave out a secret such as `?token=`. A port stays in
the list, also after `rotari web` restarts, until you **Remove** it, which closes
it too but does not stop its program. Of more than 50, the first ones without a
name or path are forgotten. A program that keeps running, under `nohup`, `tmux`, or `rotari run` on this
host, opens again at the same address once `rotari web` is back and you have
signed in.

- Open the Web UI itself as `localhost` or `127.0.0.1`; at any other address, HTTPS included,
  ports do not open.
- Only your own programs open, not one in a container whose port another user,
  such as root, holds. What a shell prints opens only on the host that runs
  `rotari web`.
- Only HTTP and WebSocket pass. A page with another address fixed in it, such as
  `http://localhost:9000` for its API, does not reach it.
- In a tab of the Web UI, a page shows even if it refuses to be framed
  elsewhere. A cookie that its script sets, rather than its server, may not be
  kept there; a browser tab keeps it. If the browser does not keep the port's
  sign-in in a tab, the tab offers a link to open it in a browser tab.
- The name needs a browser that takes every name under `localhost` as its own
  computer, as Chrome and Firefox do. Safari leaves the name to macOS, which
  before macOS 26 may not find it: use Chrome or Firefox there.

Addresses in a job's log open the same way, also those of jobs on compute nodes:
see [Opening a job's web page](#opening-a-jobs-web-page).

### Command blocks and shell integration

In bash and zsh, each command's output is a block, with a dot for how it ended:
point at a command, click its dot, or right-click to copy or fold it, or
type it again.
**Open transcript** exports commands and output as Markdown, HTML, or a shell
script. Blocks and transcripts cover the last 8 MiB the page received.

A command that ends out of sight marks its tab, and one of at least 30 seconds
also sends a [desktop notification](NOTIFICATIONS.md#terminal-commands).

rotari starts bash and zsh with its own startup files, which read yours and then
add marks (OSC 133). Pass `--terminal-shell-integration=false` for plain login
shells. Other shells have blocks if they send the marks themselves, as fish 4
does.

- **bash before 4.4** has no marks if your files set a `DEBUG` trap.
- **Shells started inside a tab:** bash and zsh are marked too, but not inside
  `tmux`, `screen`, or `ssh`, whose directory changes are not followed either.
  For this, rotari exports `PROMPT_COMMAND` and `ZDOTDIR` naming its files in
  `~/.cache/rotari/shell-integration`, so programs that read `$ZDOTDIR` see that
  directory.
- **A `.bashrc` that replaces `PROMPT_COMMAND`** leaves an inner bash unmarked.
  Add this at its end (for zsh, `marks.zsh` in `~/.zshrc`):

  ```bash
  [ -r "$ROTARI_SHELL_INTEGRATION/marks.bash" ] && . "$ROTARI_SHELL_INTEGRATION/marks.bash"
  ```

  One that appends a hook after rotari's can leave the first prompt unmarked.
- Any program can print the marks, so a file shown with `cat` can draw false
  ones. They change only what the page shows.

### Keys, fonts, and clipboard

- Some keys, such as Ctrl-W, stay with the browser. On a Mac, **Options** >
  **Use Option as Meta** gives `M-` keys.
- **Options** > **Font...** uses a font installed on the browser's computer,
  such as a Nerd Font.
- Right-click opens the terminal's menu; Shift+right-click the browser's.
- **Options** > **Let programs copy** lets `tmux`, Neovim, and other programs
  set your clipboard (OSC 52, up to 1 MiB), through `ssh` too. It is off by
  default: with it on, anything printed, including a file or a log, can replace
  the clipboard. Programs cannot read it.

For programs inside `tmux`, add `set -s set-clipboard on` to `~/.tmux.conf`. In
Neovim, `vim.g.clipboard = 'osc52'` alone makes putting from `+` wait 10 seconds
for an answer that does not come; use this in `init.lua`, with which putting
gives what Neovim last copied:

```lua
local osc52 = require('vim.ui.clipboard.osc52').copy('+')
local last = { { '' }, 'v' }
local function copy(lines, regtype)
  last = { lines, regtype }
  osc52(lines)
end
local function paste()
  return last
end
vim.g.clipboard = {
  name = 'OSC 52, copy only',
  copy = { ['+'] = copy, ['*'] = copy },
  paste = { ['+'] = paste, ['*'] = paste },
}
```

### How long shells last

Shells run on the server, so they carry on as you move between pages, close the
panel, or disconnect. They end when you close their tab, sign out, or stop
`rotari web`.

- A page that reconnects, or a tab you return to, shows only recent output.
- A page that cannot keep up lets go of the shell at 8 MiB of pending output and
  reconnects once in sight. The program is not slowed.
- Two browser tabs cannot show the same shell; the second takes it, and the
  first offers to take it back.

| Flag | Default | |
| --- | --- | --- |
| `--terminal-idle-timeout` | `0` (none) | End the shells this long after the last page closes; at least `2m`. A sleeping computer or an expired sign-in counts as closed. |
| `--terminal-max-shells` | `32` | Shells at once. |
| `--terminal-max-shells-per-project` | `8` | Shells of one project, or of one state directory's own pages, at once. |
| `--terminal-replay-size` | `256KiB` | Recent output kept in memory per shell, up to `64MiB`. A pane shows at most its last 10,000 lines. |
| `--terminal-shell` | `$SHELL`, or `/bin/sh` | The shell to run. |
| `--terminal-job-ports` | `true` | Open [the web pages of jobs on other hosts](#opening-a-jobs-web-page) over your `ssh`. A project's or state directory's config can only turn it off. |
| `--terminal-shell-integration` | `true` | Mark commands in bash and zsh. |

### Keeping shells through a disconnect

Shells last as long as the `rotari web` process. To keep them through a closed
laptop or a dropped connection, press Ctrl-D before you go, or start it detached
or so that a disconnect detaches it:

```sh
rotari web --detach --allow-terminal
rotari web --disconnect-action detach --allow-terminal
```

Leave `--terminal-idle-timeout` unset, or longer than you will be away.

**Finding it again:** run the same command. `--detach` prints the running
server's URL, or fails naming the options that differ. After an upgrade, it
notes that the server runs another binary; stop it and start it again to use the
new one. A generated token, and its sign-in URL, is printed only when the
server starts, never again and never in its log, so keep it or set
`ROTARI_WEB_AUTH_TOKEN`; a browser stays signed in for 12 hours.

**Stopping it:** `rotari web --shutdown`, or **Stop server** in Settings. Both
end its shells and ask first when anything runs in them; without a terminal,
`--shutdown` then needs `--yes`.

Signing out, stopping `rotari web`, or restarting the host ends every shell. For
work that must survive signing out or a stopped server, use `rotari run`, or
`tmux` inside the shell.

## Notes and stickies

Both are left on a page of the Web UI, by people or by agents, for whoever
reads it next. A **sticky** is a word seen at a glance, pinned over the page; a
**note** is Markdown to read, such as a table of results.

**Notes** in the top bar counts the page's notes and opens them. There you can
add, edit, and remove them, read what a note said before (**History**), and
search the notes on other pages of the state directory, each a link to its
page. A note is at most 4000 characters; raw HTML in it is shown as text, and
links open only HTTP(S) addresses. A run's page also shows the run's notes at
its top and in its report.

Anyone who can change runs in the Web UI can change any note; a read-only
server only shows them. A static export has the notes of its runs, and no
Notes button. A change made elsewhere shows up within about 10 seconds.

`rotari notes` and `rotari stickies` do the same from the command line, with
the same subcommands (`list`, `show`, `add`, `update`, `append`, `remove`) and
the same `--page`: see [Notes on any page](INSPECT.md#notes-on-any-page).
Agents use the matching [MCP tools](MCP.md).

### Documents in notes

A note can hold a document: a page in Markdown or HTML, a directory of pages,
or a PDF, an image, or a table. Put it there from the command line, Python, or
MCP ([Documents and links](INSPECT.md#documents-and-links)). The note then has a
link that opens the document [in a tab](#viewers-and-apps-in-tabs) beside the
page you are on, with a list of its files, a download link, and a choice of
earlier revisions. The tab is named after the note and the page it is on, such as
`LR sweep · PROJECT / RUN_ID`. **‹** and the page's name at its top left show the page the
note is on. When the note changes while its tab is open, the tab says so once you
are back at it, and a button there shows the note as it is now. The tab's **↗**
opens it in a browser tab, whose address can be shared with anyone who can sign
in and keeps the file you are on.

HTML may run its own scripts, such as an interactive plot, but apart from
rotari: it cannot read the Web UI, call its API, or load or send anything over
the network. Put the scripts, styles, and fonts it needs in the document. Links
to other sites open in a new tab.

A static export names a note's document but does not hold it.

### Apps in notes

A note can hold an app, a program that serves pages
([Apps](INSPECT.md#apps) says how to write and add one). Opening the note shows
the command, its directory, and the user it runs as, and **Start app** runs it.
The app then fills the page until you press **Stop app** or `rotari web` ends; it
is also in **Launches**, with its output. If it fails, the page shows what it
printed.

Read the command before you start it: it runs as you, like a
[launched command](#launching-commands), and its pages are not kept apart from
the Web UI as a document's are. Starting needs `--allow-exec`, which is on by
default. The Web UI cannot add an app or change its command, and refuses one
when another user of the host could have written the note, the app's directory,
or a file there that the command names.

## Artifacts

<iframe src="https://www.youtube-nocookie.com/embed/XlSJfi8HCCM" title="See what your runs wrote" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

Rotari records the paths each job's definition names (arguments, `--env` and
matrix values, redirections, and paths in the config files and scripts it
reads), without running the job. Paths built at runtime are missed; declare
them with `rotari add --artifact PATH`, which may use
`$ROTARI_ARRAY_TASK_ID`, `$ROTARI_JOB_DIR`, and the job's variables.

A job's **Artifacts** button lists them, also while the job runs, as does
`rotari show -j JOB --artifacts`. The first row, `.`, is the job's working
directory. The run toolbar's **Files** opens the experiment directory around
`.rotari-state`, where jobs can share one TensorBoard log directory or tracker
store. Markdown rendering and syntax highlighting stop at 2 MiB.

For `bash scripts/run.sh exp.py`, the wrapper might look for `exp.py`
beside itself. If the file is absent from the working directory but
`scripts/exp.py` exists, the listing shows `unknown` and names that possible
location instead of reporting `missing`. This does not mean the wrapper
used that file or change which path is available for preview.

A run started with `--watch-dir` also lists, under **Written by this
attempt**, the files the job actually changed there, including paths built
at runtime. A file another job also wrote is marked ⚠ with a link to that
job, and the run page shows the warning in the job's row. See
[Files two jobs both wrote](RUNNING.md#files-two-jobs-both-wrote).
Per-job `expect_written` and `require_written` declarations also show missing
outputs in the job and Artifacts views; required misses make the job fail.

Only files under the job's working directory or the directory holding the
basedir are served, and only when no other user can write the project's
state; `--artifact-root DIR` allows more. A symbolic link out of those
directories is refused, except with `--allow-terminal` over HTTPS or
localhost, where it is followed, since you could read its target from the
shell anyway. See
[Security model](SECURITY.md#artifact-files-and-static-exports).

### Launching commands

With `rotari web --allow-exec`, each row of Artifacts and **Files** has a button
per command that accepts it: TensorBoard, Jupyter Lab, MLflow, Aim, Streamlit,
Datasette, marimo, Panel, Gradio, VS Code for the Web, Spark History Server, and the commands in your
global `launchers.toml` (`rotari config --launchers` writes a template).
Services open through the Web UI's own port. With `--allow-terminal` too,
**Launch here** in the terminal runs one on the shell's directory.

Closing the page does not stop a launch; stopping it under **Launches** or
stopping `rotari web` does.

- The browser only names a registered command and an artifact; the command
  text comes from `launchers.toml`, which rotari refuses unless no other user
  can write it.
- Commands run as you, with all your file permissions.

See [Launcher commands](CONFIGURATION.md#launcher-commands) and
[Security model](SECURITY.md#launching-services-and-commands).

### Viewers and apps in tabs

The Table viewer, launched services, [ports](#opening-a-program-that-listens-on-a-port), and the
[documents and apps of notes](#documents-in-notes) open as tabs of one page, beside the
rotari page you opened them from. Moving to another run or project in the first
tab leaves the others as they are.

- **Browser tabs instead:** Ctrl-, Cmd-, or middle-click a link for one, or
  choose **Settings** > **Open viewers, apps, and notes in** > **Browser tabs** for all.
  The choice is kept in this browser.
- **Rest the pointer on a tab** to see a small live picture of its page, when it was
  opened and from which page, when you last looked at it, and an app's state and
  target. The tab you are on has no picture, nor has one not loaded since a
  reload. For the rotari tab, it says when you came to its page and from which.
- **Closing a tab** does not stop its app. **Stop app** does. `+` lists the
  running apps, each with **Stop**, and the other tabs you closed recently,
  which `×` there removes from the list.
- **Drag a tab** to another place; Escape leaves it where it was. A tab let go
  where it was is shown, as by a click. The rotari tab stays first. A reload
  keeps the order.
- **To bring in a page open in a browser tab**, drag its address to the bar of
  tabs: the icon at the left of the browser's address bar, a link, or the
  selected text of an address. Or paste the address at the top of the `+` menu.
  The page loads again in its new tab, and the browser tab stays open. Only
  pages of this server, and ports opened from it, can be tabs here; a browser
  tab itself cannot be dragged in.
- **Right-click a tab** to reload it, open it in a browser tab, stop its app, move
  it left or right, or close it, the other tabs, or those to its right.
- **Reloading** restores the tabs; each loads again when you show it. The
  browser's own close shortcut closes the whole page, not one tab.
- The first viewer or app you open reloads the rotari page into its tab, which
  closes an open dialog such as **Artifacts**.
- An app's tab has the app's own icon once it has loaded, if it has one, with a
  dot for its state. An app that refuses to be shown inside another
  page says so; open it with `↗`.

### Opening a job's web page

Many programs have a web page while they run, such as Jupyter, vLLM, Gradio, or a
Dask cluster, and print its address. A run page lists the addresses in its jobs' logs
under **Links**, with the job, what the log says there, and where the link leads or why
it does not open; click the line number to open the log there. An
address that several jobs print, such as a documentation page, is listed once. In a
job's **Log**, addresses are links too:

| Address | A click |
| --- | --- |
| On a site, such as `https://wandb.ai/...` | Opens it in a browser tab. |
| `http://127.0.0.1:8888`, by a job on the host of `rotari web` | Opens it as [a port](#opening-a-program-that-listens-on-a-port). |
| The same, by a running job on another host, such as a compute node | Shows which host that is, with **Open**. |

For the last, **Open** connects with your own `ssh` from the host of `rotari web`,
and the page opens in a tab at an address of its own:

```text
http://p8888-3f9a2c1b5d7e8f90.localhost:8787/
```

You forward nothing by hand, and nothing else listens on the server. The page
closes when the job ends. Until then **Ports** lists it, with **Disconnect**.

- `ssh` from the server to that host must work without a password. Many clusters
  allow it only to nodes on which you have a job; some not at all. If it is
  refused, you see what `ssh` said, and rotari tries nothing else.
- Instead of **Open**, you can copy an `ssh -L` command to run on your own
  computer. Do not run it on the login node, where it would open the port to
  everyone there. If you log in by another name than the server gives itself, put
  that one after `-J`.
- Rotari first asks the host whose program has the port, and opens only yours. This
  needs Linux there, and a program in a container with a network of its own is not
  found.
- The page must be open as `localhost`, with the terminal on, as for any
  [port](#opening-a-program-that-listens-on-a-port). Without these, you still get
  the command.
- To connect to no other host, start with `--terminal-job-ports=false`, or set
  `terminal-job-ports = false` under `[web]` in the global config.
- The workers of `dask_cluster()`, `ray_cluster()`, and `spark_cluster()` print where
  the cluster's page is, which is on the host of your script. It opens if that is
  also the host of `rotari web`; otherwise you get the command.

### Opening files in your editor

**Open in VS Code** opens a server's file or directory in the editor on the
machine your browser runs on. It is offered for artifacts and files, in the
terminal, and for paths in a job's **Log**, at their line. The browser hands the
editor a URL such as `vscode://` and the server runs nothing, so it works on any
live server, read-only or not. It is not the **VS Code for the Web** launcher.

Choose another editor, or **None** to hide it, in **Settings** > **Editor**:

| Editor | Checked |
| --- | --- |
| VS Code | opened over Remote SSH, a file at its line and a directory |
| VSCodium | not tried; it takes VS Code's URLs under a scheme of its own, and needs an SSH extension such as Open Remote - SSH |
| Cursor | not tried; its users report that a file over SSH opens another window each time |
| Zed | starts and connects over SSH; opening a file there, and its line, not seen yet |

For **Connect over SSH**, give the host name your editor already connects with;
VS Code may open another window for another name of the same host, and needs its
Remote - SSH extension. For another port, use a `Host` alias in `~/.ssh/config`.

- The page is not told whether the editor opened anything, so a wrong name
  shows as an error in the editor only.
- Without `--allow-terminal`, only Log paths whose files **Artifacts** may show
  are links. They are looked up on the server's host.
- A path with a number after a colon, such as `a:12`, is refused, since the
  editor would take it for a line.

### Experiment trackers

Rotari does not read tracker metrics; it lets you open a tracker on what the
job wrote. Choose **Aim** on the `.` row, or open `mlflow.db` in it and choose
**MLflow (SQLite)**. For a store shared by the run's jobs, use **Files**.

To link a tracker run back to rotari, tag it with `ROTARI_RUN_ID`,
`ROTARI_JOB_ID`, and `ROTARI_ATTEMPT_ID` from the job's environment. Avoid one
SQLite `mlflow.db` written by many parallel jobs on NFS; use a file store,
one store per job, or a tracking server.

### Viewing tables

The **Table viewer** opens tables (`.csv`, `.tsv`, `.jsonl`, `.scp`, and
similar), Markdown, scripts, PDFs, images, audio, video, and directories,
without `--allow-exec`. An image, audio, or video file opens as one row with
the file open in a pane, and a cell that names one, or a PDF, opens it in a
pane too. To try it, open the **Table viewer** tab of the
[web demo](https://rotari-dev.github.io/rotari/_views/#page=../&open=../tableview/0/&name=Table%20viewer&open=../apps/0/&name=TensorBoard&show=page).

- **Other files**, such as `.log` or one without an extension, open with a note
  that the format is not registered. Choose one under **Open as**: a table, a
  document, an image, audio, video, or a source language. When the contents look
  like a PNG or a WAV, for example, a button offers that. You can change the
  format at any time.
- **Filters** must all match. The regex ones use
  [Go's syntax](https://pkg.go.dev/regexp/syntax), without lookaround or
  backreferences, and see the stored value: a duration shown as `1:30` is `90`.
- **Describe** covers every row the filters select. Quartiles and histograms are
  left out past 10,000,000 numbers, and top values past 10,000 distinct ones.
- **Export rows** writes the selected rows in the file's own format, or a
  directory as CSV. Cells are written as they are, so a spreadsheet may read one
  starting with `=` as a formula.
- **Group by stem** in a directory puts `ref/u1.wav`, `hyp/u1.wav`, and
  `plots/u1.png` in one row, to compare outputs and find missing ones.
- **JSON Lines:** object keys become sorted columns; arrays and scalars go in a
  `value` column. Malformed records are shown as errors.
- **Audio and video:** **Channel** picks one channel to draw and play; **Mix**
  draws their mean and plays the file as it is.
- **Images** open fitted to the pane. **Zoom** `+` and `−` zoom about the
  middle, Ctrl+wheel (or a pinch) zooms about the pointer, a drag moves a
  zoomed image, and **Fit** shows all of it again; 100% is its actual size.
- **Columns:** drag a header to move its column, and its `×` hides it.
  **Columns** brings hidden columns back, and **Reset** restores the file's
  order. **Export rows** still writes every column.
- **Panes:** split each pane right or down; **Equal sizes** gives every pane
  the same share of the space. A `.csv` or `.tsv` file opens as a table of
  cells; **Show source** shows its text.
- **Edit** changes a text file of up to 2 MiB in place, and **Edit as text** the file
  behind a table. It needs the terminal (`--allow-terminal`, on by default), and is not in
  `rotari tableview`. See [Editing a file](#editing-a-file).
- **New file** and **New folder** make one in the directory shown, and `⋯` beside a name
  renames, moves, or deletes it, where **Edit** is offered. See
  [Changing files](#changing-files).
- **Open row** opens a row's files, one pane each, to compare them; `↑` `↓`
  then change all of them to the next row's. The checkboxes in the column
  headers choose which columns open.
- **Sharing:** the URL keeps the view.
- **Another screen:** drag a tab out of the window; allow pop-ups if the browser
  blocks it.

| Key | |
| --- | --- |
| `↑` `↓` | Move between rows; the active pane, and the panes of an opened row, change to the new row's files |
| `←` `→` | Move between the row's cells |
| `Enter` | Open the framed file, or the directory |
| `Shift+Enter` | Open the row's files side by side, as **Open row** does |
| `Space` | Play or pause |
| `Alt+↑` | Go up one directory |
| `F2` / `Delete` | Rename or delete the current row's file or folder, in a directory's **Files** |

Arrow keys stay with a player once you click its controls; click elsewhere to
get them back.

`rotari tableview` opens the same viewer outside any project, and with
`--static-dir` writes a snapshot of one delimited or JSON Lines file, which its
name must say it is. An image,
audio, or video file opens as one row, its properties as in a directory's
file list, with the file already open in a pane:

```sh
rotari tableview metadata.csv
rotari tableview eval/ --port 8090
rotari tableview eval/wavs/0001.wav
rotari tableview --static-dir site/eval eval/utterances.csv
```

A snapshot holds at most 10,000 rows and copies the media files its cells name
(up to 10 MiB each, 100 MiB in all), so share it only with readers who may see
them. Its filters are fixed and it has no export. `DIR` is replaced.

### Editing a file

**Edit** is for a few lines of a script, a config, or a note. It has search and replace with
regular expressions, several cursors, folding, completion from the words of the file, and
**Show changes** against the saved file. It knows nothing of your project; for that, use
[**Open in VS Code**](#opening-files-in-your-editor) or another editor.

- Ctrl+S (Cmd+S) saves, and **Done** returns to reading. `●` on a tab marks unsaved text.
- **Vim** turns Vim keys on, which the browser remembers: `:w` saves, `:q` leaves, and `:q!`
  drops your changes.
- If something else changed the file meanwhile, a save writes nothing and asks: compare,
  reload the file, or overwrite it.
- A job that is running a shell script keeps the script it started with.
- `Tab` indents, or takes the completion shown. To leave the editor by keyboard, press
  `Esc` and then `Tab`.
- Files that are not UTF-8, mix line endings, have hard links, or belong to another user
  are refused, as are rotari's own state files.

### Changing files

A directory's page has **New file**, which opens the file to edit, and **New folder**. The `⋯`
beside a name, in the **Files** list or at the top of a file's own page, has **Rename…**,
**Move…**, and **Delete…**.

- **Move…** takes a folder's path inside the topmost directory the page shows, and nothing for
  that directory itself. The folder must exist.
- Nothing is replaced: a name in use is refused.
- **Delete…** asks first and cannot be undone. A symbolic link goes alone, without its target.
- Tabs of a renamed or moved file follow it, and a deleted file's tabs close. Save or drop a
  file's unsaved text before renaming or moving it. Tabs in other windows do not follow.
- A rotari state directory cannot be moved or deleted here, nor can a folder that holds one
  the Web UI lists.

## Static export

`rotari web --static-dir DIR` writes a snapshot you can publish or open
offline. It contains the raw config sources and saved config snapshots of the
runs, so share it only with readers you trust. It holds artifact paths only,
unless `--static-artifact-contents` copies the previewable files in. Home, History
search, Usage, Host report, Scheduled, duration estimates, launching, and control are not available
in it; it opens on its state directory's All projects page. See the
[Security model](SECURITY.md).

Options of the live server are refused with `--static-dir`, except that an
`auth-token` from config or `ROTARI_WEB_AUTH_TOKEN` is ignored with a warning.
The same holds for `rotari tableview --static-dir`.

## Related

- [FAQ: Web UI](FAQ.md#web-ui)
- [CLI reference: `rotari web`](CLI_REFERENCE.md#rotari-web)
- [Security model](SECURITY.md)
