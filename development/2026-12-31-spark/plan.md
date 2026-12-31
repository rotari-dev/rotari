# Plan: Spark on rotari

Created: 2026-12-31
Status: active. **Not finished.** Implemented, tested, and documented on one machine. Not
tried on Slurm or over SSH, as no cluster was at hand. Continue at
[Next steps](#next-steps).
Remaining: a trial on Slurm and over SSH; see [Next steps](#next-steps).

## Purpose

The [Python frameworks plan](../2026-12-29-python-frameworks/plan.md) left Spark
out because it overlaps with Dask or serves other users. The user decided on
2026-12-31 that the size of the effect and the demand do not matter: an integration
belongs in rotari if it offers something, however small, that a package without
rotari could not.

Starting a master and workers and stopping them does not pass that test alone.
These do:

- the workers, and what the calls print, are in the same history and Web UI as
  every other job;
- the Web UI opens Spark's own pages from the run's artifacts after the session has
  ended. This needs no cluster, and also serves an ordinary `spark-submit` job.

The documentation must say plainly when `spark_cluster()` is useful: several machines
without a Spark cluster of their own. On one machine `local[*]` is enough.

## What there is

- `Rotari.spark_cluster()` in `python/rotari/spark_cluster.py`, on the
  `WorkerCluster` that Dask and Ray use. The master and driver run beside the script.
- `python/rotari/_spark_worker.py` runs in each job. It starts a worker, copies the
  executors' output to the job's, and ends the worker when the master's port refuses.
  With `--master` it holds the master until the script ends.
- The built-in service **Spark History Server**, for directories named
  `spark-events`, and the launcher setting `strip_prefix` (WEB-17), as that server
  writes the base path into its links but does not serve under it.
- Tests in `python/tests/test_spark_cluster.py`, with a step in the Python workflow
  that passed on Linux, and WEB-17's conformance test.
- `docs/PYTHON_FRAMEWORKS.md`, reordered to start from the reader's situation.

## Decisions

- **Spark's pages listen on loopback.** They have no sign-in, and the workers' show
  logs. `SPARK_LOCAL_IP` moves them there; the ports that need the key use the address
  of `--host`, which each worker finds from its route to the master.
- **The key stays out of arguments.** PySpark passes settings to Java as arguments,
  so the session gets the key only once Java runs. This uses `SparkContext`'s private
  `_ensure_initialized` and `_active_spark_context`.
- **The session is made by `session()`**, not by the user, for the key, the address,
  and the event log.
- **Runs share `spark-events`.** The button needs that name, and the application's
  name has the run's ID to tell them apart.
- **PySpark 4 and Java 17 at least**, as earlier versions were not tried.

## Results

PySpark 4.3.0 from pip, Java 17, Python 3.12, macOS, local jobs:

- The pip package is enough: it has `spark-class`, though not `start-master.sh`.
- Two workers connected in 7 to 9 seconds, on the loopback address.
- `print` in a call goes to the executor's files, not the worker's output.
- With the script killed by SIGKILL, nothing was left after 4 seconds.
- A worker with another key could not join; one with the right key did.
- Through `rotari web`, the History Server was ready in 4 seconds, and its pages,
  scripts, and API answered. Checked over HTTP, **not looked at in a browser**.
- `spark.eventLog.dir=file://$PWD/...` fails if the path has a space; a path without
  `file://` works, also a relative one.
- Without `PYSPARK_PYTHON`, calls ran with the first `python3` of `PATH` and failed.

## Next steps

1. **Slurm, with the script on another host than the workers.** Check that
   - workers connect, and executors reach the driver, by the addresses chosen, on
     nodes with several networks too;
   - the pages do not answer from another host;
   - `scancel`, a time limit, and a killed script leave no process or directory;
   - `--mem` holds with `memory` as documented: the worker's Java, the executor's
     overhead, and Python come on top of it.
2. The same over SSH, where the state directory and Python must be shared.
3. Then replace "It has not been tried on Slurm or over SSH yet" in
   `docs/PYTHON_FRAMEWORKS.md`, and the same words in
   `changes/unreleased/python-spark-cluster.md`.
4. Look at the History Server's pages in a browser, from the Web UI's button.
5. Done on 2026-12-31: the new step of the Python workflow passed on Linux.
6. Open: a target path with a backslash or a newline breaks the History Server's
   settings, which are a Java properties file.
7. Open: the master's log is deleted with the key, so only a failed start shows it.
8. The page of a running session is part of
   [another plan](../2026-12-31-job-web-pages/plan.md).
