"""Run one Ray node as a job, and end it with the cluster.

A job runs ``python -m rotari._ray_worker ADDRESS TOKEN_FILE PAGE_FILE [RAY_START_ARG...]``.
``ray start`` alone goes on for a minute after the cluster has ended and then
fails, and leaves its files in the temporary directory.
"""

from __future__ import annotations

import contextlib
import os
import pathlib
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
from collections.abc import MutableMapping

from ._cluster_page import print_page

PROXY_EXCEPTIONS = "no_grpc_proxy"
_ANY_ADDRESS = "0.0.0.0/0,::/0"
_CHECK_INTERVAL = 2
# How often in a row the cluster's port must refuse before the cluster has ended.
_REFUSALS = 2
# How long the node may take to leave a cluster that goes on.
_STOP_TIMEOUT = 10
# Names the node's directory in the environment of all its processes.
_NODE_VARIABLE = "ROTARI_RAY_NODE"


def connect_directly(environ: MutableMapping[str, str]) -> None:
    """Keep Ray's connections between its nodes away from an HTTP proxy.

    Its gRPC library sends them, with the token, to the proxy of ``http_proxy``.
    Nodes are IP addresses, so connections to names still use the proxy.
    """

    # gRPC reads no_proxy only when its own variable is not set.
    others = environ.get(PROXY_EXCEPTIONS) or environ.get("no_proxy")
    environ[PROXY_EXCEPTIONS] = ",".join(filter(None, (others, _ANY_ADDRESS)))


def _accepts(host: str, port: int) -> bool | None:
    """Return whether the port accepts or refuses connections, or None if neither."""

    try:
        socket.create_connection((host, port), timeout=_CHECK_INTERVAL).close()
    except ConnectionRefusedError:
        return False
    except OSError:
        # Perhaps the network: Ray gives up by itself after a minute.
        return None
    return True


def _wait(node: subprocess.Popen[bytes], host: str, port: int) -> int:
    """Return the job's exit code once the node or the cluster has ended."""

    refusals = 0
    reached = False
    while refusals < _REFUSALS:
        with contextlib.suppress(subprocess.TimeoutExpired):
            # `ray start --block` ends only when something is wrong.
            return node.wait(_CHECK_INTERVAL) or 1
        accepted = _accepts(host, port)
        reached = reached or accepted is True
        refusals = refusals + 1 if accepted is False else 0
    message = "the Ray cluster has ended"
    if not reached:
        message = (
            f"could not connect to Ray's head at {host}:{port}: its script has ended, "
            "or needs another address of its host in ray_cluster(host=...)"
        )
    print(f"rotari: {message}", file=sys.stderr, flush=True)
    # There is nothing to leave: asked to end, it would wait for the head.
    node.kill()
    node.wait()
    return 0 if reached else 1


def _stop(node: subprocess.Popen[bytes]) -> None:
    if node.poll() is None:
        node.terminate()
        try:
            node.wait(_STOP_TIMEOUT)
        except subprocess.TimeoutExpired:
            node.kill()
            node.wait()


def _kill_rest(directory: str) -> None:
    """Kill what the node left running, where /proc shows it.

    Calls have process groups of their own, but the node's variable. Ray's agents
    are in this group, and may have written their titles over their variables.
    """

    marker = f"{_NODE_VARIABLE}={directory}".encode()
    group = os.getpgrp()
    for process in pathlib.Path("/proc").glob("[0-9]*"):
        with contextlib.suppress(OSError):
            pid = int(process.name)
            if marker in (process / "environ").read_bytes().split(b"\0") or (
                os.getpgid(pid) == group
                and (process / "comm").read_bytes().startswith(b"ray::")
            ):
                os.kill(pid, signal.SIGKILL)


def main() -> int:
    address, token_file, page_file, *arguments = sys.argv[1:]
    host, _, port = address.rpartition(":")
    environ = dict(os.environ)
    connect_directly(environ)
    environ.pop("RAY_AUTH_TOKEN", None)
    environ["RAY_AUTH_MODE"] = "token" if token_file else "disabled"
    if token_file:
        environ["RAY_AUTH_TOKEN_PATH"] = token_file

    def end(number: int, _: object) -> None:
        signal.signal(number, signal.SIG_IGN)
        raise SystemExit(128 + number)

    signal.signal(signal.SIGTERM, end)
    print_page(page_file)
    # Not TMPDIR, which can be too long for the sockets that Ray makes there. One
    # directory for each node, as others may use this host for Ray as well; mkdtemp
    # makes a new one that only this user can open.
    parent = environ.get("RAY_TMPDIR") or "/tmp"  # NOSONAR
    directory = tempfile.mkdtemp(prefix="rotari-ray-", dir=parent)
    environ[_NODE_VARIABLE] = directory
    try:
        # The arguments are the job's own command, and no shell reads them.
        node = subprocess.Popen(  # NOSONAR
            [
                *(sys.executable, "-m", "ray.scripts.scripts", "start", "--block"),
                *(f"--address={address}", f"--temp-dir={directory}"),
                *("--log-color=false", "--disable-usage-stats"),
                *arguments,
            ],
            env=environ,
        )
        try:
            return _wait(node, host.strip("[]"), int(port))
        finally:
            _stop(node)
            _kill_rest(directory)
    finally:
        # Processes that end just now may still write there.
        for _ in range(5):
            shutil.rmtree(directory, ignore_errors=True)
            if not os.path.exists(directory):
                break
            time.sleep(0.5)


if __name__ == "__main__":
    sys.exit(main())
