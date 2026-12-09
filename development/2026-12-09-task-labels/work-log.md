# Work log: Task Labels

## 2026-12-09 12:14 — `c3c9e895` Show the label each attempt writes

- **Change:** every attempt gets `ROTARI_LABEL_FILE`, `label` in its
  attempt directory (`run.AssignAttemptIDs`, through
  `AttemptIDCallbacks.LabelFileName`; listed by `rotari env`).
  `internal/jobstatus/label.go` reads it (`ReadLabel`: at most 4 KiB; a
  missing file is no label, an unreadable one an error naming it) and
  sanitizes it once for every view (`SanitizeLabel`: first line, CSI/OSC/
  other escapes and C0/C1/DEL removed, tab to space, invalid UTF-8 to
  U+FFFD, trimmed, cut at a rune boundary to 200 bytes ending in `…`);
  `ShownLabel` follows a carried job to the attempt that produced it.
  Views: a LABEL column after NAME in the `show` run table (folded, full
  with `--wide`), `Label:` in `show JOB`, a LABEL column in its attempt
  table when an attempt has one, `label`/`label_error` in `show --json`
  (job and attempts) and `jobs --json`, `jobs --format %l`, `/api/run`
  (job and attempts), the Web run page (under the job name, with a copy
  button; in the attempt menu), failure groups (`labels:` line, at most
  three, and `label` on members in JSON), and the run report (`- Label:`).
  `--filter-label RE` in `jobfilter.Filter` (`Attributes.Label`, read by
  `jobstatus.AttemptAttributes`, so carried jobs use the producing
  attempt) on `show`, `copy`, `run`, `retry`, `cancel`, `suspend`,
  `resume`, and `resubmit`. Native scheduler arrays are named after their
  array: Slurm `rotari:PROJECT/JOB_NAME`, LSF the same with brackets
  replaced before the range, PBS `-N rotari-` and the job name within 15
  bytes (`JobSpec.ProjectName`, not saved, set by
  `PrepareJobEnvironments`). Contract RES-32. Docs: RUNNING (array recipe,
  SSH note), INSPECT, EXECUTORS (array names, the `rotari-array` change),
  WEB, FAQ, agent guide, generated CLI reference, environment variables,
  Python API; flag-pair inventory (9,837 pairs).
- **Reason:** plan decisions 1-4 and "Scheduler array names".
- **Plan impact:**
  - The queue table has no LABEL column: queued jobs have no attempt, so
    they have no label.
  - `jobs` reads a row's label only when `%l` or `--json` asks for it.
  - Failure groups list at most three labels in text (`+N more`).
  - Labels are read with the attempt's other files, not through the
    caching store; an attribute filter of any kind reads the label too
    (one more read per job considered).
  - SSH without a shared state directory has no label; RUNNING says to
    write it with `2>/dev/null || true` in scripts that may run there.
  - No release-notes file exists; the `rotari-array` change is in
    EXECUTORS.
- **Validation:** `go vet ./...` and `go test ./...` (conformance included,
  jsdom tests with the VS Code server's node) passed after two fixes the
  full run found: the flag-pair harnesses had no `--filter-label` sample
  (added `.*`), and `internal/run` may not import `path/filepath`
  (archtest), so the label path comes from `AttemptIDCallbacks.LabelFile`
  set by `projectrun`; the interface packages were rerun and passed. Web
  typecheck, Prettier, ruff, and the Python tests (65 passed) passed. New
  `TestTaskLabelsAreShownSafely`, `TestSchedulerArrayNamesShowTheProjectAndArrayJob`,
  `TestLabelFilterMatchesTheAttemptLabel`, label sanitizer tests, and the
  Slurm/LSF/PBS array argument checks.
- **Remaining:** a `rotari label TEXT` convenience command (optional,
  plan "Setting a label").
