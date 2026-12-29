# Using rotari with other Python tools

Rotari runs a fixed set of jobs. Some tools decide what to run next from
earlier results, and only need several processes that work together. An array
job starts those processes on any executor, and the run keeps their logs, hosts,
and results.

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
