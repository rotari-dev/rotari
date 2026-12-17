# rotari guide experiment-design: sweeps, shared steps, and output files

Read this when you design the jobs of an experiment: a sweep or array, a
step that several jobs share, or the files jobs write.

## One project, several runs

Keep independent experiments on the same theme in one project when useful:
ordinary `add` then `run --async --json` can start another run beside a
long one. Each run's jobs stay fixed; additions go to the shared next queue,
not the active run. Use distinct output paths when jobs could overwrite
each other. An interrupted sibling does not block unrelated work, but
recover it before reusing its results. To cap the jobs of several runs
together, such as at most 50 in all and 10 per value of a tag `idea`, ask
the user to set `[concurrency.global]` (or `basedir`, `project`) with
`total = 50` and `tag.idea = 10` in the config file the level belongs in
(`rotari guide setup`) instead of counting
jobs yourself; every run then waits for room.

## Shared steps

Make a step that several jobs share, such as preparing a dataset or
downloading a model, its own job, and name it in their `--depends-on`. It
then runs once, the jobs start after it succeeds, and a retry carries its
result instead of preparing it again. Jobs that each prepare a missing
shared file can start together and write it at once, which corrupts it:

```sh
rotari add --job-name prep-data -- python prepare.py --out data/train
rotari add --job-name train --depends-on prep-data --matrix LR=0.1,0.01 \
  -- sh -c 'python train.py --data data/train --lr "$LR"'
```

`add --json` returns each new job's `job_id`, which a later `--depends-on`
can name instead of a job name.

## Labels

Label array tasks and sweep members: have each write its parameters to the
label file, `echo "lr=$LR seed=$SEED" > "$ROTARI_LABEL_FILE"`, so `show`,
failure groups, and `show --filter-label RE` tell tasks apart without
reading their logs.

## Variables

Commands run without a shell, so `$LR` in an argument reaches the program
as the two characters `$` and `LR`, and `add` warns about it. Matrix values
and `--env` reach the job as environment variables: read them in the
program, or run the command through a shell, as above.

A variable that decides what an experiment is, such as a step count, should
have no default in the script: read it with `os.environ["STEPS"]` or
`: "${STEPS:?}"`, so a job added without its `--env` fails at once instead
of running the wrong experiment. `add` also warns when a job does not set a
variable the previous job of the same script set with `--env`; treat that
warning as a likely mistake.

## Output files

Build output file names from the experiment's ID, read from `--env`, never
from a constant in the script, so a new experiment cannot overwrite an old
one's results. Run with `--watch-dir results` (or `watch-dir` in
`.rotari.toml`) for the project's results directory: rotari then records
the files each job wrote and warns when a job overwrote another job's
files. Declare each job's output with `--require-written`, for example
`--require-written 'results/$EXP_ID/summary.json'`, so an empty successful
run fails before dependent jobs consume its result. Declare the inputs on a
shared file system with `--require-readable PATH`, so a node that cannot
see that file system fails the job before its command starts, naming the
node.
