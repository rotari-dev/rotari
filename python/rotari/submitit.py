"""submitit's interface with rotari running the jobs.

Replace ``import submitit`` with ``from rotari import submitit``. ``AutoExecutor``
then submits through rotari; every other name is submitit's own.
"""

from __future__ import annotations

import contextlib
import fcntl
import json
import pathlib
import re
import shlex
import sys
import threading
import time
import uuid
from collections.abc import Iterator, Mapping, Sequence
from typing import Any

try:
    import submitit as _submitit
except ImportError as error:
    raise ImportError("rotari.submitit needs: pip install submitit") from error

from submitit.core import core, logger, utils
from submitit.slurm import slurm

from ._submitit_job import REQUEUE_EXIT_CODE
from .client import Job, Rotari, RotariError, Run
from .handles import discard_queued

_PREFIX = "rotari_"
# Executors without a submitit counterpart: their options are the user's to give.
_OTHER_EXECUTORS = ("ssh", "pbs", "lsf", "sge", "condor")
_UNTRANSLATED = ("mem_gb", "cpus_per_task", "gpus_per_node")
# Options of add() that this module sets.
_OWN_OPTIONS = (
    *("array", "array_concurrency", "matrix", "matrix_exclude", "executor", "job_name"),
    *("log_mode", "retry", "retry_on", "no_retry_on", "timeout", "dry_run"),
)
# What sbatch gets from rotari instead.
_OWN_SBATCH = ("output", "error", "open-mode", "job-name", "array")
# submitit counts the time limits itself; preemptions have no limit there.
_MAX_REQUEUES = 100
# rotari's exit code for something that does not exist.
_NOT_FOUND = 4
_SLURM_ID = r"\d+(_(\d+|\*))?(\+\d+)?"
_THREADS = threading.Lock()
_STATES = {"succeeded": "COMPLETED", "failed": "FAILED", "cancelled": "CANCELLED"}


def __getattr__(name: str) -> Any:
    return getattr(_submitit, name)


class _Watcher(core.InfoWatcher):
    """Ask rotari for the states of all unfinished jobs, one call for each run."""

    def __init__(self) -> None:
        super().__init__(delay_s=30)
        self._runs: dict[str, tuple[Rotari, str]] = {}

    def register(self, job: RotariJob) -> None:
        self._runs[job.job_id] = job._rotari, job._run_id
        self.register_job(job.job_id)

    def get_state(self, job_id: str, mode: str = "standard") -> str:
        return self.get_info(job_id, mode=mode).get("State") or "UNKNOWN"

    def update(self) -> None:
        runs: dict[str, tuple[Rotari, list[str]]] = {}
        for job_id in self._registered - self._finished:
            client, run_id = self._runs[job_id]
            runs.setdefault(run_id, (client, []))[1].append(job_id)
        for run_id, (client, job_ids) in runs.items():
            self._num_calls += 1
            try:
                shown = client._json_object("show", {"run_id": run_id})
            except Exception as error:
                if (
                    isinstance(error, RotariError)
                    and error.result.returncode == _NOT_FOUND
                ):
                    self._read({"run_id": run_id}, job_ids)
                    continue
                logger.get_logger().warning(f"Could not read run {run_id}: {error}")
                continue
            self._read(shown, job_ids)
        self._last_status_check = time.time()
        self._finished |= {
            job_id
            for job_id in self._registered - self._finished
            if self.is_done(job_id, mode="cache")
        }

    def _read(self, shown: Mapping[str, Any], job_ids: Sequence[str]) -> None:
        items = {item["job_id"]: item for item in shown.get("jobs") or ()}
        for job_id in job_ids:
            item = items.get(_rotari_id(job_id))
            if item is None:
                item = {"message": "rotari no longer has its record"}
                state = "DELETED"
            elif item.get("finished"):
                state = _STATES.get(item["state"], "FAILED")
            elif shown.get("lifecycle") != "running":
                # rotari continue can still finish it.
                state = "INTERRUPTED"
            else:
                state = "RUNNING" if item["state"] == "running" else "PENDING"
            self._info_dict[job_id] = {
                "JobID": job_id,
                "State": state,
                "RunID": str(shown["run_id"]),
                "Status": str(item.get("status") or ""),
                "Message": str(item.get("message") or ""),
            }


def _rotari_id(job_id: str) -> str:
    """submitit names an array's task ID_TASK, and rotari ID-TASK."""

    return job_id.replace("_", "-")


def _record(paths: utils.JobPaths) -> pathlib.Path:
    return paths._format_id(paths.folder / "%j_rotari.json")


class RotariJob(core.Job[core.R]):
    """A submitit job that runs in a rotari run, whose ID is ``run_id``."""

    watcher = _Watcher()
    _results_timeout_s = 5

    def _register_in_watcher(self) -> None:
        record = json.loads(_record(self.paths).read_text(encoding="utf-8"))
        self._run_id = record.pop("run_id")
        self._rotari = Rotari(**record)
        self.watcher.register(self)

    @property
    def run_id(self) -> str:
        return self._run_id

    def cancel(self, check: bool = True) -> None:
        job_id = _rotari_id(self.job_id)
        try:
            self._rotari.command("cancel", "--run-id", self._run_id, "--job-id", job_id)
        except Exception:
            if check and not self.watcher.is_done(self.job_id, mode="force"):
                raise

    def _get_outcome_and_result(self) -> tuple[str, Any]:
        try:
            return super()._get_outcome_and_result()
        except utils.UncompletedJobError as error:
            info = self.get_info(mode="cache")
            notes = [info["Message"]] if info.get("Message") else []
            if info.get("State") == "INTERRUPTED":
                notes.append(
                    "rotari stopped watching the job, which may still run; go on with: "
                    f"rotari continue --run-id {self._run_id}"
                )
            if not notes:
                raise
            raise utils.UncompletedJobError("\n".join([str(error), *notes])) from None

    def __getstate__(self) -> dict[str, Any]:
        # The record in the folder has it.
        return {key: self.__dict__[key] for key in self.__dict__ if key != "_rotari"}


class AutoExecutor(_submitit.AutoExecutor):
    """submitit's ``AutoExecutor``, with rotari submitting and recording the jobs.

    ``cluster`` is ``"slurm"``, ``"local"``, or ``"debug"``, chosen as submitit
    does if omitted, or another of rotari's executors. ``rotari`` is the client to
    use, for example ``Rotari(project="sweep")``. Beside submitit's parameters,
    ``update_parameters`` takes the options of ``Rotari.add()`` with the prefix
    ``rotari_``, such as ``rotari_tag=["idea=1"]``.

    Each ``submit()`` starts a run of its own. A ``batch()``, ``map_array()``, or
    ``submit_array()`` is one run with one array job.
    """

    def __init__(
        self,
        folder: str | pathlib.Path,
        cluster: str | None = None,
        *,
        rotari: Rotari | None = None,
        **kwargs: Any,
    ) -> None:
        other = cluster in _OTHER_EXECUTORS
        super().__init__(folder, "local" if other else cluster, **kwargs)
        self._rotari_executor = cluster if other else self.cluster
        self._rotari = rotari or Rotari()
        self._rotari_options: dict[str, Any] = {}

    def _internal_update_parameters(self, **kwargs: Any) -> None:
        options = {
            name.removeprefix(_PREFIX): kwargs.pop(name)
            for name in list(kwargs)
            if name.startswith(_PREFIX)
        }
        own = [_PREFIX + name for name in _OWN_OPTIONS if name in options]
        if own:
            raise ValueError(f"set by rotari.submitit itself: {', '.join(own)}")
        if self._rotari_executor in _OTHER_EXECUTORS:
            unused = [name for name in _UNTRANSLATED if kwargs.get(name) is not None]
            if unused:
                raise ValueError(
                    f"{', '.join(unused)} cannot be translated for "
                    f"{self._rotari_executor}; use rotari_executor_options"
                )
        super()._internal_update_parameters(**kwargs)
        self._rotari_options.update(options)

    def _internal_process_submissions(
        self, delayed_submissions: Sequence[utils.DelayedSubmission]
    ) -> list[core.Job[Any]]:
        if self._rotari_executor == "debug":
            return super()._internal_process_submissions(delayed_submissions)
        submissions = list(delayed_submissions)
        parameters = self._executor.parameters
        slurm_job = self._rotari_executor == "slurm"
        name = parameters.get("job_name" if slurm_job else "name")
        plan = (_slurm_plan if slurm_job else _plan)(parameters)
        pickles = self._save(submissions, plan["timeout_min"])
        options = {
            "job_name": name or _function_name(submissions[0]),
            "executor": self._rotari_executor,
            "log_mode": "merge" if parameters.get("stderr_to_stdout") else "separate",
            "retry": _MAX_REQUEUES,
            "retry_on": [f"exit:{REQUEUE_EXIT_CODE}"],
            **plan["options"],
            **self._rotari_options,
        }
        options["executor_options"] = [
            *plan["options"].get("executor_options", ()),
            *self._rotari_options.get("executor_options", ()),
        ]
        is_array = len(submissions) > 1
        if is_array:
            options["array"] = f"0-{len(submissions) - 1}"
            limit = parameters.get("array_parallelism", 256)
            options["array_concurrency"] = min(limit, len(submissions))
        try:
            job, run = self._start(self._command(plan), options, pickles, is_array)
        finally:
            for pickle in pickles:
                pickle.unlink(missing_ok=True)
        tasks = list(range(plan["num_tasks"]))
        job_ids = _submitit_ids(job, len(submissions), is_array)
        self._write_records(job_ids, run)
        return [RotariJob(self.folder, job_id, tasks) for job_id in job_ids]

    def _save(
        self, submissions: Sequence[utils.DelayedSubmission], timeout_min: float
    ) -> list[pathlib.Path]:
        folder = utils.JobPaths.get_first_id_independent_folder(self.folder)
        folder.mkdir(parents=True, exist_ok=True)
        pickles: list[pathlib.Path] = []
        try:
            for submission in submissions:
                submission.set_timeout(timeout_min, self._executor.max_num_timeout)
                path = folder / f"{uuid.uuid4().hex}.pkl"
                pickles.append(path)
                submission.dump(path)
                size = path.stat().st_size / 1024**3 * len(submissions)
                limit = self._executor.max_pickle_size_gb
                if len(pickles) == 1 and size > limit:
                    raise RuntimeError(
                        f"the calls would take about {size:.2f} GB, more than "
                        f"max_pickle_size_gb={limit}"
                    )
        except BaseException:
            for path in pickles:
                path.unlink(missing_ok=True)
            raise
        return pickles

    def _command(self, plan: Mapping[str, Any]) -> list[str]:
        settings = {
            "folder": str(self.folder),
            "python": self._executor.python,
            **{key: plan[key] for key in ("num_tasks", "srun", "signal_after", "gpus")},
        }
        runner = [sys.executable, "-u", "-m", "rotari._submitit_job"]
        runner.append(json.dumps(settings))
        if not plan["setup"] and not plan["teardown"]:
            return runner
        if plan["setup_must_succeed"]:
            return ["bash", "-c", " && ".join([*plan["setup"], shlex.join(runner)])]
        after = ["code=$?", *plan["teardown"], "exit $code"]
        script = "\n".join([*plan["setup"], shlex.join(runner), *after])
        return ["bash", "-c", script]

    def _start(
        self,
        command: Sequence[str],
        options: Mapping[str, Any],
        pickles: Sequence[pathlib.Path],
        is_array: bool,
    ) -> tuple[Job, Run]:
        client = self._rotari
        with _queue_lock(client):
            if client.list_jobs():
                raise ValueError(
                    "the project's queue has jobs, which would run with this one; run "
                    "or reset them first, or use rotari=Rotari(project=...)"
                )
            moved: list[pathlib.Path] = []
            try:
                job = client.add(command, **options)
                # The calls must be in place before their jobs start.
                ids = _submitit_ids(job, len(pickles), is_array)
                for job_id, pickle in zip(ids, pickles, strict=True):
                    paths = utils.JobPaths(self.folder, job_id)
                    paths.move_temporary_file(pickle, "submitted_pickle")
                    moved.append(paths.submitted_pickle)
                return job, client.run(async_=True)
            except BaseException:
                # The next submission needs an empty queue. If the run took the job
                # from it, the job goes on.
                if discard_queued(client, command):
                    for path in moved:
                        path.unlink()
                raise

    def _write_records(self, job_ids: Sequence[str], run: Run) -> None:
        client = self._rotari
        info: Any = client.info()
        record = {
            "executable": client.executable,
            "basedir": str(_basedir(client, info)),
            "project": info["project"],
            "run_id": run.id,
        }
        for job_id in job_ids:
            path = _record(utils.JobPaths(self.folder, job_id))
            path.write_text(json.dumps(record), encoding="utf-8")


def _submitit_ids(job: Job, count: int, is_array: bool) -> list[str]:
    return [f"{job.id}_{index}" for index in range(count)] if is_array else [job.id]


def _function_name(submission: utils.DelayedSubmission) -> str:
    function = submission.function
    name = getattr(function, "__name__", None) or type(function).__name__
    return re.sub(r"[^A-Za-z0-9_.-]+", "-", name).strip("-") or "submitit"


def _plan(parameters: Mapping[str, Any]) -> dict[str, Any]:
    """Say how a job without Slurm runs, as submitit's LocalExecutor would."""

    if parameters.get("nodes", 1) > 1:
        raise ValueError("only Slurm jobs can have more than one node")
    timeout_min = parameters.get("timeout_min", 5)
    return {
        "timeout_min": timeout_min,
        "num_tasks": max(1, parameters.get("tasks_per_node", 1)),
        "srun": None,
        "signal_after": _signal_after(timeout_min, 30),
        "gpus": parameters.get("gpus_per_node", 0),
        "setup": parameters.get("setup") or (),
        "setup_must_succeed": True,
        "teardown": (),
        "options": {"timeout": timeout_min * 60},
    }


def _slurm_plan(parameters: Mapping[str, Any]) -> dict[str, Any]:
    timeout_min = parameters.get("time", 5)
    num_tasks = parameters.get("nodes", 1) * max(
        1, parameters.get("ntasks_per_node") or 1
    )
    use_srun = parameters.get("use_srun", True)
    if not use_srun and num_tasks > 1:
        raise ValueError("use_srun=False allows only one task")
    given = parameters.get("additional_parameters") or {}
    own = [name for name in given if name.replace("_", "-") in _OWN_SBATCH]
    if own:
        raise ValueError(f"set by rotari.submitit itself: {', '.join(own)}")
    # submitit's own translation, so that its parameters mean the same.
    script = slurm._make_sbatch_string(command="", folder="unused", **parameters)
    flags = re.findall(r"^#SBATCH --(.*)$", script, flags=re.MULTILINE)
    _check_dependency(flags)
    delay = parameters.get("signal_delay_s", 90)
    return {
        "timeout_min": timeout_min,
        "num_tasks": num_tasks,
        "srun": list(parameters.get("srun_args") or ()) if use_srun else None,
        # Slurm signals only what srun started.
        "signal_after": None if use_srun else _signal_after(timeout_min, delay),
        "gpus": None,
        "setup": parameters.get("setup") or (),
        "setup_must_succeed": False,
        "teardown": parameters.get("teardown") or (),
        "options": {
            "executor_options": [
                f"--{flag}" for flag in flags if flag.split("=")[0] not in _OWN_SBATCH
            ]
        },
    }


def _check_dependency(flags: Sequence[str]) -> None:
    for flag in flags:
        name, _, value = flag.partition("=")
        if name != "dependency":
            continue
        for condition in re.split("[,?]", "".join(shlex.split(value))):
            for job_id in condition.split(":")[1:]:
                if not re.fullmatch(_SLURM_ID, job_id):
                    raise ValueError(
                        f"slurm_dependency needs Slurm's job IDs, and {job_id} is not "
                        "one; the job_id of a job from rotari.submitit is rotari's"
                    )


def _signal_after(timeout_min: float, delay: float) -> float:
    seconds = timeout_min * 60
    return seconds - min(delay, seconds / 2)


def _basedir(client: Rotari, info: Any) -> pathlib.Path:
    return pathlib.Path(client.cwd or ".", info["basedir"]).absolute()


@contextlib.contextmanager
def _queue_lock(client: Rotari) -> Iterator[None]:
    """Keep submissions apart that share a project's queue."""

    basedir = _basedir(client, client.info())
    basedir.mkdir(parents=True, exist_ok=True)
    # The file's lock does not keep threads of one process apart.
    with _THREADS, (basedir / "submitit.lock").open("a") as stream:
        fcntl.lockf(stream, fcntl.LOCK_EX)
        yield


__all__ = ["AutoExecutor", "RotariJob"]
