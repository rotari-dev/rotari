# Getting started

<iframe src="https://www.youtube-nocookie.com/embed/DQyUqvw5Rzg" title="Every run on your cluster, recorded in one place" style="width: 100%; aspect-ratio: 16 / 9; border: 0" allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>

## Manage jobs, logs, and outputs in one place

- **A web UI for every run.** Follow job status, browse logs, and
  inspect artifacts in one place.
- **Logs stay organized and easy to find.** Logs are kept with each workspace,
  without choosing a log path for every job, and runs can be explored across
  workspaces.
- **Retry only what needs work.** Rerun failed or unfinished jobs while
  keeping successful results.
- **Easily switch execution backends.** Run jobs locally, over SSH, or on
  Slurm and other schedulers.
- **Know when jobs finish.** Get browser notifications or send updates to
  Slack.
- **Follow outputs from command to artifact.** Rotari detects likely artifacts
  from job commands and lets you inspect their contents in the Web UI.
- **For people and AI agents.** Submit jobs, follow logs, and inspect outputs
  with rotari.

## How is rotari different?

Rotari covers a narrow need, and other tools may fit yours better: [GNU
Parallel](https://www.gnu.org/software/parallel/) for one command over many
inputs, [pueue](https://github.com/Nukesor/pueue) or
[task-spooler](https://github.com/justanhduc/task-spooler) for a personal queue
on one machine, and a workflow engine such as
[Snakemake](https://snakemake.github.io/), [Nextflow](https://www.nextflow.io/),
[Dagu](https://dagu.sh/), or [Airflow](https://airflow.apache.org/) for a
pipeline you share, rerun on new data, or run on a schedule. [Comparison with
other tools](TOOL_COMPARISON.md) explains what each one does and how rotari
differs.

## Working with AI coding agents

If your coding agent can run shell commands, ask it to read `rotari guide`.
It explains how to inspect runs, diagnose failures, and rerun only what needs
work. No MCP setup is needed.

For example, suppose an overnight run's checks passed but its report job
failed:

> **You:** The report job failed. Find the cause, fix it, and show me what
> would rerun before starting anything.  
> **Agent:** The report job did not write `report.txt`. I fixed its command.
> The preview shows that only the report job will run again; the successful
> checks will be carried forward.  
> **You:** Go ahead, and note the fix.

The agent can inspect the failure, preview the retry, then start exactly the
previewed plan:

```sh
rotari lineage RUN_ID
rotari retry --dry-run --json --actor coding-agent --note "Fix missing report output"
# Take REVISION from the preview before starting:
rotari retry --async --if-revision REVISION --json --actor coding-agent --note "Fix missing report output"
rotari wait NEW_RUN_ID --json
rotari lineage --latest RUN_ID --json
```

The revision guard refuses to start if the project changed or the retry would
run a different set of jobs than the preview. Afterward, `lineage --latest`
follows each job from the original run ID to its newest result. The actor and
note leave a record you can review in the Web UI.

For agents without shell access, see the [MCP server](MCP.md).

## Installation

Prebuilt binaries for Linux and macOS are on the
[GitHub Releases](https://github.com/rotari-dev/rotari/releases) page; Go is
not required:

```sh
curl -fsSL https://raw.githubusercontent.com/rotari-dev/rotari/main/scripts/install.sh | sh
```

This downloads the release binary matching your OS/architecture into
`~/.local/bin`. Set `ROTARI_INSTALL_DIR` to override the destination or
`ROTARI_VERSION` to pin a version.

Other options:

```sh
brew install rotari-dev/tap/rotari
```

```sh
# bundles the rotari executable with the Python package
python3 -m pip install --index-url https://rotari-dev.github.io/rotari/simple/ rotari
```

```sh
# With go installed
go install github.com/rotari-dev/rotari/cmd/rotari@latest
```

Run `rotari version` to check the installed version. Use
`rotari completion install` for Bash, Zsh, or Fish; see
[Shell completion](CONFIGURATION.md#shell-completion).

### Docker

For the published image, persistent state, and runtime requirements, see the
[Docker guide](DOCKER.md).

## Choose how to submit jobs

All three approaches use the same rotari queue, run history, and status tools.
Choose one way to define jobs; these are alternatives, not steps to complete
in sequence:

| Approach | Start here | Best for |
| --- | --- | --- |
| **Shell (recommended starting point)** | [Shell quick start](#quick-start-shell) | Adding commands interactively or keeping a batch in a shell script. No new workflow format needed. |
| **Manifest** | [Manifest quick start](#quick-start-manifest) | Keeping a batch in an editable YAML file, or exporting a run to revise and import later. |
| **Python** | [Python quick start](#quick-start-python) | Submitting jobs from Python code and reading results as Python objects. Jobs still run as commands, not Python functions. |

You can switch approaches later: for example, export a run created from shell
commands as a manifest, or import a manifest with the Python client.

## Optional workspace setup

To use the same location defaults with any of the three approaches above, run
`rotari init` from this directory:

```sh
# Use the default basedir (.rotari-state); the project is named after this
# directory
rotari init

# Set a basedir explicitly; the project is still named after this directory
# rotari init .rotari-state

# Set both the basedir and the project.
# rotari init .rotari-state sweep
```

This writes `.rotari.toml`, creates the empty state directory (listed by
`rotari basedirs` and in the Web UI at once), and prints the basedir and
project it chose; the project is created when you add jobs. Commands run from
this directory use that project, so they need no `--project-name`. Defaults
apply only in this directory, and CLI options or environment variables
override them. See [Workspace defaults](CONFIGURATION.md#workspace-defaults-and-initialization)
for details.

## Quick start: Shell

Use `rotari add` to put commands in the workspace's default project queue.
You can add several variants of a command, as in this example, then use
`rotari run` to execute the queued jobs and wait for the run to finish.

```sh
rotari add python train.py --lr 0.1
rotari add python train.py --lr 0.01
rotari add python train.py --lr 0.001
rotari run
```

Jobs use the `local` executor by default. Choose another executor when adding a
job with `-e` / `--executor`; for example, submit a job to Slurm and pass a
partition option:

```sh
rotari add -e slurm --executor-option="--partition=gpu" python train.py --lr 0.1
rotari run
```

You can instead set a default for jobs that do not already have an executor
with `rotari run -e slurm`. See [Executors and schedulers](EXECUTORS.md) for
SSH and scheduler setup and backend-specific options.

`rotari run` and `rotari retry` inherit the caller's environment by default;
pass `--env=NONE` to suppress it while retaining job `--env` and rotari
metadata.

To check the workspace and see what is queued or running, use `rotari info`,
`rotari jobs`, and `rotari show`:

```sh
rotari info
rotari jobs
rotari show
```

`info` summarizes the current locations, project, and run status.
`jobs` gives a compact status overview across projects.
`show` provides details for a project, run, or job, including captured output
logs and saved results.
Use `rotari projects` to list projects, `rotari runs` to list runs, and
`rotari basedirs` to list registered state directories (`rotari basedirs create
PATH` makes an empty one). `rotari show` inspects
the selected project, run, job, or attempt; when project selection is
ambiguous, it points to `rotari projects`.

If you want a run to continue in the background, start it asynchronously.
Closing the terminal or SSH connection does not stop it, so `tmux` or `nohup`
is not needed:

```sh
rotari run --async
```

If the coordinator is stopped anyway, for example by a logout policy or a
reboot, the run becomes `interrupted`, and `rotari show` and the Web UI print
the commands to continue it. See
[Continue an interrupted run](RECOVERING.md#continue-an-interrupted-run).

If a run has failed jobs, inspect their logs and retry failed or unfinished
work; successful jobs are reused:

```sh
# Show logs for failed jobs in the selected project.
rotari show -p sweep --failed-logs
# Start a new run for failed and unfinished jobs; successful jobs are reused.
rotari retry -p sweep
```

Some options have a short form: `-p` is equivalent to `--project-name`. This
guide uses either form. For options available to each command, see the
[short option list](CLI_REFERENCE.md#short-options) in the CLI reference.

Use `--depends-on NAME` to run a job only after a prerequisite job or stage
succeeds (a job ID that `add` printed works too):

```sh
rotari add --job-name prepare ./prepare.sh
rotari add --job-name train --depends-on prepare ./train.sh
```

Use `--depends-on-finished NAME` for aggregation or cleanup jobs that should
run once the prerequisite finishes, whatever its result. See
[Dependencies and stages](RUNNING.md#dependencies-and-stages) for stages and
multiple prerequisites.

See [Projects, queues, runs, and state](CONCEPTS.md#projects-queues-runs-and-state)
for project selection and state layout, [Inspect](INSPECT.md#inspect) for
status and logs, [Recovering failed runs](RECOVERING.md) for retries,
[Running and controlling jobs](RUNNING.md#async-runs) for starting and waiting
for runs, [Executors and schedulers](EXECUTORS.md#executors-and-schedulers)
for execution backends, and [Array and matrix jobs](RUNNING.md#array-and-matrix-jobs)
for task expansion and matrix combinations.

## Quick start: Manifest

If you prefer a file you can review and edit, save this as `experiment.yaml`:

```yaml
version: 1
jobs:
  - name: train-small
    command: [python, train.py, --lr, "0.1"]
  - name: train-large
    command: [python, train.py, --lr, "0.01"]
```

Import the file into a project queue and run it:

```sh
rotari import -p sweep experiment.yaml
rotari run -p sweep
rotari show -p sweep
```

Use `rotari export --template` for a starter file, or export an existing run
to edit and re-import it. See [Workflow manifests](WORKFLOW_MANIFESTS.md) for
export, import options, and result reuse.

## Quick start: Python

Install the [Python client](PYTHON_CLIENT.md#installation), which includes the
rotari executable on supported platforms. It submits command argument lists
through the CLI:

```python
from rotari import Rotari

rotari = Rotari(project="sweep")
rotari.add(["python", "train.py", "--lr", "0.1"])
rotari.run()
result = rotari.show()
```

The client can also [exchange manifests as dictionaries](PYTHON_CLIENT.md#usage).
See the [Python API reference](python-api.md) for available methods and options.

## Examples

Start with the [basic example](examples.md#basic-example) for direct commands,
`sh -c`, and command options:

```sh
./examples/basic.sh
```

The [examples guide](examples.md) has independent, no-argument
scripts for job dependencies, artifact candidates, arrays, retrying failed
work, async runs, Slurm, workflow manifests, and diagnosis. All examples use
rotari's normally resolved state directory and switch projects rather than
creating a basedir for each example. Slurm needs a configured cluster. To fix
a failed job and accept another job's result in an exported workflow, run
`./examples/workflow-reconcile.sh`. See
[Workflow manifests](WORKFLOW_MANIFESTS.md) for the details.

## Local web UI

Start the local web status UI separately from the job runner:

```sh
rotari web
```

It comes with job control, a terminal panel beside your jobs, and launching
TensorBoard, Jupyter, and other commands against artifacts; see
[Web UI](WEB.md) for what each does and how to turn it off.

It requires a token, and a browser signs in only on a direct loopback
connection (or over HTTPS). Unless you set `ROTARI_WEB_AUTH_TOKEN`,
`rotari web` generates a token and prints a URL that signs you in with it,
such as `http://127.0.0.1:8787/_auth/login?token=...`; open that URL. To view
a server on a remote machine, forward its port to the same port on the
machine running the browser, then open the printed URL there:

```sh
# on the remote machine
rotari web
# on your machine
ssh -L 8787:127.0.0.1:8787 user@remote
```

See the [web demo](https://rotari-dev.github.io/rotari/) for a read-only UI
using generated example data. For remote access, authentication, and read-only
mode, see the [Web UI guide](WEB.md), the [FAQ](FAQ.md#web-ui), and [Security model](SECURITY.md).
