"""Fixtures that run the real binary, where ROTARI_TEST_BINARY names one."""

import importlib
import os
import pathlib
import socket
import sys
import textwrap
import time

import pytest
import rotari
from rotari import Rotari

PACKAGE_ROOT = os.path.dirname(os.path.dirname(rotari.__file__))


@pytest.fixture
def wait_for_page():
    """Wait until each worker's log says once where the cluster's page is."""

    def wait(cluster, name):
        address = f"{cluster.dashboard_link} on {socket.gethostname()}"
        deadline = time.monotonic() + 30
        for job in cluster.run.list_jobs():
            while job.log().count(f"rotari: {name}'s page: {address}\n") != 1:
                assert time.monotonic() < deadline, job.log()
                time.sleep(0.2)

    return wait


@pytest.fixture
def project(tmp_path, monkeypatch):
    binary = os.environ.get("ROTARI_TEST_BINARY")
    if not binary:
        pytest.skip("ROTARI_TEST_BINARY is not set")
    for name in list(os.environ):
        if name.startswith("ROTARI_"):
            monkeypatch.delenv(name)
    monkeypatch.setenv("ROTARI_MASTERDIR", str(tmp_path / "master"))
    monkeypatch.setenv("XDG_CONFIG_HOME", str(tmp_path / "config"))
    monkeypatch.setenv("PYTHONPATH", PACKAGE_ROOT)
    monkeypatch.chdir(tmp_path)
    return Rotari(binary, basedir=tmp_path / "state", project="demo")


@pytest.fixture
def module(tmp_path, monkeypatch):
    """Import a module of the test's own, whose source it can edit."""

    path = tmp_path / "jobcode.py"
    path.write_text(
        textwrap.dedent(
            """
            import pathlib

            class Unloadable(Exception):
                def __init__(self, first, second):
                    super().__init__(first)

            def scale(value, *, factor=1):
                return value * factor

            def fail(value):
                raise ValueError(f"bad {value}")

            def unloadable():
                raise Unloadable("one", "two")

            def leave():
                raise SystemExit(0)

            def odd_fails(value):
                with open("calls.txt", "a") as stream:
                    stream.write(f"{value}\\n")
                if value % 2 and not pathlib.Path("fixed").exists():
                    raise ValueError(f"odd {value}")
                return value * 10
            """
        )
    )
    monkeypatch.syspath_prepend(str(tmp_path))
    sys.modules.pop("jobcode", None)
    import jobcode

    yield jobcode
    sys.modules.pop("jobcode", None)


@pytest.fixture
def held(module):
    """Add functions that wait for a file the test makes."""

    path = pathlib.Path(module.__file__)
    path.write_text(
        path.read_text()
        + textwrap.dedent(
            """
            import time

            def hold(name):
                deadline = time.time() + 60
                while not pathlib.Path(name).exists():
                    if time.time() > deadline:
                        raise TimeoutError(name)
                    time.sleep(0.01)
                return name
            """
        )
    )
    return importlib.reload(module)
