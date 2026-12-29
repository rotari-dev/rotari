"""A Dask cluster whose workers are rotari jobs."""

from __future__ import annotations

import json
import os
import sys
from collections.abc import Mapping, Sequence
from typing import TYPE_CHECKING

from ._workers import WorkerCluster, check_count
from .client import Rotari

if TYPE_CHECKING:
    from distributed import Client

# Workers that have lost or never found the scheduler end after this long.
_DEATH_TIMEOUT = 60


class DaskCluster(WorkerCluster):
    """Dask workers running as the jobs of one run, from ``Rotari.dask_cluster``.

    ``get_client()`` returns a ``distributed.Client``. ``run`` is the workers'
    ``Run``. Leaving the ``with`` block, or ``close()``, ends the workers.
    """

    _name = "dask"

    def __init__(
        self,
        client: Rotari,
        num_workers: int,
        num_threads: int,
        worker_args: Sequence[str],
        host: str | None,
        security: bool,
        options: Mapping[str, object],
    ) -> None:
        check_count("num_threads", num_threads)
        if not isinstance(security, bool):
            raise TypeError("security must be True or False")
        super().__init__(client, num_workers, worker_args, options)
        try:
            from distributed import LocalCluster
            from distributed.security import Security

            keys = Security.temporary() if security else None
        except ImportError as error:
            raise ImportError(
                "dask_cluster needs: pip install distributed cryptography"
            ) from error

        # Only the scheduler; the jobs are its workers. Anyone may reach its port,
        # but with security only holders of the key can use it. The dashboard has
        # no such check.
        self._dask = LocalCluster(
            n_workers=0,
            host=host or "0.0.0.0",
            protocol="tls://" if security else "tcp://",
            security=keys,
            dashboard_address="127.0.0.1:0",
        )
        try:
            search_path = json.dumps([os.path.abspath(path) for path in sys.path])
            # Without Dask's nanny, a parent that restarts the worker: rotari watches
            # the job, and with it Dask 2026.11 loses TLS connections on some Pythons
            # and fails when it is closed while starting.
            self._start_workers(
                [
                    *(sys.executable, "-m", "rotari._dask_worker"),
                    self._save_secret("sys-path.json", search_path),
                    self._dask.scheduler_address,
                    *("--nworkers", "1", "--nthreads", str(num_threads), "--no-nanny"),
                    *("--no-dashboard", "--death-timeout", str(_DEATH_TIMEOUT)),
                    *(self._save_keys(keys) if keys else ()),
                    *worker_args,
                ]
            )
        except BaseException:
            self.close()
            raise

    def _save_keys(self, keys: object) -> list[str]:
        arguments = []
        for option, attribute in (
            ("ca-file", "tls_ca_file"),
            ("cert", "tls_worker_cert"),
            ("key", "tls_worker_key"),
        ):
            path = self._save_secret(f"{option}.pem", getattr(keys, attribute))
            arguments += [f"--tls-{option}", path]
        return arguments

    @property
    def dashboard_link(self) -> str:
        """The URL of Dask's dashboard, open to this host only."""

        port = self._dask.scheduler_info["services"].get("dashboard")
        return f"http://127.0.0.1:{port}/status" if port else ""

    def get_client(self) -> Client:
        """Return a ``distributed.Client`` of the cluster."""

        return self._dask.get_client()

    def _connected(self) -> int:
        return len(self._dask.scheduler.workers)

    def _stop(self) -> None:
        self._dask.close()

    def __enter__(self) -> DaskCluster:
        return self

    def __repr__(self) -> str:
        run = self.run.id if self.run else None
        return f"DaskCluster({self._dask.scheduler_address!r}, run={run!r})"
