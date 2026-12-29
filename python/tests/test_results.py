"""Jobs that are commands answer with the methods that function jobs have."""

import concurrent.futures
import pickle
import sys
import time

import pytest
from rotari import JobError, RotariError


def test_command_result_is_none_or_raises_with_the_log(project):
    good = project.add(["echo", "fine"], job_name="good")
    bad = project.add(
        ["sh", "-c", "seq 1 20; printf 'lost\\033[2J disk\\n' >&2; exit 3"],
        job_name="bad",
    )
    apart = project.add(
        ["sh", "-c", "echo to-stdout; echo to-stderr >&2; exit 4"],
        log_mode="separate",
    )
    blocked = project.add(["true"], depends_on="bad", job_name="after")
    with pytest.raises(ValueError, match="has not been run"):
        good.result()
    project.run(async_=True)

    assert good.result(timeout=60) is None
    assert good.exception() is None
    with pytest.raises(JobError, match=r"job bad .*failed, exit code 3") as caught:
        bad.result(timeout=60)
    assert caught.value.exit_code == 3
    lines = str(caught.value).splitlines()
    assert lines[-2:] == ["20", "lost[2J disk"]
    assert "11" not in lines
    copy = pickle.loads(pickle.dumps(caught.value))
    assert (str(copy), copy.exit_code) == (str(caught.value), 3)

    error = apart.exception(timeout=60)
    assert error.exit_code == 4
    assert "to-stderr" in str(error)
    assert "to-stdout" not in str(error)
    assert "blocked" in str(blocked.exception(timeout=60))


def test_commands_and_functions_are_waited_for_alike(project, module):
    project.add_function(module.scale, (3,), job_name="function")
    project.add(["true"], job_name="command")
    project.add(["false"], job_name="failing")
    run = project.run(async_=True)
    ended = {
        job.name: job.exception() or job.result()
        for job in project.as_completed(run.list_jobs(), timeout=60)
    }
    assert (ended["function"], ended["command"]) == (3, None)
    assert isinstance(ended["failing"], JobError)


def test_command_timeout_and_cancel(project):
    job = project.add(["sleep", "300"])
    project.run(async_=True)
    with pytest.raises(TimeoutError):
        job.result(timeout=0)
    while not job.running():
        time.sleep(0.05)
    job.cancel()
    for ask in (job.result, job.exception):
        with pytest.raises(concurrent.futures.CancelledError):
            ask(timeout=60)
    assert job.cancelled()


def test_command_result_follows_a_retry(project, tmp_path):
    flaky = project.add(["test", "-e", "fixed"])
    steady = project.add(["true"])
    first = project.run(async_=True)
    assert flaky.exception(timeout=60).exit_code == 1
    (tmp_path / "fixed").touch()
    project.retry(async_=True)
    assert flaky.result(timeout=60) is None
    assert steady.result(timeout=60) is None
    assert flaky.exception(run=first).exit_code == 1


def test_array_answers_for_all_its_tasks(project):
    script = ["sh", "-c", "sleep $((ROTARI_ARRAY_TASK_ID - 1)); exit $CODE"]
    good = project.add(script, array="1-2", env={"CODE": 0})
    bad = project.add(
        ["sh", "-c", "exit $((ROTARI_ARRAY_TASK_ID - 1))"], array="1-3", job_name="arr"
    )
    assert not good.done()
    project.run(async_=True)
    assert good.result(timeout=60) is None
    assert good.done()
    assert not good.running()
    error = bad.exception(timeout=60)
    assert error.exit_code == 1
    assert "arr[2]" in str(error)
    assert {job.id for job in project.as_completed([good, bad])} == {good.id, bad.id}


def test_matrix_names_no_single_job(project):
    matrix = project.add(["true"], matrix=["X=1,2"])
    run = project.run(async_=True)
    with pytest.raises(ValueError, match="list_jobs"):
        matrix.result()
    assert [job.result(timeout=60) for job in run.list_jobs()] == [None, None]


def test_run_results_are_in_job_order(project, held, tmp_path):
    project.add(["true"], job_name="command")
    project.add_function(held.hold, ("go",))
    project.map_function(held.scale, [1, 2, 3], num_jobs=2)
    project.add(["true"], array="1-2")
    run = project.run(async_=True)
    with pytest.raises(TimeoutError):
        run.results(timeout=0)
    (tmp_path / "go").touch()
    assert run.results(timeout=60) == [None, "go", [1], [2, 3], None, None]
    assert project.get_run(run.id).results() == run.results()


def test_run_results_raise_or_hold_failures(project, module):
    project.add_function(module.scale, (3,))
    project.add_function(module.fail, (1,))
    project.add(["false"])
    project.map_function(module.odd_fails, [0, 1], num_jobs=1)
    run = project.run(async_=True)
    with pytest.raises(ValueError, match="bad 1"):
        run.results(timeout=60)
    value, raised, command, part = run.results(return_exceptions=True)
    assert value == 3
    assert str(raised) == "bad 1"
    assert isinstance(command, JobError)
    assert str(part) == "odd 1"


def test_log_is_the_jobs_own_output(project):
    text = "import sys; sys.stdout.buffer.write(b'1%\\r2%\\n\\xfflast')"
    job = project.add([sys.executable, "-c", text])
    apart = project.add(
        ["sh", "-c", "echo out; echo err >&2"], job_name="apart", log_mode="separate"
    )
    array = project.add(
        ["sh", "-c", "echo $ROTARI_ARRAY_TASK_ID"], job_name="a", array="1-2"
    )
    matrix = project.add(["true"], job_name="m", matrix="A=1,2")
    with pytest.raises(RotariError, match="queued and has no log yet"):
        job.log()
    first = project.run()
    assert job.log() == "1%\r2%\n\ufffdlast"
    assert job.log(tail=1) == "\ufffdlast"
    assert apart.log() == "out\nerr\n"
    assert apart.log(stream="stderr") == "err\n"
    tasks = [task for task in first.list_jobs() if (task.name or "").startswith("a[")]
    assert [task.log() for task in tasks] == ["1\n", "2\n"]
    with pytest.raises(RotariError, match="whole array"):
        array.log()
    with pytest.raises(ValueError, match="matrix"):
        matrix.log()
    for tail, error in ((0, ValueError), (True, TypeError), ("1", TypeError)):
        with pytest.raises(error, match="tail"):
            job.log(tail=tail)


def test_log_is_from_the_run_that_result_uses(project, tmp_path):
    count = f"echo x >> {tmp_path}/n; wc -l < {tmp_path}/n; exit 1"
    job = project.add(["sh", "-c", count])
    with pytest.raises(RotariError):
        project.run()
    first = project.get_run()
    with pytest.raises(RotariError):
        project.retry()
    assert int(job.log()) == 2
    assert int(job.log(run=first)) == int(first.list_jobs()[0].log()) == 1
