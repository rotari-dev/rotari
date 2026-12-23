#!/bin/bash
# Starts munged, MariaDB, slurmdbd, slurmctld, and slurmd in the order each
# needs the one before, then keeps the container running. A daemon that does
# not come up stops the container with its log on stderr.
set -euo pipefail

fail() {
    echo "start-slurm.sh: $*" >&2
    for log in /var/log/mariadb/mariadb.log /var/log/slurm/slurmdbd.log \
        /var/log/slurm/slurmctld.log /var/log/slurm/slurmd.log; do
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

# slurm.conf names slurmctl as the controller and as the node.
if [[ "$(hostname -s)" != slurmctl ]]; then
    echo "start-slurm.sh: the host name is $(hostname -s); run the container with --hostname slurmctl" >&2
    exit 1
fi

# Every Slurm command reads slurm.conf, which includes the node line written
# below from slurmd -C; until then, a node with no resources stands in.
echo "NodeName=slurmctl" >/etc/slurm/nodes.conf

# A new key per container.
if command -v mungekey >/dev/null 2>&1; then
    mungekey --create --force
else
    create-munge-key -f
fi
chown munge: /etc/munge/munge.key
chmod 400 /etc/munge/munge.key
mkdir -p /run/munge && chown munge: /run/munge
runuser -u munge -- /usr/sbin/munged
wait_for 30 munged 'munge -n | unmunge'

mkdir -p /run/mariadb /var/log/mariadb && chown mysql: /run/mariadb /var/log/mariadb
if [[ ! -d /var/lib/mysql/mysql ]]; then
    mysql_install_db --user=mysql --datadir=/var/lib/mysql >/dev/null
fi
mysqld=/usr/libexec/mariadbd
[[ -x "$mysqld" ]] || mysqld=/usr/libexec/mysqld
"$mysqld" --user=mysql --datadir=/var/lib/mysql >>/var/log/mariadb/mariadb.log 2>&1 &
wait_for 60 MariaDB 'mysqladmin ping'
mysql -u root <<'SQL'
CREATE USER IF NOT EXISTS 'slurm'@'localhost' IDENTIFIED BY 'slurm';
GRANT ALL ON slurm_acct_db.* TO 'slurm'@'localhost';
SQL

slurmdbd || fail "slurmdbd failed to start"
wait_for 60 slurmdbd 'sacctmgr --noheader list cluster'
if ! timeout 30 sacctmgr --noheader --parsable2 list cluster format=cluster | grep -qx rotari; then
    timeout 30 sacctmgr --immediate add cluster rotari >/dev/null || fail "sacctmgr could not add the cluster"
fi

# Describe the node as slurmd sees this machine.
node=$(timeout 30 slurmd -C | head -n 1) || fail "slurmd -C failed"
[[ "$node" == NodeName=slurmctl\ * ]] || fail "unexpected slurmd -C output: $node"
echo "$node" >/etc/slurm/nodes.conf

slurmctld || fail "slurmctld failed to start"
# scontrol ping prints DOWN for a controller it cannot reach.
wait_for 60 slurmctld 'scontrol ping | grep -q UP'
slurmd || fail "slurmd failed to start"
wait_for 60 slurmd 'sinfo --noheader --format=%T | grep -qx idle'

echo "Slurm $(sinfo --version | awk '{print $2}') started" >&2
exec sleep infinity
