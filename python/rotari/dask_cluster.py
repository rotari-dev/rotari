"""A Dask cluster whose workers are rotari jobs."""

from __future__ import annotations

import json
import os
import sys
from collections.abc import Generator, Mapping, Sequence
from typing import TYPE_CHECKING, Any

from ._workers import WorkerCluster, check_count
from .client import Rotari

if TYPE_CHECKING:
    from distributed import Client

# Workers that have lost or never found the scheduler end after this long.
_DEATH_TIMEOUT = 60


class DaskCluster(WorkerCluster):
    """Dask workers running as the jobs of one run, from ``Rotari.dask_cluster``.

    Give it to ``distributed.Client``, as one of Dask's own clusters. ``run`` is the
    workers' ``Run``. Leaving the ``with`` block, or ``close()``, ends the workers.
    """

    _name = "dask"

    def __init__(
        self,
        client: Rotari,
        n_workers: int,
        threads_per_worker: int,
        worker_args: Sequence[str],
        host: str | None,
        security: bool,
        options: Mapping[str, object],
    ) -> None:
        check_count("n_workers", n_workers)
        check_count("threads_per_worker", threads_per_worker)
        if not isinstance(security, bool):
            raise TypeError("security must be True or False")
        super().__init__(client, n_workers, worker_args, options)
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
            if self.dashboard_link:
                self._publish_page("Dask", self.dashboard_link)
            search_path = json.dumps([os.path.abspath(path) for path in sys.path])
            # Without Dask's nanny, a parent that restarts the worker: rotari watches
            # the job, and with it Dask 2026.11 loses TLS connections on some Pythons
            # and fails when it is closed while starting.
            self._start_workers(
                [
                    *(sys.executable, "-m", "rotari._dask_worker"),
                    self._save_secret("sys-path.json", search_path),
                    self._page_file,
                    self._dask.scheduler_address,
                    *("--nworkers", "1", "--nthreads", str(threads_per_worker)),
                    "--no-nanny",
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
        """Return the current ``distributed.Client`` of the cluster, or a new one."""

        from distributed import Client

        while True:
            try:
                current = Client.current()
            except KeyError:
                # A client was garbage-collected while current() looked through
                # them. It is gone from the list now, so ask again.
                continue
            except ValueError:
                return Client(self)
            return current if current.cluster is self else Client(self)

    def wait_for_workers(
        self, n_workers: int = 1, timeout: float | None = None
    ) -> None:
        """Wait until ``n_workers`` workers are connected.

        Raise a worker's error if so many have ended that ``n_workers`` are not left,
        such as when their executor refused them, and ``TimeoutError`` after
        ``timeout`` seconds.
        """

        super().wait_for_workers(n_workers, timeout)

    def close(self) -> Any:
        """End the workers, and cancel those that have not started."""

        if self._dask.asynchronous:
            # Client.shutdown() awaits this in Dask's event loop, which must not be
            # blocked. The workers end with the scheduler; the rest is left to the
            # end of the with block.
            return self._dask.close()
        return super().close()

    # What distributed.Client uses of a cluster, beside the methods above.

    @property
    def scheduler_address(self) -> str:
        """The address of Dask's scheduler."""

        return self._dask.scheduler_address

    @property
    def scheduler(self) -> Any:
        """Dask's scheduler, which runs in this process."""

        return self._dask.scheduler

    @property
    def security(self) -> Any:
        """The keys of the connections, a ``distributed.security.Security``."""

        return self._dask.security

    @property
    def status(self) -> Any:
        """The scheduler's ``distributed.Status``."""

        return self._dask.status

    @property
    def loop(self) -> Any:
        """The event loop of Dask's scheduler."""

        return self._dask.loop

    def __await__(self) -> Generator[Any, Any, Any]:
        return self._dask.__await__()

    def _repr_html_(self) -> str:
        return self._dask._repr_html_()

    def _connected(self) -> int:
        return len(self.scheduler.workers)

    def _stop(self) -> None:
        self._dask.close()

    def __enter__(self) -> DaskCluster:
        return self

    def __repr__(self) -> str:
        run = self.run.id if self.run else None
        return f"DaskCluster({self.scheduler_address!r}, run={run!r})"
