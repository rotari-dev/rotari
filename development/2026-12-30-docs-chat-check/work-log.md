# Work log: check the documentation by asking AI chats about it

## 2026-12-30 01:14:53 +09:00 — `646f83bc` Correct what --success reruns, and document jobs a reboot stopped

- **Change:** `docs/FAQ.md` says that `--success` reruns only successful jobs,
  how to rerun one array task, and which environment a job gets, with conda as
  the example. `docs/RECOVERING.md` gains "Jobs that a reboot stopped".
- **Reason:** the findings of the first round in the [plan](plan.md).
- **Plan impact:** steps 1 to 4 are done for twelve questions. Step 5 waits for
  the push.
- **Validation:** `retry` with no option, `--success`, all three result
  options, and `-j` were tried with `--dry-run` on a plain run, an array, and an
  interrupted run in throwaway state directories. The `internal/doclinks`
  tests, the strict MkDocs build, and `scripts/sync_readme.py --check` passed.
  No host was rebooted, and the conda example was not run.
- **Remaining:** ask the questions again after the services have read the change.

## 2026-12-30 01:20:56 +09:00 — `64333aee` Give job environment variables a section in the running guide

- **Change:** `docs/RUNNING.md` gains "Environment variables", with examples of
  `add --env` and `change --set-env`, and the limit of `ROTARI_ADD_ENV`.
- **Reason:** Context7's own benchmark, shown to the library's owner, reported
  that passing variables to jobs is not documented (score 24).
- **Plan impact:** the benchmark is another source of questions, besides ones
  written by hand. The report was half right: `docs/EXECUTORS.md` described
  `--env`, without a heading or a nearby example, and nothing said how
  `ROTARI_ADD_ENV` is read. Its reports need the same check as chat answers.
- **Validation:** the examples and `ROTARI_ADD_ENV` with one value, a comma, and
  a line break were run in a throwaway state directory. The `internal/doclinks`
  tests passed. The MkDocs build passed on this machine, but cuts this page and
  the FAQ short here, as it does for the published revision; the published
  site shows them whole.
- **Remaining:** see whether the score changes after Context7 reads the change.

## 2026-12-30 01:26:59 +09:00 — `093c58cc` Say where readers look that a reboot's jobs do not rerun

- **Change:** the continue section of `docs/RECOVERING.md` and the FAQ entry on
  a dead runner say that a reboot's local jobs need `retry -j`.
  `docs/RUNNING.md` shows a working `ROTARI_ADD_ENV` value.
- **Reason:** seven questions were asked again on Context7's chat after it had
  read the first changes, about six minutes after the push ("Refresh on every
  push" is on in the library's settings).

  | Question | Second answer |
  | --- | --- |
  | success, edit, array | no longer say that `--success` adds successful jobs |
  | env | now starts with the shell that runs `rotari run` |
  | interrupted | still leaves out the jobs that do not rerun |
  | `ROTARI_ADD_ENV` (new) | says it holds one variable, but its example gives two |

- **Plan impact:** step 5 works. Correcting a wrong sentence changed the
  answers; a new section was not found until the pages that readers reach
  first point to it, which is likely true for people too.
- **Validation:** the `internal/doclinks` tests and the strict MkDocs build
  passed. DeepWiki was not asked again. Each question was asked once.
- **Remaining:** ask `interrupted` and `ROTARI_ADD_ENV` again after the push.

## 2026-12-30 01:38:13 +09:00 — `f32df154` Tell add --env from run --env, and say values are not expanded

- **Change:** "Environment variables" in `docs/RUNNING.md` says that a job's
  `--env` takes precedence, that rotari does not expand `$HOME`, and that
  `--env` of `run` and `retry` is another option. `docs/EXECUTORS.md` mentions
  `change --set-env` and links there.
- **Reason:** a separate agent session read the library's benchmark through
  Context7's Admin MCP server and compared the guides with the command.
- **Plan impact:** the benchmark gives scores (average 89.25 of 55 answers) and
  one gap, but not the questions, so the four other answers below 80 cannot be
  traced to a page. Questions of our own, whose answers can be read, are more
  useful. Some of the scored questions may be the ones asked in this check.
- **Validation:** values with `=`, empty and repeated values, `$HOME`, invalid
  names, and `run --env FOO=1` were tried in a throwaway state directory. The
  `internal/doclinks` tests and the strict MkDocs build passed.
- **Remaining:** the gap stays open on Context7 until it is scored again.

## Third round, 2026-12-30: no documentation change

- **Change:** none. The two questions left from the second round were asked
  again on Context7's chat, each twice in the same words and once in another
  language, after it had read `093c58cc` and `f32df154`.
- **Result:** all three answers about a reboot say that the stopped local jobs
  do not rerun and need `retry -j`. All three about `ROTARI_ADD_ENV` say that it
  holds one variable, with a right example. One of the reboot answers also says
  that `continue` reruns failed jobs, which it does not, and which no page says.
- **Plan impact:** pointing to the new section from the pages read first made
  the answers use it. Asking twice showed an error that one answer would have
  hidden. Context7 read this push after about 20 minutes, not six.
- **Remaining:** none; the [plan](plan.md#decision) says when to repeat it.
