"""A Spark standalone cluster whose workers are rotari jobs."""

from __future__ import annotations

import json
import os
import pathlib
import re
import secrets
import shutil
import subprocess
import sys
import time
import urllib.request
from collections.abc import Mapping, Sequence
from typing import Any

from ._spark_worker import local_address, spark_class
from ._workers import WorkerCluster, check_count
from .client import Rotari

_OLDEST_SPARK = 4
_OLDEST_JAVA = 17
_START_TIMEOUT = 60
_STOP_TIMEOUT = 15
# The name for which the Web UI offers Spark's History Server.
_EVENTS = "spark-events"
_LOOPBACK = "127.0.0.1"


def _check_java() -> None:
    """Raise if Spark would not find a Java that it can use."""

    home = os.environ.get("JAVA_HOME")
    java = os.path.join(home, "bin", "java") if home else shutil.which("java")
    needed = f"spark_cluster needs Java {_OLDEST_JAVA} or later, here and for the jobs"
    try:
        if java is None:
            raise FileNotFoundError("no java on PATH, and JAVA_HOME is not set")
        shown = subprocess.run(
            [java, "-version"], capture_output=True, text=True, check=True
        ).stderr
    except (OSError, subprocess.CalledProcessError) as error:
        raise RuntimeError(f"{needed}: {error}") from error
    # Java 8 calls itself 1.8.
    version = re.search(r'version "(?:1\.)?(\d+)', shown)
    if version is None or int(version[1]) < _OLDEST_JAVA:
        first = shown.partition("\n")[0]
        raise RuntimeError(
            f"{needed}; {java} is: {first}. Set JAVA_HOME to the directory of a newer one."
        )


class SparkCluster(WorkerCluster):
    """Spark workers running as the jobs of one run, from ``Rotari.spark_cluster``.

    ``session()`` returns the ``SparkSession`` on them. ``run`` is the workers'
    ``Run``, and ``event_log_dir`` the directory of Spark's event logs. Leaving the
    ``with`` block, or ``close()``, ends the session and the workers.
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
        event_log_dir: str | os.PathLike[str] | None,
        options: Mapping[str, object],
    ) -> None:
        check_count("cores", cores)
        super().__init__(client, num_workers, worker_args, options)
        try:
            import pyspark
        except ImportError as error:
            raise ImportError("spark_cluster needs: pip install pyspark") from error
        if int(pyspark.__version__.split(".")[0]) < _OLDEST_SPARK:
            raise ImportError(
                f"spark_cluster needs PySpark {_OLDEST_SPARK} or later, "
                f"not {pyspark.__version__}"
            )
        self._context = pyspark.SparkContext
        self._refuse_running_spark()
        _check_java()

        self._session: Any = None
        self._master: subprocess.Popen[bytes] | None = None
        self._memory = memory
        self._host = host or local_address()
        self._key = secrets.token_hex(32)
        self.event_log_dir = pathlib.Path(
            client.cwd or ".", event_log_dir or _EVENTS
        ).absolute()
        self.event_log_dir.mkdir(parents=True, exist_ok=True)
        try:
            conf = self._save_secret(
                "spark.conf",
                "".join(f"{name} {value}\n" for name, value in self._security()),
            )
            self._url, self._web = self._start_master(conf)
            artifacts = options.get("artifact") or ()
            if isinstance(artifacts, (str, os.PathLike)):
                artifacts = (artifacts,)
            self._options = {
                **options,
                "artifact": [*artifacts, str(self.event_log_dir)],  # type: ignore[misc]
            }
            self._start_workers(
                [
                    *(sys.executable, "-m", "rotari._spark_worker"),
                    *(self._url, conf, self._page_file),
                    *("--cores", str(cores), "--memory", memory),
                    *worker_args,
                ]
            )
        except BaseException:
            self.close()
            raise

    def _refuse_running_spark(self) -> None:
        # Spark has one context in a process, which a session would silently reuse.
        if self._context._active_spark_context is not None:
            raise ValueError("Spark is already running here; stop its session first")

    def _security(self) -> list[tuple[str, str]]:
        return [
            ("spark.authenticate", "true"),
            ("spark.authenticate.secret", self._key),
            ("spark.network.crypto.enabled", "true"),
        ]

    def _start_master(self, conf: str) -> tuple[str, str]:
        """Start the master, and return its URL and that of its page."""

        log = self._directory / "master.log"
        with log.open("wb") as output:
            self._master = subprocess.Popen(
                [
                    *(sys.executable, "-m", "rotari._spark_worker", "--master"),
                    *(spark_class(), "org.apache.spark.deploy.master.Master"),
                    *("--host", self._host, "--port", "0", "--webui-port", "0"),
                    *("--properties-file", conf),
                ],
                # Closed by this process's end, however it ends.
                stdin=subprocess.PIPE,
                stdout=output,
                stderr=subprocess.STDOUT,
                # Spark's pages have no sign-in; the workers use ``--host``.
                env={**os.environ, "SPARK_LOCAL_IP": _LOOPBACK},
                # Ctrl-C is for the script, which then closes the cluster.
                start_new_session=True,
            )
        deadline = time.monotonic() + _START_TIMEOUT
        while True:
            text = log.read_text(encoding="utf-8", errors="replace")
            url = re.search(r"Starting Spark master at (spark://\S+)", text)
            page = re.search(r"'MasterUI' on port (\d+)", text)
            if url and page:
                # Spark serves the page over plain HTTP, here on loopback only.
                return url[1], f"http://{_LOOPBACK}:{page[1]}"  # NOSONAR
            if self._master.poll() is not None or time.monotonic() > deadline:
                raise RuntimeError(f"Spark's master did not start:\n{text[-2000:]}")
            time.sleep(0.1)

    def session(self, conf: Mapping[str, object] | None = None) -> Any:
        """Return the ``SparkSession`` on this cluster, made by the first call.

        ``conf`` are Spark's settings, such as
        ``{"spark.sql.shuffle.partitions": 64}``; only the first call takes them.
        """

        if self._closed or self.run is None:
            raise ValueError("the cluster is closed")
        if self._session is not None:
            if conf:
                raise ValueError("the session has started; use its own conf.set()")
            return self._session
        self._refuse_running_spark()
        from pyspark import SparkConf
        from pyspark.sql import SparkSession

        settings = {
            # The History Server's list shows the name.
            "spark.app.name": f"rotari {self.run.id}",
            "spark.driver.host": self._host,
            "spark.executor.memory": self._memory,
            "spark.eventLog.enabled": "true",
            "spark.eventLog.dir": self.event_log_dir.as_uri(),
            **{name: str(value) for name, value in (conf or {}).items()},
            "spark.master": self._url,
        }
        # The calls otherwise run with the first python3 on the jobs' PATH.
        os.environ.setdefault("PYSPARK_PYTHON", sys.executable)
        address = os.environ.get("SPARK_LOCAL_IP")
        os.environ["SPARK_LOCAL_IP"] = _LOOPBACK
        try:
            # Starting Java puts these in its arguments, which every user of the
            # host can read. The key therefore follows once Java runs.
            self._context._ensure_initialized(
                conf=SparkConf(loadDefaults=False).setAll(list(settings.items()))
            )
        finally:
            if address is None:
                del os.environ["SPARK_LOCAL_IP"]
            else:
                os.environ["SPARK_LOCAL_IP"] = address
        builder = SparkSession.builder
        for name, value in (*settings.items(), *self._security()):
            builder = builder.config(name, value)
        self._session = builder.getOrCreate()
        if self.dashboard_link:
            self._publish_page("Spark", self.dashboard_link)
        return self._session

    @property
    def dashboard_link(self) -> str:
        """The URL of Spark's page about the session, open to this host only."""

        link = self._session.sparkContext.uiWebUrl if self._session else None
        # Spark names the driver's address, but serves the page on loopback, over
        # plain HTTP.
        port = link.rpartition(":")[2] if link else ""
        return f"http://{_LOOPBACK}:{port}" if port else ""  # NOSONAR

    def _connected(self) -> int:
        direct = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with direct.open(f"{self._web}/json/", timeout=10) as answer:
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
                    self._master.wait(_STOP_TIMEOUT)
                except subprocess.TimeoutExpired:
                    self._master.kill()
                    self._master.wait()

    def __enter__(self) -> SparkCluster:
        return self

    def __repr__(self) -> str:
        run = self.run.id if self.run else None
        return f"SparkCluster({self._url!r}, run={run!r})"
