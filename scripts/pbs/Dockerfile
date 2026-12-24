# OpenPBS test image built from OpenPBS's source, following its INSTALL: one
# container runs PostgreSQL (PBS's data store) and the PBS server, scheduler,
# comm, and MoM, so qsub, qstat, qdel, and qsig answer as on a cluster.
#
# TAG is a tag of https://github.com/openpbs/openpbs. BASE is the Enterprise
# Linux image to build on. Both are required; ./versions holds them, and
# scripts/scheduler-image.sh and .github/workflows/scheduler-images.yml pass
# them. One stage: make install and pbs_postinstall install into the system
# the image runs on.
ARG BASE

FROM ${BASE}
ARG TAG
RUN test -n "$TAG" || { echo "set the build argument TAG" >&2; exit 1; }
# hwloc-devel and libedit-devel are in PowerTools on EL8 and CRB on EL9.
RUN . /etc/os-release \
    && dnf install -y dnf-plugins-core \
    && case "${VERSION_ID%%.*}" in \
        8) dnf config-manager --set-enabled powertools ;; \
        9) dnf config-manager --set-enabled crb ;; \
        *) echo "unsupported base: $PRETTY_NAME" >&2; exit 1 ;; \
       esac \
    && dnf install -y --setopt=install_weak_deps=False \
        autoconf automake expat-devel gcc gcc-c++ git hwloc-devel libedit-devel \
        libical-devel libtool libX11-devel libXext libXft libXt-devel make ncurses-devel \
        openssl-devel perl postgresql-contrib postgresql-devel python3-devel swig tcl-devel \
        tk-devel \
        expat libedit libical postgresql-server python3 tcl tk \
        diffutils findutils hostname procps-ng sudo which \
    && dnf clean all
RUN git -c advice.detachedHead=false clone --depth 1 --branch "$TAG" \
        https://github.com/openpbs/openpbs /src \
    && cd /src \
    && ./autogen.sh \
    && ./configure --prefix=/opt/pbs \
    && make -j"$(nproc)" \
    && make install \
    && cd / \
    && rm -rf /src
# pbs_postinstall writes /etc/pbs.conf, the init script, and the profile that
# puts the PBS commands on the login PATH; start-pbs.sh rewrites pbs.conf for
# the container's host name, and the first start initializes the data store.
RUN /opt/pbs/libexec/pbs_postinstall \
    && chmod 4755 /opt/pbs/sbin/pbs_iff /opt/pbs/sbin/pbs_rcp \
    && useradd -m testuser
COPY start-pbs.sh /usr/local/bin/start-pbs.sh
ENTRYPOINT ["/usr/local/bin/start-pbs.sh"]
