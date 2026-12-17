# Work log: Failures by node in lineage

## Step 1: plan

**Commits:** 2026-12-17 10:49:38 `827ccde9`.

**Change:** [plan.md](plan.md) written with the other plans from the same
user feedback.

**Reason:** A user's loop lost time finding that every job sent to one node
failed at once because the node could not see a shared file system. They asked
`lineage` to group failures by node and suggest `--exclude`.

**Plan impact:** Decisions recorded: count per host from the attempt's
recorded host, how fast a failure counts as quick, and when to suggest
excluding a host.

**Validation:** Documentation only; none needed.

**Remaining:** Step 2.

## Step 2: `Failures by node:` in lineage, JSON, and the Web run page

**Commits:** 2026-12-17 11:26:43 `5fd4f44b`, 2026-12-17 11:33:34 `e15ca647`.

**Change:** [internal/runlineage/nodes.go](../../internal/runlineage/nodes.go)
counts a run's own jobs per single host, and `nodeExcludeHint` words the
suggestion per case: Slurm or not, and whether the jobs have their own executor
options, which a retry's `--executor-option` does not reach. A host needs at
least two quick failures, no success or long run, and a job that ran on
another host. `lineage` prints the section and `--json` gives `nodes`
([cmd/rotari/lineage.go](../../cmd/rotari/lineage.go),
[cmd/rotari/failure_groups.go](../../cmd/rotari/failure_groups.go)). The Web
run page shows the same section, from
[internal/web/loader.go](../../internal/web/loader.go). Contract CLI-48, the
conformance test `TestFailuresByNodeSuggestExcludingANodeWhereJobsFailedQuickly`
in
[conformance/03-interfaces/failure_groups_test.go](../../conformance/03-interfaces/failure_groups_test.go),
docs (INSPECT, RECOVERING, MCP, ARCHITECTURE), and a release note. The second
commit replaced the user's real host names in tests, docs, and plans with
generic ones (`gpu12`, `gpu07`).

**Reason:** [The plan](plan.md#decisions).

**Plan impact:** Done as planned.

**Validation:** Each commit passed pre-commit. On `0df8b1fc`, which builds
on both commits, `go test ./cmd/... ./internal/...` (with `NODE_PATH` set to
the default checkout's `node_modules`) and `go test ./conformance/...`
passed.

**Remaining:** In [ISSUES.md](../ISSUES.md), the older logless startup node
hint still always suggests the retry option, even for jobs that have their
own executor options.

## Step 3: a flaky conformance test

**Commits:** 2026-12-17 13:41:53 `78cf5c79`.

**Change:** `TestFailuresByNodeSuggestExcludingANodeWhereJobsFailedQuickly`
now polls for the fake `sbatch`'s second submission instead of reading it
once.

**Reason:** The test failed in 1 of 8 runs under load. The run answers a
resubmit before it submits the jobs again ([internal/run/engine.go](../../internal/run/engine.go)
replies before `schedule()`), so the file could still be missing.

**Plan impact:** None.

**Validation:** With the fake `sbatch` delaying its second submission by
1 s, the old check failed with `no such file or directory` and the new one
passed. Without the delay, 12 runs before the change and 4 after it passed.

**Remaining:** None.
