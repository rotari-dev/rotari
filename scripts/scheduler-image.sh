#!/usr/bin/env bash
# Prints the test image of a scheduler for a label of scripts/SCHEDULER/versions,
# by default its first entry. A published entry is pulled by its digest; an
# entry not yet published is built here from scripts/SCHEDULER with its tag
# and base image. Docker's output goes to stderr, so stdout holds only the
# image name.
#
#   scheduler-image.sh SCHEDULER [LABEL]
set -euo pipefail

scripts=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
scheduler=${1:-}
want=${2:-}
if [[ ! "$scheduler" =~ ^[a-z]+$ ]]; then
    echo "usage: scheduler-image.sh SCHEDULER [LABEL]" >&2
    exit 2
fi
dir="$scripts/$scheduler"
if [[ ! -f "$dir/versions" ]]; then
    echo "scheduler-image.sh: no $dir/versions" >&2
    exit 1
fi
line=$(awk -v want="$want" '!/^#/ && NF { if (want == "" || $1 == want) { print; exit } }' "$dir/versions")
if [[ -z "$line" ]]; then
    echo "scheduler-image.sh: no $scheduler version ${want:-at all} in $dir/versions" >&2
    exit 1
fi
read -r label tag base image extra <<<"$line"
if [[ -z "$image" || -n "${extra:-}" ]]; then
    echo "scheduler-image.sh: want four columns in $dir/versions, got: $line" >&2
    exit 1
fi

if [[ "$image" != - ]]; then
    docker pull "$image" >&2
else
    image="rotari-$scheduler-test:$label"
    echo "scheduler-image.sh: $scheduler $label is not published; building $tag on $base" >&2
    docker build --tag "$image" --build-arg "TAG=$tag" --build-arg "BASE=$base" "$dir" >&2
fi
printf '%s\n' "$image"
