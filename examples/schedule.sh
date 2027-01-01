#!/usr/bin/env bash
set -eu

export ROTARI_PROJECT_NAME=schedule-example
work="$PWD/.rotari-example-work/schedule"
mkdir -p "$work"

# Clear the next-run queue: a round does not start while it holds jobs.
# Completed run history is kept.
rotari reset

basedir=$(rotari info --json | sed -n 's/^  "basedir": "\(.*\)",$/\1/p')
project_dir="$basedir/projects/$ROTARI_PROJECT_NAME"
mkdir -p "$project_dir"

# Write a file of the project from standard input, whole at once: a rotari web
# that is already running may read it at any time. mktemp makes it private;
# rotari reads these files only when no other user can write them.
put() {
    local new
    new=$(mktemp "$project_dir/.example.XXXXXX")
    cat >"$new"
    mv -f "$new" "$project_dir/$1"
}

# Turn the schedule off, as its switch on the Web UI's Scheduled page does.
turn_off() { echo '{"version": 1, "enabled": false}' | put workflow-state.json; }

# A schedule stays until it is deleted, and every rotari web runs it. So this
# example turns its own off when it ends, also when it fails.
web=
finish() {
    turn_off
    if [ -n "$web" ]; then
        kill "$web" 2>/dev/null || true
        wait "$web" || true
    fi
}
trap finish EXIT

# The jobs and what starts them are the project's workflow.yaml. The Web UI's
# Schedule... button above a project's queue writes one for you.
turn_off
put workflow.yaml <<YAML
version: 2
directory: "$work"
triggers:
  # The first round of an interval starts at once. For every night, give
  # instead: {at: "02:00"}
  - schedule: {interval: 6h}
jobs:
  - name: score
    command: [sh, -c, "date '+%F %T accuracy 0.91' >> scores.txt"]
  - name: report
    command: [sh, -c, "echo rounds so far:; cat scores.txt"]
    depends_on: [score]
YAML
# Forget when the last round was, so that running this again starts one at
# once. Without workflow-state.json, the schedule is on.
rm -f "$project_dir/schedules.json" "$project_dir/workflow-state.json"

# rotari web starts the rounds, as long as it runs. If you have one running
# already, either may start this round; only one does. Port 0 takes a free one.
rotari web --port 0 --allow-terminal=false >"$work/web.log" 2>&1 &
web=$!

echo "Waiting for the first round..."
tries=0
until grep -qs '"run_id"' "$project_dir/schedules.json"; do
    tries=$((tries + 1))
    if [ "$tries" -gt 60 ] || ! kill -0 "$web" 2>/dev/null; then
        echo "No round started; see $work/web.log" >&2
        exit 1
    fi
    sleep 1
done
rotari wait "$ROTARI_PROJECT_NAME"
rotari show
rotari show --job-name report --log-only

echo "The schedule is now turned off, and this example's server stops."
echo "See the project and its schedule in the Web UI with: rotari web"
echo "Turn it on there, on the Scheduled page, for a round every 6 hours while"
echo "rotari web runs; rotari web --detach keeps it running."
echo "Inspect this project later with: rotari show -p $ROTARI_PROJECT_NAME"
