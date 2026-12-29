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
