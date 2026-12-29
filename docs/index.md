# rotari documentation

Rotari keeps track of experiment batches run from shell scripts or Python: which jobs
are running, which failed and why, their logs, and every earlier run.

It runs the same batch on a workstation, over SSH, or on a shared Slurm, PBS,
LSF, Sun Grid Engine, or HTCondor cluster while keeping commands, results, and logs together.

## Start here

- [Getting started](GETTING_STARTED.md): installation and the first run.
- [Videos](VIDEOS.md): short videos of each feature, made from real runs.
- [Concepts](CONCEPTS.md): projects, queues, runs, IDs, and state.
- [Running and controlling jobs](RUNNING.md): define jobs, start and wait for
  runs, and control arrays, dependencies, retries, timeouts, and interruptions.
- [Recovering failed runs](RECOVERING.md): rerun failed jobs, optionally after editing them.
- [Executors and schedulers](EXECUTORS.md): local, SSH, Slurm, PBS, LSF, SGE, and HTCondor execution backends.
- [Inspecting runs and jobs](INSPECT.md): status, logs, run readiness, and history.
- [Web UI](WEB.md): modes, remote access, and previewing what jobs write or
  opening TensorBoard and Jupyter Lab on it.
- [Python client](PYTHON_CLIENT.md): installation and a short usage guide.
- [Using rotari with other Python tools](PYTHON_FRAMEWORKS.md): integrations
  with submitit, Dask, and Ray, and examples for Optuna and W&B Sweeps.

The repository [README](https://github.com/rotari-dev/rotari) provides the
project overview; installation and quick start instructions are maintained in
the [Getting started](GETTING_STARTED.md) guide.

## Reference

- [CLI reference](CLI_REFERENCE.md): commands and common options.
- [Python API](python-api.md)
- [Go API](go-api.md)

## Asking an AI assistant about rotari

To get help from an AI assistant such as ChatGPT, Claude, or GitHub Copilot,
give it this documentation:

- If the assistant can open web links, share the
  [documentation index](https://rotari-dev.github.io/rotari/docs/llms.txt).
  It lists every page, so the assistant can read the ones it needs.
- If it cannot, download the
  [full documentation as one text file](https://rotari-dev.github.io/rotari/docs/llms-full.txt)
  and attach it to the conversation.
