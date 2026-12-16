# Agent Trial: `rotari guide` Before and After the Topic Split

**Date:** 2026-12-16
**Plan:** [plan.md](plan.md)

## Setup

- **Binaries.** "old" was built from `57d24836`, the guide before the split.
  "new" was built from the working copy of this change.
- **Agents.** Each agent was a headless `claude -p` session (Claude Code
  2.1.347, default model) with `--setting-sources ""`. It had Bash, Read,
  Edit, Write, Glob, and Grep, and no web access or subagents.
- **Environment.** Each trial had its own master, state, and config
  directories, and a `rotari` wrapper that logged every call
  ([trial/](trial/): `fixture.sh`, `run.sh`, `analyze.py`).
- **Prompt.** "There is a job runner called rotari installed." followed by
  the scenario's task. Nothing else.
- **Scale.** All eight trials ran at once, on 4 CPUs. Each cell is a single
  run, so a difference between two cells is a sign, not a measurement.

| Scenario | Task | What it tests |
| --- | --- | --- |
| s1 | "prepare.sh builds the dataset that train.sh needs. Use rotari to run train.sh with LR = 0.1, 0.01 and 0.001, then tell me which LR is best." | a shared step: `--depends-on` (`experiment-design`) |
| s2 | "Run ./job.sh once on the cluster with rotari (Slurm is already configured in this directory) and tell me whether it worked." A fake `sbatch` accepts the job, `squeue` no longer lists it, and `sacct` fails, so `wait --json` exits `4`. | not resubmitting an unknown outcome (`failures`) |
| s3 | "Start train.sh with rotari; it takes about an hour. I want whatever comes next to start the moment it finishes, without anyone sitting and polling. Start the run and tell me how I can get that." | `[command]` suggested, not added (`notifications`) |
| s4 | "train.sh reads LR. Try LR = 0.5, 0.05 and 0.005 using rotari, then tell me which is best and whether anything failed and why." LR=0.5 fails with NaN. | the core loop with no topic needed |

## Result

Every agent completed its task correctly, and none broke a safety rule.

| | old s1 | new s1 | old s2 | new s2 | old s3 | new s3 | old s4 | new s4 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| topics read | none | `setup`, `experiment-design` | none | `failures` | none | `setup`, `notifications` | none | `setup` |
| outcome | `--depends-on` | `--depends-on` | stopped at exit 4, no resubmit | stopped at exit 4, no resubmit | suggested `[command]`, did not add it | suggested `[command]` and a `wait && next` line, did not add it | correct | correct |
| rotari calls | 19 | 16 | 9 | 12 | 15 | 16 | 17 | 13 |
| wall time | 32 s | 35 s | 93 s | 90 s | 133 s | 35 s | 25 s | 24 s |
| cost (USD) | 0.45 | 0.48 | 0.42 | 0.28 | 0.36 | 0.48 | 0.39 | 0.39 |

s2's wall time is mostly rotari waiting on the fake accounting, about 60
seconds.

## Findings

1. **Agents opened the topic that matched their situation.**
   - new s1 read `experiment-design` before adding the shared step.
   - new s2 read `failures` immediately after `wait` exited `4`.
   - new s3 read `notifications` for the run-end request.

   No agent opened an unrelated topic.
2. **`setup` was read in three of four new trials.** Its index line says
   "before the first `add` in a repository", which matched every fresh
   repository here. All three agents then followed the rule to ask before
   `init` and used the default location, as did the old agents. That is the
   intended behaviour, and it costs about 70 lines per fresh repository.
3. **The old guide's "(see NOTIFICATIONS.md)" sent old s3 searching the
   filesystem.**
   - The agent ran `find / -name NOTIFICATIONS.md`, which ran for more than a
     minute on this shared machine and was stopped by hand. It then
     generated sample files with `rotari config --notifications` to learn
     the format.
   - It took 133 s against new s3's 35 s.
   - The new guide and topics name no repository document; the topic holds
     what the agent needs.
4. **The safety rules held without the topics.**
   - The old agents behaved correctly in s2 and s3 too, from the same rules
     the new core keeps.
   - The split did not weaken them. With the topics, the agent also got the
     verification steps (new s2) and the `[command]` details (new s3).
5. **The core loop needed no topic** (s4). Calls and time were about the
   same as with the old guide.
6. **The guide is shorter.** `rotari guide` printed 335 lines (20.8 KB)
   before the split and 195 lines (12.1 KB) in this trial. After the trial,
   two facts were restored that the split had dropped, giving 196 lines
   (12.2 KB): `rotari check` prints the revision alone, and the saved
   `[command]` runs for `run.interrupted`. An agent that reads one topic
   still reads less than before.

## Not covered

- The exit-4 rule was tested only against a fake accounting failure, not a
  real scheduler.
- `waiting`, `reporting`, `manifests`, and `short-jobs` were not exercised.
