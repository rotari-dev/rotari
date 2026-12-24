#!/bin/bash
# Points PBS at the container's host name, starts it (the first start
# initializes PBS_HOME and the data store for that host and creates its node),
# waits until the node is free, and keeps the container running. A start that
# fails stops the container with the PBS logs on stderr.
set -euo pipefail

fail() {
    echo "start-pbs.sh: $*" >&2
    for log in /var/spool/pbs/server_logs/* /var/spool/pbs/mom_logs/* \
        /var/spool/pbs/sched_logs/* /var/spool/pbs/comm_logs/* \
        /var/spool/pbs/datastore/pg_log/*; do
        if [[ -s "$log" ]]; then
            echo "== $log" >&2
            tail -n 50 "$log" >&2
        fi
    done
    exit 1
}

# wait_for SECONDS DESCRIPTION COMMAND runs the shell COMMAND, each try
# limited to 10 seconds, until it succeeds or SECONDS have passed, and then
# shows the last try's output.
wait_for() {
    local seconds=$1 description=$2 command=$3 output
    local deadline=$((SECONDS + seconds))
    while :; do
        if output=$(timeout 10 bash -c "$command" 2>&1); then
            return 0
        fi
        if ((SECONDS >= deadline)); then
            fail "$description did not come up within ${seconds}s; last try of '$command': $output"
        fi
        sleep 1
    done
}

host=$(hostname -s)
cat >/etc/pbs.conf <<CONF
PBS_EXEC=/opt/pbs
PBS_SERVER=$host
PBS_START_SERVER=1
PBS_START_SCHED=1
PBS_START_COMM=1
PBS_START_MOM=1
PBS_HOME=/var/spool/pbs
PBS_CORE_LIMIT=unlimited
CONF

/etc/init.d/pbs start || fail "pbs start failed"
# Not /etc/profile.d/pbs.sh: it reads MANPATH unset, which set -u refuses.
export PATH=/opt/pbs/bin:/opt/pbs/sbin:$PATH
wait_for 120 "the PBS server and node $host" \
    "qstat -Bf >/dev/null && pbsnodes -a | grep -q 'state = free'"

echo "OpenPBS $(qstat --version | sed 's/^.* = //') started on $host" >&2
exec sleep infinity
