# Slurm test image built from Slurm's source. One container runs munged,
# MariaDB, slurmdbd, slurmctld, and slurmd on the host name slurmctl, so
# sbatch, squeue, sacct, scancel, and scontrol all answer as on a cluster.
#
# SLURM_TAG is a tag of https://github.com/SchedMD/slurm. BASE is the
# Enterprise Linux image to build on: Rocky Linux 8 or 9.
ARG BASE=rockylinux/rockylinux:9

FROM ${BASE} AS build
# The defaults are the newest Slurm tested; the Slurm example job of
# .github/workflows/examples.yml builds them, and the scheduler integration
# matrix names the same tag and base for its newest entry.
ARG SLURM_TAG=slurm-26-11-1-1
# munge-devel is in CRB on EL9 and PowerTools on EL8. EL9 has no
# mariadb-devel, only the connector, which provides mysql_config.
# Slurm 19.05 builds its HTML documentation with a script run as `python`,
# which EL8 does not provide; the script also runs under Python 3.
RUN . /etc/os-release \
    && dnf install -y dnf-plugins-core epel-release \
    && case "${VERSION_ID%%.*}" in \
        8) dnf config-manager --set-enabled powertools; mysql_devel=mariadb-devel ;; \
        9) dnf config-manager --set-enabled crb; mysql_devel=mariadb-connector-c-devel ;; \
        *) echo "unsupported base: $PRETTY_NAME" >&2; exit 1 ;; \
       esac \
    && dnf install -y --setopt=install_weak_deps=False \
        bzip2 diffutils gcc git make munge-devel "$mysql_devel" pam-devel perl python3 \
        readline-devel \
    && dnf clean all \
    && if ! command -v python >/dev/null; then ln -s /usr/bin/python3 /usr/local/bin/python; fi
RUN git -c advice.detachedHead=false clone --depth 1 --branch "$SLURM_TAG" \
        https://github.com/SchedMD/slurm /src
WORKDIR /src
RUN ./configure --prefix=/usr --libdir=/usr/lib64 --sysconfdir=/etc/slurm \
    && make -j"$(nproc)" \
    && make install DESTDIR=/out
# cgroup.conf turns cgroups off, which slurmd needs in the container where
# it would otherwise try them (26.11 does). Only releases whose cgroup.conf
# accepts CgroupPlugin=disabled get it: older ones reject the key or value,
# and 19.05, which has no such key, fails to parse the file at all.
COPY cgroup.conf /tmp/cgroup.conf
RUN if grep -F 'fBCgroupPlugin' doc/man/man5/cgroup.conf.5 | grep -q disabled; then \
        install -D -m 644 /tmp/cgroup.conf /out/etc/slurm/cgroup.conf; \
    fi
# Without the MySQL plugin slurmdbd cannot store accounting, and sacct, which
# rotari reads results from, would have nothing to report.
RUN test -e /out/usr/lib64/slurm/accounting_storage_mysql.so \
    || { echo "Slurm was built without accounting_storage/mysql; check mysql_config" >&2; exit 1; }

FROM ${BASE}
RUN dnf install -y epel-release \
    && dnf install -y --setopt=install_weak_deps=False \
        diffutils findutils hostname mariadb-connector-c mariadb-server munge pam perl \
        procps-ng python3 readline which \
    && dnf clean all
COPY --from=build /out/ /
RUN ldconfig \
    && useradd -m slurm \
    && useradd -m testuser \
    && mkdir -p /var/spool/slurmctld /var/spool/slurmd /var/log/slurm /run/munge \
    && chown slurm: /var/spool/slurmctld /var/log/slurm \
    && chown munge: /run/munge
COPY slurm.conf slurmdbd.conf /etc/slurm/
RUN chown slurm: /etc/slurm/slurmdbd.conf && chmod 600 /etc/slurm/slurmdbd.conf
COPY start-slurm.sh /usr/local/bin/start-slurm.sh
ENTRYPOINT ["/usr/local/bin/start-slurm.sh"]
