# Plan: Dependency graph on the run page

Created: 2026-12-31 (before implementation)
Status: active. Phases 1 and 2 implemented 2026-12-31, see the [work log](work-log.md); phase 3 not started.
Remaining: phase 3 (the queue page).

## Purpose

Show a run's dependencies as a graph in which an array or matrix is one node with its
tasks or members drawn inside. The user can then see which task waits for which, and what
a failure blocked, without reading names in the jobs table.

## Today

- The jobs table lists each job's dependencies as text. Nothing draws them.
- `web_app_matrix.js` draws each matrix as a grid, unconnected to other jobs. It calls
  every job without a result `running` while the run is active, even one that waits for a
  dependency.
- `model.QueueToJobs` resolves names, IDs, stages, arrays, matrices, and task dependencies
  to job IDs (`Prerequisites`, `FinishedPrerequisites`). The Web API does not return them.

## Decisions

- **A node is what the user added:** a plain job, a whole array, or a whole matrix
  (including a matrix of arrays). One node per task would be 1200 nodes for a 4×3 matrix
  of 100-task arrays.
- **The server resolves and folds dependencies.** `internal/web` builds the graph from
  `Prerequisites`; the page does not repeat the name rules.
- **An edge lists job pairs only when it is partial.** When every job of one node waits for
  every job of the other, the edge says so by having no pairs. This keeps a 1000×1000
  dependency to one edge.
- **Line styles:** thin when all wait for all, thick when partial (usually
  `--depends-on-task`), dashed for the `finished` kinds.
- **Pointing at a job lights its direct prerequisites and dependents, and continues through
  blocked jobs.** This one rule gives both the counterpart of a task and the reach of a
  failure, and leads from a blocked job back to its cause.
- **Status comes from the displayed status** (`jobDisplayStatus`, `statusTone`), as in the
  job timeline. The matrix grid's `running` mistake is fixed with it.
- **Large groups become a bar** of status proportions above 200 cells.
- **Jobs without dependencies are counted, not drawn.** A run without any dependency has no
  graph section.
- **No new library.** Columns come from dependency depth; nodes are HTML over an SVG of edges.
  An edge that passes a column gets a gap in it, so that it does not run behind a node and
  seem to end there.
- **Folding can make a cycle** that the jobs do not have (one member waits for a job that
  waits for another member). Layout ignores the edge that closes it, but still draws it.
  Dependencies inside one node are noted on the node.

## Phases

1. Graph in the run API; section on the run page with nodes, status cells, edges, and the
   matrix grid's action box on click.
2. Highlighting on pointing, including the reach of failures.
3. The same graph for a queue, before it runs, to find mistaken dependencies. Not part of
   the first change: the queue page has no statuses and must handle dependencies that do
   not resolve.

## Non-goals

- Editing dependencies in the graph.
- Folding plain jobs by stage. Consider it if runs with many plain jobs are hard to read.
- Critical path, or durations on nodes; the job timeline shows time.
- A graph in the CLI or MCP.

## Open questions

- Is the section useful enough to be open by default on every run with dependencies?
- Runs with hundreds of connected plain jobs scroll in a 460px box. Folding by stage or a
  closed default may be needed; judge it on real runs.
- An array above 200 tasks has no cell to point at for one task. The jobs table is the way
  to a single task there.

## Validation

- Unit tests of folding: plain jobs, arrays, matrices, matrices of arrays, stages, task and
  finished dependencies, a folded cycle, and no dependencies.
- A page test of nodes, cells, edge styles, highlighting, and the action box.
- A conformance test of the graph in `/api/run`.
- A look at a real run in a browser, in light and dark themes, including a large array.
