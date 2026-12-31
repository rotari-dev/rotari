# Using rotari with other Python tools

Rotari can start the workers of other Python tools as its jobs, on your machine,
over SSH, or on a scheduler such as Slurm. Their logs, hosts, usage, and results are
then in the same history and Web UI as your other jobs.

It does not make a tool faster or add to what it computes. If the tool alone does
what you need, use it directly.

## Which one to use

| You have | Use |
| --- | --- |
| New code, with calls that take minutes or more | [Function jobs](PYTHON_CLIENT.md#python-functions-as-jobs), without another tool. Each job has its own log and can be retried |
| Code written for submitit | [submitit](#submitit), with one changed line |
| Many short calls, or calls that use each other's results | [Dask](#dask) or [Ray](#ray) |
| Code written for Dask, Ray, or Spark, and machines but no cluster of that tool | [Dask](#dask), [Ray](#ray), or [Spark](#spark). Rotari starts a cluster for one script and ends it afterwards |
| A Dask, Ray, or Spark cluster that already runs | That cluster, directly |
| Spark on one machine | Spark's own `local[*]`, as [an ordinary job](#spark-on-one-machine) if you want it in the history |
| A search for the best parameters | Optuna or Weights & Biases Sweeps, as [ordinary array jobs](#examples-without-an-integration) |

For several tools in one project, see
[`examples/pipeline.py`](https://github.com/rotari-dev/rotari/blob/main/examples/pipeline.py):
it prepares data with Spark, trains with a W&B run for each setting, and serves the
best model on a web page.

## Integrations

These are part of rotari's Python client. Each needs the tool's own package too.

| Tool | In Python | Without rotari | What rotari adds |
| --- | --- | --- | --- |
| [submitit](#submitit) | `from rotari import submitit` | It calls `sbatch`, and keeps results and logs in its folder | One history with your other jobs. Also runs on PBS, LSF, SGE, HTCondor, and SSH hosts |
| [Dask](#dask) | `Rotari.dask_cluster()` | [Dask-Jobqueue](https://jobqueue.dask.org/) submits the workers to a scheduler. If it serves you well, there is little to gain | The workers in the history. The same code runs on any executor. Encrypted by default |
| [Ray](#ray) | `Rotari.ray_cluster()` | On Slurm, you often write a script that starts a head and nodes, connects them, and stops them | A `with` block does that, with access by token. The nodes in the history |
| [Spark](#spark) | `Rotari.spark_cluster()` | On Slurm, you often write a script that starts a master and workers, connects them, and stops them | A `with` block does that, encrypted. The workers, and what the calls print, in the history. Spark's own pages can be opened from the Web UI afterwards |

Dask, Ray, and Spark clusters have these limits:

- **Rotari records the workers, not the calls.** The tool's own page shows those, and
  `rotari retry` cannot repeat them.
- **The number of workers is fixed**, and one that dies is not started again. If it
  should follow the load, use Dask-Jobqueue or Ray's own autoscaler.
- **Your script must keep running**, on a host that the jobs can connect to. The
  cluster ends with it.

### submitit

Code written for [submitit](https://github.com/facebookincubator/submitit) can run
through rotari with one changed line. It needs `pip install submitit`, for the jobs
too:

```python
from rotari import submitit  # was: import submitit


def add(a, b):
    return a + b


executor = submitit.AutoExecutor(folder="logs")
executor.update_parameters(timeout_min=10, slurm_partition="gpu")
job = executor.submit(add, 5, 7)
print(job.result())  # 12
```

`AutoExecutor` is replaced, and everything else in `submitit` is the original:
`Checkpointable`, `JobEnvironment`, `helpers`, and so on. As in submitit, jobs go to
Slurm where it is installed and otherwise run locally, `cluster="local"` chooses,
and `slurm_` parameters keep their meaning. The folder has the results and logs
where submitit puts them.

- `submit()` starts a run of its own, which takes a second or more. For many
  calls, use `executor.batch()` or `map_array()`: they are one array job in one
  run. Each unfinished run also keeps a `rotari` process on this host. `job.run_id`
  names the run.
- `job.job_id` is rotari's ID, not Slurm's, so `squeue`, `scancel`, and
  `slurm_dependency` do not know it. `submitit.RotariJob(folder, job_id)` finds a job
  again; `SlurmJob` and `LocalJob` do not.
- The project is chosen as for other commands, or with
  `AutoExecutor(folder="logs", rotari=Rotari(project="sweep"))`. Its queue must be
  empty.
- Options of `Rotari.add()` can be added with the prefix `rotari_`, as in
  `update_parameters(rotari_tag=["idea=1"])`.
- When a `Checkpointable` nears its time limit, rotari retries the job, and it goes
  on from the checkpoint. In rotari's history these are attempts of one job, each
  with its own log; `job.stdout()` gives the last one's.
- `cluster="pbs"`, `"lsf"`, `"sge"`, `"condor"`, and `"ssh"` also work, with a folder
  that the job's host shares. submitit has no translation of memory, CPUs, and GPUs
  for them: give those with `rotari_executor_options`.
- Only `AutoExecutor` is replaced: `submitit.SlurmExecutor` and `LocalExecutor` still
  submit without rotari.

Tried with submitit 1.5.4 on Slurm: arrays, two nodes with two tasks each, and
checkpoints after a time limit with one and two tasks. For new code,
[function jobs](PYTHON_CLIENT.md#python-functions-as-jobs) need no submitit and mix
with commands in one run.

### Dask

[Dask](https://distributed.dask.org/) sends Python function calls to workers that
stay up. Use it for many short calls, or calls that use each other's results. For
calls that take minutes or more,
[function jobs](PYTHON_CLIENT.md#python-functions-as-jobs) are simpler, and each
job has its own log and can be retried.

`dask_cluster()` starts the workers as the jobs of one run, and ends them after
the `with` block. It needs `pip install distributed cryptography`, for the jobs
too:

```python
from distributed import Client

from rotari import Rotari


def square(x):
    return x * x


rotari = Rotari(project="dask")
with (
    rotari.dask_cluster(n_workers=4, executor="slurm") as cluster,
    Client(cluster) as client,
):
    cluster.wait_for_workers()
    print(sum(client.gather(client.map(square, range(1000)))))
```

`client` is an ordinary `distributed.Client`, so Dask's arrays and dataframes, and
joblib's Dask backend, work with it too. `cluster.wait_for_workers()` waits until
one worker is connected, and raises the error if the workers failed to start;
without it, the calls would then wait forever. `cluster.wait_for_workers(4)` waits
for all four.

- Other options are those of `add()`, for each worker, such as
  `executor_options=["--gres=gpu:1"]`. `threads_per_worker` is how many calls a
  worker makes at once; ask the executor for as many CPUs.
- The run holds the workers, not the calls. `cluster.run` is that run, and
  `cluster.dashboard_link` is Dask's page about the calls, open to this host only.
- The workers run the Python that started them, by its path, and read files in the
  state directory. The jobs' hosts must share both.
- Dask's scheduler runs in your script, so keep the script running, on a host
  that the jobs can connect to. If it dies, the workers end within about a minute.
- The project's queue must be empty, as the workers get a run of their own. Scripts
  that start at the same time need a project each.
- If a worker dies, Dask gives its calls to the others. It is not started again,
  so `client.restart()` does not work, and once no worker is left, calls wait
  forever.
- Dask assumes that a worker may use its CPUs' share of the host's memory, whatever
  the job asked for, and pauses the worker near that. Tell it the job's memory, such
  as with `worker_args=["--memory-limit=64GB"]`.
- Connections are encrypted and need a key, kept in the basedir where only you can
  read it. `security=False` turns this off. Anyone who can connect to your host
  can then run code as you, so use it only on a network where you trust everyone.

Tried with Dask 2026.11.0 on Slurm, with the script on another host than the
workers.

### Ray

[Ray](https://docs.ray.io/) also sends calls to workers that stay up, and keeps
objects with state, called actors, on them. Libraries such as Ray Tune and Ray
Train build on it. `ray_cluster()` starts Ray nodes as the jobs of one run,
connects your script to them, and ends them after the `with` block. It needs
`pip install "ray[default]"`, version 2.61 or later, for the jobs too:

```python
import ray

from rotari import Rotari


@ray.remote
def square(x):
    return x * x


rotari = Rotari(project="ray")
with rotari.ray_cluster(num_workers=4, executor="slurm") as cluster:
    cluster.wait_for_workers()
    print(sum(ray.get([square.remote(x) for x in range(1000)])))
```

Use `ray` as usual inside the block, without `ray.init()`. Calls also wait for
nodes by themselves, but then Ray keeps printing that no node can run them.
`cluster.wait_for_workers(4)` waits for all nodes, and raises the error if they
failed to start.

- `num_cpus` and `num_gpus` are what Ray may use of each job, by default one CPU
  and no GPU. Ask the executor for as many, such as with
  `num_gpus=1, executor_options=["--gres=gpu:1"]`.
- The run holds the nodes, not the calls. `cluster.run` is that run, and
  `cluster.dashboard_link` is Ray's page about the calls, open to this host only.
- The nodes run the Python that started them, by its path, and read files in the
  state directory. The jobs' hosts must share both.
- Ray's head runs in your script, so keep the script running, on a host that the
  jobs can connect to. If it dies, the nodes end within seconds. Calls run on the
  jobs only, except those with `num_cpus=0`.
- The project's queue must be empty, as the nodes get a run of their own. A node
  that dies is not started again.
- Only holders of a token can use the cluster. Ray makes it in `~/.ray/auth_token`,
  and rotari gives the jobs a copy that only you can read. Connections are not
  encrypted; for that, set up
  [TLS](https://docs.ray.io/en/latest/ray-core/configure.html) with Ray's own
  environment variables.
- Each node may keep objects in shared memory up to a share of the whole host's
  memory. If a job has a memory limit, set less with
  `worker_args=["--object-store-memory=2000000000"]`.

Tried with Ray 2.61.0 on Slurm. Ray has no package for Python 3.15 yet.

### Spark

[Spark](https://spark.apache.org/) processes tables and files that are too large or
too slow for one machine, by dividing the work among many. `spark_cluster()` starts
Spark's workers as the jobs of one run, and ends them after the `with` block.

| Where you run | Is `spark_cluster()` useful? |
| --- | --- |
| Several machines of Slurm or another scheduler | **Yes.** It replaces the script that starts, connects, and stops Spark |
| Several machines over SSH | **Yes**, if you do not want Spark to run there all the time |
| One machine | **No.** `local[*]` already uses all its cores; see [below](#spark-on-one-machine) |
| YARN, Kubernetes, Databricks, or another Spark cluster | **No.** Submit to it directly |

It needs `pip install "pyspark>=4"` and Java 17 or later, for the jobs too. If
`java` on `PATH` is an older one, set `JAVA_HOME` to the directory of the newer:

```python
from rotari import Rotari

rotari = Rotari(project="spark")
with rotari.spark_cluster(
    num_workers=4,
    cores=8,
    memory="24g",
    executor="slurm",
    executor_options=["--cpus-per-task=8", "--mem=32G"],
) as cluster:
    cluster.wait_for_workers()
    spark = cluster.session()
    spark.read.parquet("/shared/logs").groupBy("user").count().show()
```

`spark` is an ordinary `SparkSession`. `cluster.wait_for_workers()` waits until one
worker is connected, and raises the error if the workers failed to start; without it,
Spark would wait and only print warnings. `cluster.wait_for_workers(4)` waits for all
four.

- `cores` and `memory` are what Spark may use of each job, by default one core and
  `1g`. Ask the executor for more memory than that: the worker itself and Python
  functions need some too.
- Give Spark's settings to the first call, as in
  `cluster.session({"spark.sql.shuffle.partitions": 64})`. Do not make a session
  yourself.
- What your functions print, and Spark's messages about them, are in the logs of
  the jobs. `cluster.run` is their run.
- `cluster.dashboard_link` is Spark's page about the session while it runs, open to
  this host only. [Afterwards](#sparks-pages-after-a-run), open it from the Web UI.
- The data must be on storage that your script and all jobs can read. The jobs run
  the Python that started them, by its path, and read files in the state directory.
- Spark's master and driver run beside your script. If it dies, the workers end
  within seconds. If the jobs cannot reach the address that rotari chose, give
  another one of this host as `host`.
- The project's queue must be empty, as the workers get a run of their own.
- Connections are encrypted and need a key, kept in the basedir where only you can
  read it.

Tried with PySpark 4.3.0 on one machine only. It has not been tried on Slurm or over
SSH yet.

#### Spark's pages after a run

Spark's page about a session, with its stages, slow tasks, and errors, ends with the
session. `spark_cluster()` therefore saves Spark's event logs, in `spark-events` in
the client's directory unless you give another `event_log_dir`. To open them later:

1. Open **Artifacts** of one of the workers in the Web UI.
2. On the row `spark-events`, choose **Spark History Server**. It needs `spark-class`,
   which PySpark installs, and Java where `rotari web` runs; see
   [Built-in services](CONFIGURATION.md#built-in-services).
3. Choose the session. Its name has the ID of the run.

The runs of one directory share `spark-events`, so the list has the sessions of all of
them. The button is offered only for directories of that name.

#### Spark on one machine

Run Spark as an ordinary job, without a cluster. The history then has the command, its
log, and its result, and event logs in a directory named `spark-events` open in the
same way:

```sh
mkdir -p spark-events
rotari add spark-submit --master 'local[*]' \
  --conf spark.eventLog.enabled=true \
  --conf spark.eventLog.dir=spark-events \
  job.py
rotari run
```

## Examples without an integration

Rotari has no code for these tools, and needs none: their workers are ordinary
commands that share the search among themselves. Rotari starts the workers as an
array job, and knows nothing of the trials they run. Other tools whose workers
find each other through a file, a database, or a server can be run the same way.

### Optuna

[Optuna](https://optuna.org/) searches for good parameters. Its workers share a
study in a file or database, so that each trial uses the results of the others.
Save this as `search.py`:

```python
import optuna
from optuna.storages import JournalStorage
from optuna.storages.journal import JournalFileBackend

TOTAL = 60


def objective(trial):
    lr = trial.suggest_float("lr", 1e-5, 1e-1, log=True)
    layers = trial.suggest_int("layers", 1, 4)
    return (lr - 0.01) ** 2 + layers  # train here, and return the score


study = optuna.create_study(
    study_name="search",
    storage=JournalStorage(JournalFileBackend("search.log")),
    load_if_exists=True,
)
study.optimize(
    objective, callbacks=[optuna.study.MaxTrialsCallback(TOTAL, states=None)]
)
```

Run four workers, each on its own GPU:

```sh
rotari add --job-name search --array 1-4 -e slurm --executor-option="--gres=gpu:1" python search.py
rotari run
```

Each worker stops when the study has 60 trials, so a few more can run. Look at the best one from any host that sees
the file:

```sh
python -c '
import optuna
from optuna.storages import JournalStorage
from optuna.storages.journal import JournalFileBackend
study = optuna.load_study(study_name="search", storage=JournalStorage(JournalFileBackend("search.log")))
print(study.best_value, study.best_params)'
```

- The file must be on a filesystem that the jobs share. Optuna advises against
  SQLite on NFS; use this journal file or a database server.
- `rotari retry` starts the failed workers again, and they continue the same
  study. To search anew, use another study name or file.
- A trial whose worker was killed can stay `RUNNING` in the study, and then
  counts towards the total.

Tried with Optuna 5.1.0 on four Slurm nodes and a file on NFS.

### Weights & Biases Sweeps

In a [sweep](https://docs.wandb.ai/guides/sweeps), the W&B server chooses the
parameters, and agents ask it for the next trial. Create the sweep once, then run
the agents as an array job, with the ID that the first command printed:

```sh
wandb sweep sweep.yaml
rotari add --job-name sweep --array 1-4 -e slurm --executor-option="--gres=gpu:1" wandb agent --count 10 ENTITY/PROJECT/SWEEP_ID
rotari run
```

`--count` limits the trials of each agent. The jobs need network access to the
server and your login, for example from `wandb login`. An agent can succeed
although some of its trials failed: see the sweep's page for each trial.
Unlike the Optuna example, this one has not been run as part of writing this
page.
