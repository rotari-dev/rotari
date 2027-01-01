#!/usr/bin/env bash
set -eu

export ROTARI_PROJECT_NAME=schedule-example
work="$PWD/.rotari-example-work/schedule"
mkdir -p "$work"

# A schedule stays until it is deleted, and rotari web runs every schedule it
# knows. So, unlike the other examples, this one keeps its state directory and
# settings in the work directory: nothing is left scheduled in yours.
export ROTARI_BASEDIR="$work/state" ROTARI_MASTERDIR="$work/master" XDG_CONFIG_HOME="$work/config"
project_dir="$ROTARI_BASEDIR/projects/$ROTARI_PROJECT_NAME"
if [ -d "$project_dir" ]; then
    rotari delete --project --project-name "$ROTARI_PROJECT_NAME"
fi

# The jobs and what starts them are the project's workflow.yaml. The Web UI's
# Schedule... button above a project's queue writes one for you.
mkdir -p "$project_dir"
cat >"$project_dir/workflow.yaml" <<YAML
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
# rotari reads it only when no other user can write it.
chmod 600 "$project_dir/workflow.yaml"

# rotari web starts the rounds, as long as it runs. Port 0 takes a free one.
rotari web --port 0 --allow-terminal=false >"$work/web.log" 2>&1 &
web=$!
trap 'kill "$web" 2>/dev/null || true; wait "$web" || true' EXIT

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

echo "This example's server stops now, so no other round starts."
echo "To schedule your own jobs, write workflow.yaml in a new project's directory,"
echo "or press Schedule... in rotari web, and keep it running: rotari web --detach"
