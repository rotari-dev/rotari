# Work log: Concurrency limits shared across runs

## Step 1: plan

**Commits:**
- 2026-12-17 10:49:38 `827ccde9`
- 2026-12-17 11:26:38 `3d2466d9`
- 2026-12-17 11:33:34 `e15ca647`
- 2026-12-17 11:51:22 `1f27cd47`
- 2026-12-17 12:22:58 `36fd4469`

**Change:**
- `827ccde9`: the first plan, limits per basedir.
- `3d2466d9`: rewritten as this plan, with limits per tag value and in all,
  at the global and basedir levels.
- `e15ca647`: the user's real host and partition names replaced with
  generic ones.
- `1f27cd47`: rewritten with one `[concurrency.LEVEL]` table and the same
  keys at the global, basedir, project, and run levels.
- `36fd4469`: says no level has a default, after the run level's old
  defaults were removed (RUN-44).

**Reason:** A user's loop starting several runs kept "N jobs at once in
all, M per idea" by counting `squeue` before each submission. The requester
chose per-tag limits counted across the masterdir over named pools (see the
plan's decision history). They then asked for the same treatment at every
level, and for the default run limit of 8 to be removed.

**Plan impact:** [The named pools plan](../2026-11-19-cross-basedir-concurrency-pools/plan.md)
is superseded.

**Validation:** Documentation only; none needed.

**Remaining:** Step 2.

## Step 2: limits at four levels

**Commits:** 2026-12-17 14:49:55 `3ccccfc1`.

**Change:**
- **Config and record:**
  [internal/limits](../../internal/limits/doc.go) parses
  `[concurrency.LEVEL]`, enforces where each level may be written, and merges
  levels key by key. It reads the global, basedir, and project files itself,
  so `--config` cannot skip them. It keeps one hashed entry per counted
  attempt in each level's `limits/` record under `flock`, with a lock
  self-test per run and level. It also handles release and pruning.
- **Dispatcher:** [internal/run/limits.go](../../internal/run/limits.go) and
  [internal/run/dispatch.go](../../internal/run/dispatch.go) hold jobs a
  full limit applies to, without taking a lane slot. They recheck held jobs
  with jitter, record a held job's cancel at once, and submit array tasks one
  by one under a shared limit.
- **Wiring:**
  - `projectrun` and `supervisor` read the levels at run start and record
    them in the run's context.
  - `unlock` frees a run's entries at every level.
  - `runview` gives the wait reasons, such as `global total limit (50/50)`.
  - `rotari status` prints `Limits:`, and `status --json` adds `limits`.
- **Run options:** new `--total-concurrency` and `--tag-concurrency KEY=N`
  options ([cmd/rotari/run_limits.go](../../cmd/rotari/run_limits.go)) with
  `ROTARI_RUN_TOTAL_CONCURRENCY` and `ROTARI_RUN_TAG_CONCURRENCY`. The old
  `[run] *-concurrency` keys stay aliases of `[concurrency.run]`.
- **Interfaces:** the MCP `agent` profile now resolves run limits from the
  config of its `cwd` and the server's environment, which resolves the
  `agent` profile entry in [ISSUES.md](../ISSUES.md). The Python client
  covers the new options, and the config template documents the tables.
- **Contracts, tests, and docs:**
  - contracts RES-39, RUN-38, RUN-39, and RUN-45;
  - conformance tests
    `TestConcurrencyLevelsAreReadOnlyFromTheFilesTheyBelongIn`,
    `TestConcurrencyLimitsHoldOnlyTheJobsTheyApplyTo`,
    `TestCrashedRunKeepsItsSlotsUntilUnlock`, and
    `TestMCPAgentRunsHonorConcurrencyLimits`;
  - docs (CONFIGURATION, EXECUTORS, CONCEPTS, ARCHITECTURE, OPERATIONS, MCP,
    and the guide);
  - a release note.

**Reason:** [The plan](plan.md#decisions).

**Plan impact:**
- **Review fix (decision 6 revised):** a review found that a coordinator
  pruned another host's live entries when it could not see their run
  directory. That happens when a basedir is visible only on one host or
  mounted at another path. The run-directory and summary signs now apply
  only to entries of the pruning host. Other hosts' entries end only on
  their attempt's finished status, their own release, or `unlock`
  (`TestPruneEndsAnotherHostsEntryOnlyByItsStatus`).
- **Choices made during implementation:**
  - `--total-concurrency 0` means no limit, as the other run options do
    (RUN-44). In a table every key must be positive, so
    `[concurrency.run] total = 0` is an error.
  - Two levels that would share one record directory are an error.
  - The check against setting one run limit in two forms in one file also
    covers `[retry]` and top-level keys.
  - `status` shows each run's own total and tag limits in that run's
    CONCURRENCY column, and only the shared levels under `Limits:`. It exits
    1 only when it cannot locate the levels. An error at one level is shown
    on that level's line.
  - Lock files are opened read-write, which `flock` on NFS needs.
  - `unlock` fails if it recovered a run but could not free its entries.
  - The Web UI needs no contract of its own: it shows the new wait reasons
    through the shared views, and it has no run launch that passes limits.

**Validation:**
- **Implementing agent:** `go vet ./...`; `go test ./cmd/... ./internal/...`;
  `go test -race` on limits, run, runview, supervisor, projectrun, config,
  mcp, model, project, server, archtest, and cmd/rotari; ruff and pytest
  (81 passed, 4 skipped); pre-commit.
- **Manual trial** with temporary `ROTARI_MASTERDIR`, XDG directories, and
  two basedirs under a global `total = 1`:
  - `show` named `global total limit (1/1)` while the second run waited;
  - the entry of a `kill -9`ed coordinator held the next run until
    `unlock`;
  - a level in a project config failed `run --dry-run`, naming the file.
- **Before the review fix**, with the default TMPDIR and `NODE_PATH`:
  `go test ./cmd/... ./internal/...` and `go test ./conformance/...`
  passed.
- **After the fix:** `go vet ./...`, gofmt, pre-commit, and
  `scripts/release_notes.py check` (7 fragments) passed, and the diff has
  no environment-specific names. With the default TMPDIR and `NODE_PATH`,
  `go test ./cmd/... ./internal/...`, `go test -race` on limits, run,
  runview, project, supervisor, and projectrun, and
  `go test ./conformance/...` passed.

**Remaining:** Entries in [ISSUES.md](../ISSUES.md) recorded on
2026-12-17. The Web config editor's gap is step 3.

## Step 3: the Web config editor checks the levels

**Commits:** 2026-12-17 15:08:13 `bc621ef1`.

**Change:** `saveSelectedConfig` runs `limits.CheckFile` after
`config.Validate`. A save that puts a level in a file it may not be set in,
sets a non-positive value, or sets a run limit in both forms answers 400
with the error `run` would give, and leaves the file unchanged
(`TestWebConfigSaveChecksConcurrencyLevels`, RES-39).

**Reason:** `config.Validate` skips the `[concurrency]` table, so the
editor saved `[concurrency.global]` into a project config and reported
success, and every later run of the project failed. Step 2's note that the
Web UI needs no contract of its own missed the editor.

**Plan impact:** None.

**Validation:** The new test failed without the fix (status 200, file
overwritten) and passes with it. `go test` of webui, archtest, limits,
`./conformance`, `conformance/01-resolution`, and `conformance/05-web`;
`go vet`; gofmt; pre-commit; and `scripts/release_notes.py check` passed.

**Remaining:** None.
