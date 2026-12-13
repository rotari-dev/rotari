# Work log: Catch a Forgotten `--env` When Adding a Job

The plan is [plan.md](plan.md). Entries are added after each commit exists.

## 2026-12-13 23:58 +09:00 — `f851192e` Warn when a job leaves out a variable its script's last job set

The plan was committed earlier as `e23f511e`, with D1–D4 open; the user
accepted all four recommendations on 2026-12-13 (options A and C).

- **Change:** new `internal/queueops/env_drift.go`. `commandScript` derives
  a job's script from its argv: the program, or what `python*`, a shell,
  `uv run`, or `env` is given. `python -m MODULE` becomes `-m MODULE`, and
  `sh -c SCRIPT` uses the first command after `VAR=value` words; it gives
  nothing for `python -c` or a script starting with a builtin such as `cd`.
  `envDriftCheck` finds the earlier job per script.
  - `Editor.Add` searches the project's queue inside its lock. After the
    lock is released, it reads other projects' queues changed in the last
    30 days, newest first, stopping when every script has a match. A queue
    it cannot read becomes a warning naming the project.
  - The warning names the missing variables, the earlier job and its
    project, any variables only the new job sets, and the `--env` options to
    add. Added jobs with the same difference from the same earlier job, such
    as matrix members, share one warning. Matrix dimensions and `ROTARI_*`
    are left out of the comparison.
  - `Editor.ChangeWithFilter` warns when `--env` drops a variable a changed
    job had, comparing the raw queued environment before and after.
  - Tests: unit tests in `env_drift_test.go` (script keys, grouping, and the
    exclusions); conformance tests
    `TestAddWarnsAboutAForgottenEnvironmentVariable` (same project, another
    project, values differing, another script, `uv run ./train.py`, extra
    variable, `ROTARI_*`, `--quiet`, `--dry-run`) and
    `TestChangeWarnsWhenEnvDropsAVariable`.
  - Docs: contract CLI-35 (note in `contracts/03`, status row),
    `docs/EXECUTORS.md` (behavior and its limits), and an agent-guide bullet
    telling agents to give experiment-defining variables no default in the
    script.
- **Reason:** plan D1 (options A and C), D2 (script key), D3 (whole
  basedir, 30 days), D4 (names only, `--env` keys).
- **Plan impact:** implemented. The plan gained an "Implemented" section
  with the differences: the project's own queue is searched before other
  projects, because jobs record no time they were added; matrix dimensions
  are excluded, which D4 did not foresee; unreadable queues are warned
  about. Its limits are documented: the check follows the previous job, so a
  mistake repeated twice is not warned about the second time, and launchers
  such as `torchrun` are compared by name.
- **Interfaces:** only the CLI adds or changes jobs. The Python client runs
  the CLI and keeps stderr on the returned `Job`, so it carries the warning
  as it carries CLI-18 and CLI-25. Neither MCP nor the Web API has an add.
- **Validation:** `go test ./internal/queueops` and the two conformance
  tests passed. The first full `go test ./...` failed only in
  `TestContractStatus`, because the CLI-35 contract text was written while
  it ran. After that, `go vet ./...`, `go test -timeout 15m ./...` (pinned
  to 8 CPUs, conformance included), and `go test -race ./internal/queueops`
  passed. No existing test was affected by the new warning. The binary was
  checked by hand for a matrix add in another project and for
  `change --env`. `scripts/check.sh` was not run as a whole because `tsc` is
  missing here; no TypeScript changed. Add latency with many projects on NFS
  was not measured.
- **Remaining:** a timing of `add` on the user's NFS basedir, if it seems
  slow. Option B (declared required variables) stays open if A's matching
  proves too loose.
