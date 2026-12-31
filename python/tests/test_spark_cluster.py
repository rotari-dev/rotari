"""A Spark cluster of rotari jobs, with real workers where PySpark is installed."""

import os
import pathlib
import signal
import socket
import subprocess
import sys
import textwrap
import time

import pytest
from rotari import JobError
from rotari._spark_worker import spark_class
from rotari.spark_cluster import _check_java

PORTS = {"spark.ui.port": 0}


@pytest.fixture
def spark(monkeypatch):
    spark = pytest.importorskip("pyspark")
    # Requests to the master must not go to a proxy.
    monkeypatch.setenv("http_proxy", "http://127.0.0.1:9")
    for name in ("SPARK_HOME", "SPARK_LOCAL_IP", "PYSPARK_PYTHON"):
        monkeypatch.delenv(name, raising=False)
    # The first python3 is not the one with PySpark.
    monkeypatch.setenv("PATH", os.defpath + os.pathsep + os.environ["PATH"])
    return spark


def spark_processes(directory):
    """Spark's processes whose arguments name the state directory."""

    listed = subprocess.run(
        ["ps", "-A", "-ww", "-o", "args="], capture_output=True, text=True, check=True
    )
    return [
        line
        for line in listed.stdout.splitlines()
        if f"{directory}/spark/" in line and "deploy" in line
    ]


def assert_nothing_left(project):
    deadline = time.monotonic() + 15
    while left := spark_processes(project.basedir):
        assert time.monotonic() < deadline, left
        time.sleep(0.2)


def test_calls_run_in_jobs_that_end_with_the_block(project, spark, wait_for_page):
    # Twice, as Java goes on in this process, with the first cluster's settings.
    for _ in range(2):
        with project.spark_cluster(num_workers=2, memory="512m") as cluster:
            cluster.wait_for_workers(2, timeout=90)
            session = cluster.session(PORTS)
            assert cluster.session() is session

            def where(value):
                print(f"call {value}", flush=True)
                time.sleep(0.05)
                return value, os.environ["ROTARI_JOB_ID"]

            context = session.sparkContext
            calls = context.parallelize(range(40), 8).map(where).collect()
            values, jobs = zip(*calls, strict=True)
            assert values == tuple(range(40))
            assert set(jobs) == {job.id for job in cluster.run.list_jobs()}
            key = next(pathlib.Path(project.basedir).glob("spark/*/spark.conf"))
            assert key.stat().st_mode & 0o077 == 0
            assert key.parent.stat().st_mode & 0o077 == 0
            shown = subprocess.run(
                ["ps", "-A", "-ww", "-o", "args="], capture_output=True, text=True
            )
            assert cluster._key not in shown.stdout
            assert cluster.dashboard_link.startswith("http://127.0.0.1:")
            wait_for_page(cluster, "Spark")
            with pytest.raises(ValueError, match="already running"):
                project.spark_cluster(num_workers=1)
            application = context.applicationId
        assert cluster.run.results(timeout=0) == [None, None]
        assert not key.exists()
        assert "SPARK_LOCAL_IP" not in os.environ
        assert_nothing_left(project)
        # What the calls print is in the jobs' logs.
        logs = "".join(job.log() for job in cluster.run.list_jobs())
        assert all(f"call {value}\n" in logs for value in range(40))
        assert cluster._key not in logs
        assert list(cluster.event_log_dir.glob(f"*{application}*"))
        with pytest.raises(ValueError, match="closed"):
            cluster.session()
        cluster.close()


def test_pages_are_open_to_this_host_only(project, spark):
    with project.spark_cluster(num_workers=1, memory="512m") as cluster:
        if cluster._host == "127.0.0.1":
            pytest.skip("this host has no other address")
        cluster.wait_for_workers(1, timeout=90)
        cluster.session(PORTS)
        for page in (cluster._web, cluster.dashboard_link):
            port = int(page.rpartition(":")[2])
            socket.create_connection(("127.0.0.1", port), timeout=5).close()
            with pytest.raises(ConnectionRefusedError):
                socket.create_connection((cluster._host, port), timeout=5)


def test_worker_without_the_key_is_refused(project, spark, tmp_path):
    with project.spark_cluster(num_workers=1, memory="512m") as cluster:
        cluster.wait_for_workers(1, timeout=90)
        right = next(pathlib.Path(project.basedir).glob("spark/*/spark.conf"))
        wrong = tmp_path / "wrong.conf"
        wrong.write_text(right.read_text().replace(cluster._key, "0" * 64))
        for conf, workers in ((wrong, 1), (right, 2)):
            intruder = subprocess.Popen(
                [
                    *(spark_class(), "org.apache.spark.deploy.worker.Worker"),
                    *("--host", cluster._host, "--webui-port", "0"),
                    *("--work-dir", str(tmp_path / "work")),
                    *("--properties-file", str(conf), cluster._url),
                ],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            try:
                # The right key shows that the wait is long enough.
                deadline = time.monotonic() + 10
                while cluster._connected() < 2 and time.monotonic() < deadline:
                    time.sleep(0.2)
                assert cluster._connected() == workers
            finally:
                intruder.terminate()
                intruder.wait()


def test_workers_that_fail_to_start_raise(project, spark):
    with (
        project.spark_cluster(num_workers=1, worker_args=["--no-such"]) as cluster,
        pytest.raises(JobError),
    ):
        cluster.wait_for_workers(timeout=60)


def test_cancelled_worker_leaves_nothing(project, spark):
    with project.spark_cluster(num_workers=1, memory="512m") as cluster:
        cluster.wait_for_workers(1, timeout=90)
        cluster.run.cancel(wait=True)
        deadline = time.monotonic() + 10
        while [
            line for line in spark_processes(project.basedir) if "worker.Worker" in line
        ]:
            assert time.monotonic() < deadline
            time.sleep(0.2)


def test_arguments_are_checked(project, spark):
    with pytest.raises(ValueError, match="cores must be at least 1"):
        project.spark_cluster(num_workers=1, cores=0)
    with pytest.raises(TypeError, match="spark_cluster does not support: array"):
        project.spark_cluster(num_workers=1, array="1-2")
    with pytest.raises(TypeError, match="no-such"):
        project.spark_cluster(num_workers=1, no_such=1)
    assert project.list_jobs() == []
    assert not list(pathlib.Path(project.basedir).glob("spark/*"))
    assert_nothing_left(project)


def test_cluster_ends_when_the_driver_is_killed(project, spark, tmp_path):
    script = tmp_path / "driver.py"
    script.write_text(
        textwrap.dedent(
            f"""
            import time
            from rotari import Rotari
            project = Rotari({project.executable!r}, basedir={str(project.basedir)!r}, project="demo")
            cluster = project.spark_cluster(num_workers=1, memory="512m")
            cluster.wait_for_workers(1, timeout=90)
            print("ready", flush=True)
            time.sleep(300)
            """
        )
    )
    with subprocess.Popen([sys.executable, script], stdout=subprocess.PIPE) as driver:
        assert b"ready\n" in iter(driver.stdout.readline, b"")
        driver.send_signal(signal.SIGKILL)
    assert project.get_run().results(timeout=30) == [None]
    assert_nothing_left(project)


def test_worker_that_never_reaches_the_master_fails(spark, tmp_path):
    with socket.create_server(("127.0.0.1", 0)) as server:
        address = f"127.0.0.1:{server.getsockname()[1]}"
    conf = tmp_path / "spark.conf"
    conf.touch()
    ended = subprocess.run(
        [
            sys.executable,
            "-m",
            "rotari._spark_worker",
            f"spark://{address}",
            conf,
            "none",
        ],
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    assert ended.returncode == 1
    assert f"could not connect to Spark's master at {address}" in ended.stderr


@pytest.mark.parametrize(
    ("version", "accepted"),
    [("1.8.0_503", False), ("11.0.2", False), ("17.0.21.1", True), ("25", True)],
)
def test_java_version_is_checked(tmp_path, monkeypatch, version, accepted):
    java = tmp_path / "bin" / "java"
    java.parent.mkdir()
    java.write_text(f"#!/bin/sh\necho 'openjdk version \"{version}\"' >&2\n")
    java.chmod(0o755)
    monkeypatch.setenv("JAVA_HOME", str(tmp_path))
    if accepted:
        _check_java()
    else:
        with pytest.raises(
            RuntimeError, match=f"needs Java 17 or later.*{version}.*JAVA_HOME"
        ):
            _check_java()


def test_missing_java_is_named(tmp_path, monkeypatch):
    monkeypatch.delenv("JAVA_HOME", raising=False)
    monkeypatch.setenv("PATH", str(tmp_path))
    with pytest.raises(RuntimeError, match="JAVA_HOME is not set"):
        _check_java()
