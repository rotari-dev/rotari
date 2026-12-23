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

# wait_for SECONDS DESCRIPTION COMMAND...
wait_for() {
    local seconds=$1 description=$2
    shift 2
    for ((i = 0; i < seconds; i++)); do
        if "$@" >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    fail "$description did not come up within ${seconds}s"
}

munge_works() { munge -n | unmunge; }
# scontrol ping prints DOWN for a controller it cannot reach.
controller_up() { scontrol ping | grep -q UP; }

# slurm.conf names slurmctl as the controller and as the node.
if [[ "$(hostname -s)" != slurmctl ]]; then
    echo "start-slurm.sh: the host name is $(hostname -s); run the container with --hostname slurmctl" >&2
    exit 1
fi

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
wait_for 30 munged munge_works

mkdir -p /run/mariadb /var/log/mariadb && chown mysql: /run/mariadb /var/log/mariadb
if [[ ! -d /var/lib/mysql/mysql ]]; then
    mysql_install_db --user=mysql --datadir=/var/lib/mysql >/dev/null
fi
mysqld=/usr/libexec/mariadbd
[[ -x "$mysqld" ]] || mysqld=/usr/libexec/mysqld
"$mysqld" --user=mysql --datadir=/var/lib/mysql >>/var/log/mariadb/mariadb.log 2>&1 &
wait_for 60 MariaDB mysqladmin ping
mysql -u root <<'SQL'
CREATE USER IF NOT EXISTS 'slurm'@'localhost' IDENTIFIED BY 'slurm';
GRANT ALL ON slurm_acct_db.* TO 'slurm'@'localhost';
SQL

slurmdbd || fail "slurmdbd failed to start"
wait_for 60 slurmdbd sacctmgr --noheader list cluster
if ! sacctmgr --noheader --parsable2 list cluster format=cluster | grep -qx rotari; then
    sacctmgr --immediate add cluster rotari >/dev/null || fail "sacctmgr could not add the cluster"
fi

# Describe the node as slurmd sees this machine. The included file must
# exist before slurmd -C, in case it reads slurm.conf.
echo "NodeName=slurmctl" >/etc/slurm/nodes.conf
node=$(slurmd -C | head -n 1) || fail "slurmd -C failed"
[[ "$node" == NodeName=slurmctl\ * ]] || fail "unexpected slurmd -C output: $node"
echo "$node" >/etc/slurm/nodes.conf

slurmctld || fail "slurmctld failed to start"
wait_for 60 slurmctld controller_up
slurmd || fail "slurmd failed to start"

echo "Slurm $(sinfo --version | awk '{print $2}') started" >&2
exec sleep infinity
