# rotari guide short-jobs: agents that reach the cluster only through short jobs

Read this when you cannot keep a process running on the cluster: for
example, you work from a cloud sandbox or container and reach the cluster
only by submitting short Slurm jobs.

## Do not start runs inside a short job

`rotari run --async` returns at once, but the run's coordinator keeps
running on the host that started it, submitting jobs and recording results.
Inside a Slurm job that host is the job: when the job ends, the coordinator
stops and the run is left interrupted.

## Start runs through a resident listener

Ask the user to start one listener on a login host and keep it running, for
example in tmux or with the site's approved service manager:

```sh
tmux new -d -s rotari-mcp 'rotari mcp --listen'
```

It prints its socket, by default
`~/.local/state/rotari/master/mcp/HOST.sock`. A run started through it has
its coordinator on the listener's host, so the run outlives your job and
your connection. From each short job, connect, make a few calls, and leave:

- From a shell, `rotari mcp --call TOOL --arguments JSON` makes one call,
  prints the result, and exits with the tool's exit code; `4` means the
  connection ended before the result arrived, so check `status` before
  repeating the call. `rotari mcp --list-tools` lists the tools and their
  arguments.
- With an MCP client, configure `rotari mcp --connect` as a stdio server.

Both find the listener through the master directory and use SSH when it is
on another host. If the job cannot see the master directory, add
`--endpoint ssh:HOST:SOCKET` with the socket the listener printed.

```sh
rotari mcp --call add --arguments '{"project": "sweep", "executor": "slurm", "env": ["DATA=/data/sweep", "LR=0.1"], "command": ["python", "train.py"]}'
rotari mcp --call run --arguments '{"project": "sweep"}'
rotari mcp --call status --arguments '{"project": "sweep"}'
rotari mcp --call show --arguments '{"run_id": "RUN_ID", "failed_logs": true, "tail": 40}'
```

## How the tools differ from the CLI

- Every call takes `cwd`, a directory on the listener's host; `--call`
  fills in the current directory when you leave it out.
- Check `environment` with `dry_run` before starting. Without `[environment]`,
  jobs get a standard `PATH`, their own `env` and rotari variables, not
  `HOME` or your shell's environment. Ask the user to declare the environment
  if needed. `ALL` and `pass` take variables from the listener, not your shell.
- Read the warnings `add` returns before calling `run`: it warns when a
  variable that an earlier job of the same script set is missing from `env`.
- Give `add` the scheduler executor (`"executor": "slurm"`, with
  `executor_options` for its options). A `local` job runs on the listener's
  host itself.
- `run` submits every ready scheduler job at once unless you pass
  `slurm_concurrency` (or `batch_concurrency` for every scheduler).
- `run` and `retry` return a `run_id` at once; keep it. If a response is
  lost, call `status` before repeating a call.
- If the coordinator stopped, preview
  `rotari mcp --call continue --arguments '{"run_id":"RUN_ID","dry_run":true}'`.
  If allowed, omit `dry_run` to continue the same run asynchronously on the
  listener host without resubmitting active jobs. Never assume it stopped
  just because the listener was restarted.
- To see why a job failed, call `show` with the `run_id`,
  `"failed_logs": true` and `tail`.
- Text output stops at 40 lines; pass `max_lines` or narrow the call, or ask
  for `"format": "json"`.

## Check that it works first

1. In one short job, `add` a probe such as `["sleep", "120"]` with the
   Slurm executor, `run` it, and keep the `run_id`.
2. Let that job end.
3. From a later job, call `status` with that `run_id`: the run is still
   running, and later finished.
