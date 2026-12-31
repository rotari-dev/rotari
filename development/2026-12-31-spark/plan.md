# Plan: Spark on rotari

Created: 2026-12-31
Status: Prototype works on one host. Not tried on Slurm or over SSH, and not
ready to release.

## Purpose

The [Python frameworks plan](../2026-12-29-python-frameworks/plan.md) left Spark
out because it overlaps with Dask or serves other users. The user decided on
2026-12-31 that demand does not matter: an integration belongs in rotari if it
offers something, however small, that a package without rotari could not.

Starting a master and workers and stopping them does not pass that test alone.
These do:

- the workers' and calls' output, hosts, usage, and results are in the same
  history and Web UI as every other job;
- the event log is an artifact of the run, and the Web UI opens Spark's own pages
  on it after the cluster is gone. This needs no cluster: it can also serve an
  ordinary `spark-submit` job that writes to a directory named `spark-events`.

## Prototype

- `Rotari.spark_cluster()` shares `WorkerCluster` with Dask and Ray. The master
  runs beside the script, and `session()` returns the `SparkSession`.
- `_spark_worker.py` runs a worker in each job, copies the executors' output to
  the job's, and ends the worker when the master's port refuses.
- A built-in launcher, **Spark History Server**, for directories named
  `spark-events`. The server writes the base path into its links but does not
  serve under it, so the launcher's new `StripPrefix` makes the proxy remove it.

## Results

PySpark 4.3.0 from pip, Java 17, Python 3.12, macOS, local jobs:

- The pip package is enough: it has `spark-class`, though not `start-master.sh`.
- Two workers connected in 7 to 9 seconds, and both jobs succeeded.
- `print` in a call goes to the executor's files, not the worker's output.
  Copying them put it in the job's log.
- Through `rotari web`, the History Server was ready in 3 seconds. Its list, jobs,
  stages, and executors pages, a script, and its API answered, and no link on the
  jobs page left the base path. This was checked over HTTP, not in a browser.
- With the script killed by SIGKILL, nothing was left after 4 seconds.
- A worker with another key, and one without, could not join.
- PySpark passes the builder's settings as arguments, which others on the host can
  read, so the key goes through a properties file.
- Without `PYSPARK_PYTHON`, calls ran with the first `python3` of `PATH` and failed.

## Before a release

1. Try it on Slurm, with the script on another host than the workers.
2. **Web pages of the master, workers, and driver have no sign-in**, and the
   workers' pages show logs. Bind them to loopback or turn them off.
3. Decide where `spark-events` goes; now it is in the client's directory, shared
   by all runs, so the History Server lists the applications of all of them.
4. Decide whether the master's log, now deleted with the key, is kept.
5. Check paths with a backslash or a newline in the History Server's settings.
6. Offer `StripPrefix` in `launchers.toml`, or say why only built-ins have it.
7. Say clearly when Java is missing or too old.
8. Add Python tests and CI, a proxy test for `StripPrefix`, documentation,
   contract notes, and a release note.
