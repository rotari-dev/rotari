"""A Dask cluster of rotari jobs, with real workers where Dask is installed."""

import os
import pathlib
import signal
import subprocess
import sys
import textwrap
import urllib.request

import pytest
from rotari import JobError

pytest.importorskip("distributed")
pytest.importorskip("cryptography")


def project_dir(project):
    return pathlib.Path(project.basedir)


def test_calls_run_in_worker_jobs_that_end_with_the_block(project):
    with project.dask_cluster(num_workers=2) as cluster:
        client = cluster.get_client()
        cluster.wait_for_workers(2, timeout=60)
        assert client.gather(client.map(abs, range(-50, 0))) == list(range(50, 0, -1))
        jobs = client.run(os.getenv, "ROTARI_JOB_ID")
        assert set(jobs.values()) == {job.id for job in cluster.run.list_jobs()}
        keys = next((project_dir(project) / "dask").iterdir())
        assert keys.stat().st_mode & 0o077 == 0
        assert (keys / "key.pem").stat().st_mode & 0o077 == 0
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(cluster.dashboard_link, timeout=60) as page:
            assert page.status == 200
    assert cluster.run.results(timeout=0) == [None, None]
    assert not keys.exists()
    cluster.close()


def test_client_without_the_key_is_refused(project):
    from distributed import Client

    with project.dask_cluster(num_workers=1) as cluster:
        address = cluster._dask.scheduler_address
        for scheme in ("tcp", "tls"):
            with pytest.raises((OSError, TypeError)):
                Client(address.replace("tls", scheme), timeout=3)
        assert cluster.get_client().submit(abs, -3).result(timeout=60) == 3


def test_security_can_be_turned_off(project):
    with project.dask_cluster(num_workers=1, security=False) as cluster:
        assert cluster._dask.scheduler_address.startswith("tcp://")
        assert cluster.get_client().submit(abs, -3).result(timeout=60) == 3
        assert not (project_dir(project) / "dask").exists()
    assert cluster.run.results(timeout=0) == [None]


def test_workers_that_fail_to_start_raise(project):
    with (
        project.dask_cluster(num_workers=2, worker_args=["--no-such"]) as cluster,
        pytest.raises(JobError, match="no-such"),
    ):
        cluster.wait_for_workers(timeout=60)


def test_unstarted_workers_are_cancelled(project, monkeypatch):
    monkeypatch.setattr("rotari.dask_cluster._END_TIMEOUT", 1)
    monkeypatch.setenv("ROTARI_RUN_LOCAL_CONCURRENCY", "1")
    with (
        project.dask_cluster(
            num_workers=1, require_readable=["."], env=["A=1"]
        ) as cluster,
        pytest.raises(TimeoutError, match="of 2 workers"),
    ):
        cluster.wait_for_workers(2, timeout=0)
    assert cluster.run.wait(timeout=0)["state"] != "running"


def test_queue_and_arguments_are_checked(project):
    project.add(["true"])
    with pytest.raises(ValueError, match="queue has jobs"):
        project.dask_cluster(num_workers=1)
    project.reset()
    with pytest.raises(ValueError, match="at least 1"):
        project.dask_cluster(num_workers=0)
    with pytest.raises(TypeError, match="array"):
        project.dask_cluster(num_workers=1, array="1-2")
    with pytest.raises(TypeError, match="security"):
        project.dask_cluster(num_workers=1, security="no")
    with pytest.raises(TypeError, match="no-such"):
        project.dask_cluster(num_workers=1, no_such=1)
    assert project.list_jobs() == []
    assert not list((project_dir(project) / "dask").glob("*"))


def test_workers_end_when_the_driver_is_killed(project, tmp_path):
    script = tmp_path / "driver.py"
    script.write_text(
        textwrap.dedent(
            f"""
            import time
            from rotari import Rotari
            if __name__ == "__main__":
                project = Rotari({project.executable!r}, basedir={str(project.basedir)!r}, project="demo")
                cluster = project.dask_cluster(num_workers=2)
                cluster.wait_for_workers(2, timeout=60)
                print("ready", flush=True)
                time.sleep(300)
            """
        )
    )
    driver = subprocess.Popen([sys.executable, script], stdout=subprocess.PIPE)
    assert driver.stdout.readline() == b"ready\n"
    driver.send_signal(signal.SIGKILL)
    driver.wait()
    # Raises TimeoutError if the workers go on without their scheduler.
    project.get_run().results(timeout=100, return_exceptions=True)
