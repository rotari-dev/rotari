"""Run a call that rotari.submitit saved, and tell submitit about its job.

A job runs ``python -m rotari._submitit_job SETTINGS``, which starts one process
for each task, with srun on Slurm. A task runs submitit's own code, which writes
the result to submitit's folder.

Sonar reports the commands made from SETTINGS as argument injection. They are
intended, and marked NOSONAR: rotari.submitit wrote SETTINGS into the job's own
command, and whoever can change that can already make the job run any command.
"""

from __future__ import annotations

import json
import os
import pathlib
import shlex
import signal
import subprocess
import sys
import time
from collections.abc import Mapping, Sequence
from typing import Any

from submitit.core import job_environment, logger, plugins, utils

# The job asks to be started again, to go on from a checkpoint.
REQUEUE_EXIT_CODE = 75
_REQUEUE_FILE = "submitit-requeue"
_PREFIX = "SUBMITIT_ROTARI_"
# Seconds that tasks get to end by themselves; less than rotari gives the job.
_GRACE = 3


class RotariJobEnvironment(job_environment.JobEnvironment):
    """What ``submitit.JobEnvironment()`` gives in such a job."""

    _env = {  # noqa: RUF012
        name: _PREFIX + name.upper()
        for name in (
            *("job_id", "array_job_id", "array_task_id", "num_tasks", "num_nodes"),
            *("node", "global_rank", "local_rank"),
        )
    }

    @property
    def hostnames(self) -> Sequence[str]:
        if self.num_nodes == 1:
            return [self.hostname]
        slurm = plugins.get_job_environments()["slurm"]
        return slurm.hostnames

    def _requeue(self, countdown: int) -> None:
        # Every task's exit code counts, so the job reads the wish from a file.
        pathlib.Path(os.environ["ROTARI_JOB_DIR"], _REQUEUE_FILE).touch()
        logger.get_logger().info(
            f"Asked rotari for a retry ({countdown} timeouts left)"
        )
        sys.exit(REQUEUE_EXIT_CODE)


def _paths(folder: str, rank: int) -> utils.JobPaths:
    return utils.JobPaths(folder, _job_id(), rank)


def _job_id() -> str:
    # rotari names an array's task ID-TASK, and submitit ID_TASK.
    return os.environ["ROTARI_JOB_ID"].replace("-", "_")


def _link_logs(folder: str) -> None:
    """Show rotari's log of this attempt where submitit looks for the job's."""

    directory = pathlib.Path(os.environ["ROTARI_JOB_DIR"])
    paths = _paths(folder, 0)
    paths.folder.mkdir(parents=True, exist_ok=True)
    separate = (directory / "stdout").exists()
    links = {paths.stdout: directory / ("stdout" if separate else "output")}
    if separate:
        links[paths.stderr] = directory / "stderr"
    for link, target in links.items():
        link.unlink(missing_ok=True)
        link.symlink_to(target)


def _start(settings: Mapping[str, Any]) -> list[subprocess.Popen[bytes]]:
    # `python` is a shell command, such as one that starts a container.
    command = f"{settings['python']} -u -m rotari._submitit_job --task"
    task = ["bash", "-c", f"exec {command} {shlex.quote(settings['folder'])}"]
    # A job that submitted this one from within leaves its own.
    environ = {
        name: value
        for name, value in os.environ.items()
        if not name.startswith(_PREFIX)
    }
    environ["SUBMITIT_EXECUTOR"] = "rotari"
    if settings["gpus"] is not None and os.environ["ROTARI_EXECUTOR"] == "local":
        environ["CUDA_VISIBLE_DEVICES"] = ",".join(map(str, range(settings["gpus"])))
    if settings["srun"] is not None:
        command = ["srun", "--unbuffered", *settings["srun"], *task]
        # srun does not take this from the job.
        if "SLURM_CPUS_PER_TASK" in os.environ:
            environ.setdefault("SRUN_CPUS_PER_TASK", os.environ["SLURM_CPUS_PER_TASK"])
        return [subprocess.Popen(command, env=environ)]  # NOSONAR
    count = settings["num_tasks"]
    return [
        subprocess.Popen(  # NOSONAR
            task,
            env={
                **environ,
                _PREFIX + "NUM_TASKS": str(count),
                _PREFIX + "NUM_NODES": "1",
                _PREFIX + "NODE": "0",
                _PREFIX + "GLOBAL_RANK": str(rank),
                _PREFIX + "LOCAL_RANK": str(rank),
            },
        )
        for rank in range(count)
    ]


def _requeued() -> bool:
    # Opening the directory makes NFS look for files that another host has made.
    return _REQUEUE_FILE in os.listdir(os.environ["ROTARI_JOB_DIR"])


def _wait(
    tasks: Sequence[subprocess.Popen[bytes]],
    signal_after: float | None,
    stopped: Sequence[int],
) -> int:
    """Return the first failing exit code, or 0.

    Signal the tasks before the time limit. End them once ``stopped`` has a signal, and
    also once the first one has asked for a retry: the others do not know of it.
    """

    started = checked = time.monotonic()
    kill_at = None
    while running := [task for task in tasks if task.poll() is None]:
        time.sleep(0.1)
        now = time.monotonic()
        if kill_at is not None:
            if now >= kill_at:
                for task in running:
                    task.kill()
        elif stopped:
            # submitit's tasks ignore SIGTERM.
            for task in running:
                task.send_signal(signal.SIGINT)
            kill_at = now + _GRACE
        elif now - checked >= 1:
            checked = now
            if _requeued():
                kill_at = now + _GRACE
        if signal_after is not None and now - started >= signal_after:
            signal_after = None
            for task in running:
                task.send_signal(RotariJobEnvironment._usr_sig())
    codes = [task.returncode for task in tasks if task.returncode]
    return 0 if not codes else codes[0] if codes[0] > 0 else 128 - codes[0]


def run_job(settings: Mapping[str, Any]) -> int:
    # Not an Event: a cancel sends SIGTERM twice, to the process group and to this
    # process, and the second would wait forever for the lock the first one holds.
    stopped: list[int] = []

    def stop(number: int, _: object) -> None:
        # Slurm ends srun's tasks itself, after giving them time for a checkpoint.
        if settings["srun"] is None:
            stopped.append(number)

    for number in (signal.SIGTERM, signal.SIGINT):
        signal.signal(number, stop)
    _link_logs(settings["folder"])
    code = _wait(_start(settings), settings["signal_after"], stopped)
    if stopped:
        return code or 128 + signal.SIGTERM
    if _requeued():
        return REQUEUE_EXIT_CODE
    # Only a checkpoint may ask for a retry.
    return 1 if code == REQUEUE_EXIT_CODE else code


def run_task(folder: str) -> None:
    from submitit.core.submission import process_job

    if _PREFIX + "GLOBAL_RANK" not in os.environ:
        # srun started this task, and knows best how many it started.
        for name, variable in (
            ("GLOBAL_RANK", "SLURM_PROCID"),
            ("LOCAL_RANK", "SLURM_LOCALID"),
            ("NODE", "SLURM_NODEID"),
            ("NUM_TASKS", "SLURM_NTASKS"),
            ("NUM_NODES", "SLURM_JOB_NUM_NODES"),
        ):
            os.environ[_PREFIX + name] = os.environ[variable]
    job_id, _, index = _job_id().partition("_")
    os.environ[_PREFIX + "JOB_ID"] = job_id
    if index:
        os.environ[_PREFIX + "ARRAY_JOB_ID"] = job_id
        os.environ[_PREFIX + "ARRAY_TASK_ID"] = index
    rank = int(os.environ[_PREFIX + "GLOBAL_RANK"])
    paths = _paths(folder, rank)
    if rank:
        # The first task's output is the job's log.
        merged = os.path.sameopenfile(1, 2)
        with paths.stdout.open("a") as stream:
            os.dup2(stream.fileno(), 1)
        with (paths.stdout if merged else paths.stderr).open("a") as stream:
            os.dup2(stream.fileno(), 2)
    # Left by an attempt that was killed while it wrote; submitit would refuse.
    for path in (paths.result_pickle, *(() if rank else (paths.submitted_pickle,))):
        path.with_suffix(path.suffix + ".save_tmp").unlink(missing_ok=True)
    # Where the package is on the path but not installed, submitit has no entry
    # point to find this by.
    environments: Any = plugins.get_job_environments()
    environments.setdefault("rotari", RotariJobEnvironment())
    process_job(folder)


def main() -> int:
    if sys.argv[1] == "--task":
        run_task(sys.argv[2])
        return 0
    return run_job(json.loads(sys.argv[1]))


if __name__ == "__main__":
    # Not this module's second copy, whose class submitit would not know.
    from rotari._submitit_job import main as imported_main

    sys.exit(imported_main())
