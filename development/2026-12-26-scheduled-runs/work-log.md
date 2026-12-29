# Work log: queues on a schedule

## 2026-12-29: implemented

Queues, probes, and clusters are kinds of one `periodic.Scheduler` and rows of
one table; [WEB-105](../../contracts/05-web-assets-and-static-export.md) and
NOT-12 hold what is promised.

Where it differs from the [plan](plan.md):

- **Probes still fill their queue with `rotari add`, not a manifest.** `import`
  does not apply the `[add]` defaults of a config, such as an account in
  `executor-option`, so probes would have lost them. All else of a round is
  shared in `internal/rounds`.
- **A schedule has a `directory`.** A queue does not record where its jobs run:
  that is where `rotari run` is typed. The conformance test showed rounds
  running in the state directory. The dialog suggests where the project last
  ran.
- **One change at a time under a lock**, not whole-list saves by revision, since
  a schedule's jobs are a second file.
- **`notify`**, `always` or `never`, on queues and probes, passed as the new
  `run --notify`. Clusters have none: their runs are notified by the settings
  on the cluster.
- **Settings of the source project do not follow** to the schedule's project;
  creating one warns when there are some.
- **A time already past does not run at once** when a schedule is made, turned
  on, or moved. An interval's first round does.

Every suite was run on the commit rebased onto main, with the browser tests.
Two tests failed once and passed on every repetition, with this change and
without it ([ISSUES.md](../ISSUES.md)). Not tried: a real cluster, Safari, and
Firefox.
