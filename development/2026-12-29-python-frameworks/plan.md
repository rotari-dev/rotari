# Plan: Dask, Ray, and other Python frameworks on rotari

Created: 2026-12-29
Status: done. All phases done on 2026-12-29.

## Purpose

[Function jobs](../2026-12-29-python-function-jobs/plan.md) start a process for
each job. Dask and Ray keep workers running and send them many short calls,
which can pass data to each other. Both are useful together: rotari gets the
nodes and records the workers' logs, hosts, usage, and results on any of its
executors, and the framework hands out the calls. dask-jobqueue submits workers
itself, so rotari neither records nor cancels them.

## Decisions

- **Show how first, add code where it saves work.** Frameworks that need no
  coordination get an example only.

  | Framework | Support | Why |
  | --- | --- | --- |
  | Dask | example, then a helper | A scheduler to start, wait for, secure, and stop |
  | Ray | after Dask, if the same form fits | A head node, but fixed ports and one instance for each node |
  | Optuna | example | Workers share a study in storage: an array job is enough |
  | W&B Sweeps | example | Agents ask the server for trials: an array job is enough |
  | joblib, scikit-learn | mention under Dask | They can use a Dask cluster |
  | torchrun, MPI | none | Several nodes in one job are the scheduler's work |
  | Parsl, ipyparallel | none | They overlap with Dask, or serve other users |
  | Spark | `spark_cluster()`, since 2026-12-31 | See [its plan](../2026-12-31-spark/plan.md) |

- **One page of its own**, `docs/PYTHON_FRAMEWORKS.md`, for all the examples. The
  Python client guide only links to it.
- **No dependency.** rotari does not install or import a framework unless its
  helper is called.
- **Secure by default.** Dask's scheduler and workers accept anyone who can
  connect, and run their code as the user. On a shared cluster the examples and
  the helper must use TLS with certificates only the user can read.
- **Calls are not rotari jobs.** The history holds the workers; the framework's
  own dashboard shows the calls.

## Phases

1. **Try Dask on Slurm** with one scheduler and two workers:
   - workers on other nodes reach the scheduler, and so does a client on the
     submitting host, with TLS;
   - `client.shutdown()` ends all jobs as succeeded;
   - calls finish when one worker is cancelled;
   - nothing is left running when the client dies without a shutdown.
2. **Write the page** with the Dask, Optuna, and W&B Sweeps examples. Run the
   Dask and Optuna ones as written.
3. **Add `Rotari.dask_cluster()`** if phase 1 shows that the example needs much
   code that every user would repeat: a context manager that starts a run with a
   fixed number of workers, waits for them, gives a client, and stops them.
   Changing the number of workers while running is left out at first.
4. **Try Ray** the same way, and decide on its support from the result.

## Results of phase 1

Dask 2026.11.0, one scheduler and two workers of one CPU each, on three Slurm
nodes, with the client on the submitting host and a self-signed certificate:

- The nodes and the client reached each other over TLS, and a client without
  the certificate was refused.
- After `client.shutdown()`, all jobs ended as succeeded within 4 seconds.
- With one worker cancelled in the middle, the other finished all 60 calls. The
  run is then failed, as one job was cancelled.
- When the client died, `--idle-timeout 60s` ended the scheduler, and the workers
  with it, as succeeded. The idle time also passes while a client only thinks, so
  a notebook needs a longer one.
- A first try failed: the client polled for the scheduler file with
  `os.path.exists()`, and NFS kept answering that it was missing until the
  scheduler had stopped. Listing the directory instead worked. A helper must do
  so.
- It took 40 to 70 seconds until the workers were ready, with Python and Dask
  on NFS.

The example thus needs certificates, a wait that works on NFS, an idle timeout,
and a shutdown: about 30 lines that each user would repeat, which favors the
helper of phase 3.

## Results of phase 3

`Rotari.dask_cluster()` differs from the phase 1 trial:

- **The scheduler runs in the driver process**, not in a job. No scheduler file is
  needed, so NFS does not matter, and no idle timeout: the scheduler ends with the
  driver, and the workers with it.
- **Workers run without Dask's nanny**, the parent process that restarts a worker.
  With it, Dask 2026.11.0 lost healthy TLS connections
  (`scheduler-connection-lost`) on Pythons with OpenSSL 3.5: with Python 3.12.15 and
  workers started from the command line on one host, 0 of 7 clusters worked, and 58
  of 58 did without the nanny. It did not appear with Python 3.10.12 and OpenSSL
  3.0.2, without TLS, or in a reproduction with only Python's `ssl`. The cause is
  not known. A nanny that was closed while starting also failed the job.
- **`security=False`** turns TLS off, for networks where everyone is trusted.
- **Names follow each tool**, by the user's decision on 2026-12-30: `n_workers` and
  `threads_per_worker` as in Dask's `LocalCluster`, `num_cpus` and `num_gpus` as in
  Ray. `Client(cluster)` works as with Dask's own clusters: Dask takes any object
  with the attributes that it uses, which `DaskCluster` passes on.

## Results of phase 4

Ray 2.61.0 fits the same form, so `Rotari.ray_cluster()` shares its base with
`dask_cluster()`:

- **The head runs in the driver process**, from `ray.init()` with no CPUs, and the
  jobs join it. Ray picks free ports itself: three clusters with ten nodes in all
  ran on one host at once.
- **A small runner starts `ray start` in each job.** Alone, it went on for 60
  seconds after the head had ended and then failed. The runner asks the head's port
  every 2 seconds, ends the node when it refuses twice, and removes the node's
  temporary directory and any processes left.
- **gRPC used the HTTP proxy** of `http_proxy` between the nodes, which would carry
  the token through it and made a node take 18 seconds to stop instead of 1.
  `no_grpc_proxy` with all IP addresses avoids it.
- **The token is Ray's own**, on by default since 2.61, which is why older versions
  are refused. TLS is left to Ray's environment variables.

## submitit

Added on 2026-12-29 at the user's request, so that existing code need not be
rewritten for function jobs:

- **One changed line**, `from rotari import submitit`. submitit's plugin interface
  with `cluster="rotari"` was considered, but `AutoExecutor` drops the `slurm_`
  parameters of other clusters without a word. Only the job environment is
  registered as a plugin.
- **A subclass of `AutoExecutor`** that reuses submitit's checks, its translation to
  `sbatch` flags, its saved calls, and its code in the job. This uses some private
  names of submitit, whose last releases changed little.
- **`submit()` starts a run**, as submitit's jobs start at once. A lock on the state
  directory keeps submissions to one project's queue apart.
- **A checkpoint exits with a code that rotari retries**, instead of `scontrol
  requeue`, so it works on every executor. On Slurm the signal before the limit
  comes from `sbatch --signal`, and elsewhere from the job's own runner.
- **The job's runner ends the tasks** after a cancel, a time limit, or the first
  task's checkpoint: submitit's tasks ignore SIGTERM, and the others do not know of
  the checkpoint. On Slurm a cancel or time limit is left to Slurm.

## Tests

The Python workflow installs `distributed` and Ray and tests the helpers with
local jobs, Ray in a step of its own, as it has no package for Python 3.15.
The scheduler container tests do not cover them. The documentation examples are run by hand and the versions noted.
