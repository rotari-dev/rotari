# Work log: Require readable paths before a job starts

## Step 1: plan

**Commits:** 2026-12-17 10:49:38 `827ccde9`, 2026-12-17 11:33:34 `e15ca647`.

**Change:** [plan.md](plan.md) written; the second commit replaced the user's
real node names and file-system paths with generic ones.

**Reason:** A node that could not see a shared file system failed every job
sent to it. The user asked for a check that fails such a job, on its node,
before the command runs.

**Plan impact:** Decisions recorded: `--require-readable PATH`, checked on
the node by every executor's wrapper, with its own failure kind.

**Validation:** Documentation only; none needed.

**Remaining:** Step 2.

## Step 2: `--require-readable` on every executor

**Commits:** 2026-12-17 12:38:25 `0df8b1fc`.

**Change:** `require_readable` on queued jobs and job specs, with validation
in [internal/model](../../internal/model/model.go) and `queueops`. It is
exposed through `add`, `change` (replace or clear), manifests, MCP, the
Python client, and `POST /api/change`. Every wrapper (shared, scheduler array
tasks, and the SSH remote script) enters the working directory and tests each
path. This happens after the running status, cancel handling, and `--timeout`
watchdog are set up, and before the command starts. A failure ends the
attempt with exit 1 and `required path not readable on HOST: PATH`
([internal/executor/wrapper.go](../../internal/executor/wrapper.go),
[internal/executor/scheduler_shared.go](../../internal/executor/scheduler_shared.go),
[internal/executor/ssh.go](../../internal/executor/ssh.go)).

The failure kind is `unreadable_path`, ahead of diagnoses and missing
outputs. Its message prefixes are shared by the wrapper and the classifier,
and a new diagnosis rule recognizes it. The local executor and the shared
status chain now keep the wrapper's error. `lineage` names the hosts in the
group's suggestion. When the change was integrated, the suggestion was
reworded to cover jobs with their own executor options, as `nodeExcludeHint`
does, and INSPECT.md and the failures guide say the same.

Contracts RUN-42, RUN-43, RES-40, and WEB-87 (SEL-11 adjusted), conformance
tests in 02-lifecycle and 05-web, docs, and a release note.

**Reason:** [The plan](plan.md#decisions).

**Plan impact:** Done as planned. For SSH jobs, "every executor's result
carries the error" is met by reading the last line of the job's stderr log,
because the remote script cannot write the local status.

**Validation:** After the rebase onto `92adf666`, these passed:
- `go build ./...` and `go vet ./...`;
- `go test ./cmd/... ./internal/...` (with `NODE_PATH`);
- `go test ./conformance/...`;
- pre-commit on the changed files, and `scripts/release_notes.py check`.

The flag-pair inventory was updated for `add` (40 flags) and `change` (63
flags).

**Remaining:** Entries in [ISSUES.md](../ISSUES.md):
- `write_status` does not JSON-escape the hostname or error text.
- The array wrapper's fallback job directory is single-quoted.
- `require_written`/`expect_written` set-and-clear is refused only by the
  CLI.
- An SSH job's remote state directory is not pruned without a `process`
  file.

Known limits are documented: a basedir on the missing file system, a hanging
mount, and root.
