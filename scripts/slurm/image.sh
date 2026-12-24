#!/usr/bin/env bash
# Prints the Slurm test image for a label of ./versions, by default its first
# entry. A published entry is pulled by its digest; an entry not yet
# published is built here from its SchedMD tag and base image. Docker's
# output goes to stderr, so stdout holds only the image name.
#
#   image.sh [LABEL]
set -euo pipefail

dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
want=${1:-}
line=$(awk -v want="$want" '!/^#/ && NF { if (want == "" || $1 == want) { print; exit } }' "$dir/versions")
if [[ -z "$line" ]]; then
    echo "image.sh: no Slurm version ${want:-at all} in $dir/versions" >&2
    exit 1
fi
read -r label tag base image extra <<<"$line"
if [[ -z "$image" || -n "${extra:-}" ]]; then
    echo "image.sh: want four columns in $dir/versions, got: $line" >&2
    exit 1
fi

if [[ "$image" != - ]]; then
    docker pull "$image" >&2
else
    image="rotari-slurm-test:$label"
    echo "image.sh: Slurm $label is not published; building $tag on $base" >&2
    docker build --tag "$image" --build-arg "SLURM_TAG=$tag" --build-arg "BASE=$base" "$dir" >&2
fi
printf '%s\n' "$image"
