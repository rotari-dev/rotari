"""A Spark standalone cluster whose workers are rotari jobs."""

from __future__ import annotations

import json
import os
import pathlib
import re
import secrets
import socket
import subprocess
import sys
import time
import urllib.request
from collections.abc import Mapping, Sequence
from typing import Any

from ._spark_worker import spark_class
from ._workers import WorkerCluster, check_count
from .client import Rotari

_START_TIMEOUT = 60
EVENTS = "spark-events"


def _own_address() -> str:
    """Return the address of this host that others most likely reach."""

    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as probe:
        try:
            # Connecting a datagram socket sends nothing.
            probe.connect(("192.0.2.1", 9))
        except OSError:
            return "127.0.0.1"
        return str(probe.getsockname()[0])


class SparkCluster(WorkerCluster):
    """Spark workers running as the jobs of one run, from ``Rotari.spark_cluster``.

    ``session()`` returns the ``SparkSession`` connected to them. ``run`` is the
    workers' ``Run``. Leaving the ``with`` block, or ``close()``, ends them.
    """

    _name = "spark"

    def __init__(
        self,
        client: Rotari,
        num_workers: int,
        cores: int,
        memory: str,
        worker_args: Sequence[str],
        host: str | None,
        options: Mapping[str, object],
    ) -> None:
        check_count("cores", cores)
        super().__init__(client, num_workers, worker_args, options)
        try:
            import pyspark  # noqa: F401
        except ImportError as error:
            raise ImportError("spark_cluster needs: pip install pyspark") from error

        self._session: Any = None
        self._master: subprocess.Popen[bytes] | None = None
        self._memory = memory
        self._host = host or _own_address()
        # In the directory of the jobs, where the Web UI may show it afterwards.
        self.events = pathlib.Path(client.cwd or ".").absolute() / EVENTS
        self.events.mkdir(exist_ok=True)
        try:
            self._conf = self._save_secret(
                "spark.conf",
                "spark.authenticate true\n"
                f"spark.authenticate.secret {secrets.token_hex(32)}\n"
                "spark.network.crypto.enabled true\n"
                "spark.ui.killEnabled false\n",
            )
            self._url, self._web = self._start_master()
            artifacts = options.get("artifact") or []
            if isinstance(artifacts, str):
                artifacts = [artifacts]
            self._options = {
                **options,
                "artifact": [*artifacts, str(self.events)],  # type: ignore[misc]
            }
            self._start_workers(
                [
                    *(sys.executable, "-m", "rotari._spark_worker"),
                    *(self._url, self._conf, f"--cores={cores}", f"--memory={memory}"),
                    *worker_args,
                ]
            )
        except BaseException:
            self.close()
            raise

    def _start_master(self) -> tuple[str, str]:
        log = self._directory / "master.log"
        with log.open("wb") as output:
            self._master = subprocess.Popen(
                [
                    *(sys.executable, "-m", "rotari._spark_worker", "--master"),
                    *(spark_class(), "org.apache.spark.deploy.master.Master"),
                    *("--host", self._host, "--port", "0", "--webui-port", "0"),
                    *("--properties-file", self._conf),
                ],
                stdin=subprocess.PIPE,
                stdout=output,
                stderr=subprocess.STDOUT,
                # Ctrl-C is for the script, which then closes the cluster.
                start_new_session=True,
            )
        deadline = time.monotonic() + _START_TIMEOUT
        while True:
            text = log.read_text(encoding="utf-8", errors="replace")
            url = re.search(r"Starting Spark master at (spark://\S+)", text)
            web = re.search(r"'MasterUI' on port (\d+)|MasterWebUI.*:(\d+)", text)
            if url and web:
                return url[1], f"http://{self._host}:{web[1] or web[2]}"
            if self._master.poll() is not None or time.monotonic() > deadline:
                raise RuntimeError(f"Spark's master did not start:\n{text[-2000:]}")
            time.sleep(0.1)

    def session(self, **conf: object) -> Any:
        """Return the ``SparkSession`` on this cluster, made on the first call.

        ``conf`` are Spark's settings, with ``__`` for the dots in their names.
        """

        if self._session is not None:
            return self._session
        from pyspark.sql import SparkSession

        builder = SparkSession.builder.master(self._url)
        settings = {
            "spark.driver.host": self._host,
            "spark.executor.memory": self._memory,
            "spark.eventLog.enabled": "true",
            "spark.eventLog.dir": self.events.as_uri(),
            **{name.replace("__", "."): str(value) for name, value in conf.items()},
        }
        for name, value in settings.items():
            builder = builder.config(name, value)
        # Otherwise the calls run with the first python3 of the jobs' PATH.
        os.environ.setdefault("PYSPARK_PYTHON", sys.executable)
        # PySpark passes the builder's settings as arguments, which every user of
        # the host can read; the key goes through a file.
        before = os.environ.get("PYSPARK_SUBMIT_ARGS")
        os.environ["PYSPARK_SUBMIT_ARGS"] = (
            f"--properties-file {self._conf} {before or 'pyspark-shell'}"
        )
        try:
            self._session = builder.getOrCreate()
        finally:
            if before is None:
                del os.environ["PYSPARK_SUBMIT_ARGS"]
            else:
                os.environ["PYSPARK_SUBMIT_ARGS"] = before
        return self._session

    def _connected(self) -> int:
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(f"{self._web}/json/", timeout=10) as answer:
            return int(json.load(answer)["aliveworkers"])

    def _stop(self) -> None:
        try:
            if self._session is not None:
                self._session.stop()
        finally:
            if self._master is not None:
                assert self._master.stdin is not None
                self._master.stdin.close()
                try:
                    self._master.wait(15)
                except subprocess.TimeoutExpired:
                    self._master.kill()

    def __enter__(self) -> SparkCluster:
        return self

    def __repr__(self) -> str:
        run = self.run.id if self.run else None
        return f"SparkCluster({getattr(self, '_url', None)!r}, run={run!r})"
