# Using rotari with other Python tools

Rotari runs a fixed set of jobs. Some tools instead hand out work to processes
that stay up, or decide what to run next from earlier results. Rotari can start
those processes as an array job on any executor, and the run keeps their logs,
hosts, and results.

## Dask

[Dask](https://distributed.dask.org/) sends Python function calls to workers that
stay up. Use it for many short calls, or calls that use each other's results. For
calls that take minutes or more,
[function jobs](PYTHON_CLIENT.md#python-functions-as-jobs) are simpler, and each
job has its own log and can be retried.

`dask_cluster()` starts the workers as the jobs of one run, and ends them after
the `with` block. It needs `pip install distributed cryptography`, for the jobs
too:

```python
from rotari import Rotari


def square(x):
    return x * x


rotari = Rotari(project="dask")
with rotari.dask_cluster(num_workers=4, executor="slurm") as cluster:
    client = cluster.get_client()
    print(sum(client.gather(client.map(square, range(1000)))))
```

`client` is an ordinary `distributed.Client`, so Dask's arrays and dataframes, and
joblib's Dask backend, work with it too. Calls start as soon as one worker is
connected; `cluster.wait_for_workers(4)` waits for more, and raises the error if
the workers failed to start.

- Other options are those of `add()`, for each worker, such as
  `executor_options=["--gres=gpu:1"]`. `num_threads` is how many calls a worker
  makes at once; ask the executor for as many CPUs.
- The run holds the workers, not the calls. `cluster.run` is that run, and
  `cluster.dashboard_link` is Dask's page about the calls, open to this host only.
- Dask's scheduler runs in your script, so keep the script running, on a host
  that the jobs can connect to. If it dies, the workers end within about a minute.
- The project's queue must be empty, as the workers get a run of their own.
- If a worker dies, Dask gives its calls to the others. It is not started again,
  so `client.restart()` does not work.
- Connections are encrypted and need a key, kept in the basedir where only you can
  read it. `security=False` turns this off. Anyone who can connect to your host
  can then run code as you, so use it only on a network where you trust everyone.

Tried with Dask 2026.11.0 on Slurm, with the script on another host than the
workers.

## Optuna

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

## Weights & Biases Sweeps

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
