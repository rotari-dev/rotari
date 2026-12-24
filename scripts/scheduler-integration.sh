#!/usr/bin/env bash
# Starts a scheduler container and runs the TestSchedulerContainer* tests in
# cmd/rotari against it; the scheduler integration workflow runs it too. Extra
# arguments go to go test, for example -run to select tests.
#
# LSF Community Edition is not downloaded: pass the package downloaded from
# IBM, either the archive or a directory it was extracted into. The image
# built from scripts/lsf holds no LSF software and installs it at startup.
set -euo pipefail

usage() {
    cat >&2 <<EOF
usage: $0 slurm|pbs|sge [GO_TEST_ARGS...]
       $0 lsf --accept-license LSF_PACKAGE [GO_TEST_ARGS...]
  --accept-license  accept the LSF license for the silent install
  LSF_DISTRIBUTION  file name of the LSF distribution archive, when the package has several
  SLURM_IMAGE  image built from scripts/slurm to use instead of building one
  SLURM_TAG, SLURM_BASE  SchedMD tag and base image to build, instead of the Dockerfile's defaults
  SCHEDULER_TEST_RUNNER  go (default) or gotestsum, which reads GOTESTSUM_FORMAT
EOF
}

executor=${1:-}
case "$executor" in
slurm | pbs | sge)
    shift
    ;;
lsf)
    if [[ "${2:-}" != --accept-license || -z "${3:-}" || ! -e "${3:-}" ]]; then
        usage
        exit 2
    fi
    lsf_package=$3
    shift 3
    if [[ "$(id -u)" == 0 ]]; then
        echo "run as a non-root user: LSF does not run root's jobs by default" >&2
        exit 1
    fi
    ;;
*)
    usage
    exit 2
    ;;
esac

runner=${SCHEDULER_TEST_RUNNER:-go}
if [[ "$runner" != go && "$runner" != gotestsum ]]; then
    usage
    exit 2
fi
for command in docker go "$runner"; do
    if ! command -v "$command" >/dev/null 2>&1; then
        echo "$command not found" >&2
        exit 1
    fi
done

workspace=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
container="rotari-${executor}-$$"
work=$(mktemp -d)
state_dir="$work/state"
mkdir -p "$state_dir"
chmod 0777 "$state_dir"

# sge_diagnostics prints what docker logs lacks when SGE tests fail: qmaster's
# messages file, which records why it rejected a submission, and test
# submissions that tell a plain qsub from one with -V or a rotari-style -N.
# The environment -V sends is listed by variable name and value length only.
sge_diagnostics() {
    docker exec --user "$scheduler_user" "$container" sh -lc "$scheduler_setup"'
        spool=$(awk '\''$1 == "qmaster_spool_dir" { print $2 }'\'' "$SGE_ROOT/$SGE_CELL/common/bootstrap")
        echo "== tail of $spool/messages"
        tail -n 100 "$spool/messages"
        printf "#!/bin/sh\ntrue\n" > /tmp/sge-probe.sh
        echo "== qsub plain"
        qsub -terse /tmp/sge-probe.sh
        echo "exit $?"
        echo "== qsub -V"
        qsub -terse -V /tmp/sge-probe.sh
        echo "exit $?"
        echo "== qsub -N \"rotari show att_probe-0 (true)\""
        qsub -terse -N "rotari show att_probe-0 (true)" /tmp/sge-probe.sh
        echo "exit $?"
        echo "== environment sent by -V (name and value length)"
        env | awk -F= '\''{ name = $1; sub(/^[^=]*=/, ""); print name, length($0) }'\''
        echo "== tail of $spool/messages after the test submissions"
        tail -n 30 "$spool/messages"
    '
}

cleanup() {
    local status=$?
    if docker container inspect "$container" >/dev/null 2>&1; then
        if [[ $status -ne 0 ]]; then
            docker logs "$container" >&2 || true
            if [[ "$executor" == sge ]]; then
                sge_diagnostics >&2 || true
            fi
            if [[ "$executor" == slurm ]]; then
                docker exec "$container" sh -c 'for log in /var/log/slurm/*.log; do echo "== tail of $log"; tail -n 100 "$log"; done' >&2 || true
            fi
        fi
        # Container users own files in /state that the host user cannot remove.
        docker exec --user root "$container" find /state -mindepth 1 -delete >/dev/null 2>&1 || true
        docker rm --force "$container" >/dev/null 2>&1 || true
    fi
    rm -rf "$work" || echo "could not remove $work" >&2
    exit "$status"
}
trap cleanup EXIT

scheduler_setup=
version=
case "$executor" in
slurm)
    # SLURM_IMAGE names an image already built from scripts/slurm, as CI
    # builds it with its layer cache; without it, build one here, of
    # SLURM_TAG on SLURM_BASE when given, else of the Dockerfile's defaults.
    image=${SLURM_IMAGE:-}
    if [[ -z "$image" ]]; then
        image=rotari-slurm-test
        build_args=()
        if [[ -n "${SLURM_TAG:-}" ]]; then
            build_args+=(--build-arg "SLURM_TAG=$SLURM_TAG")
        fi
        if [[ -n "${SLURM_BASE:-}" ]]; then
            build_args+=(--build-arg "BASE=$SLURM_BASE")
        fi
        docker build --tag "$image" "${build_args[@]}" "$workspace/scripts/slurm"
    fi
    docker run --detach --name "$container" --hostname slurmctl \
        --volume "$state_dir:/state" "$image" >/dev/null
    scheduler_user=root
    ready='sinfo --noheader --format=%T | grep -qx idle && sacctmgr --noheader --parsable2 list cluster format=cluster | grep -qx rotari'
    version='sinfo --version'
    ;;
pbs)
    docker run --detach --name "$container" --cap-add SYS_RESOURCE \
        --volume "$state_dir:/state" \
        naoso5/test-openpbs:latest >/dev/null
    scheduler_user=testuser
    ready='qstat -Bf'
    ;;
sge)
    # Pinned amd64 digest: the CentOS 7 image, last rebuilt in 2021, must not change under CI.
    docker run --detach --name "$container" --hostname docker \
        --cap-add SYS_ADMIN \
        --volume "$state_dir:/state" \
        drmaa/gridengine@sha256:bebb328113b2f4b6eb14d01d18f4a5714ffd3c41659df6b0013d7e1b63588415 \
        /bin/bash -lc 'exec sleep infinity' >/dev/null
    # Grid Engine refuses to run jobs of users below min_uid and min_gid (100
    # by default), so root's first job fails, marks all.q QERROR, and leaves
    # every later job pending. Submit as an ordinary user, as on a real cluster.
    docker exec "$container" useradd --create-home testuser
    scheduler_user=testuser
    scheduler_setup='. /opt/sge/default/common/settings.sh'
    ready='qstat -xml && qconf -sql | grep -qx all.q'
    ;;
lsf)
    if [[ -d "$lsf_package" ]]; then
        distrib=$(cd "$lsf_package" && pwd)
    else
        distrib="$work/distrib"
        mkdir -p "$distrib"
        tar -xf "$lsf_package" -C "$distrib"
    fi
    docker build --tag rotari-lsf-test \
        --build-arg TEST_UID="$(id -u)" --build-arg TEST_GID="$(id -g)" \
        "$workspace/scripts/lsf"
    docker run --detach --name "$container" --hostname lsfhost \
        --env LSF_DISTRIBUTION \
        --volume "$distrib:/lsf-distrib:ro" --volume "$state_dir:/state" \
        rotari-lsf-test >/dev/null
    scheduler_user=rotari
    scheduler_setup='. /opt/lsf/conf/profile.lsf'
    ready='bhosts | awk "NR > 1 && \$2 == \"ok\" { found = 1 } END { exit !found }"'
    ;;
esac

echo "waiting for $executor to start" >&2
for attempt in {1..150}; do
    if [[ "$(docker container inspect --format '{{.State.Running}}' "$container")" != true ]]; then
        echo "the $executor container stopped with exit code $(docker container inspect --format '{{.State.ExitCode}}' "$container")" >&2
        exit 1
    fi
    if [[ "$executor" != pbs || "$(docker container inspect --format '{{.State.Health.Status}}' "$container")" == healthy ]] &&
        timeout 30 docker exec --user "$scheduler_user" "$container" sh -lc "${scheduler_setup:+$scheduler_setup; }$ready" >/dev/null 2>&1; then
        break
    fi
    if [[ "$attempt" == 150 ]]; then
        echo "$executor did not become ready" >&2
        exit 1
    fi
    sleep 2
done

# Say which scheduler version the tests ran against.
if [[ -n "$version" ]]; then
    docker exec --user "$scheduler_user" "$container" sh -lc "${scheduler_setup:+$scheduler_setup; }$version" >&2
fi

cd "$workspace"
export ROTARI_SCHEDULER_CONTAINER_TEST=1 \
    ROTARI_SCHEDULER_EXECUTOR="$executor" \
    SCHEDULER_CONTAINER="$container" \
    SCHEDULER_USER="$scheduler_user" \
    SCHEDULER_SETUP="$scheduler_setup" \
    SCHEDULER_STATE_DIR="$state_dir"
test_args=(./cmd/rotari -run '^TestSchedulerContainer' -count=1)
if [[ "$runner" == gotestsum ]]; then
    gotestsum -- "${test_args[@]}" "$@"
else
    go test "${test_args[@]}" -v "$@"
fi
