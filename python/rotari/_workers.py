"""What Dask's and Ray's clusters share: workers that are the jobs of one run."""

from __future__ import annotations

import pathlib
import shutil
import time
import uuid
from abc import ABC, abstractmethod
from collections.abc import Mapping, Sequence

from .client import Rotari, Run
from .handles import finished
from .results import outcomes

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

    def _start_workers(self, command: Sequence[str]) -> None:
        self._job = self._client.add(
            command,
            **{
                "job_name": f"{self._name}-worker",
                **self._options,
                "array": f"1-{self._num_workers}",
            },
        )
        self.run = self._client.run(async_=True)

    def _save_secret(self, name: str, text: str) -> str:
        """Write a file that only this user can read, and return its path."""

        self._directory.mkdir(parents=True, mode=0o700, exist_ok=True)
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

        Raise the first worker's error if all of them have ended, such as when
        their executor refused them, and ``TimeoutError`` after ``timeout``
        seconds.
        """

        if self.run is None or self._closed:
            raise ValueError("the cluster is closed")
        deadline = None if timeout is None else time.monotonic() + timeout
        pause = 0.1
        while (connected := self._connected()) < count:
            project = self.run._project()
            if finished(project, [self._job], self.run.id):
                for _, error in outcomes(project, [self._job], self.run, None)[0]:
                    if error is not None:
                        raise error
                raise RuntimeError("the workers have ended")
            if deadline is not None and time.monotonic() >= deadline:
                raise TimeoutError(f"{connected} of {count} workers are connected")
            time.sleep(pause)
            pause = min(pause * 1.5, 5)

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
                    summary = self.run.wait(timeout=_END_TIMEOUT)
                    if summary.get("timed_out"):
                        self.run.cancel(wait=True)
            finally:
                shutil.rmtree(self._directory, ignore_errors=True)

    def __exit__(self, *_: object) -> None:
        self.close()
