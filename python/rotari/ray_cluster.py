"""A Ray cluster whose nodes are rotari jobs."""

from __future__ import annotations

import os
import pathlib
import sys
from collections.abc import Mapping, Sequence

from ._ray_worker import PROXY_EXCEPTIONS, connect_directly
from ._workers import WorkerCluster, check_count
from .client import Rotari

# Earlier versions let anyone in unless told otherwise.
_OLDEST_RAY = (2, 61)


def _read_token() -> str:
    """Return the token that Ray uses in this process, found in Ray's order."""

    if token := os.environ.get("RAY_AUTH_TOKEN"):
        return token
    path = os.environ.get("RAY_AUTH_TOKEN_PATH") or "~/.ray/auth_token"
    return pathlib.Path(path).expanduser().read_text(encoding="utf-8")


class RayCluster(WorkerCluster):
    """Ray nodes running as the jobs of one run, from ``Rotari.ray_cluster``.

    Use ``ray`` as usual while it is open: this process is connected. ``run`` is
    the nodes' ``Run``. Leaving the ``with`` block, or ``close()``, ends them.
    """

    _name = "ray"

    def __init__(
        self,
        client: Rotari,
        num_workers: int,
        num_cpus: int,
        num_gpus: int,
        worker_args: Sequence[str],
        host: str | None,
        options: Mapping[str, object],
    ) -> None:
        check_count("num_cpus", num_cpus)
        check_count("num_gpus", num_gpus, least=0)
        super().__init__(client, num_workers, worker_args, options)
        try:
            import ray
        except ImportError as error:
            raise ImportError(
                "ray_cluster needs: pip install 'ray[default]'"
            ) from error
        if tuple(int(part) for part in ray.__version__.split(".")[:2]) < _OLDEST_RAY:
            oldest = ".".join(map(str, _OLDEST_RAY))
            raise ImportError(
                f"ray_cluster needs Ray {oldest} or later, not {ray.__version__}"
            )
        if ray.is_initialized():
            raise ValueError("Ray is already running here; call ray.shutdown() first")

        self._ray = ray
        self._proxy_exceptions = os.environ.get(PROXY_EXCEPTIONS)
        connect_directly(os.environ)
        try:
            # Only the head; the jobs do the work. Its ports are open to anyone who
            # has the token.
            context = ray.init(
                # Not RAY_ADDRESS's cluster.
                address="local",
                num_cpus=0,
                num_gpus=0,
                dashboard_host="127.0.0.1",
                _node_ip_address=host or ray.util.get_node_ip_address(),
            )
            self._address = context.address_info["gcs_address"]
            self._head = context.address_info["node_id"]
            self._dashboard = context.dashboard_url
            disabled = os.environ.get("RAY_AUTH_MODE", "token") == "disabled"
            token = "" if disabled else self._save_secret("token", _read_token())
            if self.dashboard_link:
                self._publish_page("Ray", self.dashboard_link)
            self._start_workers(
                [
                    *(sys.executable, "-m", "rotari._ray_worker"),
                    *(self._address, token, self._page_file),
                    *(f"--num-cpus={num_cpus}", f"--num-gpus={num_gpus}"),
                    *worker_args,
                ]
            )
        except BaseException:
            self.close()
            raise

    @property
    def dashboard_link(self) -> str:
        """The URL of Ray's dashboard, open to this host only."""

        # Ray serves it over plain HTTP, here on 127.0.0.1.
        return f"http://{self._dashboard}" if self._dashboard else ""  # NOSONAR

    def _connected(self) -> int:
        return sum(
            node["Alive"] and node["NodeID"] != self._head for node in self._ray.nodes()
        )

    def _stop(self) -> None:
        try:
            self._ray.shutdown()
        finally:
            if self._proxy_exceptions is None:
                os.environ.pop(PROXY_EXCEPTIONS, None)
            else:
                os.environ[PROXY_EXCEPTIONS] = self._proxy_exceptions

    def __enter__(self) -> RayCluster:
        return self

    def __repr__(self) -> str:
        run = self.run.id if self.run else None
        return f"RayCluster({self._address!r}, run={run!r})"
