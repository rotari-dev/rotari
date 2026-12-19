# rotari guide notifications: acting when a run ends, and run events

Read this when the user wants something to happen as soon as a run ends, or
you see a `run.interrupted`, `run.unresponsive`, or `run.responsive`
notification.

## A program that runs when a run ends

Do not add a `[command]` section to `notifications.toml` unless the user
asks for one: the run's coordinator then runs that program on its host when
runs end. Suggest it to the user, who can add it, set it in the Web UI's
**Settings** → **Notification config**, or ask you to add it:

```toml
[command]
argv = ["/home/me/bin/on-run-end.sh"]   # run without a shell
run_failure = true                       # these are the defaults
run_success = true
job_failure = false
job_success = false
```

- The run's coordinator runs the program on its own host, in the directory
  `rotari run` was started in, once for each batch of selected events: with
  the defaults, once when the run ends.
- Its stdin is the event batch as JSON. Its environment adds `ROTARI_EVENT`
  (such as `run.finished` or `run.interrupted`), `ROTARI_PROJECT`,
  `ROTARI_RUN_ID`, and, for a run's event, `ROTARI_RUN_STATUS`, with
  `ROTARI_EXIT_CODE` when the run ended. `ROTARI_BASEDIR` (absolute) and
  `ROTARI_PROJECT_NAME` name the run's basedir and project, so a `rotari`
  command it runs reads that run.
- It is killed after its `timeout` (default 5m). Its output and exit status
  go to `notify-command.log` in the run's directory; nothing it does
  changes the run's result.
- rotari uses the first `notifications.toml` it finds in the project
  (`BASEDIR/projects/PROJECT/`), the basedir, then the global config
  directory. To limit the program to one project, put it in that project's
  file. Files are not merged: a new project file replaces the basedir or
  global one for that project, so start it as a copy of the file in effect
  to keep its Webhook and browser settings.
- A run uses the notification file it started with: a `[command]` added
  later applies only to runs started afterwards.
- If the coordinator is killed before it can run the program, the first
  rotari command that finds it gone runs the program for `run.interrupted`,
  without waiting for it.

Without a `[command]`, an agent learns that a run ended with
`rotari wait RUN_ID --json`; `rotari guide waiting` covers several runs.

## Run events

`rotari notifications` lists recorded notifications from the command line
(`--since 7d`, `--unread`, `--json`); it never marks them read.

- `run.continued`: a replacement coordinator took over the same run. It is
  recorded once per generation in the inbox and is not sent to `[command]`
  or Webhooks.
- `run.finished`: the run ended; `ROTARI_RUN_STATUS` and `ROTARI_EXIT_CODE`
  give its outcome. Read it with `rotari lineage RUN_ID`.
- `run.interrupted`: the coordinator stopped before the run ended, for
  example on SIGTERM or because a later command found its process gone.
  The run's jobs were not cancelled and unsubmitted work did not complete.
Assess it with `rotari continue -r RUN_ID --dry-run` before continuing; if
that refuses unsupported recovery state, preview
`rotari unlock -r RUN_ID --dry-run` and follow its recovery guidance before
reusing results.
- `run.unresponsive`: a coordinator on another host stopped writing its
  heartbeat. Its death is not established. Check as the notification's
  message says (`ssh HOST ps -p PID`, `squeue -j JOB`) and ask the user; do
  not run `rotari continue`, `rotari unlock`, or resubmit its jobs on that
  notice alone, which could run them twice.
- `run.responsive`: the heartbeat moved again after `run.unresponsive`.
