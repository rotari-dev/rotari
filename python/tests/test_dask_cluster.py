"""A Dask cluster of rotari jobs, with real workers where Dask is installed."""

import os
import pathlib
import signal
import subprocess
import sys
import textwrap
import time
import urllib.request
from concurrent.futures import CancelledError

import pytest
from rotari import JobError

pytest.importorskip("distributed")
pytest.importorskip("cryptography")


def project_dir(project):
    return pathlib.Path(project.basedir)


def test_calls_run_in_worker_jobs_that_end_with_the_block(project, wait_for_page):
    with project.dask_cluster(n_workers=2) as cluster:
        client = cluster.get_client()
        cluster.wait_for_workers(2, timeout=60)
        assert client.gather(client.map(abs, range(-50, 0))) == list(range(50, 0, -1))
        jobs = client.run(os.getenv, "ROTARI_JOB_ID")
        assert set(client.run(os.getenv, "OMP_NUM_THREADS").values()) == {"1"}
        assert set(jobs.values()) == {job.id for job in cluster.run.list_jobs()}
        keys = next((project_dir(project) / "dask").iterdir())
        assert keys.stat().st_mode & 0o077 == 0
        assert (keys / "key.pem").stat().st_mode & 0o077 == 0
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(cluster.dashboard_link, timeout=60) as page:
            assert page.status == 200
        wait_for_page(cluster, "Dask")
    assert cluster.run.results(timeout=0) == [None, None]
    assert not keys.exists()
    cluster.close()


@pytest.mark.parametrize("security", [True, False])
def test_dask_client_takes_the_cluster(project, security):
    from distributed import Client

    with project.dask_cluster(n_workers=1, security=security) as cluster:
        with Client(cluster) as client:
            client.wait_for_workers(1, timeout=60)
            assert client.submit(abs, -3).result(timeout=60) == 3
            assert cluster.get_client() is client
            assert client.dashboard_link == cluster.dashboard_link
            assert len(client.scheduler_info()["workers"]) == 1
            assert "Client" in client._repr_html_()
        # Closing a client leaves the cluster for the next one.
        with Client(cluster) as client:
            assert client.submit(abs, -4).result(timeout=60) == 4
    assert cluster.run.results(timeout=0) == [None]
    with pytest.raises(RuntimeError, match="closed"):
        Client(cluster)


def test_client_shutdown_ends_the_workers(project):
    from distributed import Client

    with project.dask_cluster(n_workers=1) as cluster:
        client = Client(cluster)
        client.wait_for_workers(1, timeout=60)
        client.shutdown()
        assert cluster.run.results(timeout=60) == [None]
    assert not list((project_dir(project) / "dask").glob("*"))


def test_client_raises_the_error_of_workers_that_fail_to_start(project):
    from distributed import Client

    with (
        project.dask_cluster(n_workers=1, worker_args=["--no-such"]) as cluster,
        Client(cluster) as client,
        pytest.raises(JobError, match="no-such"),
    ):
        client.wait_for_workers(1, timeout=60)


def test_client_without_the_key_is_refused(project):
    from distributed import Client

    with project.dask_cluster(n_workers=1) as cluster:
        address = cluster.scheduler_address
        for scheme in ("tcp", "tls"):
            with pytest.raises((OSError, TypeError)):
                Client(address.replace("tls", scheme), timeout=3)
        assert cluster.get_client().submit(abs, -3).result(timeout=60) == 3


def test_get_client_outlasts_a_client_collected_meanwhile(project, monkeypatch):
    from distributed import Client

    with project.dask_cluster(n_workers=1) as cluster:
        client = cluster.get_client()
        current = Client.current
        collected = [KeyError(1)]

        def collected_once():
            if collected:
                raise collected.pop()
            return current()

        monkeypatch.setattr(Client, "current", collected_once)
        assert cluster.get_client() is client
        assert not collected


def test_security_can_be_turned_off(project):
    with project.dask_cluster(n_workers=1, security=False) as cluster:
        assert cluster.scheduler_address.startswith("tcp://")
        assert cluster.get_client().submit(abs, -3).result(timeout=60) == 3
        assert not list((project_dir(project) / "dask").rglob("*.pem"))
    assert cluster.run.results(timeout=0) == [None]


def test_workers_that_fail_to_start_raise(project):
    with (
        project.dask_cluster(n_workers=2, worker_args=["--no-such"]) as cluster,
        pytest.raises(JobError, match="no-such"),
    ):
        cluster.wait_for_workers(timeout=60)


def test_unstarted_workers_are_cancelled(project, monkeypatch):
    monkeypatch.setattr("rotari._workers._END_TIMEOUT", 1)
    monkeypatch.setenv("ROTARI_RUN_LOCAL_CONCURRENCY", "1")
    with (
        project.dask_cluster(
            n_workers=2, require_readable=["."], env=["A=1"]
        ) as cluster,
        pytest.raises(TimeoutError, match="of 2 workers"),
    ):
        cluster.wait_for_workers(2, timeout=0)
    assert cluster.run.wait(timeout=0)["state"] != "running"


def test_queue_and_arguments_are_checked(project):
    project.add(["true"])
    with pytest.raises(ValueError, match="queue has jobs"):
        project.dask_cluster(n_workers=1)
    project.reset()
    with pytest.raises(ValueError, match="n_workers must be at least 1"):
        project.dask_cluster(n_workers=0)
    with pytest.raises(ValueError, match="threads_per_worker must be at least 1"):
        project.dask_cluster(n_workers=1, threads_per_worker=0)
    with pytest.raises(TypeError, match="array"):
        project.dask_cluster(n_workers=1, array="1-2")
    with pytest.raises(TypeError, match="security"):
        project.dask_cluster(n_workers=1, security="no")
    with pytest.raises(TypeError, match="no-such"):
        project.dask_cluster(n_workers=1, no_such=1)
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
                cluster = project.dask_cluster(n_workers=2)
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


def test_workers_import_modules_beside_the_script(project, tmp_path, monkeypatch):
    # The script may be started from another directory than its own.
    directory = tmp_path / "scripts"
    directory.mkdir()
    (directory / "besidescript.py").write_text("def double(x):\n    return 2 * x\n")
    monkeypatch.syspath_prepend(str(directory))
    from besidescript import double

    with project.dask_cluster(n_workers=1) as cluster:
        client = cluster.get_client()
        cluster.wait_for_workers(timeout=60)
        assert client.submit(double, 4).result(timeout=30) == 8


def test_workers_that_cannot_connect_any_more_raise(project, monkeypatch):
    with project.dask_cluster(n_workers=2) as cluster:
        with pytest.raises(ValueError, match="only 2 workers"):
            cluster.wait_for_workers(3)
        cluster.wait_for_workers(2, timeout=60)
        cluster.run.list_jobs()[0].cancel()
        deadline = time.monotonic() + 30
        while cluster._connected() == 2:
            assert time.monotonic() < deadline
            time.sleep(0.1)
        with pytest.raises(CancelledError):
            cluster.wait_for_workers(2, timeout=60)
        cluster.wait_for_workers(1, timeout=60)
        # As when rotari's own process on this host was killed.
        shown = {**project.show(cluster.run), "lifecycle": "interrupted"}
        monkeypatch.setattr(cluster, "_connected", lambda: 0)
        with monkeypatch.context() as patch:
            patch.setattr(project, "_json_object", lambda *_: shown)
            with pytest.raises((JobError, CancelledError)):
                cluster.wait_for_workers()


def test_failed_start_leaves_the_queue_as_it_was(project, monkeypatch):
    def refuse(**_):
        project.add(["true"], job_name="other")
        raise RuntimeError("no run")

    monkeypatch.setattr(project, "run", refuse)
    with pytest.raises(RuntimeError, match="no run"):
        project.dask_cluster(n_workers=1)
    assert [job.name for job in project.list_jobs()] == ["other"]
    assert not list((project_dir(project) / "dask").glob("*"))


def test_interrupted_close_cancels_the_run(project, monkeypatch):
    cluster = project.dask_cluster(n_workers=1)
    dask = cluster._dask
    monkeypatch.setattr(cluster, "_stop", lambda: None)

    def interrupted(*_, **__):
        raise KeyboardInterrupt

    with monkeypatch.context() as patch:
        patch.setattr(project, "wait", interrupted)
        with pytest.raises(KeyboardInterrupt):
            cluster.close()
    assert cluster.run.wait(timeout=60)["state"] == "cancelled"
    dask.close()


def test_script_that_forgets_to_close_leaves_no_key(project):
    code = f"""
from rotari import Rotari
if __name__ == "__main__":
    project = Rotari({project.executable!r}, basedir={str(project.basedir)!r}, project="demo")
    cluster = project.dask_cluster(n_workers=1)
"""
    subprocess.run([sys.executable, "-c", code], timeout=60, check=False)
    project.get_run().wait(timeout=100)
    assert not list((project_dir(project) / "dask").glob("*"))
