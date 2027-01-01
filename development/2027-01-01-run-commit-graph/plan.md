# Plan: Runs beside the commits they ran from, on the project page

Created: 2027-01-01 (before implementation)
Status: done. Both phases are implemented; the user asked for phase 2 without waiting to judge phase 1.
Remaining: judge on real projects whether the graph is worth its place where one change gets most runs.

Builds on the source records of the
[shared experiment record](../2026-10-10-shared-experiment-record/plan.md) and the
[per-attempt source](../2026-12-22-per-attempt-source/plan.md).

## Purpose

The project page lists runs by time. It does not say whether two runs with different
results ran the same code. Show which runs share code (phase 1), and where that code sits
in the repository's history (phase 2).

## Today

- A run records the revision of each repository its executed jobs ran from in
  `sources.json`, and each attempt its own in `source.json` (RUN-15).
- `web.Run` has `sources` and `source_labels`, which `/api/run` fills and the run page shows.
  `/api/project` leaves them out, and the Runs table (`projectRunsHTML`) has no source.
- `LoadQueueState` drops an error from reading `sources.json`, so an unreadable record looks
  like one that was never made.
- A record has no parents and no description. Only the repository has them.

Tried on this repository on 2027-01-01, with jj 0.47.1:

- A commit recorded by a run was later rewritten. jj still reads it by commit ID, as
  `hidden`, with its parent; its change ID now names the rewritten commit.
- With `--ignore-working-copy`, `jj log` added no operation.
- `fork_point(X)::X` gives the commits that connect the recorded ones, hidden ones included:
  13 commits in 0.3 s.
- jj fails the whole command when one commit ID does not exist; `present(ID)` skips it.

## Decisions

- **The axis is the commit, not time.** The Runs table already gives the order in time.
- **jj runs are grouped by change ID, with one version per commit ID inside.** Each edit
  before a run gives the working copy a new commit ID, so one node per commit would scatter
  the runs of one change. Versions stay separate because their code differs.
- **Git runs are grouped by `HEAD`, and a run with uncommitted changes is marked.** Two such
  runs on one commit may have run different code. The page never calls them the same.
- **"Same code" follows `model.CompareSourceRevisions`**, decided on the server. The page
  does not repeat the rule.
- **The graph shows each run's record, `sources.json`.** A run with an attempt that started
  from other code gets a mark that leads to the run page. It is not drawn at two commits.
- **Carried jobs are not claimed.** The record covers only the jobs a run executed, and the
  section says so.
- **What cannot be read is said, not guessed.** A missing commit, a missing repository, a
  failed or timed-out command, and a run without a record each have their own text. No edge is
  drawn that the repository did not give.
- **Viewing changes nothing.** jj is read with `--ignore-working-copy`, git with
  `--no-optional-locks`.
- **Each repository has its own graph**, since a run can record more than one.
- **No new library.** The graph is drawn as SVG and HTML, as the
  [dependency graph](../2026-12-31-workflow-graph/plan.md) is.

## Phase 1: the record in the Runs table

- Add a **Source** column: short change ID (jj) or commit ID (git), with the uncommitted mark,
  and the full label in the tooltip. With several repositories, show the first and a count.
- The server gives each run a key per repository that is equal only for runs known to have run
  the same code. Pointing at a source lights the runs with the same key; sorting by the column
  puts runs of one change or commit together.
- Show a failed read of `sources.json` as an error in the column.
- It reads no repository, so a static export has it too.

## Phase 2: the graph

```text
 ○  zqsnukxx  Tune the learning rate     ● run-9 success   ● run-8 failed
 │              └ earlier version        ● run-7 failed
 ○  mkvtplqr  Add warmup                 ● run-6 success
 ┊  12 commits without runs
 │ ○ rlvkpnrz  Try another loss          ● run-5 failed
 ├─╯
 ○  a1b2c3d4  Baseline                   ◐ run-4 success (uncommitted changes)
```

- `internal/sourcerev` gains a reader of history: for a repository and a set of commit IDs,
  the commits that connect them, with parents, change ID, first description line, and
  whether jj hides them. Commits it does not find are listed as missing.
- The request is bounded: `sourcerev.Timeout`, and a limit on commits, past which the page
  says that the graph is cut. Commits without common history give separate pieces.
- `internal/web` joins commits and runs, and folds stretches without runs, forks, or merges
  into one row with a count.
- The page asks a new endpoint (for example `/api/source-graph`) after it has drawn, and only
  when the section is open. A slow repository then does not hold up the project page. The
  reply is cached by the set of recorded commits.
- The client sends a project, never a path or a revision. Roots and commit IDs come from the
  state directory, and a commit ID that is not hexadecimal is refused before it reaches a
  command.
- Reading a repository obeys its configuration, which can name programs to run. Turn off
  those a log can start (git: `log.showSignature`, `core.fsmonitor`), and check what jj
  honours. Git's own ownership check stays on, and its refusal is shown.
- Descriptions are untrusted text (WEB-28).
- A static export writes the graph it read at export time, or why it has none.

## Non-goals

- Diffs, or checking out, describing, or changing commits.
- Running from a checkout of the recorded revision, which the user declined on 2026-12-22.
- Recording parents and descriptions with each run. Reconsider if missing commits turn out to
  be common.
- The graph in the CLI or MCP. `lineage` compares sources there.
- A graph across projects.

## Open questions

- Commit descriptions reach everyone who can open the page or a static export. Is that fine by
  default, or does an export need an option? Decide before phase 2.
- Is the graph worth it where one change gets most runs? It is then one tall node, and phase 1
  says nearly as much. Judge on real projects after phase 1.
- Is the section open or closed by default?

## Validation

Phase 1:

- Unit tests of the keys: the same clean commit, git with uncommitted changes, two versions of
  one jj change, a failed read, no record, and several repositories.
- A page test of the column, sorting, and lighting; a conformance test of the Web API fields.

Phase 2:

- Tests with real git and jj repositories: a fork, a merge, unrelated histories, a rewritten jj
  change, a missing commit, a missing repository, and the commit limit.
- A test that reading adds no jj operation and leaves git's index untouched.
- Page tests of folding, marks, and each failure text; a conformance test of the endpoint.
- A look in a browser at a real project, in light and dark themes, and at the static demo.

Each phase updates `docs/WEB.md`, the Web contract and the table in `contracts/README.md`,
and adds a fragment to `changes/unreleased/`.

## As built

### Phase 1 (2027-01-01)

**Departures:**

- The key is one per run, over all its repositories (`RunSources.CodeKey`), not one per
  repository: a run is lit as the same code only when every repository matches.
- `/api/project` and the run summaries of `/api/state` now read one more small file,
  `sources.json`, for each run they list. The cost on a network file system was not measured.
- The column stands after Status, not last. At the right edge it was cut off at 1400 px and
  pushed the row's buttons out of view. Times break into date and clock where the table has no
  room, and below 650 px Client is hidden, as before, and Source is kept.

**Validation:** the tests named in WEB-111, and the project page looked at in Chrome at 1700,
1400, 1100, and 390 px with jj and git runs, in light; in dark before the column moved.
Page tests need a Node that jsdom supports (22, as in CI); they fail to start on 23.7.

**Remaining:** None.

### Phase 2 (2027-01-01)

**Open questions settled** (by the implementer; the user may want them otherwise):

- Commit descriptions show on a live page. An export leaves them out, since it is made to be
  passed on and nothing else in it holds them.
- The section starts closed.

**Departures:**

- A run with an attempt that started from other code has no mark of its own. Finding it means
  reading each attempt's `source.json`, or each run's whole journal, for every run of the
  project. The section says that the run page warns of it.
- A rewritten jj commit needs a second look: its change's visible commit is read too, for the
  place and description the change has now.
- The section stands above the runs, and so does Project runtime now: the user found that a
  long run list hid what was below it.
- The first parent keeps its row's lane, so lines to one parent can run side by side; sharing
  one lane bent the main line at each merge.
- An answer is reused for ten seconds, not as long as the recorded commits stay the same,
  because descriptions change without them.

**Validation:** the tests named in WEB-112, and the live page in Chrome at 1400 and 390 px, in
light and dark, on a jj repository with a branch, a folded stretch, and a change edited between
runs. The cost on a large repository or a network file system was not measured.

**Remaining:** None beyond the status above.
