---
kind: added
interfaces: [cli, web, python]
---
`rotari change --set-executor-option=--mem=56G` sets one executor option in
the selected jobs' own options and keeps the others: a `--mem=` word is
replaced where it stands, and the option is appended when the job has none.
It refuses, changing no job, a job that takes its options from the run, and
an option given as a bare `--mem 32G`. `POST /api/change` takes the same
options as `set_executor_options`. To raise memory for the failed jobs of
a finished run, run `rotari change -r RUN_ID ... --set-executor-option=...`
and then `rotari retry`. The help of `resubmit --executor-option` now says
that sbatch uses the last of two values for one option, and the help of
`--total-concurrency` and `--tag-concurrency` points to the
`[concurrency.project]` and `[concurrency.basedir]` limits shared by runs.
