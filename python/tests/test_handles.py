"""Runs and jobs found by a client that did not start them."""

import json
import os
import pathlib

import pytest
from rotari import FunctionJob, Rotari


@pytest.fixture
def later(project):
    """Return a client as another process would make it."""

    return lambda: Rotari(project.executable, basedir=project.basedir, project="demo")


def test_runs_and_jobs_are_listed_with_working_handles(project, module, later):
    project.add(["true"], job_name="prep")
    project.add_function(module.scale, (3,), job_name="scale")
    project.add_function(module.fail, (1,), job_name="fail")
    project.add(["true"], job_name="arr", array="0-1")
    assert [(job.name, job.state) for job in later().list_jobs()] == [
        ("prep", "queued"),
        ("scale", "queued"),
        ("fail", "queued"),
        ("arr", "queued"),
    ]
    first = project.run(async_=True, run_name="first")
    first.wait()
    project.add(["true"])
    second = project.run(async_=True)
    second.wait()

    client = later()
    runs = client.list_runs()
    assert {(run.id, run.name, run.state) for run in runs} == {
        (first.id, "first", "failed"),
        (second.id, None, "finished"),
    }
    assert project.list_runs()[0].id == second.id
    assert client.list_jobs() == []

    run = client.get_run("first")
    assert client.get_run(first.id) == run
    assert run.wait()["run_id"] == first.id
    jobs = run.list_jobs()
    assert [(job.name, job.state) for job in jobs] == [
        ("prep", "succeeded"),
        ("scale", "succeeded"),
        ("fail", "failed"),
        ("arr[0]", "succeeded"),
        ("arr[1]", "succeeded"),
    ]
    assert [job.name for job in run.list_jobs(failed=True)] == ["fail"]
    assert jobs[0].show()["run_id"] == first.id
    values = [
        job.result()
        for job in jobs
        if isinstance(job, FunctionJob) and job.state == "succeeded"
    ]
    assert values == [3]


def test_job_is_found_by_name_or_id_in_its_last_run(project, module, later, tmp_path):
    added = project.add_function(module.odd_fails, (1,), job_name="odd")
    assert later().get_job("odd").state == "queued"
    first = project.run(async_=True)
    first.wait()
    (tmp_path / "fixed").touch()
    project.retry(async_=True).wait()
    project.add(["true"])
    project.run(async_=True).wait()

    listed = project.get_job(added.id)
    assert isinstance(listed, FunctionJob)
    assert listed.result() == 10
    # What was picked from one run stays that run's.
    old = later().get_job("odd", run=first.id)
    assert old.state == "failed"
    with pytest.raises(ValueError, match="odd 1"):
        old.result()
    with pytest.raises(ValueError, match="no job 'other'"):
        later().get_job("other")


def test_map_jobs_are_found_together(project, module, later):
    jobs = project.map_function(module.scale, range(12), num_jobs=11)
    project.map_function(module.fail, [1], num_jobs=1, job_name="named")
    run = project.run(async_=True)
    run.wait()

    found = later().get_function_jobs(jobs.name)
    assert found.results() == list(range(12))
    assert [job.id for job in found.jobs] == [job.id for job in jobs.jobs]
    assert found.jobs[10].result() == [10, 11]
    with pytest.raises(ValueError, match="bad 1"):
        later().get_function_jobs("named").results()
    with pytest.raises(ValueError, match="no map_function jobs"):
        later().get_function_jobs("other")


def test_old_runs_are_found(project, module, later):
    job = project.add_function(module.scale, (3,), job_name="old")
    run = project.run(async_=True)
    run.wait()
    directory = pathlib.Path(run.show()["run_dir"])
    day = json.loads((directory / "summary.json").read_text())["started_at"][:10]
    for path in directory.rglob("*"):
        if path.suffix == ".json" or path.name.endswith("_at"):
            path.write_text(path.read_text().replace(day, "2020-01-02"))
    call = pathlib.Path(job.command[3], "call.pkl")
    os.utime(call, (0, 0))
    assert later().runs() == []
    assert [item.id for item in later().list_runs()] == [run.id]
    assert job.result() == 3
    assert later().get_job("old").result() == 3


def test_missing_project_has_no_runs_or_jobs(project):
    assert project.list_runs() == []
    assert project.list_jobs() == []
    with pytest.raises(ValueError, match="has no run"):
        project.get_run()
    with pytest.raises(ValueError, match="failed requires a run"):
        project.list_jobs(failed=True)
