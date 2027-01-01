"""Function jobs, run through the real binary where one is given."""

import concurrent.futures
import functools
import importlib
import json
import os
import pathlib
import re
import signal
import subprocess
import sys
import textwrap
import time
from unittest.mock import patch

import pytest
from rotari import JobError, Rotari
from rotari import functions as functions_module

PACKAGE_ROOT = os.path.dirname(os.path.dirname(functions_module.__file__))


def edit(module, old, new):
    path = pathlib.Path(module.__file__)
    text = path.read_text()
    assert old in text
    path.write_text(text.replace(old, new))


def saved_calls(tmp_path):
    directory = tmp_path / "state" / "functions"
    return list(directory.iterdir()) if directory.exists() else []


def test_function_and_command_share_a_run(project, module):
    project.add(["touch", "prepared"], job_name="prep")
    job = project.add_function(
        module.scale, (3,), {"factor": 2}, depends_on="prep", tag=["kind=f"]
    )
    assert job.name.startswith("scale-")
    assert job.command[-1] == "scale(3, factor=2)"
    run = project.run(async_=True)
    assert job.result(run=run) == 6
    assert job.result() == 6


def test_failures_raise_what_the_function_raised(project, module):
    failing = project.add_function(module.fail, (1,))
    unloadable = project.add_function(module.unloadable)
    leaving = project.add_function(module.leave)
    unchecked = project.add_function(
        module.scale, (1,), require_readable=["missing-file"]
    )
    run = project.run(async_=True)
    with pytest.raises(ValueError, match="bad 1") as caught:
        failing.result(run=run)
    assert "in fail" in str(caught.value.__cause__)
    with pytest.raises(JobError, match="Unloadable: one"):
        unloadable.result(run=run)
    with pytest.raises(SystemExit):
        leaving.result(run=run)
    with pytest.raises(JobError, match="missing-file"):
        unchecked.result(run=run)


def test_map_splits_items_and_retries_only_failed_calls(project, module, tmp_path):
    jobs = project.map_function(module.odd_fails, range(5), num_jobs=2)
    assert [job.command[-1] for job in jobs.jobs] == [
        "odd_fails(items 0-1 of 5)",
        "odd_fails(items 2-4 of 5)",
    ]
    run = project.run(async_=True)
    with pytest.raises(ValueError, match="odd 1"):
        jobs.results(run=run)
    values = jobs.results(run=run, return_exceptions=True)
    assert [values[0], values[2], values[4]] == [0, 20, 40]
    assert [str(values[1]), str(values[3])] == ["odd 1", "odd 3"]
    calls = tmp_path / "calls.txt"
    assert sorted(calls.read_text().split()) == list("01234")

    calls.unlink()
    (tmp_path / "fixed").touch()
    retried = project.retry(run_id=run.id, async_=True)
    assert jobs.results(run=retried) == [0, 10, 20, 30, 40]
    assert sorted(calls.read_text().split()) == ["1", "3"]


def test_result_of_a_carried_job(project, module):
    good = project.add_function(module.scale, (3,))
    project.add(["false"])
    run = project.run(async_=True)
    run.wait()
    retried = project.retry(run_id=run.id, async_=True)
    assert good.result(run=retried) == 3


def test_result_is_of_the_last_run_with_the_job(project, module, tmp_path):
    def run_unrelated():
        project.add(["true"])
        project.run(async_=True).wait()

    jobs = project.map_function(module.odd_fails, [1, 2], num_jobs=2)
    with pytest.raises(ValueError, match="has not been run"):
        jobs.results()
    first = project.run(async_=True)
    run_unrelated()
    with pytest.raises(ValueError, match="odd 1"):
        jobs.results()

    # A retry that another client starts, such as the Web UI.
    (tmp_path / "fixed").touch()
    other = Rotari(project.executable, basedir=project.basedir, project="demo")
    time.sleep(1.1)  # Runs of other clients are ordered by the second.
    other.retry(run_id=first.id, async_=True)
    run_unrelated()
    assert jobs.results() == [10, 20]
    with pytest.raises(ValueError, match="odd 1"):
        jobs.results(run=first)

    project.add(["true"])
    with pytest.raises(ValueError, match="is not in run"):
        jobs.results(run=project.run(async_=True))


def test_result_follows_a_retry_in_the_same_second(project, module, tmp_path):
    job = project.add_function(module.odd_fails, (1,))
    project.run(async_=True).wait()
    (tmp_path / "fixed").touch()
    project.retry(async_=True)
    assert job.result() == 10


def test_imported_function_runs_its_current_code(project, module):
    job = project.add_function(module.scale, (3,))
    edit(module, "return value * factor", "return 'edited'")
    assert job.result(run=project.run(async_=True)) == "edited"
    log = project.command("show", "--logs", "--job-id", job.id).stdout
    assert "changed after the job was added; running its current code" in log


SCRIPT = """
import sys
from rotari import Rotari

class Box:
    def __init__(self, value):
        self.value = value

offset = 10

def shift(box):
    if box.value < 0:
        raise ValueError("negative")
    return Box(box.value + offset)

project = Rotari(sys.argv[1], basedir=sys.argv[2], project="demo")
jobs = project.map_function(
    shift, [Box(1), Box(int(sys.argv[3]))], num_jobs=1, num_workers=int(sys.argv[4])
)
run = project.run(async_=True)
values = jobs.results(run=run, return_exceptions=True)
print([value.value if type(value) is Box else str(value) for value in values])
"""


def run_script(project, path, value, workers="1"):
    return subprocess.run(
        [
            sys.executable,
            str(path),
            project.executable,
            project.basedir,
            value,
            workers,
        ],
        capture_output=True,
        text=True,
        check=False,
    )


def test_script_function_is_saved_and_not_rerun_after_an_edit(project, tmp_path):
    pytest.importorskip("cloudpickle")
    script = tmp_path / "driver.py"
    script.write_text(SCRIPT)
    assert run_script(project, script, "2").stdout == "[11, 12]\n"
    assert run_script(project, script, "2", workers="2").stdout == "[11, 12]\n"
    assert run_script(project, script, "-1").stdout == "[11, 'negative']\n"

    log = project.command("show", "--failed-logs").stdout
    assert f"function __main__.shift, {script}:11 (code saved when added)" in log

    # Unedited code may be retried; edited code would silently be the old one.
    project.retry(async_=True).wait()
    script.write_text(SCRIPT.replace("negative", "below zero"))
    project.retry(async_=True).wait()
    log = project.command("show", "--failed-logs").stdout
    assert "would rerun the code saved then" in log
    assert "negative" not in log

    allowed = Rotari(
        project.executable,
        basedir=project.basedir,
        project="demo",
        env={**os.environ, "ROTARI_FUNCTION_ALLOW_STALE": "1"},
    )
    allowed.retry(async_=True).wait()
    assert "ValueError: negative" in project.command("show", "--failed-logs").stdout


def test_script_function_without_cloudpickle_is_refused(project, tmp_path):
    script = tmp_path / "driver.py"
    script.write_text("import sys\nsys.modules['cloudpickle'] = None\n" + SCRIPT)
    result = run_script(project, script, "2")
    assert "cannot save shift" in result.stderr
    assert "pip install cloudpickle" in result.stderr
    assert saved_calls(tmp_path) == []


def test_without_cloudpickle_imported_functions_work(project, module, monkeypatch):
    monkeypatch.setitem(sys.modules, "cloudpickle", None)
    job = project.add_function(functools.partial(module.scale, factor=2), (3,))
    assert job.result(run=project.run(async_=True)) == 6
    with pytest.raises(TypeError, match="pip install cloudpickle"):
        project.add_function(lambda: 1)


def test_refused_add_leaves_nothing_behind(project, module, tmp_path):
    with pytest.raises(TypeError, match="do not support: array"):
        project.add_function(module.scale, (1,), array="0-3")
    add = project.add
    added = []

    def fail_on_second(command, **options):
        if added:
            raise RuntimeError("refused")
        added.append(add(command, **options))
        return added[0]

    with (
        patch.object(project, "add", side_effect=fail_on_second),
        pytest.raises(RuntimeError, match="refused"),
    ):
        project.map_function(module.scale, [1, 2], num_jobs=2)
    assert added
    assert project.check()["queued"] == 0
    assert saved_calls(tmp_path) == []


@pytest.mark.parametrize(
    ("items", "num_jobs", "error"),
    [([1], 0, ValueError), ([], 1, ValueError), ([1], True, TypeError)],
)
def test_map_refuses_unusable_arguments(items, num_jobs, error):
    with pytest.raises(error):
        Rotari().map_function(len, items, num_jobs=num_jobs)


@pytest.mark.parametrize(("workers", "error"), [(0, ValueError), (1.5, TypeError)])
def test_map_refuses_unusable_num_workers(workers, error):
    with pytest.raises(error, match="num_workers"):
        Rotari().map_function(len, ["a"], num_jobs=1, num_workers=workers)


def test_job_without_the_state_directory_says_so(tmp_path):
    result = subprocess.run(
        [sys.executable, "-m", "rotari._function_job", str(tmp_path / "gone"), "f()"],
        capture_output=True,
        text=True,
        check=False,
        env={**os.environ, "PYTHONPATH": PACKAGE_ROOT},
    )
    assert result.returncode == 1
    assert "is not on this host" in result.stderr


def test_log_shows_each_item_with_its_output_in_order(project, module):
    source = pathlib.Path(module.__file__)
    source.write_text(
        source.read_text() + "\ndef loud(x):\n    print('in', x)\n    1 / x\n"
    )
    importlib.reload(module)
    jobs = project.map_function(module.loud, [1, 0, 2], num_jobs=1)
    project.run(async_=True).wait()
    log = project.command("show", "--logs", "--job-id", jobs.jobs[0].id).stdout
    expected = [
        "===== rotari: item 0: loud(1) =====",
        "in 1",
        "===== rotari: returned None in ",
        "===== rotari: item 1: loud(0) =====",
        "in 0",
        "===== rotari: failed after ",
        "ZeroDivisionError",
        "===== rotari: item 2: loud(2) =====",
        "in 2",
        "===== rotari: 1 of 3 calls failed =====",
    ]
    lines = iter(log[log.index(expected[0]) :].splitlines())
    for text in expected:
        assert any(line.startswith(text) for line in lines), (text, log)
    assert "RuntimeWarning" not in log


def test_separate_logs_both_name_the_items(project, module):
    project.map_function(module.odd_fails, [0, 1], num_jobs=1, log_mode="separate")
    run = project.run(async_=True)
    run.wait()
    attempts = pathlib.Path(run.show()["run_dir"]).glob("*/attempts/*")
    (attempt,) = attempts
    logs = {
        path.name: path.read_text() for path in attempt.iterdir() if "std" in path.name
    }
    assert len(logs) == 2, list(attempt.iterdir())
    for text in logs.values():
        assert "===== rotari: item 0: odd_fails(0) =====" in text
        assert "===== rotari: item 1: odd_fails(1) =====" in text
    assert sum("ValueError: odd 1" in text for text in logs.values()) == 1


class Array:
    dtype = "float32"

    def __init__(self, *shape):
        self.shape = shape

    def item(self):
        return 0.5


class Broken:
    @property
    def shape(self):
        raise RuntimeError("no shape")

    def __repr__(self):
        raise RuntimeError("no repr")


POSIX_PATH = type(pathlib.Path()).__name__


@pytest.mark.parametrize(
    ("value", "text"),
    [
        (None, "None"),
        (0.93, "float: 0.93"),
        ("two\nlines", r"str: 'two\nlines'"),
        ({"loss": 0.1, "best": [1, 2]}, "dict: {'loss': 0.1, 'best': [1, 2]}"),
        (pathlib.Path("a.wav"), f"{POSIX_PATH}: {POSIX_PATH}('a.wav')"),
        (
            {
                "id": "S01",
                "audio": Array(3, 4),
                "text": [0] * 60,
                "more": {"a": Array(2)},
            },
            "dict: {'id': 'S01', 'audio': <Array (shape (3, 4), float32)>, "
            "'text': <list (length 60)>, 'more': <dict (length 1)>}",
        ),
        (
            {"wav": "/data/" + "x" * 200 + "/S01.wav", "broken": Broken()},
            f"dict: {{'wav': '/data/{'x' * 24}...{'x' * 39}/S01.wav', "
            "'broken': <Broken>}",
        ),
        (
            dict.fromkeys(range(1000), 0),
            f"dict: {{{', '.join(f'{key}: 0' for key in range(20))}, ...}}",
        ),
        ("x" * 1000, "str (length 1000)"),
        (list(range(1000)), "list (length 1000)"),
        ([10**90, 10**90, 10**90], "list (length 3)"),
        (Array(3, 4), "Array (shape (3, 4), float32)"),
        (Array(), "Array: 0.5"),
        ([Broken()], "list (length 1)"),
        (Broken(), "Broken"),
    ],
)
def test_describe_shows_small_plain_values(value, text):
    assert functions_module.describe(value) == text


def test_describe_accepts_a_list_in_itself():
    value = []
    value.append(value)
    assert functions_module.describe(value) == "list (length 1)"


def test_describe_bounds_a_dict_with_long_entries():
    value = {f"{key}" * 300: "x" * 300 for key in range(1000)}
    assert len(functions_module.describe(value)) < 700
    value["self"] = value
    assert functions_module.describe({"self": value, "a": Broken()}) == (
        "dict: {'self': <dict (length 1001)>, 'a': <Broken>}"
    )


def test_log_says_how_long_each_call_took(project, module):
    path = pathlib.Path(module.__file__)
    path.write_text(
        path.read_text()
        + "\ndef slow(x):\n    import time\n    time.sleep(0.3)\n    return 1 / x\n"
    )
    importlib.reload(module)
    jobs = project.map_function(module.slow, [1, 0], num_jobs=1)
    project.run(async_=True).wait()
    log = job_log(project, jobs.jobs[0])
    returned = re.search(r"rotari: returned float: 1.0 in (.*) s =====", log)
    failed = re.search(r"rotari: failed after (.*) s =====", log)
    assert returned, log
    assert float(returned[1]) >= 0.3
    assert failed, log
    assert float(failed[1]) >= 0.3


def job_log(project, job):
    return project.command("show", "--logs", "--job-id", job.id).stdout


def test_log_names_the_function_its_file_and_the_call(project, module):
    source = pathlib.Path(module.__file__)
    source.write_text(
        source.read_text()
        + textwrap.dedent(
            """
            import contextlib

            @contextlib.contextmanager
            def nothing():
                yield

            @nothing()
            def decorated(values, *, flag):
                return len(values)
            """
        )
    )
    importlib.reload(module)
    line = 1 + source.read_text().splitlines().index("@nothing()")
    job = project.add_function(module.decorated, ([0] * 1000,), {"flag": True})
    edit(module, "return len(values)", "return -1")
    assert job.result(run=project.run(async_=True)) == -1
    log = job_log(project, job)
    origin = f"function jobcode.decorated, {source}:{line} (imported)"
    assert f"===== rotari: {origin} =====" in log
    call = "decorated(<list (length 1000)>, flag=True)"
    assert f"===== rotari: {call} =====\n===== rotari: returned int: -1 in " in log
    # The decorator is in contextlib, whose file did not change.
    assert f"{source} changed after the job was added" in log


PARALLEL = """
import os, pathlib, signal, sys, time

def meet(name):
    # Each of two calls waits for the other, so they must overlap.
    print("first", name)
    pathlib.Path(name).touch()
    deadline = time.time() + 30
    while len(list(pathlib.Path().glob("meet-*"))) < 2:
        if time.time() > deadline:
            raise TimeoutError(name)
        time.sleep(0.01)
    os.system(f"echo child {name}")
    print("last", name, file=sys.stderr)
    return name

def die_once(value):
    if value == 1 and not pathlib.Path("fixed").exists():
        print("about to die")
        os.kill(os.getpid(), signal.SIGKILL)
    return value
"""


@pytest.fixture
def parallel(module):
    path = pathlib.Path(module.__file__)
    path.write_text(path.read_text() + PARALLEL)
    return importlib.reload(module)


@pytest.mark.parametrize("log_mode", ["merge", "separate"])
def test_workers_overlap_and_keep_each_items_output_together(
    project, parallel, log_mode
):
    names = ["meet-a", "meet-b"]
    jobs = project.map_function(
        parallel.meet, names, num_jobs=1, num_workers=2, log_mode=log_mode
    )
    run = project.run(async_=True)
    assert jobs.results(run=run) == names
    (attempt,) = pathlib.Path(run.show()["run_dir"]).glob("*/attempts/*")
    assert not (attempt / "items").exists()
    if log_mode == "merge":
        outputs = {"output": ["first {0}", "child {0}", "last {0}"]}
    else:
        outputs = {"stdout": ["first {0}", "child {0}"], "stderr": ["last {0}"]}
    for file, lines in outputs.items():
        log = (attempt / file).read_text()
        for index, name in enumerate(names):
            block = [
                f"===== rotari: item {index}: meet('{name}') =====",
                *(line.format(name) for line in lines),
                f"===== rotari: returned str: '{name}' in ",
            ]
            assert "\n".join(block) in log


def test_failed_calls_in_workers_are_retried_alone(project, module, tmp_path):
    jobs = project.map_function(module.odd_fails, range(5), num_jobs=1, num_workers=3)
    run = project.run(async_=True)
    values = jobs.results(run=run, return_exceptions=True)
    assert [values[0], values[2], values[4]] == [0, 20, 40]
    assert [str(values[1]), str(values[3])] == ["odd 1", "odd 3"]
    (tmp_path / "calls.txt").unlink()
    (tmp_path / "fixed").touch()
    retried = project.retry(run_id=run.id, async_=True)
    assert jobs.results(run=retried) == [0, 10, 20, 30, 40]
    assert sorted((tmp_path / "calls.txt").read_text().split()) == ["1", "3"]


def test_dead_worker_fails_the_job_and_a_retry_finishes_it(project, parallel, tmp_path):
    jobs = project.map_function(parallel.die_once, range(6), num_jobs=1, num_workers=2)
    run = project.run(async_=True)
    with pytest.raises(JobError, match="worker process died"):
        jobs.results(run=run)
    log = job_log(project, jobs.jobs[0])
    assert "about to die" in log
    assert "a worker process died" in log
    (tmp_path / "fixed").touch()
    assert jobs.results(run=project.retry(run_id=run.id, async_=True)) == list(range(6))


def test_workers_warn_about_shared_cpus_and_gpus(project, module):
    job = project.map_function(
        module.scale,
        [1, 2],
        num_jobs=1,
        num_workers=2,
        assume_cpus=1,
        assume_gpus=1,
    ).jobs[0]
    project.run(async_=True).wait()
    log = job_log(project, job)
    assert "warning: 2 workers share the job's 1 CPUs" in log
    assert "warning: all 2 workers see the same 1 GPUs" in log


def test_result_waits_for_its_job_only_as_long_as_asked(project, held, tmp_path):
    quick = project.add_function(held.scale, (3,))
    slow = project.add_function(held.hold, ("go",), job_name="slow")
    both = project.map_function(held.hold, ["now", "go"], num_jobs=2)
    assert not quick.done()
    run = project.run(async_=True)
    (tmp_path / "now").touch()

    # The run goes on, but this job and this part have ended.
    assert quick.result() == 3
    assert quick.done()
    assert both.jobs[0].result() == ["now"]
    assert not slow.done()
    assert not both.done()
    for seconds in (0, 0.3):
        start = time.monotonic()
        with pytest.raises(TimeoutError, match="1 of 1 jobs have not ended: slow"):
            slow.result(timeout=seconds)
        assert time.monotonic() - start >= seconds
    with pytest.raises(TimeoutError, match="1 of 2 jobs"):
        both.results(timeout=0)

    # A timeout leaves the job alone.
    (tmp_path / "go").touch()
    assert slow.result(timeout=60) == "go"
    assert both.results() == ["now", "go"]
    assert both.done()
    assert run.wait()["state"] == "succeeded"


def test_result_waits_for_an_automatic_retry(project, module, tmp_path):
    job = project.add_function(module.odd_fails, (1,), retry=1, retry_delay="2s")
    project.run(async_=True)
    calls = tmp_path / "calls.txt"
    while not calls.exists():
        time.sleep(0.01)
    time.sleep(0.5)
    assert not job.done()
    (tmp_path / "fixed").touch()
    assert job.result(timeout=60) == 10


def test_blocked_function_ends_without_a_result(project, module):
    project.add(["false"], job_name="prep")
    job = project.add_function(module.scale, (3,), depends_on="prep")
    project.run(async_=True)
    with pytest.raises(JobError, match="blocked"):
        job.result(timeout=60)
    assert job.done()


def test_result_of_an_interrupted_run_raises(project, held, tmp_path):
    job = project.add_function(held.hold, ("go",))
    run = project.run(async_=True)
    owner = pathlib.Path(project.basedir, "projects/demo/runs", run.id)
    pid = json.loads((owner / "coordinator_owner.json").read_text())["pid"]
    command = subprocess.run(
        ["ps", "-ww", "-o", "args=", "-p", str(pid)],
        capture_output=True,
        text=True,
        check=True,
    )
    assert str(tmp_path) in command.stdout
    os.kill(pid, signal.SIGKILL)
    with pytest.raises(JobError, match=r"(?s)was interrupted.*rotari continue"):
        job.result(timeout=60)
    (tmp_path / "go").touch()


def test_job_answers_like_a_future(project, held, tmp_path):
    good = project.add_function(held.scale, (3,))
    bad = project.add_function(held.fail, (1,))
    part = project.map_function(held.odd_fails, [0, 1], num_jobs=1).jobs[0]
    held_job = project.add_function(held.hold, ("never",))
    waiting = project.add_function(held.scale, (1,), depends_on=held_job.name)
    for job in (good, held_job):
        assert not job.running()
        assert not job.cancelled()
    project.run(async_=True)

    assert good.exception() is None
    assert str(bad.exception()) == "bad 1"
    assert str(part.exception()) == "odd 1"
    assert not bad.cancelled()
    while not held_job.running():
        time.sleep(0.05)
    with pytest.raises(TimeoutError):
        held_job.exception(timeout=0)
    held_job.cancel()
    for ask in (held_job.result, held_job.exception):
        with pytest.raises(concurrent.futures.CancelledError):
            ask(timeout=60)
    assert held_job.cancelled()
    assert held_job.done()
    assert not held_job.running()
    assert isinstance(waiting.exception(timeout=60), JobError)


def test_as_completed_yields_jobs_as_they_end(project, held, tmp_path):
    with pytest.raises(ValueError, match="has not been run"):
        list(project.as_completed([project.add_function(held.scale, (1,))]))
    project.reset()
    slow = project.add_function(held.hold, ("go",), job_name="slow")
    project.run(async_=True)
    # From another run, and one of them a command.
    quick = project.add_function(held.scale, (3,))
    command = project.add(["false"])
    project.run(async_=True)

    completed = project.as_completed([slow, quick, command], timeout=60)
    assert {next(completed).id, next(completed).id} == {quick.id, command.id}
    with pytest.raises(TimeoutError, match="1 of 1 jobs have not ended: slow"):
        list(project.as_completed([slow], timeout=0))
    (tmp_path / "go").touch()
    assert [job.result() for job in completed] == ["go"]
    assert list(project.as_completed([])) == []


def test_run_wait_takes_seconds(project, held, tmp_path):
    project.add_function(held.hold, ("go",), timeout=60)
    run = project.run(async_=True)
    for seconds in (0, 0.2):
        assert run.wait(timeout=seconds)["state"] == "running"
    (tmp_path / "go").touch()
    assert run.wait(timeout=60)["state"] == "succeeded"


def test_jobs_of_a_map_can_be_iterated(project):
    jobs = project.map_function(abs, [-1, -2, -3], num_jobs=2)
    project.run()
    assert len(jobs) == 2
    assert [job.id for job in jobs] == [jobs[0].id, jobs[1].id]
    assert {job.id for job in project.as_completed(jobs)} == {job.id for job in jobs}


def test_function_arguments_given_as_options_are_explained(project):
    with pytest.raises(TypeError, match=r"lr.*args=\(\.\.\.\) and kwargs="):
        project.add_function(abs, lr=0.1)
    with pytest.raises(TypeError, match=r"lr.*functools\.partial"):
        project.map_function(abs, [1], num_jobs=1, lr=0.1)
    assert project.list_jobs() == []


def start_another(executable, basedir):
    """Use the client in a job, whose variables are defaults for options."""

    project = Rotari(executable, basedir=basedir, project="inner")
    assert project.list_jobs() == []
    job = project.add_function(abs, (-3,))
    project.run()
    assert project.get_job(job.name).done()
    return job.result(), job.name, job.id


def test_jobs_can_use_the_client(project, monkeypatch):
    here = os.path.dirname(__file__)
    monkeypatch.setenv("PYTHONPATH", f"{here}:{os.environ['PYTHONPATH']}")
    arguments = (project.executable, str(project.basedir))
    job = project.add_function(start_another, arguments, job_name="outer")
    project.run(run_name="outer-run")
    value, name, inner = job.result()
    assert (value, name[:4]) == (3, "abs-")
    assert inner != job.id
