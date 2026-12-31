"""Run one Spark worker as a job, and end it with the cluster.

A job runs ``python -m rotari._spark_worker URL PROPERTIES_FILE [WORKER_ARG...]``.
Spark's worker alone goes on for minutes after the master has ended, and writes
the output of the calls to files of its own; here it becomes the job's output.
"""

from __future__ import annotations

import os
import pathlib
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time

_CHECK_INTERVAL = 1
_REFUSALS = 2
_STOP_TIMEOUT = 10


def spark_class() -> str:
    """Return the program that starts Spark's own classes."""

    if home := os.environ.get("SPARK_HOME"):
        return os.path.join(home, "bin", "spark-class")
    import pyspark

    return os.path.join(os.path.dirname(pyspark.__file__), "bin", "spark-class")


def stop(process: subprocess.Popen[bytes]) -> None:
    if process.poll() is None:
        process.terminate()
        try:
            process.wait(_STOP_TIMEOUT)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait()


def hold(command: list[str]) -> int:
    """Run Spark's master until standard input closes, which the script's end does."""

    master = subprocess.Popen(command, stdin=subprocess.DEVNULL)

    def end_with_script() -> None:
        sys.stdin.buffer.read()
        stop(master)

    threading.Thread(target=end_with_script, daemon=True).start()
    return master.wait()


class _Output:
    """Copies what the executors append to their files to this job's output."""

    def __init__(self, directory: str) -> None:
        self._directory = pathlib.Path(directory)
        self._read: dict[pathlib.Path, int] = {}

    def forward(self, last: bool = False) -> None:
        for path in sorted(self._directory.glob("app-*/*/std*")):
            start = self._read.get(path, 0)
            with path.open("rb") as file:
                file.seek(start)
                data = file.read()
            # Only whole lines, as several files share the output.
            end = len(data) if last else data.rfind(b"\n") + 1
            if end:
                stream = sys.stdout if path.name == "stdout" else sys.stderr
                stream.buffer.write(data[:end])
                stream.buffer.flush()
                self._read[path] = start + end


def _accepts(host: str, port: int) -> bool | None:
    try:
        socket.create_connection((host, port), timeout=2).close()
    except ConnectionRefusedError:
        return False
    except OSError:
        return None
    return True


def _wait(
    worker: subprocess.Popen[bytes], host: str, port: int, output: _Output
) -> int:
    refusals = 0
    reached = False
    while refusals < _REFUSALS:
        if worker.poll() is not None:
            return worker.returncode or 1
        output.forward()
        accepted = _accepts(host, port)
        reached = reached or accepted is True
        refusals = refusals + 1 if accepted is False else 0
        time.sleep(_CHECK_INTERVAL)
    message = "the Spark cluster has ended"
    if not reached:
        message = f"could not connect to Spark's master at {host}:{port}"
    print(f"rotari: {message}", file=sys.stderr, flush=True)
    return 0 if reached else 1


def main() -> int:
    if sys.argv[1] == "--master":
        return hold(sys.argv[2:])
    url, conf, *arguments = sys.argv[1:]
    host, _, port = url.removeprefix("spark://").rpartition(":")

    def end(number: int, _: object) -> None:
        signal.signal(number, signal.SIG_IGN)
        raise SystemExit(128 + number)

    signal.signal(signal.SIGTERM, end)
    directory = tempfile.mkdtemp(prefix="rotari-spark-")
    environ = {**os.environ, "PYSPARK_PYTHON": sys.executable}
    environ["SPARK_LOCAL_DIRS"] = os.path.join(directory, "local")
    work = os.path.join(directory, "work")
    try:
        worker = subprocess.Popen(
            [
                *(spark_class(), "org.apache.spark.deploy.worker.Worker"),
                *("--webui-port", "0", "--work-dir", work),
                *("--properties-file", conf),
                *(part for argument in arguments for part in argument.split("=", 1)),
                url,
            ],
            env=environ,
        )
        output = _Output(work)
        try:
            return _wait(worker, host.strip("[]"), int(port), output)
        finally:
            stop(worker)
            output.forward(last=True)
    finally:
        shutil.rmtree(directory, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
