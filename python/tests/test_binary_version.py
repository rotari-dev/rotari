"""The Python package and an executable of another version, stood in for by a script."""

import warnings
from unittest.mock import patch

import pytest
from rotari import Rotari, _binary_version


@pytest.fixture
def executable(tmp_path, monkeypatch):
    monkeypatch.setattr(_binary_version, "_checked", set())

    def make(version, answer="{}"):
        path = tmp_path / "bin" / "rotari"
        path.parent.mkdir(exist_ok=True)
        path.write_text(
            "#!/bin/sh\n"
            f'echo "$1" >> {tmp_path}/calls\n'
            f"if [ \"$1\" = version ]; then echo '{version}'; else echo '{answer}'; fi\n"
        )
        path.chmod(0o755)
        return path

    return make


def package(version):
    return patch.object(_binary_version, "_package_version", return_value=version)


def test_an_older_release_is_warned_about_once(executable, tmp_path):
    path = executable("rotari v0.1.28\nRelease notes: https://example.com")
    env = {"PATH": f"{path.parent}:/bin:/usr/bin"}
    with package("0.1.43.dev122+gabc"), warnings.catch_warnings(record=True) as warned:
        warnings.simplefilter("always")
        Rotari(env=env).info()
        Rotari(env=env).info()
    assert len(warned) == 1
    for part in (str(path), "v0.1.28", "0.1.43.dev122", "executable="):
        assert part in str(warned[0].message)
    assert (tmp_path / "calls").read_text().split() == ["version", "info", "info"]


def test_an_older_development_build_is_warned_about(executable):
    client = Rotari(
        executable("rotari dev (abc)\nModule version: v0.1.41-0.20261201000000-abc")
    )
    with package("0.1.43"), pytest.warns(RuntimeWarning, match=r"v0\.1\.41-0"):
        client.info()


@pytest.mark.parametrize(
    ("installed", "version"),
    [
        ("0.1.43", "rotari v0.1.43"),
        ("0.1.43.dev2", "rotari v0.1.43"),
        ("0.1.9", "rotari v0.1.10"),
        ("0.1.43", "rotari dev (913da5af4f84)"),
        ("0.1.43", "rotari dev (913da5af4f84)\nModule version: v0.1.43-0.2026-913d"),
        ("0.1.43", "something else"),
        (None, "rotari v0.1.28"),
    ],
)
def test_no_warning_unless_surely_older(executable, installed, version):
    client = Rotari(executable(version))
    with package(installed), warnings.catch_warnings():
        warnings.simplefilter("error")
        client.info()


def test_a_missing_executable_is_the_commands_own_error(executable, tmp_path):
    with package("0.1.43"), pytest.raises(FileNotFoundError):
        Rotari(tmp_path / "none").info()


def test_an_answer_without_a_needed_field_names_both_versions(executable):
    path = executable("rotari dev (abc)", '{"run_id": "r", "jobs": [{"job": {}}]}')
    from rotari import Job
    from rotari.handles import items_of

    client = Rotari(path)
    job = Job((), 0, "", "", id="j", name=None, command=(), _client=client)
    with package("0.1.43"), pytest.raises(RuntimeError) as raised:
        items_of(client.command("show", "--json").json(), job)
    for part in (str(path), "dev (abc)", "0.1.43", "'job_id'"):
        assert part in str(raised.value)
