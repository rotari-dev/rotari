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
