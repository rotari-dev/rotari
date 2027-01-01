# Workflow manifests

Export a run as an editable manifest, fix or accept jobs, and import it as the next queue.

Export a saved run, edit its failed jobs, import the result, and retry failed
and unfinished jobs while carrying other completed results forward:

```sh
rotari export -p sweep -r RUN_ID > experiment.yaml
# Edit commands, status, executor options, or dependencies.
rotari import -p sweep experiment.yaml
rotari retry -p sweep
```

`retry` selects failed and unfinished imported jobs by default. In contrast,
`run` without a result selection executes every job in the queue, including
jobs whose successful results were exported in the manifest.

The copy target and output file can be passed positionally. The target is a
project or run ID; when both a project and a run must be named explicitly, use
`--project-name` for the project:

```sh
rotari export sweep experiment.yaml
rotari export RUN_ID experiment.yaml
rotari export --project-name sweep RUN_ID experiment.yaml
rotari import experiment.yaml sweep
```

A project exports its queue when it has queued jobs, and otherwise its
newest-started settled run, which `export` names on stderr. Active or
interrupted siblings do not block either source. An explicitly selected run
that is still running or was interrupted cannot be exported: wait for that
run with `rotari wait RUN_ID`, or recover it with
`rotari unlock -p PROJECT --run-id RUN_ID`, first.

The selected results determine what executes, not whether a job definition
changed. With the default `retry` selection, failed and unfinished jobs execute,
along with their downstream dependents; other completed jobs carry their result
and output reference forward. A changed job that previously succeeded is still
successful for selection purposes, so mark its `status` as `unfinished` if it
should execute again. Changing an unchanged failed job's `status` to `success`
manually accepts that result; the new run displays `success (accepted)` and
retains a link to the original failed attempt.

Create a commented starter file without reading project state:

```sh
rotari export --template > experiment.yaml
```

A manifest uses the same job settings as the CLI. In YAML, `env` matches
`add --env`; its variables use a name-to-value mapping, as in GitHub Actions:

```yaml
version: 1
jobs:
  - name: train
    command: [python, train.py]
    executor: slurm
    executor_options:
      --partition: gpu
    env:
      EPOCHS: "20"
    array: [1, 2, 3]
    matrix:
      SEED: [1, 2]
      MODEL: [small, large]
    matrix_exclude:
      - SEED: 2
        MODEL: large
  - name: collect
    command: [python, collect.py]
    depends_on_finished: [train]
```

## Job options and values

- `depends_on` and `depends_on_finished` map to `add --depends-on` and
  `add --depends-on-finished`; `depends_on_task` and
  `depends_on_task_finished` map to `add --depends-on-task` and
  `add --depends-on-task-finished`.
- `timeout`, `pending_limit`, `retry`, `retry_delay`, `retry_backoff`, and
  `retry_max_delay` map to the `add` options with the same names; `retry_on` and `no_retry_on` are
  lists of `add --retry-on` and `--no-retry-on` conditions, such as
  `no_retry_on: ["exit:3"]`.
- `env` accepts a name-to-value mapping or a `KEY=VALUE` sequence, for example
  `env: ["EPOCHS=20", "DATA_ROOT=./data"]`. YAML `environment` remains an
  accepted alias. YAML export uses a mapping when variable names are unique;
  JSON and TOML use the `environment` sequence field.
- `array` accepts a range string, such as `array: "1-10"`, or a task list, such
  as `array: [1, 2, 4]`. JSON and TOML use the string form.
- `array_concurrency` matches `add --array-concurrency`: the most tasks of the
  array that run at once. It must be positive and requires `array`.
- `executor_options` accepts a string sequence or an option-to-value mapping.
  For example, `--partition: gpu` becomes `--partition=gpu`. YAML export keeps
  this field as a sequence; JSON and TOML use the `executor_options` sequence
  field as well.
- A manifest is self-contained and has no executor profile key: a job added
  with `add --profile` exports the executor and `executor_options` the
  profile gave it. See
  [Executor profiles](CONFIGURATION.md#executor-profiles).

## Matrix and exclusions

Each YAML `matrix` key defines a dimension, and its sequence lists the values
for that dimension. The compact form `matrix: ["SEED=1,2,3"]` is also accepted.

`matrix_exclude` omits combinations matching every assignment in an entry.
Entries may use only declared dimensions and values. A partial entry excludes
all combinations matching its assignments; for example, `- SEED: 2` excludes
every combination where `SEED` is `2`. Entries must be non-empty and unique,
and all rules together must leave at least one combination. JSON and TOML also
support this field. Queue and run exports preserve the exclusions, and import
expands only the combinations that remain.

## Artifacts

`artifacts` lists the files and directories declared by a job, like
`rotari add --artifact`; for example, `artifacts: [results/, "out/$SEED.csv"]`.
Each attempt records these as artifact candidates, expanding `$SEED`-style job
variables, `$ROTARI_ARRAY_TASK_ID`, and `$ROTARI_JOB_DIR`. Artifact declarations
do not affect whether a job counts as changed when matching runs.

## Declared outputs

`expect_written` and `require_written` declare paths the job is expected to
write, unlike `artifacts`, which may also name files the job reads. For
example:

```yaml
jobs:
  - name: train
    command: [python, train.py]
    env:
      EXP_ID: "I-24"
    expect_written: ["results/$EXP_ID/metrics.csv"]
    require_written: ["results/$EXP_ID/summary.json"]
```

An `expect_written` miss warns without changing success. A
`require_written` miss fails the job and is eligible for normal retries.
Patterns expand from job environment, array-task, and matrix values. They
need no `run --watch-dir`, also with no directory, as `summary.json`; SSH
jobs cannot use declarations.
See [Declaring outputs on a job](RUNNING.md#declaring-outputs-on-a-job).

`require_readable` lists paths that must be readable on the node before the
job's command starts, like `rotari add --require-readable`; for example,
`require_readable: [/shared/data]`. Paths are literal, relative to the
job's working directory unless absolute. Exports keep them, and they do not
affect whether a job counts as changed. See
[Checking paths on the node before a job starts](RUNNING.md#checking-paths-on-the-node-before-a-job-starts).

`require_gpus` and `require_free` are the requirements of `rotari add
--require-gpus` and `--require-free`, such as `require_gpus: 1` and
`require_free: [/scratch=50G]`, which `rotari probe` checks on the node
before the command starts. Exports keep them, and they do not affect
whether a job counts as changed. See
[Checking requirements before a job starts](RUNNING.md#checking-requirements-before-a-job-starts).

## Tags

`tags` maps keys to values, like `rotari add --tag`; for example,
`tags: {idea: I-14, seed: "3"}`. Keys and values follow the
[tag rules](RUNNING.md#tags); an invalid tag is refused on import. Exports
keep them, and they do not affect whether a job counts as changed.

On a matrix job, `tags` applies to every member unless `matrix_tags`
overrides that member. Each key names a full combination in dimension
order. Its value replaces the entire tag mapping; `{}` clears all tags.
For example:

```yaml
matrix: ["SEED=1,2,3", "MODEL=small"]
tags: {idea: I-14}
matrix_tags:
  "SEED=2,MODEL=small": {idea: I-15}
  "SEED=3,MODEL=small": {}
```

This keeps `SEED=1` tagged `idea=I-14`. Queue and run exports write
`matrix_tags` only when members have different tags; the matrix stays intact.

## GPU counts

`gpus` is the job's [fallback GPU count](RUNNING.md#gpu-counts), like
`rotari add --assume-gpus`, from 0 to 100000; for example, `gpus: 2`. It does
not reserve GPUs or affect whether a job counts as changed.

On a matrix job, `gpus` applies to every member unless `matrix_gpus` gives
that member its own count, keyed like `matrix_tags`:

```yaml
matrix: ["SEED=1,2,3"]
matrix_gpus:
  "SEED=1": 1
  "SEED=2": 2
```

Here `SEED=3` has no count. A manifest cannot give one member no count while
`gpus` is set, so when members' counts differ, queue and run exports leave
out `gpus` and list every member that has a count in `matrix_gpus`; the
matrix stays intact.

## CPU counts

`cpus` is the [CPU accounting fallback](RUNNING.md#cpu-allocation-and-core-hours)
for a job, from 1 to 100000. It does not reserve CPUs or affect whether a job
counts as changed. On a matrix job it applies to each member unless
`matrix_cpus` gives a member its own fallback, keyed like `matrix_tags`:

```yaml
matrix: ["SEED=1,2,3"]
matrix_cpus:
  "SEED=1": 4
  "SEED=2": 8
```

`SEED=3` has no fallback. When matrix members have differing CPU fallbacks,
an export leaves out `cpus` and writes each member that has a count to
`matrix_cpus`; importing it restores those per-member settings. Detected
scheduler counts still take precedence over the fallback.

## Import preview and exports

Run `rotari import --dry-run FILE` to validate a manifest and preview `execute`,
`reuse`, and `accept` decisions without changing the queue. The preview also
shows the source attempt and status for jobs with provenance (per task for
arrays), and lists source jobs missing from the manifest as `remove`. Each job
line ends with its command. `--json` reports the same plan and includes source
run and job IDs.

IDs in the preview have two cases:

- A job retaining its source job ID has the same ID in the preview and actual
  import.
- New or changed jobs receive a fresh ID on each import, so their preview IDs
  are provisional.

A non-empty destination queue requires `--overwrite`. Queue export omits
previous-run status, so its jobs import as fresh work. Run export includes
source and attempt references for reconciliation. Repeat `--run-id` to combine
saved runs by job ID: distinct IDs are retained, while duplicate non-empty job
names are rejected.

## Workflow definitions

A workflow definition is a manifest's jobs with what starts them. It stays in
its project, as `projects/NAME/workflow.yaml` in the state directory, and
`rotari web` starts a run of the jobs each time a trigger fires. A queue, in
contrast, is the draft of one run, which takes it.

```yaml
version: 2
directory: /home/me/exp
triggers:
  - schedule: {at: "02:00"}
jobs:
  - name: eval
    command: [python, eval.py]
```

- `version` is `2`, and the file is YAML.
- `directory` is the absolute path the jobs run in.
- `triggers` lists what starts a run. For now it takes one trigger, a
  `schedule` with either `at`, a time of day of the server's host, or
  `interval`, at least `10m`. `once: true` beside `at` turns the schedule off
  when it has started one run.
- `jobs` is as in a manifest, without results of earlier runs. With `jobs: []`
  nothing runs until you add some.

**Schedule…** above a project's queue writes one for you; see
[Run a queue on a schedule](RUNNING.md#run-a-queue-on-a-schedule). `rotari
import` refuses a definition, since a queue cannot hold its triggers. To import
its jobs alone, give a copy `version: 1` without `directory` and `triggers`.

## Provenance and status editing

`attempt_id` is provenance and should normally remain unchanged. Import rejects
malformed, missing, or unreachable attempts. Status, by contrast, is
intentionally editable.

Matrix and array manifests store only non-success leaves under `instances`;
successful leaves are recovered from the source runs. A matrix or array job
does not have a `status` of its own. Edit the status of each combination or task
in its `instances` entry—for example, set it to `success` to accept that
failure. A leaf omitted from `instances` keeps its source result, even if all
entries are removed. Widening an array adds new tasks, which run as new work.

Import rejects `status` on a matrix or array job, except for the aggregate value
exported by older versions. To execute a whole matrix again after importing,
run `rotari run --matrix NAME`.
