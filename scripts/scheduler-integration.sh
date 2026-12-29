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
usage: $0 slurm|pbs|sge|condor [GO_TEST_ARGS...]
       $0 lsf --accept-license LSF_PACKAGE [GO_TEST_ARGS...]
  --accept-license  accept the LSF license for the silent install
  LSF_DISTRIBUTION  file name of the LSF distribution archive, when the package has several
  SLURM_VERSION  label in scripts/slurm/versions to test (default: its first, newest)
  SLURM_IMAGE  Slurm image to use instead of the one scripts/scheduler-image.sh gives
  SCHEDULER_PYTHON_ARCHIVE  the Python archive, already downloaded, for a machine that cannot
  SCHEDULER_TEST_RUNNER  go (default) or gotestsum, which reads GOTESTSUM_FORMAT
EOF
}

executor=${1:-}
case "$executor" in
slurm | pbs | sge | condor)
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
for command in docker go curl sha256sum "$runner"; do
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
            if [[ "$executor" == pbs ]]; then
                docker exec "$container" sh -c 'for log in /var/spool/pbs/*_logs/*; do echo "== tail of $log"; tail -n 100 "$log"; done' >&2 || true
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

# The function job test needs a Python newer than the images have. This build
# is pinned by digest and runs on the glibc 2.17 of the oldest image, CentOS 7.
# The Python client goes into its site-packages, as an installation puts it.
install_python() {
    local version=3.12.16 release=20261215
    local sha256=482ab7e324d42b0701f9ae88a8a86e9591b84a9a89d69e91d760796474609aad
    local archive=${SCHEDULER_PYTHON_ARCHIVE:-}
    local url="https://github.com/astral-sh/python-build-standalone/releases/download/${release}/cpython-${version}%2B${release}-x86_64-unknown-linux-gnu-install_only_stripped.tar.gz"
    if [[ -n "$archive" ]]; then
        if ! echo "$sha256  $archive" | sha256sum --check --status; then
            echo "SCHEDULER_PYTHON_ARCHIVE=$archive is not the file from $url" >&2
            exit 1
        fi
    else
        archive="$work/python.tar.gz"
        curl --fail --silent --show-error --location --retry 5 --output "$archive" "$url" || return 1
        if ! echo "$sha256  $archive" | sha256sum --check --status; then
            echo "got something other than the Python archive from $url" >&2
            echo "($(wc -c <"$archive") bytes; a proxy or a network's sign-in page may have answered). It starts with:" >&2
            head -c 300 "$archive" | tr -cd '[:print:]\n' >&2
            echo >&2
            return 1
        fi
    fi
    tar -xzf "$archive" -C "$state_dir" || return 1
    cp -R "$workspace/python/rotari" "$state_dir/python/lib/python${version%.*}/site-packages/"
}
# The other tests run without it; the function job test then fails.
if ! install_python; then
    echo "continuing without Python: TestSchedulerContainerRunsPythonFunctions will fail" >&2
    echo "to run it, download the archive elsewhere and name it in SCHEDULER_PYTHON_ARCHIVE" >&2
    rm -rf "$state_dir/python"
fi

scheduler_setup=
version=
case "$executor" in
slurm)
    # The published image of SLURM_VERSION, pulled by digest, or built here
    # while that version is not published yet.
    image=${SLURM_IMAGE:-}
    if [[ -z "$image" ]]; then
        image=$("$workspace/scripts/scheduler-image.sh" slurm "${SLURM_VERSION:-}")
    fi
    docker run --detach --name "$container" --hostname slurmctl \
        --volume "$state_dir:/state" "$image" >/dev/null
    scheduler_user=root
    ready='sinfo --noheader --format=%T | grep -qx idle && sacctmgr --noheader --parsable2 list cluster format=cluster | grep -qx rotari'
    version='sinfo --version'
    ;;
pbs)
    # The published OpenPBS image, pulled by digest, or built here while it
    # is not published yet.
    image=$("$workspace/scripts/scheduler-image.sh" pbs)
    docker run --detach --name "$container" --cap-add SYS_RESOURCE \
        --volume "$state_dir:/state" "$image" >/dev/null
    scheduler_user=testuser
    ready="qstat -Bf >/dev/null && pbsnodes -a | grep -q 'state = free'"
    version='qstat --version'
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
condor)
    # HTCondor's own one-node image of the LTS release 26.0.3 (tag 26.0.3-el9).
    docker run --detach --name "$container" \
        --volume "$state_dir:/state" \
        htcondor/mini@sha256:ee5cc17cbde0a862ec3feb5d1f480a8145d660ee7ec8c66b35ea6a9f1bfc744a >/dev/null
    scheduler_user=submituser
    ready='condor_status -af State | grep -q . && condor_q >/dev/null'
    version='condor_version'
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
    if timeout 30 docker exec --user "$scheduler_user" "$container" sh -lc "${scheduler_setup:+$scheduler_setup; }$ready" >/dev/null 2>&1; then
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
