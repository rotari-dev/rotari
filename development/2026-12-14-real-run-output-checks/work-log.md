# Work log: Expected-Written Warnings for Ordinary Runs

The plan is [plan.md](plan.md).

## 2026-12-14 19:44:11 +09:00 - `c2bcd8f0`

- **Change:** Added repeatable `run`/`retry --expect-written`, configuration,
  environment defaults, and Python options. Moved smoke's matching into
  `written.CheckExpected`, shared with ordinary successful-final-attempt
  checks. Saved warnings appear in progress, `show`, artifact listings,
  Web job/artifact views, JSON, and selected success notifications.
  Persisted notifications now retain the written-warning fields. Added
  RUN-32, updated guides, and regenerated schema, CLI/environment/Python
  references and Python metadata.
- **Reason:** A stale skip marker must not silently satisfy an opt-in check
  just because an old output file still exists. Warning-only checks must not
  change job success, dependency release, or retry selection.
- **Plan impact:** Completed the implementation across applicable interfaces.
  Invalid patterns, missing watch directories, and selected SSH execution
  fail before consuming work. Unselected SSH jobs do not block valid local
  checks. Carried results retain their original warnings. Strict smoke
  expectations remain a separate trial gate.
- **Validation:** Focused tests cover recorded rather than existing files,
  recursive/absolute/alternative patterns, symlink working directories,
  missing/unreadable/truncated listings, config/environment defaults,
  plain jobs, array tasks, matrix members, final retries, failed outcomes,
  carried/older results, async runs, Web/API/artifacts, notifications, and
  smoke plus `--then-run`. Invalid actual/preview requests preserve the queue
  and history. Artifact warnings survive loss of the listing; jsdom tests
  check warning text, copied text, success status, and HTML escaping.
  The run/retry preview matrices each contain 3,081 pairs; the reviewed
  total is 12,175 generated, 11,852 executable, and 323 deferred pairs.
  Python's default suite passed 71 tests with three opt-in tests skipped;
  `-k real_cli` with the separately built `ROTARI_TEST_BINARY` then passed
  all four selected cases, including those three. Ruff, generated-file
  checks, changed-file pre-commit, and contract/doclink checks passed.
  A strict MkDocs build and nonempty LLM documentation outputs passed using
  isolated documentation extras with existing Python 3.12; client tests used
  system Python 3.10. `GOMAXPROCS=4 scripts/check.sh` exited zero with
  `==> all checks passed`, including vet, Web typecheck, all Go tests, and all
  race tests. The explicit local `TestTerminalPanelInBrowser` probe skipped
  because Chrome/Chromium was unavailable; Go CI requires those tests.
- **Remaining:** No implementation work. The user's requested push and CI
  monitoring follow this completion record.

## 2026-12-14 21:13:29 +09:00 - `589808ed`

- **Change:** Corrected shared expected-written matching for directory
  aliases. Relative checks retain literal matching first, then resolve
  existing directory prefixes of recorded paths. Recorded files and removed
  child directories need not exist. Parent-directory resolutions are cached
  within a check; absolute patterns retain their recorded-path semantics.
  Necessary inspection failures are reported, but an unrelated unreadable
  path does not invalidate already-proven output.
- **Reason:** The first [Go CI run](https://github.com/rotari-dev/rotari/actions/runs/49268969508)
  failed the symlink-working-directory case on macOS. Resolving only the
  working directory could not match a written listing that retained a
  different logical path spelling, including macOS's symlinked temporary
  directory. This was a real warning bug, not just a fixture problem: a
  Linux CLI run using an aliased absolute watch directory wrote its expected
  output but reported the relative pattern missing.
- **Plan impact:** Strengthened the existing unit fixture to reproduce
  ancestor aliases on Linux, covered aliases of watched subdirectories and
  inspection errors, and added a real-CLI case under RUN-32. Updated the
  contract and running guide. The shared correction also applies to smoke;
  ordinary warning outcomes and the independent strict smoke gate remain
  unchanged.
- **Validation:** All six strengthened alias/error cases failed against
  `0216d1eb` in an isolated baseline workspace, which was then forgotten and
  removed. Focused recorded-write and smoke tests, the written/smoke/projectrun
  package suites, lifecycle/root conformance, and changed-file pre-commit
  passed. The full `GOMAXPROCS=4 scripts/check.sh` invocation completed both
  normal and race suites, printed `==> all checks passed`, and exited zero.
  Local browser execution remains unavailable without Chrome/Chromium.
- **Remaining:** The same initial macOS CI job also timed out in
  `TestTerminalAnswersOnceInBrowser` and `TestTerminalProjectLinkInBrowser`;
  the Linux Go and race jobs and every other workflow passed. These separate
  terminal failures are recorded in [ISSUES.md](../ISSUES.md), with their
  cause still unconfirmed and no weakened assertions. The corrected commit
  and this record still need the requested push and CI monitoring.
