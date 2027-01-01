"""submitit's interface on rotari, with real jobs where submitit is installed."""

import asyncio
import functools
import json
import os
import pathlib
import pickle
import shutil
import signal
import subprocess
import sys
import time

import pytest

pytest.importorskip("submitit")

import submitit as original
from rotari import submitit

PACKAGE_ROOT = os.path.dirname(os.path.dirname(submitit.__file__))


@pytest.fixture
def executor(project, tmp_path, monkeypatch):
    # The jobs import this file's functions.
    here = os.path.dirname(__file__)
    monkeypatch.setenv("PYTHONPATH", f"{here}:{os.environ['PYTHONPATH']}")
    executor = submitit.AutoExecutor(
        folder=tmp_path / "logs", cluster="local", rotari=project
    )
    executor.update_parameters(timeout_min=1)
    return executor


def add(a, b):
    print(f"adding {a}")
    print("warned", file=sys.stderr)
    return a + b


def fail():
    raise ValueError("broken")


def identity(_=None):
    environment = original.JobEnvironment()
    return (
        environment.job_id,
        environment.global_rank,
        environment.num_tasks,
        os.environ.get("CUDA_VISIBLE_DEVICES"),
    )


class Counter:
    """Goes on from where a time limit stopped it."""

    def __init__(self):
        self.starts = 0

    def __call__(self, path, wanted):
        self.starts += 1
        with open(path, "a") as stream:
            stream.write("start\n")
        if self.starts < wanted:
            time.sleep(60)
        return self.starts

    def checkpoint(self, path, wanted):
        return original.helpers.DelayedSubmission(self, path, wanted)


def test_other_names_are_submitits():
    assert submitit.JobEnvironment is original.JobEnvironment
    assert submitit.helpers.Checkpointable is original.helpers.Checkpointable
    assert issubclass(submitit.AutoExecutor, original.AutoExecutor)
    with pytest.raises(AttributeError, match="no_such"):
        submitit.no_such  # noqa: B018


def test_submitted_call_returns_its_value(executor, project):
    job = executor.submit(add, 5, b=7)
    assert job.result() == 12
    assert job.exception() is None
    assert job.done()
    assert "adding 5" in job.stdout()
    assert "warned" in job.stderr()
    assert job.paths.stdout.is_file()
    run = project.get_run()
    assert run.id == job.run_id
    assert run.wait()["state"] == "succeeded"
    assert [item.name for item in run.list_jobs()] == ["add"]
    assert job.get_info()["State"] == job.state == "COMPLETED"
    assert project.list_jobs() == []


def test_job_can_be_found_again(executor):
    job = executor.submit(add, 1, 2)
    again = submitit.RotariJob(executor.folder, job.job_id)
    assert again.result() == 3
    assert pickle.loads(pickle.dumps(job)).result() == 3
    assert asyncio.run(job.awaitable().result()) == 3


def test_failure_is_raised(executor):
    job = executor.submit(fail)
    with pytest.raises(original.core.utils.FailedJobError, match="ValueError: broken"):
        job.result()
    executor.update_parameters(rotari_require_readable=["/no/such/file"])
    job = executor.submit(add, 1, 2)
    with pytest.raises(original.core.utils.UncompletedJobError, match="FAILED"):
        job.result()


def test_arrays_are_one_run(executor, project):
    jobs = executor.map_array(add, range(3), range(3))
    assert [job.result() for job in jobs] == [0, 2, 4]
    assert len({job.run_id for job in jobs}) == 1
    assert [job.job_id.split("_")[1] for job in jobs] == ["0", "1", "2"]
    with executor.batch():
        jobs = [executor.submit(identity) for _ in range(2)]
    assert [job.result()[0] for job in jobs] == [job.job_id for job in jobs]
    assert len(project.list_runs()) == 2
    one = executor.submit_array([functools.partial(add, 3, 4)])
    assert one[0].result() == 7


def test_tasks_of_a_job(executor):
    executor.update_parameters(tasks_per_node=2, gpus_per_node=1)
    job = executor.submit(identity)
    assert job.results() == [(job.job_id, rank, 2, "0") for rank in range(2)]
    for rank in range(2):
        assert "completed successfully" in job.task(rank).stdout() + (
            job.task(rank).stderr() or ""
        )


def test_checkpoint_goes_on_after_a_time_limit(executor, project, tmp_path):
    # Signalled halfway, as submitit's delay is longer than the limit.
    executor.update_parameters(timeout_min=1)
    executor._executor.parameters["timeout_min"] = 0.1
    job = executor.submit(Counter(), str(tmp_path / "starts"), 3)
    assert job.result() == 3
    assert (tmp_path / "starts").read_text() == "start\n" * 3
    assert project.get_run().wait()["state"] == "succeeded"
    job = executor.submit(time.sleep, 60)
    with pytest.raises(original.core.utils.FailedJobError, match="not checkpointable"):
        job.result()


def test_exit_code_of_a_requeue_alone_is_no_retry(executor, project):
    job = executor.submit(sys.exit, 75)
    with pytest.raises(original.core.utils.UncompletedJobError):
        job.result()
    shown = project.show(project.get_run())
    assert shown["jobs"][0]["exit_code"] == 1


def test_cancel(executor):
    jobs = executor.map_array(time.sleep, [60, 0])
    assert jobs[1].result() is None
    jobs[0].cancel()
    with pytest.raises(original.core.utils.UncompletedJobError, match="CANCELLED"):
        jobs[0].result()
    jobs[0].cancel()


def test_parameters_are_checked(executor, project, tmp_path):
    for name in ("retry", "array", "timeout"):
        with pytest.raises(ValueError, match=f"rotari_{name}"):
            executor.update_parameters(**{f"rotari_{name}": 1})
    with pytest.raises(NameError, match="slurm_no_such"):
        executor.update_parameters(slurm_no_such=1)
    executor.update_parameters(rotari_no_such=1)
    with pytest.raises(TypeError, match="no-such"):
        executor.submit(add, 1, 2)
    assert not list(executor.folder.glob("*.pkl"))
    pbs = submitit.AutoExecutor(tmp_path / "logs", cluster="pbs", rotari=project)
    with pytest.raises(ValueError, match=r"mem_gb.*rotari_executor_options"):
        pbs.update_parameters(mem_gb=4)


def test_queued_jobs_are_not_run_with_a_call(executor, project):
    project.add(["true"])
    with pytest.raises(ValueError, match="queue has jobs"):
        executor.submit(add, 1, 2)
    assert len(project.list_jobs()) == 1


def test_setup_runs_first(executor):
    executor.update_parameters(local_setup=["export GREETING=hello"])
    assert executor.submit(os.getenv, "GREETING").result() == "hello"

    executor.update_parameters(local_setup=["false", "echo hi"])
    with pytest.raises(original.core.utils.UncompletedJobError, match="FAILED"):
        executor.submit(os.getenv, "GREETING").result()


def test_debug_runs_here(project, tmp_path):
    executor = submitit.AutoExecutor(tmp_path / "logs", cluster="debug", rotari=project)
    assert executor.submit(os.getpid).result() == os.getpid()


def test_concurrent_submissions_get_their_own_runs(project, tmp_path):
    code = f"""
import json, operator
from rotari import Rotari, submitit
project = Rotari({project.executable!r}, basedir={str(project.basedir)!r}, project="demo")
executor = submitit.AutoExecutor({str(tmp_path / "logs")!r}, cluster="local", rotari=project)
jobs = [executor.submit(operator.add, index, 1) for index in range(3)]
print(json.dumps([[job.result() for job in jobs], [job.run_id for job in jobs]]))
"""
    drivers = [
        subprocess.Popen([sys.executable, "-c", code], stdout=subprocess.PIPE)
        for _ in range(3)
    ]
    outputs = [json.loads(driver.communicate(timeout=60)[0]) for driver in drivers]
    assert [values for values, _ in outputs] == [[1, 2, 3]] * 3
    assert len({run for _, runs in outputs for run in runs}) == 9


@pytest.fixture
def fake_srun(tmp_path, monkeypatch):
    """Enough of Slurm for submitit to choose it."""

    directory = tmp_path / "bin"
    directory.mkdir()
    (directory / "srun").write_text("#!/bin/sh\n")
    (directory / "srun").chmod(0o755)
    monkeypatch.setenv("PATH", f"{directory}:{os.environ['PATH']}")


def test_slurm_parameters_become_options(project, tmp_path, fake_srun, monkeypatch):
    executor = submitit.AutoExecutor(tmp_path / "logs", rotari=project)
    assert executor.cluster == "slurm"
    executor.update_parameters(
        name="train",
        timeout_min=60,
        mem_gb=4,
        gpus_per_node=2,
        tasks_per_node=2,
        slurm_partition="gpu",
        slurm_array_parallelism=3,
        slurm_additional_parameters={"mail-user": "a b"},
        rotari_tag=["idea=1"],
        rotari_executor_options=["--nice"],
    )
    seen = {}
    monkeypatch.setattr(project, "run", lambda **_: pytest.fail("stop here"))
    original_add = project.add

    def spy(command, **options):
        seen.update(options, command=command)
        return original_add(command, **options)

    monkeypatch.setattr(project, "add", spy)
    with pytest.raises(pytest.fail.Exception, match="stop here"):
        executor.map_array(add, range(5), range(5))
    assert seen["job_name"] == "train"
    assert seen["executor"] == "slurm"
    assert seen["array"] == "0-4"
    assert seen["array_concurrency"] == 3
    assert seen["tag"] == ["idea=1"]
    assert "timeout" not in seen
    options = seen["executor_options"]
    for option in (
        *("--partition=gpu", "--mem=4GB", "--time=60", "--gpus-per-node=2"),
        *("--ntasks-per-node=2", "--signal=USR2@90", "--mail-user='a b'", "--nice"),
    ):
        assert option in options
    assert not [option for option in options if "output" in option or "array" in option]
    assert '"num_tasks": 2' in seen["command"][-1]
    assert project.list_jobs() == []
    assert not list(executor.folder.glob("*.pkl"))
    assert pathlib.Path(executor.folder).is_dir()


def sleep_in(directory):
    rank = original.JobEnvironment().global_rank
    pathlib.Path(directory, f"pid{rank}").write_text(str(os.getpid()))
    time.sleep(60)


def wait_until(condition):
    deadline = time.monotonic() + 30
    while not condition():
        assert time.monotonic() < deadline
        time.sleep(0.1)


def alive(directory):
    for path in directory.glob("pid*"):
        try:
            os.kill(int(path.read_text()), 0)
        except ProcessLookupError:
            continue
        return True
    return False


@pytest.mark.parametrize("ending", ["cancel", "timeout"])
def test_tasks_end_with_their_job(executor, tmp_path, ending):
    executor.update_parameters(tasks_per_node=2)
    if ending == "timeout":
        executor._executor.parameters["timeout_min"] = 0.15
    job = executor.submit(sleep_in, str(tmp_path))
    wait_until(lambda: len(list(tmp_path.glob("pid*"))) == 2)
    if ending == "cancel":
        job.cancel()
    wait_until(lambda: job.done(force_check=True))
    wait_until(lambda: not alive(tmp_path))
    with pytest.raises(
        (
            original.core.utils.UncompletedJobError,
            original.core.utils.FailedJobError,
        )
    ):
        job.results()


# A second SIGTERM arrives at every line that handling the first one runs.
SIGNAL_TWICE = """
import signal, sys
from rotari import _submitit_job as job

def again(*_):
    signal.raise_signal(signal.SIGTERM)
    return again

def wait(tasks, signal_after, stopped):
    sys.settrace(again)
    signal.raise_signal(signal.SIGTERM)
    sys.settrace(None)
    return 0

job._link_logs = lambda folder: None
job._start = lambda settings: []
job._wait = wait
sys.exit(job.run_job({"folder": "", "srun": None, "signal_after": None}))
"""


def test_a_second_signal_while_stopping_does_not_hang():
    ended = subprocess.run([sys.executable, "-c", SIGNAL_TWICE], timeout=30)
    assert ended.returncode == 128 + signal.SIGTERM


def test_checkpoint_of_a_job_with_two_tasks(executor, project, tmp_path):
    executor.update_parameters(tasks_per_node=2)
    executor._executor.parameters["timeout_min"] = 0.2
    job = executor.submit(Counter(), str(tmp_path / "starts"), 2)
    assert job.results() == [2, 2]
    assert project.get_run().wait()["state"] == "succeeded"


def test_checkpoint_of_two_tasks_under_srun(tmp_path, monkeypatch):
    # srun waits for all tasks, and only the first asks for a retry.
    srun = tmp_path / "bin" / "srun"
    srun.parent.mkdir()
    srun.write_text(
        """#!/bin/bash
        shift
        export SLURM_NODEID=0 SLURM_NTASKS=2 SLURM_JOB_NUM_NODES=1
        SLURM_PROCID=0 SLURM_LOCALID=0 "$@" & first=$!
        SLURM_PROCID=1 SLURM_LOCALID=1 "$@" & second=$!
        while [ "$(wc -l < "$STARTS")" -lt 2 ]; do sleep 0.1; done
        kill -USR2 $first $second
        wait $first $second
        """
    )
    srun.chmod(0o755)
    starts = tmp_path / "starts"
    starts.touch()
    (tmp_path / "attempt").mkdir()
    (tmp_path / "attempt" / "output").touch()
    for name, value in (
        ("PATH", f"{srun.parent}:{os.environ['PATH']}"),
        ("PYTHONPATH", f"{PACKAGE_ROOT}:{os.path.dirname(__file__)}"),
        ("STARTS", starts),
        ("ROTARI_JOB_ID", "abc"),
        ("ROTARI_JOB_DIR", tmp_path / "attempt"),
        ("ROTARI_EXECUTOR", "slurm"),
    ):
        monkeypatch.setenv(name, str(value))
    monkeypatch.delenv("ROTARI_ARRAY_TASK_ID", raising=False)
    call = original.core.utils.DelayedSubmission(Counter(), str(starts), 9)
    call.set_timeout(1, 3)
    call.dump(tmp_path / "abc_submitted.pkl")
    settings = {"folder": str(tmp_path), "python": sys.executable, "num_tasks": 2}
    settings |= {"srun": [], "signal_after": None, "gpus": None}
    began = time.monotonic()
    ended = subprocess.run(
        [sys.executable, "-m", "rotari._submitit_job", json.dumps(settings)],
        timeout=50,
        check=False,
    )
    assert ended.returncode == 75
    assert time.monotonic() - began < 40
    saved = original.core.utils.DelayedSubmission.load(tmp_path / "abc_submitted.pkl")
    assert saved.function.starts == 1


def first_fails():
    if original.JobEnvironment().global_rank == 0:
        raise ValueError("broken")
    time.sleep(2)
    return "went on"


def test_a_failing_task_leaves_the_others(executor):
    executor.update_parameters(tasks_per_node=2)
    job = executor.submit(first_fails)
    assert job.task(1).result() == "went on"
    with pytest.raises(original.core.utils.FailedJobError, match="broken"):
        job.task(0).result()


def submit_identity(folder, executable, basedir):
    project = submitit.Rotari(executable, basedir=basedir, project="demo")
    executor = submitit.AutoExecutor(folder, cluster="local", rotari=project)
    executor.update_parameters(timeout_min=1)
    job = executor.submit(identity)
    return job.job_id, job.result()


def test_jobs_can_submit_jobs(executor, project, tmp_path):
    arguments = (str(tmp_path / "inner"), project.executable, str(project.basedir))
    jobs = executor.map_array(submit_identity, *([value] * 2 for value in arguments))
    for job in jobs:
        inner, (inner_id, rank, count, _) = job.result()
        assert inner_id == inner != job.job_id
        assert (rank, count) == (0, 1)


def nodes():
    environment = original.JobEnvironment()
    return environment.num_nodes, environment.node, environment.local_rank


def test_local_job_in_a_slurm_allocation(executor, monkeypatch):
    for name, value in (("JOB_NUM_NODES", 2), ("NODEID", 1), ("LOCALID", 1)):
        monkeypatch.setenv(f"SLURM_{name}", str(value))
    assert executor.submit(nodes).result() == (1, 0, 0)


def test_a_task_can_be_unpickled_alone(executor):
    executor.update_parameters(tasks_per_node=2)
    job = executor.submit(add, 1, 2)
    code = "import pickle, sys; print(pickle.load(sys.stdin.buffer).result())"
    ended = subprocess.run(
        [sys.executable, "-c", code],
        input=pickle.dumps(job.task(1)),
        capture_output=True,
        timeout=50,
        check=True,
    )
    assert ended.stdout == b"3\n"


def test_waiting_for_a_deleted_run_ends(executor, project):
    job = executor.submit(add, 1, 2)
    job.wait()
    run = project.get_run()
    run.wait()
    job.paths.result_pickle.unlink()
    shutil.rmtree(project.show(run)["run_dir"])
    again = submitit.RotariJob(executor.folder, job.job_id)
    again.watcher.clear()
    with pytest.raises(original.core.utils.UncompletedJobError, match="no longer"):
        again.result()


def test_interrupted_submission_leaves_the_queue_empty(executor, project, monkeypatch):
    original_add = project.add

    def interrupted(command, **options):
        original_add(command, **options)
        raise KeyboardInterrupt

    with monkeypatch.context() as patch:
        patch.setattr(project, "add", interrupted)
        with pytest.raises(KeyboardInterrupt):
            executor.submit(add, 1, 2)
    assert project.list_jobs() == []
    assert not list(executor.folder.glob("*.pkl"))
    assert executor.submit(add, 1, 2).result() == 3


def test_what_sbatch_says_is_in_the_error(project, tmp_path, fake_srun):
    sbatch = tmp_path / "bin" / "sbatch"
    sbatch.write_text("#!/bin/sh\necho 'invalid partition: nope' >&2\nexit 1\n")
    sbatch.chmod(0o755)
    executor = submitit.AutoExecutor(tmp_path / "logs", rotari=project)
    executor.update_parameters(slurm_partition="nope")
    job = executor.submit(add, 1, 2)
    with pytest.raises(
        original.core.utils.UncompletedJobError, match="invalid partition: nope"
    ):
        job.result()


def test_slurm_parameters_are_checked(project, tmp_path, fake_srun):
    executor = submitit.AutoExecutor(tmp_path / "logs", rotari=project)
    executor.update_parameters(slurm_additional_parameters={"job_name": "x"})
    with pytest.raises(ValueError, match="job_name"):
        executor.submit(add, 1, 2)
    executor.update_parameters(slurm_additional_parameters={})
    executor.update_parameters(slurm_dependency="afterok:12,afterany:54d38e985")
    with pytest.raises(ValueError, match="54d38e985 is not"):
        executor.submit(add, 1, 2)
    for value in ("singleton", "afterok:12:13_4,after:5+10", "afternotok:1_*?after:2"):
        submitit._check_dependency([f"dependency='{value}'"])
