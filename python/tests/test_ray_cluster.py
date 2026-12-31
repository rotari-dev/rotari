"""A Ray cluster of rotari jobs, with real nodes where Ray is installed."""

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
from rotari._ray_worker import PROXY_EXCEPTIONS, connect_directly


def test_proxy_exceptions_keep_the_users():
    environ = {"no_proxy": "example.org"}
    connect_directly(environ)
    assert environ["no_grpc_proxy"] == "example.org,0.0.0.0/0,::/0"
    environ = {"no_proxy": "example.org", "no_grpc_proxy": "example.com"}
    connect_directly(environ)
    assert environ["no_grpc_proxy"] == "example.com,0.0.0.0/0,::/0"
    environ = {}
    connect_directly(environ)
    assert environ["no_grpc_proxy"] == "0.0.0.0/0,::/0"


@pytest.fixture(scope="module")
def ray_home(tmp_path_factory):
    # Ray saves its token here, and reads it once in a process.
    return tmp_path_factory.mktemp("home")


@pytest.fixture
def ray(ray_home, monkeypatch):
    ray = pytest.importorskip("ray")
    monkeypatch.setenv("HOME", str(ray_home))
    monkeypatch.setenv("RAY_TMPDIR", "/tmp")
    # An unreachable proxy: nodes must not use it.
    monkeypatch.setenv("http_proxy", "http://127.0.0.1:9")
    for name in ("RAY_ADDRESS", "RAY_AUTH_TOKEN", "RAY_AUTH_MODE", "no_grpc_proxy"):
        monkeypatch.delenv(name, raising=False)
    yield ray
    ray.shutdown()


def job_processes(run_id):
    """Processes whose environment names the run."""

    found = []
    for path in pathlib.Path("/proc").glob("[0-9]*"):
        try:
            if run_id.encode() in (path / "environ").read_bytes():
                found.append((path / "cmdline").read_bytes())
        except OSError:
            continue
    return found


def assert_nothing_left(run_id):
    # Ray's agents would end by themselves some time later.
    deadline = time.monotonic() + 3
    while left := job_processes(run_id):
        assert time.monotonic() < deadline, left
        time.sleep(0.2)


def test_calls_run_in_jobs_that_end_with_the_block(
    project, ray, wait_for_page, monkeypatch
):
    monkeypatch.setenv(PROXY_EXCEPTIONS, "example.org")
    with project.ray_cluster(num_workers=2, num_cpus=2) as cluster:
        cluster.wait_for_workers(2, timeout=90)
        run_id = cluster.run.id

        @ray.remote
        def where(value):
            time.sleep(0.05)
            return value, os.environ["ROTARI_JOB_ID"]

        values, jobs = zip(*ray.get([where.remote(i) for i in range(60)]), strict=True)
        assert values == tuple(range(60))
        assert set(jobs) == {job.id for job in cluster.run.list_jobs()}
        assert ray.cluster_resources()["CPU"] == 4
        token = next(pathlib.Path(project.basedir).glob("ray/*/token"))
        assert token.stat().st_mode & 0o077 == 0
        assert token.parent.stat().st_mode & 0o077 == 0
        assert cluster.dashboard_link.startswith("http://127.0.0.1:")
        wait_for_page(cluster, "Ray")
        assert job_processes(run_id)
        with pytest.raises(ValueError, match="already running"):
            project.ray_cluster(num_workers=1)
    assert cluster.run.results(timeout=0) == [None, None]
    assert not token.exists()
    assert not ray.is_initialized()
    assert os.environ[PROXY_EXCEPTIONS] == "example.org"
    assert_nothing_left(run_id)
    cluster.close()


def test_client_without_the_token_is_refused(project, ray, tmp_path):
    wrong = tmp_path / "wrong"
    wrong.write_text("0" * 64)
    with project.ray_cluster(num_workers=1) as cluster:
        cluster.wait_for_workers(1, timeout=90)
        code = f"import ray; ray.init(address={cluster._address!r}); print('in')"
        right = pathlib.Path(os.environ["HOME"], ".ray/auth_token")
        for path, status in ((wrong, 1), (right, 0)):
            intruder = subprocess.run(
                [sys.executable, "-c", code],
                env={**os.environ, "RAY_AUTH_TOKEN_PATH": str(path)},
                capture_output=True,
                text=True,
                timeout=60,
            )
            assert intruder.returncode == status, intruder.stderr
            assert ("in" in intruder.stdout.split()) == (status == 0)
            assert status == 0 or "Authentication" in intruder.stderr


def test_nodes_that_fail_to_start_raise(project, ray):
    with (
        project.ray_cluster(num_workers=1, worker_args=["--no-such"]) as cluster,
        pytest.raises(JobError, match="no-such"),
    ):
        cluster.wait_for_workers(timeout=60)


def test_cancelled_node_leaves_nothing(project, ray):
    with project.ray_cluster(num_workers=1) as cluster:
        cluster.wait_for_workers(1, timeout=90)
        cluster.run.cancel(wait=True)
        assert_nothing_left(cluster.run.id)


def test_arguments_are_checked(project, ray):
    with pytest.raises(ValueError, match="num_gpus must be at least 0"):
        project.ray_cluster(num_workers=1, num_gpus=-1)
    with pytest.raises(TypeError, match="ray_cluster does not support: array"):
        project.ray_cluster(num_workers=1, array="1-2")
    with pytest.raises(TypeError, match="no-such"):
        project.ray_cluster(num_workers=1, no_such=1)
    assert not ray.is_initialized()
    assert project.list_jobs() == []
    assert not list(pathlib.Path(project.basedir).glob("ray/*"))


def test_nodes_end_when_the_driver_is_killed(project, ray, tmp_path):
    script = tmp_path / "driver.py"
    script.write_text(
        textwrap.dedent(
            f"""
            import time
            from rotari import Rotari
            project = Rotari({project.executable!r}, basedir={str(project.basedir)!r}, project="demo")
            cluster = project.ray_cluster(num_workers=1)
            cluster.wait_for_workers(1, timeout=90)
            print("ready", flush=True)
            time.sleep(300)
            """
        )
    )
    with subprocess.Popen([sys.executable, script], stdout=subprocess.PIPE) as driver:
        assert b"ready\n" in iter(driver.stdout.readline, b"")
        driver.send_signal(signal.SIGKILL)
    run = project.get_run()
    assert run.results(timeout=30) == [None]
    assert_nothing_left(run.id)


def test_node_that_never_reaches_the_head_fails(ray):
    with socket.create_server(("127.0.0.1", 0)) as server:
        address = f"127.0.0.1:{server.getsockname()[1]}"
    ended = subprocess.run(
        [
            sys.executable,
            "-m",
            "rotari._ray_worker",
            address,
            "",
            "none",
            "--num-cpus=1",
        ],
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    assert ended.returncode == 1
    assert f"could not connect to Ray's head at {address}" in ended.stderr
