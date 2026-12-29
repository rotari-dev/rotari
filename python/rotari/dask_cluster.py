"""A Dask cluster whose workers are rotari jobs."""

from __future__ import annotations

import pathlib
import shutil
import sys
import time
import uuid
from collections.abc import Mapping, Sequence
from typing import TYPE_CHECKING

from .client import Rotari, Run
from .handles import finished
from .results import outcomes

if TYPE_CHECKING:
    from distributed import Client

_REFUSED_OPTIONS = ("array", "matrix", "matrix_exclude", "dry_run")
# Workers that have lost or never found the scheduler end after this long.
_DEATH_TIMEOUT = 60
# How long workers may take to end by themselves before their run is cancelled.
_END_TIMEOUT = 20


class DaskCluster:
    """Dask workers running as the jobs of one run, from ``Rotari.dask_cluster``.

    ``get_client()`` returns a ``distributed.Client``. ``run`` is the workers'
    ``Run``. Leaving the ``with`` block, or ``close()``, ends the workers.
    """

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
        for option, number in (
            ("num_workers", num_workers),
            ("num_threads", num_threads),
        ):
            if isinstance(number, bool) or not isinstance(number, int):
                raise TypeError(f"{option} must be an integer")
            if number < 1:
                raise ValueError(f"{option} must be at least 1")
        if isinstance(worker_args, (str, bytes)):
            raise TypeError("worker_args must be a sequence of arguments")
        if not isinstance(security, bool):
            raise TypeError("security must be True or False")
        refused = [name for name in _REFUSED_OPTIONS if options.get(name)]
        if refused:
            raise TypeError(f"dask_cluster does not support: {', '.join(refused)}")
        if client.list_jobs():
            raise ValueError(
                "the project's queue has jobs, which would run with the workers; "
                "run or reset them first, or use another project"
            )
        try:
            from distributed import LocalCluster
            from distributed.security import Security

            keys = Security.temporary() if security else None
        except ImportError as error:
            raise ImportError(
                "dask_cluster needs: pip install distributed cryptography"
            ) from error

        self.run: Run | None = None
        self._closed = False
        basedir = pathlib.Path(client.cwd or ".", str(client.info()["basedir"]))
        self._directory = basedir.absolute() / "dask" / uuid.uuid4().hex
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
            # Without Dask's nanny, a parent that restarts the worker: rotari watches
            # the job, and with it Dask 2026.11 loses TLS connections on some Pythons
            # and fails when it is closed while starting.
            command = [
                *(sys.executable, "-m", "distributed.cli.dask_worker"),
                self._dask.scheduler_address,
                *("--nworkers", "1", "--nthreads", str(num_threads)),
                *("--death-timeout", str(_DEATH_TIMEOUT), "--no-nanny"),
                "--no-dashboard",
                *(self._save_keys(keys) if keys else ()),
                *worker_args,
            ]
            self._job = client.add(
                command,
                **{
                    "job_name": "dask-worker",
                    **options,
                    "array": f"1-{num_workers}",
                },
            )
            self.run = client.run(async_=True)
        except BaseException:
            self.close()
            raise

    def _save_keys(self, keys: object) -> list[str]:
        self._directory.mkdir(parents=True, mode=0o700)
        arguments = []
        for option, attribute in (
            ("ca-file", "tls_ca_file"),
            ("cert", "tls_worker_cert"),
            ("key", "tls_worker_key"),
        ):
            path = self._directory / f"{option}.pem"
            path.touch(mode=0o600)
            path.write_text(getattr(keys, attribute), encoding="utf-8")
            arguments += [f"--tls-{option}", str(path)]
        return arguments

    @property
    def dashboard_link(self) -> str:
        """The URL of Dask's dashboard, open to this host only."""

        port = self._dask.scheduler_info["services"].get("dashboard")
        return f"http://127.0.0.1:{port}/status" if port else ""

    def get_client(self) -> Client:
        """Return a ``distributed.Client`` of the cluster."""

        return self._dask.get_client()

    def wait_for_workers(self, count: int = 1, timeout: float | None = None) -> None:
        """Wait until ``count`` workers are connected.

        Raise the first worker's error if all of them have ended, such as when
        their executor refused them, and ``TimeoutError`` after ``timeout``
        seconds.
        """

        if self.run is None or self._closed:
            raise ValueError("the cluster is closed")
        deadline = None if timeout is None else time.monotonic() + timeout
        pause = 0.1
        while len(self._dask.scheduler.workers) < count:
            if finished(self.run._project(), [self._job], self.run.id):
                for _, error in outcomes(
                    self.run._project(), [self._job], self.run, None
                )[0]:
                    if error is not None:
                        raise error
                raise RuntimeError("the workers have ended")
            if deadline is not None and time.monotonic() >= deadline:
                connected = len(self._dask.scheduler.workers)
                raise TimeoutError(f"{connected} of {count} workers are connected")
            time.sleep(pause)
            pause = min(pause * 1.5, 5)

    def close(self) -> None:
        """End the workers, and cancel those that have not started."""

        if self._closed:
            return
        self._closed = True
        try:
            self._dask.close()
            if self.run is not None:
                summary = self.run.wait(timeout=_END_TIMEOUT)
                if summary.get("timed_out"):
                    self.run.cancel(wait=True)
        finally:
            shutil.rmtree(self._directory, ignore_errors=True)

    def __enter__(self) -> DaskCluster:
        return self

    def __exit__(self, *_: object) -> None:
        self.close()

    def __repr__(self) -> str:
        run = self.run.id if self.run else None
        return f"DaskCluster({self._dask.scheduler_address!r}, run={run!r})"
