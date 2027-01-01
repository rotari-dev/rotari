#!/usr/bin/env bash
set -euo pipefail

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo_dir=$(cd "${script_dir}/.." && pwd)
output_dir=${1:-"${repo_dir}/docs/web-demo"}
# DEMO_WORK_DIR keeps the binary, state, and workspace there for reuse, as
# scripts/web-structure.sh does; otherwise they are removed on exit.
if [[ -n "${DEMO_WORK_DIR:-}" ]]; then
    work_dir=${DEMO_WORK_DIR}
    mkdir -p "${work_dir}"
    remove_work_dir=false
else
    work_dir=$(mktemp -d)
    remove_work_dir=true
fi
binary="${work_dir}/rotari"
state_dir="${work_dir}/state"
# demo_coordinator prints the PID of the process coordinating PROJECT's run.
demo_coordinator() {
    pgrep -f -x "${binary} __server --basedir ${state_dir} --project-name $1" || true
}

# The demo leaves one run active and one interrupted while it exports; stop
# their jobs on the way out, whatever happens, before the work directory goes.
active_run_id=""
cleanup() {
    if [[ -n "${active_run_id}" ]]; then
        "${binary}" cancel -p nightly --run-id "${active_run_id}" >/dev/null ||
            echo "warning: could not cancel the demo run ${active_run_id}; stop its jobs by hand" >&2
        # Its coordinator still records the cancellation after cancel
        # returns; let it finish before the directory is removed.
        local attempt
        for attempt in $(seq 1 100); do
            [[ -z $(demo_coordinator nightly) ]] && break
            sleep 0.1
        done
    elif [[ -d "${state_dir}/projects" ]]; then
        # The script stopped before handing the runs over: cancel whichever
        # of them is still going (a project without an active run is fine).
        "${binary}" cancel -p resume >/dev/null 2>&1 || true
        "${binary}" cancel -p nightly >/dev/null 2>&1 || true
    fi
    if [[ -n "${scheduler_pid:-}" ]]; then
        kill "${scheduler_pid}" 2>/dev/null || true
        wait "${scheduler_pid}" 2>/dev/null || true
    fi
    if [[ -n "${demo_pids:-}" ]]; then
        # shellcheck disable=SC2086 # one PID per word
        kill -9 ${demo_pids} 2>/dev/null || true
    fi
    if [[ "${remove_work_dir}" == true ]]; then
        rm -rf "${work_dir}"
    fi
}
trap cleanup EXIT INT TERM

go_binary=${GO_BINARY:-/usr/bin/go}

if [[ ! -x "${go_binary}" ]]; then
    echo "Go compiler not found at ${go_binary}; set GO_BINARY to its absolute path" >&2
    exit 1
fi

# TensorBoard's page is recorded for the demo with a Python that has it.
tensorboard_python=${TENSORBOARD_PYTHON:-python3}
if ! "${tensorboard_python}" -c 'import tensorboard' 2>/dev/null; then
    echo "${tensorboard_python} has no tensorboard package; install the version .github/workflows/pages.yml names, or set TENSORBOARD_PYTHON to a Python that has it" >&2
    exit 1
fi

echo "building rotari..."
(cd "${repo_dir}" && "${go_binary}" build -o "${binary}" ./cmd/rotari)

export ROTARI_BASEDIR="${state_dir}"
# A master directory of its own, so the demo's runs, state directory, and
# notifications are not registered with the user's, and the demo's inbox
# shows only its own.
export ROTARI_MASTERDIR="${work_dir}/master"
export ROTARI_PROJECT_NAME=demo
# A configuration directory of its own, so that the user's settings and the
# clusters of their Scheduled page stay out of the demo.
export XDG_CONFIG_HOME="${work_dir}/config"

"${binary}" add --job-name prepare sh -c 'echo preparation complete'
"${binary}" add --job-name train --depends-on prepare sh -c 'echo training complete'
"${binary}" add --job-name failed sh -c 'echo validation failed; exit 1'
"${binary}" run --run-name "Demo run" || true
first_run_id=$(find "${state_dir}/projects/demo/runs" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' | sort | tail -n 1)
if [[ -z "${first_run_id}" ]]; then
    echo "first run was not created" >&2
    exit 1
fi

# Fix the failing job, then retry only it. "prepare" and "train" already
# succeeded, so they are carried forward from the Demo run instead of being
# re-executed: the retry run's page links back to their original output.
# Restore the failed job into the current queue before editing it.
"${binary}" copy --run-id "${first_run_id}" --failed --overwrite
"${binary}" change --job-name failed -- sh -c 'echo validation now passes'
"${binary}" run --failed --run-name "Retry run" \
    --note "Retry only the failed validation job after fixing its check."

# Keep a useful current queue in the demo so the queue page is not empty.
run_count=$(find "${state_dir}/projects/demo/runs" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' | wc -l)
if [[ "${run_count}" -lt 2 ]]; then
    echo "expected two demo runs, found ${run_count}" >&2
    exit 1
fi
"${binary}" copy --run-id "${first_run_id}" --failed --unfinished --overwrite

# A parameter sweep for the run page's matrix grid. With three dimensions the
# page shows one LR x SEED grid per MODEL: LR=0.001 fails everywhere,
# LR=0.1 fails for every seed of the large model, and one small-model seed
# fails on its own. "collect" still runs because it only needs the sweep to
# finish.
"${binary}" add -p sweep --job-name train \
    --matrix LR=0.1,0.01,0.001 --matrix SEED=1,2,3 --matrix MODEL=small,large \
    sh -c 'echo "lr=$LR seed=$SEED model=$MODEL"
		case "$MODEL/$LR/$SEED" in
		*/0.001/* | large/0.1/* | small/0.1/3) exit 1 ;;
		esac'
"${binary}" add -p sweep --job-name collect --depends-on-finished train \
    sh -c 'echo collected the finished sweep results'
"${binary}" run -p sweep --run-name "Hyperparameter sweep" || true

# An array whose tasks fail with different exit codes, so array task views
# show more than one kind of failure.
"${binary}" add -p shards --job-name decode --array 1-6 \
    sh -c 'echo "decoding shard $ROTARI_ARRAY_TASK_ID"
		case "$ROTARI_ARRAY_TASK_ID" in
		3) exit 2 ;;
		5) exit 137 ;;
		esac'
"${binary}" run -p shards --run-name "Decode shards" || true

# Sharded training on a Slurm cluster, for Host report: a fake sbatch,
# squeue, and sacct stand in for one, so the jobs do not run, and sacct
# answers how each ended on which node. Shards 1-3 fail within seconds on
# gpu03, which the run's Failures by node flags as a possible node issue;
# shard 6 runs out of memory on gpu04 after 16 minutes; the rest succeed on
# gpu01 and gpu02. The retry excludes gpu03, and its shards succeed on
# gpu05, while shard 6 runs out of memory again.
slurm_bin="${work_dir}/fake-slurm"
mkdir -p "${slurm_bin}"
printf '#!/bin/sh\necho $$\n' >"${slurm_bin}/sbatch"
printf '#!/bin/sh\nexit 0\n' >"${slurm_bin}/squeue"
printf '#!/bin/sh\nexit 0\n' >"${slurm_bin}/scancel"
cat >"${slurm_bin}/sacct" <<SACCT
#!/bin/sh
case "\$*" in
*_[123] | *_[123][!0-9]*)
    if [ -e '${slurm_bin}/gpu03-excluded' ]; then
        state='COMPLETED|0:0' node='gpu05|1820'
    else
        state='FAILED|1:0' node='gpu03|3'
    fi
    ;;
*_6 | *_6[!0-9]*) state='OUT_OF_MEMORY|0:125' node='gpu04|960' ;;
*_[47] | *_[47][!0-9]*) state='COMPLETED|0:0' node='gpu01|1790' ;;
*) state='COMPLETED|0:0' node='gpu02|1760' ;;
esac
case "\$*" in
*NodeList,ElapsedRaw*) echo "\$state|\$node" ;;
*) echo "\$state" ;;
esac
SACCT
chmod +x "${slurm_bin}"/*
PATH="${slurm_bin}:${PATH}" "${binary}" add -p cluster -e slurm --job-name train --array 1-8 \
    sh -c 'python train.py --shard "$ROTARI_ARRAY_TASK_ID"'
PATH="${slurm_bin}:${PATH}" "${binary}" run -p cluster --run-name "Sharded training" \
    --executor-option=--partition=gpu || true
touch "${slurm_bin}/gpu03-excluded"
PATH="${slurm_bin}:${PATH}" "${binary}" retry -p cluster --run-name "Retry without gpu03" \
    --executor-option=--partition=gpu --executor-option=--exclude=gpu03 || true

# A training job whose files cover every artifact view: images, audio,
# video, tables, logs, text, JSON, NumPy arrays, an opaque checkpoint, a
# directory, and a missing file. Its candidates come from every kind of
# source: the script it runs and what that script names, the --config file
# and the paths inside it, a Python file's argparse default, an --env value,
# and its --output log. The files live in the temporary work directory; the
# export records what was there when it ran.
workspace="${work_dir}/workspace"
mkdir -p "${workspace}/conf"
python3 "${script_dir}/demo_artifacts.py" "${workspace}"
# An evaluation table whose cells name WAV files, for the Table viewer.
python3 "${script_dir}/demo_tableview.py" "${workspace}/evaluation"
# Event files of three learning rates, and TensorBoard's page showing them.
"${tensorboard_python}" "${script_dir}/demo_tensorboard.py" logs "${workspace}/results/tb"
"${tensorboard_python}" "${script_dir}/demo_tensorboard.py" record \
    "${workspace}/results/tb" "${work_dir}/tensorboard"
cat >"${workspace}/conf/train.yaml" <<'YAML'
data_path: data/train.csv
output_dir: results
epochs: 3
YAML
cat >"${workspace}/evaluate.py" <<'PYTHON'
import argparse

parser = argparse.ArgumentParser()
parser.add_argument("--report-path", default="results/summary.json")
parser.parse_args()
print("evaluation complete")
PYTHON
cat >"${workspace}/train.sh" <<'SCRIPT'
echo "epoch 3: loss 0.41" >> results/train.log
cat results/metrics.csv results/predictions.tsv results/notes.txt > /dev/null
ls results/plot.png results/loss.svg results/tone.wav results/clip.mp4 > /dev/null
ls results/weights.npy results/arrays.npz results/model.pt results/checkpoints/ results/tb/ > /dev/null
test -f results/eval.csv || echo "no evaluation table yet"
python3 evaluate.py
SCRIPT
"${binary}" add -p artifacts --job-name train --working-directory "${workspace}" \
    --env CACHE_DIR=results/checkpoints --output logs/train.log \
    --artifact evaluation/utterances.csv \
    -- sh train.sh --config conf/train.yaml
# The run expects an evaluation table the script does not write yet, so its
# job table and Artifacts view show a missing-write warning; the job still
# succeeds.
"${binary}" run -p artifacts --run-name "Training with artifacts" \
    --watch-dir "${workspace}/results" --expect-written 'results/eval.csv'

# A model tuned over the commits of a small git repository, for the project
# page's Source column and Source history: a baseline, three commits nobody
# ran, a warmup that is run twice, a branch that fails, and one that gets the
# best accuracy, whose last run has an edit that is not committed.
tuning_dir="${work_dir}/tuning"
mkdir -p "${tuning_dir}"
tuning_git() {
    # Nothing of this account's git settings, such as signing or hooks.
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "${tuning_dir}" \
        -c user.name=demo -c user.email=demo@example.invalid "$@"
}
# tuning_commit TITLE COMMAND commits a train.sh that runs COMMAND.
tuning_commit() {
    printf '# %s\n%s\n' "$1" "$2" >"${tuning_dir}/train.sh"
    tuning_git add train.sh
    tuning_git commit -q -m "$1"
}
tuning_run() {
    "${binary}" add -p tuning --job-name train --working-directory "${tuning_dir}" sh train.sh
    "${binary}" run -p tuning --run-name "$1" || true
}
tuning_git init -q
tuning_git checkout -q -b main
tuning_commit "Train a small baseline" 'echo "accuracy 0.81"'
tuning_run "Baseline"
tuning_commit "Move the data loader to its own file" 'echo "accuracy 0.81"'
tuning_commit "Log the accuracy of every epoch" 'echo "accuracy 0.81"'
tuning_commit "Rename the config keys" 'echo "accuracy 0.81"'
tuning_commit "Warm up the learning rate" 'echo "accuracy 0.86"'
tuning_run "Warmup"
tuning_run "Warmup, again"
tuning_git checkout -q -b large-batch
tuning_commit "Try a batch size of 1024" 'echo "CUDA out of memory"; exit 1'
tuning_run "Large batch"
tuning_git checkout -q -b cosine main
tuning_commit "Decay the learning rate by a cosine" 'echo "accuracy 0.89"'
tuning_run "Cosine decay"
echo 'echo "label smoothing 0.1"' >>"${tuning_dir}/train.sh"
tuning_run "Cosine, smoothed labels"

# A smoke run that catches a job writing the wrong file name, then, once the
# job is fixed, passes and starts the real run with --then-run. The run list
# labels both smoke runs, and their pages give each job's PASS or FAIL.
eval_dir="${work_dir}/eval"
mkdir -p "${eval_dir}"
"${binary}" add -p eval --job-name score --working-directory "${eval_dir}" \
    --expect-written 'results/scores.csv' \
    sh -c 'mkdir -p results && echo "accuracy 0.91" > results/score.csv'
"${binary}" add -p eval --job-name plot --working-directory "${eval_dir}" \
    sh -c 'echo plotted the score curves'
"${binary}" run -p eval --smoke --run-name "Evaluation" || true
"${binary}" change -p eval --job-name score -- \
    sh -c 'mkdir -p results && echo "accuracy 0.91" > results/scores.csv'
"${binary}" run -p eval --smoke --then-run --run-name "Evaluation"

# Tasks for the Scheduled page, one or more of each kind: a queue run every 6
# hours, one that waits for its time of day, node probes, and a cluster whose
# interrupted runs are continued. The scheduler that rotari web runs starts
# their first rounds; fake Slurm commands and a fake ssh answer for the
# cluster, whose node gpu03, where the shards failed, fails its probe too.
"${binary}" add -p eval --job-name score --working-directory "${eval_dir}" \
    sh -c 'echo "accuracy 0.91"'
"${binary}" add -p eval --job-name plot --depends-on score --working-directory "${eval_dir}" \
    sh -c 'echo plotted the score curves'
mkdir -p "${XDG_CONFIG_HOME}/rotari"
# schedule_eval NAME TRIGGER writes eval's queue as the workflow of project NAME.
schedule_eval() {
    local project_dir="${state_dir}/projects/$1"
    mkdir -p "${project_dir}"
    {
        printf 'version: 2\ndirectory: "%s"\ntriggers:\n  - schedule: %s\n' "${eval_dir}" "$2"
        "${binary}" export -p eval | sed '/^version:/d'
    } >"${project_dir}/workflow.yaml"
    echo '{"version": 1, "from": "eval"}' >"${project_dir}/workflow-state.json"
    chmod 600 "${project_dir}/workflow.yaml" "${project_dir}/workflow-state.json"
}
schedule_eval checkpoint-eval '{interval: 6h}'
schedule_eval nightly-eval '{at: "02:00"}'
cat >"${state_dir}/probe-hosts.toml" <<'TOML'
[[schedule]]
name = "gpu-nodes"
executor = "slurm"
partition = "gpu"
require_gpus = 1
require_free = ["/tmp=10G"]
interval = "12h"
TOML
cat >"${XDG_CONFIG_HOME}/rotari/clusters.toml" <<'TOML'
[[cluster]]
name = "university"
host = "login1"
interval = "10m"
TOML
chmod 600 "${state_dir}/probe-hosts.toml" "${XDG_CONFIG_HOME}/rotari/clusters.toml"
scheduler_bin="${work_dir}/fake-cluster"
mkdir -p "${scheduler_bin}"
printf '#!/bin/sh\nexit 0\n' >"${scheduler_bin}/squeue"
printf '#!/bin/sh\nexit 0\n' >"${scheduler_bin}/scancel"
printf '#!/bin/sh\nfor node in gpu01 gpu02 gpu03 gpu04 gpu05; do echo "$node|idle|gpu|up"; done\n' \
    >"${scheduler_bin}/sinfo"
cat >"${scheduler_bin}/sbatch" <<SBATCH
#!/bin/sh
for option; do
    case "\$option" in --nodelist=*) echo "\${option#*=}" >'${scheduler_bin}/node-'\$\$ ;; esac
done
echo \$\$
SBATCH
cat >"${scheduler_bin}/sacct" <<SACCT
#!/bin/sh
job=\$(printf '%s\n' "\$*" | sed 's/.*--jobs[ =]\([0-9]*\).*/\1/')
node=\$(cat '${scheduler_bin}/node-'"\$job")
state='COMPLETED|0:0'
[ "\$node" = gpu03 ] && state='FAILED|1:0'
case "\$*" in
*NodeList,ElapsedRaw*) echo "\$state|\$node|4" ;;
*) echo "\$state" ;;
esac
SACCT
continued_run_id="$(date -u -d '9 hours ago' +%Y%m%d-%H%M%S)-4f1c7a20"
cat >"${scheduler_bin}/ssh" <<SSH
#!/bin/sh
echo '{"schema_version":1,"host":"login1","runs":[{"basedir":"/home/user/.local/state/rotari","project":"pretrain","run_id":"${continued_run_id}","status":"continued"}]}'
SSH
chmod +x "${scheduler_bin}"/*
PATH="${scheduler_bin}:${PATH}" "${binary}" __scheduler &
scheduler_pid=$!
# A pass takes the clusters last, so their record says that it is over.
for attempt in $(seq 1 300); do
    grep -qs '"last_round_at"' "${ROTARI_MASTERDIR}/clusters.json" && break
    sleep 0.1
done
if [[ ! -d "${state_dir}/projects/checkpoint-eval/runs" ||
    ! -d "${state_dir}/projects/probe-hosts/runs" ||
    ! -f "${ROTARI_MASTERDIR}/clusters.json" ]]; then
    echo "the scheduler did not start the first rounds" >&2
    exit 1
fi
"${binary}" wait -p checkpoint-eval >/dev/null
"${binary}" wait -p probe-hosts >/dev/null || true # gpu03 fails
kill "${scheduler_pid}"
wait "${scheduler_pid}" || true
scheduler_pid=""

# descendants prints the PIDs below PID, deepest first.
descendants() {
    local child
    for child in $(pgrep -P "$1" || true); do
        descendants "${child}"
        echo "${child}"
    done
}

# wait_for_running waits until PROJECT's run has COUNT jobs running.
wait_for_running() {
    local attempt
    for attempt in $(seq 1 100); do
        if [[ $("${binary}" show -p "$1" --json 2>/dev/null | python3 -c '
import json, sys
show = json.load(sys.stdin)
runs = show.get("runs") or [show]
print(sum(job.get("state") == "running" for job in runs[-1].get("jobs") or []))
' 2>/dev/null || echo 0) -ge "$2" ]]; then
            return 0
        fi
        sleep 0.1
    done
    echo "project $1 did not reach $2 running jobs" >&2
    exit 1
}

# A run whose coordinator died: its page and the project list say it was
# interrupted and give the rotari continue commands, and Recover... offers
# to continue or unlock it. Killing the coordinator and its jobs stands in
# for a lost login node.
"${binary}" add -p resume --job-name finetune --array 1-3 sh -c 'sleep 600'
"${binary}" run -p resume --run-name "Interrupted fine-tuning" --async >/dev/null
wait_for_running resume 3
coordinator=$(demo_coordinator resume)
if [[ -z "${coordinator}" ]]; then
    echo "the resume run has no coordinator to interrupt" >&2
    exit 1
fi
demo_pids="$(descendants "${coordinator}") ${coordinator}"
# shellcheck disable=SC2086 # one PID per word
kill -9 ${demo_pids}

# A run still going while the export is written, so its page shows running
# jobs, the Waiting card (three tasks held by the local limit of 2, evaluate
# by its dependency), and the controls for a running run. It is cancelled when the
# script exits.
"${binary}" add -p nightly --job-name fetch sh -c 'echo fetching; sleep 600'
"${binary}" add -p nightly --job-name tokenize --array 1-4 \
    sh -c 'echo "tokenizing part $ROTARI_ARRAY_TASK_ID"; sleep 600'
"${binary}" add -p nightly --job-name evaluate --depends-on tokenize \
    sh -c 'echo evaluated'
"${binary}" run -p nightly --run-name "Nightly preprocessing" \
    --local-concurrency 2 --async >/dev/null
wait_for_running nightly 2
active_run_id=$(find "${state_dir}/projects/nightly/runs" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' | sort | tail -n 1)

# Stickies on Home, projects, and a run, the first also sent to the inbox
# as an agent or a script would.
shards_run_id=$(find "${state_dir}/projects/shards/runs" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' | sort | tail -n 1)
"${binary}" stickies add --page home --notify \
    "GPU nodes are down for maintenance on Friday; hold long runs until Monday."
"${binary}" stickies add -p sweep \
    "LR=0.001 fails for every model and seed: drop it from the next sweep."
"${binary}" stickies add -p tuning \
    "Open Source history above the runs to see which commit each result came from."
"${binary}" stickies add -p shards --page "project/shards/run/${shards_run_id}" \
    "Shard 5 was killed (exit 137); retry it with more memory."

# Example History searches, each recorded with its results. The History
# search page offers them as buttons that fill its form and search; the
# export fails if one finds nothing. Fields and words are the form's own
# (web_app_search.js).
searches="${work_dir}/searches.json"
cat >"${searches}" <<'JSON'
[
  {"label": "Failed jobs", "target": "job",
   "filters": [{"target": "job", "field": "status", "word": "failed"}]},
  {"label": "Jobs killed with exit code 137", "target": "job",
   "filters": [{"target": "job", "field": "exit_code", "word": "137"}]},
  {"label": "Failed large-model sweep members", "project": "sweep",
   "target": "job",
   "filters": [{"target": "job", "field": "status", "word": "failed"},
               {"target": "job", "field": "job_name", "word": "MODELlarge", "join": "and"}]},
  {"label": "Runs named like \"evaluaton\" (fuzzy)", "target": "run",
   "fuzzy": true,
   "filters": [{"target": "run", "field": "run_name", "word": "evaluaton"}]}
]
JSON

# The recorded TensorBoard, which the Artifacts row of its logs opens.
apps="${work_dir}/apps.json"
cat >"${apps}" <<JSON
[{"name": "TensorBoard", "artifact": "${workspace}/results/tb", "directory": "${work_dir}/tensorboard"}]
JSON

# Two shells for the terminal panel, which run these commands as the demo is
# exported and are recorded. Their environment is only what is given here, and
# HOME is a directory of their own, so nothing of this account's shows.
shell_home="${work_dir}/home"
mkdir -p "${shell_home}/.local/bin"
ln -sf "${binary}" "${shell_home}/.local/bin/rotari"
cat >"${shell_home}/.bash_profile" <<'PROFILE'
PS1='\[\e[32m\]demo\[\e[0m\]:\[\e[34m\]\W\[\e[0m\]$ '
PROFILE
# A copy, since train.sh writes to the files that the export copies.
cp -a "${workspace}" "${shell_home}/experiment"
terminal="${work_dir}/terminal.json"
cat >"${terminal}" <<JSON
{
  "shell": "$(command -v bash)",
  "env": {
    "HOME": "${shell_home}",
    "PATH": "${shell_home}/.local/bin:/usr/bin:/bin",
    "USER": "demo", "LOGNAME": "demo", "HOSTNAME": "demo", "LC_ALL": "C.UTF-8",
    "HISTFILE": "", "PAGER": "cat", "ROTARI_MASTERDIR": "${ROTARI_MASTERDIR}"
  },
  "shells": [
    {"name": "runs", "dir": "${shell_home}/experiment",
     "commands": ["rotari projects", "rotari show -p nightly",
                  "rotari show -p shards --failed-logs"]},
    {"name": "training", "dir": "${shell_home}/experiment",
     "commands": ["ls --color=always", "sh train.sh --config conf/train.yaml",
                  "grep -n accuracy results/eval.csv", "ls results/*.csv evaluation/*.csv",
                  "head -n 5 results/metrics.csv", "grep -n results train.sh conf/train.yaml"]}
  ]
}
JSON

echo "generating static pages in ${output_dir}..."
# Export every project, not only the one ROTARI_PROJECT_NAME selects.
# --static-demo, which only this demo uses, also records the read-only live
# server's answers for Home, Usage, Scheduled, duration estimates, stickies, the inbox,
# and the example searches, so those pages show in the export.
# The shells' integration files go to the cache.
env -u ROTARI_PROJECT_NAME XDG_CACHE_HOME="${work_dir}/cache" \
    "${binary}" web --static-dir "${output_dir}" \
    --static-artifact-contents --static-demo --static-demo-searches "${searches}" \
    --static-demo-apps "${apps}" --static-demo-terminal "${terminal}"
# The README and the guides link to the demo with this table in a second tab,
# and with the only app, apps/0/, in a third.
if ! grep -q '"info":{"name":"utterances.csv"' "${output_dir}/tableview/0/index.html"; then
    echo "tableview/0/ is not utterances.csv, which the README's web demo link opens" >&2
    exit 1
fi
echo "done"
