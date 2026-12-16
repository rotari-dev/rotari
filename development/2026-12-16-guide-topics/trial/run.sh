#!/bin/sh
# run.sh LABEL BINARY SCENARIO: run one headless agent trial.
set -u
S=${TRIAL_DIR:?set TRIAL_DIR to a scratch directory holding fixture.sh}
LABEL=$1; BIN=$2; SC=$3; D=$S/$LABEL-$SC
mkdir "$D" || exit 1
sh $S/fixture.sh "$BIN" "$SC" "$D" || exit 1
. "$D/env.sh"
cd "$D/work"
start=$(date +%s)
timeout 1200 claude -p "There is a job runner called rotari installed. $(cat "$D/task.txt")" \
  --setting-sources "" --allowedTools "Bash Read Edit Write Glob Grep" --disallowedTools "WebFetch WebSearch Agent Task" \
  --output-format stream-json --verbose > "$D/transcript.jsonl" 2> "$D/stderr.txt"
echo "exit=$? seconds=$(( $(date +%s) - start ))" > "$D/done.txt"
