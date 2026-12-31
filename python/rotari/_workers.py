"""What Dask's, Ray's, and Spark's clusters share: workers that are the jobs of one run."""

from __future__ import annotations

import atexit
import contextlib
import functools
import os
import pathlib
import shutil
import time
import uuid
from abc import ABC, abstractmethod
from collections.abc import Mapping, Sequence

from ._cluster_page import page_line
from .client import JobError, Rotari, RotariError, Run
from .handles import discard_queued, items_of
from .results import item_outcomes

_REFUSED_OPTIONS = ("array", "matrix", "matrix_exclude", "dry_run")
# How long workers may take to end by themselves before their run is cancelled.
_END_TIMEOUT = 20


def check_count(option: str, number: object, least: int = 1) -> None:
    if isinstance(number, bool) or not isinstance(number, int):
        raise TypeError(f"{option} must be an integer")
    if number < least:
        raise ValueError(f"{option} must be at least {least}")


class WorkerCluster(ABC):
    """A framework's scheduler in this process, with rotari jobs as its workers.

    A subclass checks its own arguments, calls ``super().__init__``, starts the
    scheduler, and then calls ``_start_workers``. ``self._directory`` is where it
    may keep secrets for the workers until the cluster is closed.
    """

    _name: str

    def __init__(
        self,
        client: Rotari,
        num_workers: int,
        worker_args: Sequence[str],
        options: Mapping[str, object],
    ) -> None:
        check_count("num_workers", num_workers)
        if isinstance(worker_args, (str, bytes)):
            raise TypeError("worker_args must be a sequence of arguments")
        refused = [name for name in _REFUSED_OPTIONS if options.get(name)]
        if refused:
            raise TypeError(
                f"{self._name}_cluster does not support: {', '.join(refused)}"
            )
        if client.list_jobs():
            raise ValueError(
                "the project's queue has jobs, which would run with the workers; "
                "run or reset them first, or use another project"
            )
        self.run: Run | None = None
        self._client = client
        self._num_workers = num_workers
        self._options = options
        self._closed = False
        basedir = pathlib.Path(client.cwd or ".", str(client.info()["basedir"]))
        self._directory = basedir.absolute() / self._name / uuid.uuid4().hex
        self._remove_secrets = functools.partial(
            shutil.rmtree, self._directory, ignore_errors=True
        )

    def _start_workers(self, command: Sequence[str]) -> None:
        try:
            self._job = self._client.add(
                command,
                **{
                    "job_name": f"{self._name}-worker",
                    **self._options,
                    "array": f"1-{self._num_workers}",
                },
            )
            self.run = self._client.run(async_=True)
        except BaseException:
            discard_queued(self._client, command)
            raise

    @property
    def _page_file(self) -> str:
        """Where the workers read where the cluster's page is, once it is known."""

        return str(self._directory / "page")

    def _publish_page(self, name: str, address: str) -> None:
        """Have the workers print where the page is, which opens it from their logs."""

        # Whole at once, as the workers look for it.
        os.replace(
            self._save_secret("page.new", page_line(name, address)), self._page_file
        )

    def _save_secret(self, name: str, text: str) -> str:
        """Write a file that only this user can read, and return its path."""

        if not self._directory.exists():
            self._directory.mkdir(parents=True, mode=0o700)
            # For a script that ends without closing the cluster.
            atexit.register(self._remove_secrets)
        path = self._directory / name
        path.touch(mode=0o600)
        path.write_text(text, encoding="utf-8")
        return str(path)

    @abstractmethod
    def _connected(self) -> int:
        """Return how many workers are connected."""

    @abstractmethod
    def _stop(self) -> None:
        """Stop the scheduler, which makes the workers end."""

    def wait_for_workers(self, count: int = 1, timeout: float | None = None) -> None:
        """Wait until ``count`` workers are connected.

        Raise a worker's error if so many have ended that ``count`` are not left,
        such as when their executor refused them, and ``TimeoutError`` after
        ``timeout`` seconds.
        """

        if self.run is None or self._closed:
            raise ValueError("the cluster is closed")
        if count > self._num_workers:
            raise ValueError(f"the cluster has only {self._num_workers} workers")
        deadline = None if timeout is None else time.monotonic() + timeout
        pause = 0.1
        while (connected := self._connected()) < count:
            self._check_workers(count)
            if deadline is not None and time.monotonic() >= deadline:
                raise TimeoutError(f"{connected} of {count} workers are connected")
            time.sleep(pause)
            pause = min(pause * 1.5, 5)

    def _check_workers(self, count: int) -> None:
        """Raise if ``count`` workers can no longer connect."""

        assert self.run is not None
        project = self.run._project()
        shown = project._json_object("show", {"run_id": self.run.id})
        workers = items_of(shown, self._job)
        ended = [worker for worker in workers if worker.get("finished")]
        watched = shown.get("lifecycle") == "running"
        if watched and len(workers) - len(ended) >= count:
            return
        for worker in ended:
            for _, error in item_outcomes(project, shown, worker, self._job):
                if error is not None:
                    raise error
        if len(ended) < len(workers) and not watched:
            raise JobError(
                f"the workers' run {self.run.id} is {shown.get('lifecycle')}: rotari "
                "no longer starts or watches them"
            )
        raise RuntimeError(f"{len(ended)} of {len(workers)} workers have ended")

    def close(self) -> None:
        """End the workers, and cancel those that have not started."""

        if self._closed:
            return
        self._closed = True
        try:
            self._stop()
        finally:
            try:
                if self.run is not None:
                    try:
                        summary = self.run.wait(timeout=_END_TIMEOUT)
                    except BaseException:
                        # Interrupted; the run may have been cancelled already.
                        with contextlib.suppress(RotariError):
                            self.run.cancel()
                        raise
                    if summary.get("timed_out"):
                        self.run.cancel(wait=True)
            finally:
                self._remove_secrets()
                atexit.unregister(self._remove_secrets)

    def __exit__(self, *_: object) -> None:
        self.close()
