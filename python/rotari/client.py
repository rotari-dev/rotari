from __future__ import annotations

import inspect
import json
import os
import re
import shutil
import subprocess
from collections.abc import Callable, Iterable, Iterator, Mapping, Sequence
from dataclasses import dataclass, field
from typing import TYPE_CHECKING, TypeVar, overload

from ._binary_version import warn_if_older
from .generated_cli import CLI_SCHEMA

if TYPE_CHECKING:
    from .dask_cluster import DaskCluster
    from .functions import FunctionJob, FunctionJobs
    from .ray_cluster import RayCluster
    from .spark_cluster import SparkCluster

JobT = TypeVar("JobT", bound="Job")


class UnknownOption(TypeError):
    """An option that the rotari command does not have."""


_REQUIRE_OUTPUT = "--quiet=false"
# A job's variables that are defaults for options, such as --job-id, or that jobs
# started from it would inherit. A command that names its own target, or makes new
# jobs, must not take the surrounding job's.
_JOB_VARIABLES = {
    "ROTARI_ARRAY_FIRST",
    "ROTARI_ARRAY_LAST",
    "ROTARI_ARRAY_RANGE",
    "ROTARI_ARRAY_SIZE",
    "ROTARI_ARRAY_TASK_ID",
    "ROTARI_JOB_ID",
    "ROTARI_JOB_NAME",
    "ROTARI_RUN_ID",
    "ROTARI_RUN_NAME",
}
_NEW_WORK_COMMANDS = {"add", "run"}
_TARGET_OPTIONS = {"--run-id", "--job-id", "--queue"}
_PAGE_NOTE_COMMANDS = {"notes", "stickies"}
_JSON_COMMANDS = {
    "check",
    "info",
    "jobs",
    "lineage",
    "notes",
    "notifications",
    "runs",
    "show",
    "status",
    "stickies",
    "usage",
    "wait",
}


def _cli_option_name(name: str) -> str:
    if name == "async_":
        return "async"
    if name.endswith("_ids"):
        return name[:-1].replace("_", "-")
    if name == "executor_options":
        return "executor-option"
    return name.replace("_", "-")


def _takes_mapping(flag: Mapping[str, object]) -> bool:
    """Tell whether a flag's values are pairs, such as KEY=VALUE or DIR=SIZE."""

    form = str(flag.get("value_name") or "")
    return (
        bool(flag.get("repeated")) and re.fullmatch("[A-Z]+=[A-Z]+", form) is not None
    )


def _mapping_values(
    name: str, flag: Mapping[str, object], value: Mapping[object, object]
) -> list[str]:
    option = _python_option_name("", name)
    if not _takes_mapping(flag):
        raise TypeError(f"{option} does not take a dict")
    for key, item in value.items():
        if "=" in str(key):
            raise ValueError(f"{option}: the key {key!r} contains '='")
        if item is None or isinstance(item, bool):
            raise TypeError(
                f"{option}: the value of {key!r} is {item}; give it as text, such as "
                '"1" or ""'
            )
    return [f"{key}={item}" for key, item in value.items()]


def _append_flag_arguments(
    arguments: list[str], name: str, flag: Mapping[str, object], value: object
) -> None:
    prefix = f"--{name}"
    if isinstance(value, Mapping):
        value = _mapping_values(name, flag, value)
    values = (
        value
        if flag.get("repeated")
        and isinstance(value, Sequence)
        and not isinstance(value, (str, bytes))
        else (value,)
    )
    for item in values:
        if isinstance(item, bool):
            if item:
                arguments.append(prefix)
        elif flag.get("value_name") == "DURATION" and isinstance(item, (int, float)):
            seconds = str(item) if isinstance(item, int) else f"{item:f}"
            arguments.extend((prefix, f"{seconds}s"))
        elif flag.get("value_name"):
            arguments.extend((prefix, str(item)))
        else:
            arguments.append(f"{prefix}={item}")


def build_command_arguments(
    command: str,
    options: Mapping[str, object] | None = None,
    positional: Sequence[str] = (),
) -> list[str]:
    """Build command argv from the generated CLI schema."""
    command_spec = next(
        (item for item in CLI_SCHEMA["commands"] if item["name"] == command), None
    )
    if command_spec is None:
        raise ValueError(f"unknown CLI command: {command}")
    flags = {item["name"]: item for item in command_spec.get("flags", ())}
    provided = {}
    for option, value in (options or {}).items():
        name = _cli_option_name(option)
        if name in provided:
            raise TypeError(f"duplicate option for rotari {command}: {name}")
        provided[name] = value
    unknown = sorted(provided.keys() - flags.keys())
    if unknown:
        names = ", ".join(unknown)
        message = f"unknown option(s) for rotari {command}: {names}"
        if "executor-option" in flags:
            message += (
                "; options of the executor itself go in executor_options, such as "
                'executor_options=["--partition=gpu"]'
            )
        raise UnknownOption(message)
    arguments = [command]
    for name, flag in flags.items():
        value = provided.get(name)
        if value is not None:
            _append_flag_arguments(arguments, name, flag, value)
    arguments.extend(positional)
    return arguments


def _python_option_name(command: str, name: str) -> str:
    if name == "async":
        return "async_"
    if name == "executor-option":
        return "executor_options"
    if name == "job-id" and command != "change":
        return "job_ids"
    return name.replace("-", "_")


def _include_signature_flag(command: str, flag: Mapping[str, object]) -> bool:
    if flag["name"] in {"basedir", "project-name"}:
        return False
    if command == "jobs" and flag["name"] in {"format", "wide"}:
        return False
    return not (flag["name"] == "json" and command in _JSON_COMMANDS)


def _signature_flag(command: str, flag: Mapping[str, object]) -> inspect.Parameter:
    name = _python_option_name(command, str(flag["name"]))
    if flag.get("repeated"):
        default: object = ()
    elif flag.get("value_name"):
        default = None
    else:
        default = False
    return inspect.Parameter(name, inspect.Parameter.KEYWORD_ONLY, default=default)


def _install_cli_signatures() -> None:
    for command_spec in CLI_SCHEMA["commands"]:
        command = command_spec["name"]
        method = getattr(Rotari, "import_" if command == "import" else command, None)
        if method is None:
            continue
        signature = inspect.signature(method)
        parameters = list(signature.parameters.values())
        if parameters[-1].kind != inspect.Parameter.VAR_KEYWORD:
            continue
        parameters.pop()
        parameters.extend(
            _signature_flag(command, flag)
            for flag in command_spec.get("flags", ())
            if _include_signature_flag(command, flag)
        )
        method.__signature__ = signature.replace(parameters=parameters)


def _note_attachment(
    document: str | os.PathLike[str] | None,
    url: str | None,
    app: str | os.PathLike[str] | None,
    app_command: Sequence[str] | None,
) -> dict[str, object]:
    if (app is None) != (not app_command):
        raise ValueError("app and app_command go together")
    if isinstance(app_command, str):
        raise TypeError("app_command is a list: the program and its arguments")
    return {
        "from": None if document is None else os.fspath(document),
        "url": url,
        "app": None if app is None else os.fspath(app),
        "app_command": app_command,
    }


def _installed_executable(env: Mapping[str, str] | None) -> str:
    """Return ``rotari``, or its path in this package if PATH does not have it.

    PATH lacks it when a virtual environment's Python runs without activation.
    """

    from ._cli import _bundled_binary

    path = (os.environ if env is None else env).get("PATH", os.defpath)
    if shutil.which("rotari", path=path) is None:
        bundled = _bundled_binary()
        if bundled is not None:
            return str(bundled)
    return "rotari"


def _reject_managed_json_option(command: str, options: Mapping[str, object]) -> None:
    if "json" in options:
        raise TypeError(f"{command}() always returns JSON; do not pass json=")


@dataclass(frozen=True)
class CommandResult:
    """Result of one rotari CLI invocation."""

    args: tuple[str, ...]
    returncode: int
    stdout: str
    stderr: str

    @property
    def run_id(self) -> str | None:
        if self.stdout.lstrip().startswith("{"):
            return self._receipt_id("run_id")
        match = re.search(r"\brun_id=([^\s]+)", self.stdout)
        if match:
            return match.group(1)
        match = re.search(r"(?m)^ {2}Run ID: ([^\s]+)$", self.stdout)
        if match:
            return match.group(1)
        match = re.search(r"(?m)^ {2}rotari show --run-id ([^\s]+)$", self.stdout)
        if match:
            return match.group(1)
        # A named run is shown as "NAME (ID)", and the name may hold parentheses.
        match = re.search(r"(?m)^ {2}Run: (?:.* \()?([^\s()]+)\)?$", self.stdout)
        return match.group(1) if match else None

    def _receipt_id(self, field: str) -> str | None:
        receipt = self.json()
        if not isinstance(receipt, dict) or receipt.get("schema_version") != 1:
            raise ValueError("unsupported rotari JSON receipt")
        value = receipt.get(field)
        if value is not None and not isinstance(value, str):
            raise TypeError(f"rotari receipt {field} is not a string")
        return value

    def json(self) -> object:
        """Decode the first JSON value printed by the command."""

        return json.loads(self.stdout)


@dataclass(frozen=True)
class Job(CommandResult):
    """A job returned by add, get_job, or list_jobs.

    A matrix addition has no single ID. ``state`` is the job's state when it was
    listed or looked up; it is not updated.
    """

    id: str | None
    name: str | None
    command: tuple[str, ...]
    _client: Rotari | None = field(default=None, repr=False, compare=False)
    state: str | None = None
    # The run a job was listed from, whose results it shows.
    _run_id: str | None = field(default=None, repr=False)

    @property
    def job_id(self) -> str | None:
        return self.id

    @property
    def job_name(self) -> str | None:
        return self.name

    def show(self, *, run: Run | str | None = None) -> dict[str, object]:
        return self._project().show(self, run=run or self._run_id)

    def log(
        self,
        *,
        tail: int | None = None,
        stream: str = "both",
        run: Run | str | None = None,
    ) -> str:
        """Return what the job has written so far, without waiting for its end.

        ``tail`` keeps only the last lines. ``stream`` is ``"both"``, or
        ``"stdout"`` or ``"stderr"`` of a job added with ``log_mode="separate"``.
        The log is of the job's last attempt in the run that ``result`` would use;
        ``run`` names another. The text is unchanged, control characters included,
        except that bytes that are not UTF-8 are replaced.

        Raise ``RotariError`` if there is no log, such as before the job starts,
        or for an array: use its tasks from ``Run.list_jobs``.
        """

        return self._project()._job_log(self, tail, stream, run or self._run_id)

    def done(self) -> bool:
        """Return whether the job has ended, with any result, and will not retry.

        That is in the run it was listed from, or else in the last run with it.
        A job that has not been run is not done. An array has ended when all its
        tasks have.
        """

        from .handles import finished

        return finished(self._project(), [self], self._run_id)

    def running(self) -> bool:
        """Return whether the job, or a task of an array, is running.

        One that is submitted to its scheduler counts as running.
        """

        return "running" in self._current_states()

    def cancelled(self) -> bool:
        """Return whether the job, or a task of an array, ended by being cancelled."""

        return "cancelled" in self._current_states()

    def result(
        self, timeout: float | None = None, *, run: Run | str | None = None
    ) -> object:
        """Wait until the job has ended, and raise an exception if it failed.

        A job from ``add_function`` returns the function's value, or raises the
        function's exception. One that is a command returns None if it succeeded.
        An array returns None once all its tasks succeeded, or raises for the
        first that did not.

        Wait for at most ``timeout`` seconds, and then raise ``TimeoutError``; 0
        does not wait. The job goes on, also if the wait is interrupted.

        The result is from the run the job was listed from, or else the last run
        with this job, such as a retry; ``run`` names another. Loading a
        function's value unpickles it, which can run code: use only state
        directories you trust.

        A cancelled job raises ``concurrent.futures.CancelledError``. A failed
        command, or a function job that ended without a result, raises
        ``JobError``.
        """

        from .results import outcomes

        values = []
        for value, error in outcomes(self._project(), [self], run, timeout)[0]:
            if error is not None:
                raise error
            values.append(value)
        return self._value(values)

    def exception(
        self, timeout: float | None = None, *, run: Run | str | None = None
    ) -> BaseException | None:
        """Return what ``result`` would raise, or None if the job succeeded.

        Wait as ``result`` does. A cancelled job raises ``CancelledError``.
        """

        from .results import JobCancelled, outcomes

        for _, error in outcomes(self._project(), [self], run, timeout)[0]:
            if isinstance(error, JobCancelled):
                raise error
            if error is not None:
                return error
        return None

    def _value(self, values: list[object]) -> object:
        return None

    def _current_states(self) -> list[str]:
        from .handles import current_states

        return current_states(self._project(), self, self._run_id)

    def cancel(self) -> CommandResult:
        return self._project().cancel(self)

    def suspend(self) -> CommandResult:
        return self._project().suspend(self)

    def resubmit(self, **options: object) -> CommandResult:
        return self._project().resubmit(self, **options)

    def resume(self) -> CommandResult:
        return self._project().resume(self)

    def _project(self) -> Rotari:
        if self._client is None:
            raise ValueError("job is not bound to a Rotari client")
        return self._client


@dataclass(frozen=True)
class Run(CommandResult):
    """A run handle, whether started, continued, looked up, or listed.

    ``state`` is the run's lifecycle, as ``rotari runs`` gives it, when it was
    listed or looked up; a run whose jobs succeeded is ``finished``.
    """

    id: str
    name: str | None
    _client: Rotari | None = field(default=None, repr=False, compare=False)
    state: str | None = None

    @property
    def run_id(self) -> str:
        return self.id

    @property
    def run_name(self) -> str | None:
        return self.name

    def wait(self, **options: object) -> dict[str, object]:
        """Wait for the run and return its summary, as ``Rotari.wait`` does."""

        return self._project().wait(self, **options)

    def results(
        self, timeout: float | None = None, *, return_exceptions: bool = False
    ) -> list[object]:
        """Return what ``Job.result`` gives for each job, in ``list_jobs`` order.

        Wait until all the jobs have ended, or for at most ``timeout`` seconds,
        and then raise ``TimeoutError``. The run goes on, also if the wait is
        interrupted. The first failure is raised, unless
        ``return_exceptions=True`` puts each exception in its job's place.
        """

        from .results import run_results

        return run_results(self, timeout, return_exceptions)

    def show(self) -> dict[str, object]:
        return self._project().show(self)

    def list_jobs(self, *, failed: bool = False) -> list[Job]:
        """List the run's jobs in queue order, or only its failed ones."""

        return self._project().list_jobs(self, failed=failed)

    def cancel(self, *, wait: bool = False) -> CommandResult:
        return self._project().cancel(self, wait=wait)

    def notes(self, *, search: str | None = None) -> list[dict[str, object]]:
        """Return the notes on the run and its attempts, last updated first."""

        pages = self._project().notes(page=self, search=search)["pages"]
        return pages[0]["notes"] if pages else []

    def add_note(
        self,
        text: str | None = None,
        *,
        title: str | None = None,
        document: str | os.PathLike[str] | None = None,
        url: str | None = None,
        app: str | os.PathLike[str] | None = None,
        app_command: Sequence[str] | None = None,
    ) -> dict[str, object]:
        """Add a note to the run, as ``Project.add_note`` does."""

        return self._project().add_note(
            text,
            page=self,
            title=title,
            document=document,
            url=url,
            app=app,
            app_command=app_command,
        )

    def _project(self) -> Rotari:
        if self._client is None:
            raise ValueError("run is not bound to a Rotari client")
        return self._client


class RotariError(RuntimeError):
    """A rotari command could not be completed."""

    def __init__(self, result: CommandResult):
        self.result = result
        message = (
            result.stderr.strip() or result.stdout.strip() or "rotari command failed"
        )
        super().__init__(f"{message} (exit code {result.returncode})")


class JobError(RuntimeError):
    """A job failed, or ended without a result.

    ``exit_code`` is None if the job has none, such as one that never started.
    """

    def __init__(self, message: str, exit_code: int | None = None):
        super().__init__(message, exit_code)
        self.exit_code = exit_code

    def __str__(self) -> str:
        return str(self.args[0])


class Rotari:
    """Thin, process-based client for the rotari executable.

    The Go CLI remains the source of truth. This class only constructs argv,
    starts the process, and decodes the CLI's machine-readable JSON modes.
    add_function() and map_function() save Python calls and queue commands that
    run them.
    """

    def __init__(
        self,
        executable: str | os.PathLike[str] = "rotari",
        *,
        basedir: str | os.PathLike[str] | None = None,
        project: str | None = None,
        cwd: str | os.PathLike[str] | None = None,
        env: Mapping[str, str] | None = None,
    ) -> None:
        self.executable = os.fspath(executable)
        if self.executable == "rotari":
            self.executable = _installed_executable(env)
        self.basedir = os.fspath(basedir) if basedir is not None else None
        self.project = project
        self.cwd = os.fspath(cwd) if cwd is not None else None
        self.env = dict(env) if env is not None else None
        # Run times have whole seconds; this orders the runs started here.
        self._started_runs: list[str] = []

    def command(
        self,
        *arguments: str,
        check: bool = True,
        input_data: str | None = None,
    ) -> CommandResult:
        """Run a subcommand with the client location options it supports."""

        if not arguments:
            raise ValueError("a rotari subcommand is required")
        # Note and sticky commands parse flags only after their verb.
        start = 2 if arguments[0] in _PAGE_NOTE_COMMANDS else 1
        argv = [
            self.executable,
            *arguments[:start],
            *self._location_options(arguments),
            *arguments[start:],
        ]
        result = self._invoke(argv, input_data=input_data)
        if check and result.returncode != 0:
            raise RotariError(result)
        return result

    def _job_log(
        self, job: Job, tail: int | None, stream: str, run: Run | str | None
    ) -> str:
        if tail is not None and (isinstance(tail, bool) or not isinstance(tail, int)):
            raise TypeError("tail must be an integer")
        if tail is not None and tail < 1:
            raise ValueError("tail must be at least 1")
        if job.id is None:
            raise ValueError("a matrix has no single log; use the jobs of list_jobs()")
        arguments = ["show", "--job-id", job.id, "--log-only", "--stream", stream]
        # 0 is all lines, whatever ROTARI_SHOW_TAIL says.
        arguments += ["--tail", str(tail or 0)]
        if run is not None:
            arguments += ["--run-id", run.id if isinstance(run, Run) else run]
        argv = [self.executable, "show", *self._location_options(arguments)]
        argv += arguments[1:]
        # Text mode would turn a progress bar's carriage returns into newlines, and
        # fail on other bytes than UTF-8.
        process = subprocess.run(
            argv,
            cwd=self.cwd,
            env=self._environment(argv),
            capture_output=True,
            check=False,
        )
        output = process.stdout.decode("utf-8", "replace")
        if process.returncode != 0:
            errors = process.stderr.decode("utf-8", "replace")
            raise RotariError(
                CommandResult(tuple(argv), process.returncode, output, errors)
            )
        return output

    def add(
        self,
        command: Sequence[str],
        **options: object,
    ) -> Job:
        """Add an executable argument list to the current project queue."""

        if isinstance(command, (str, bytes)):
            raise TypeError(
                'command must be a list of arguments, such as ["python", "train.py"]; '
                'for shell syntax, use ["bash", "-c", "..."]'
            )
        # The subprocess output is captured, so CLI quiet mode would only
        # hide the ID that add needs to return.
        arguments = build_command_arguments("add", {**options, "quiet": False})
        arguments.insert(1, _REQUIRE_OUTPUT)
        arguments += ["--", *command]
        result = self.command(*arguments)
        if result.stdout.lstrip().startswith("{"):
            job_id = result._receipt_id("job_id")
        else:
            match = re.search(r"\bjob_id=([^\s]+)", result.stdout)
            job_id = match.group(1) if match else None
        if job_id is None and not options.get("matrix"):
            raise ValueError("rotari add did not report a job ID")
        name = options.get("job_name") if not options.get("matrix") else None
        return Job(
            result.args,
            result.returncode,
            result.stdout,
            result.stderr,
            id=job_id,
            name=str(name) if name is not None else None,
            command=tuple(command),
            _client=self,
        )

    def add_function(
        self,
        function: Callable[..., object],
        args: Sequence[object] = (),
        kwargs: Mapping[str, object] | None = None,
        **options: object,
    ) -> FunctionJob:
        """Add one function call to the queue.

        ``options`` are those of ``add()``, without arrays and matrices.
        """

        from .functions import add_function

        return add_function(self, function, args, kwargs, options)

    def map_function(
        self,
        function: Callable[..., object],
        items: Iterable[object],
        *,
        num_jobs: int,
        num_workers: int = 1,
        **options: object,
    ) -> FunctionJobs:
        """Add ``function(item)`` for every item, as at most ``num_jobs`` jobs.

        Jobs run side by side. Each calls the function for its share of the
        items, ``num_workers`` at a time, in that many processes. ``options`` are
        those of ``add_function()``. The function gets one argument, the item; use
        ``functools.partial`` to fix others.
        """

        from .functions import map_function

        return map_function(self, function, items, num_jobs, num_workers, options)

    def dask_cluster(
        self,
        *,
        n_workers: int,
        threads_per_worker: int = 1,
        worker_args: Sequence[str] = (),
        host: str | None = None,
        security: bool = True,
        **options: object,
    ) -> DaskCluster:
        """Start Dask workers as jobs, in a run of their own.

        Use it in a ``with`` statement, which ends the workers, and give it to
        ``distributed.Client``. Dask's scheduler runs in this process, so the jobs
        must be able to connect to this host; ``host`` is the address to listen on if
        the default does not suit.
        ``threads_per_worker`` is how many calls a worker makes at once, and
        ``worker_args`` are further arguments of ``dask worker``. Connections are
        encrypted and need a key that only you can read. ``security=False`` turns
        this off: anyone who can connect to this host can then run code as you.
        ``options`` are those of ``add()``, for each worker. Needs ``distributed`` and
        ``cryptography``.
        """

        from .dask_cluster import DaskCluster

        return DaskCluster(
            self, n_workers, threads_per_worker, worker_args, host, security, options
        )

    def ray_cluster(
        self,
        *,
        num_workers: int,
        num_cpus: int = 1,
        num_gpus: int = 0,
        worker_args: Sequence[str] = (),
        host: str | None = None,
        **options: object,
    ) -> RayCluster:
        """Start Ray nodes as jobs, in a run of their own, and connect to them.

        Use it in a ``with`` statement, which ends the nodes, and call ``ray`` as
        usual inside. Ray's head runs in this process, so the jobs must be able to
        connect to this host; ``host`` is its IP address if the default does not
        suit. ``num_cpus`` and ``num_gpus`` are what Ray may use of each job: ask
        the executor for as many. ``worker_args`` are further arguments of ``ray
        start``. ``options`` are those of ``add()``, for each job. Needs ``ray``
        2.61 or later.
        """

        from .ray_cluster import RayCluster

        return RayCluster(
            self, num_workers, num_cpus, num_gpus, worker_args, host, options
        )

    def spark_cluster(
        self,
        *,
        num_workers: int,
        cores: int = 1,
        memory: str = "1g",
        worker_args: Sequence[str] = (),
        host: str | None = None,
        event_log_dir: str | os.PathLike[str] | None = None,
        **options: object,
    ) -> SparkCluster:
        """Start Spark workers as jobs, in a run of their own.

        Use it in a ``with`` statement, which ends the workers, and call its
        ``session()`` for the ``SparkSession``. On one machine, use Spark's own
        ``local[*]`` instead. Spark's master and driver run on this host, so the
        jobs must be able to connect to it; ``host`` is its IP address if the
        default does not suit. ``cores`` and ``memory`` are what Spark may use of
        each job: ask the executor for as many cores and more memory.
        ``worker_args`` are further arguments of Spark's worker. Event logs go to
        ``event_log_dir``, by default ``spark-events`` in the client's directory.
        ``options`` are those of ``add()``, for each job. Needs ``pyspark`` 4 and
        Java 17 or later.
        """

        from .spark_cluster import SparkCluster

        return SparkCluster(
            self,
            num_workers,
            cores,
            memory,
            worker_args,
            host,
            event_log_dir,
            options,
        )

    def run(self, **options: object) -> Run:
        """Run the queue, or build from ``run_id`` without changing the next queue."""

        if options.get("partial_array") is not None:
            options["partial_array"] = str(options["partial_array"]).lower()
        # Captured CLI output is the only source of the newly allocated run ID.
        # Do not suppress it, even if the caller requests quiet mode.
        arguments = build_command_arguments("run", {**options, "quiet": False})
        arguments.insert(1, _REQUIRE_OUTPUT)
        result = self.command(*arguments)
        run_id = result.run_id
        if run_id is None:
            raise ValueError("rotari run did not report a run ID")
        self._started_runs.append(run_id)
        name = options.get("run_name")
        return Run(
            result.args,
            result.returncode,
            result.stdout,
            result.stderr,
            id=run_id,
            name=str(name) if name is not None else None,
            _client=self,
        )

    def retry(self, **options: object) -> Run:
        """Retry failed and unfinished jobs; ``run_id`` leaves the next queue untouched.

        Set ``use_resubmit_options=True`` to reuse the saved run's extra
        executor options for the jobs that execute.
        """

        arguments = build_command_arguments("retry", {**options, "quiet": False})
        arguments.insert(1, _REQUIRE_OUTPUT)
        result = self.command(*arguments)
        run_id = result.run_id
        if run_id is None:
            raise ValueError("rotari retry did not report a run ID")
        self._started_runs.append(run_id)
        name = options.get("run_name")
        return Run(
            result.args,
            result.returncode,
            result.stdout,
            result.stderr,
            id=run_id,
            name=str(name) if name is not None else None,
            _client=self,
        )

    def continue_run(
        self, target: Run | str | None = None, **options: object
    ) -> Run | CommandResult:
        """Continue an interrupted run, or return its read-only dry-run preview."""

        if target is not None:
            if "run_id" in options:
                raise ValueError("target and run_id cannot be used together")
            options["run_id"] = self._run_id("continue", target)
        dry_run = bool(options.get("dry_run"))
        arguments = build_command_arguments("continue", options)
        result = self.command(*arguments)
        if dry_run:
            return result
        run_id = result.run_id
        if run_id is None and target is not None:
            run_id = self._run_id("continue", target)
        if run_id is None:
            raise ValueError("rotari continue did not report a run ID")
        return Run(
            result.args,
            result.returncode,
            result.stdout,
            result.stderr,
            id=run_id,
            name=None,
            _client=self,
        )

    def export(
        self,
        target: str | None = None,
        *,
        as_dict: bool = False,
        **options: object,
    ) -> CommandResult | dict[str, object]:
        """Export a workflow manifest, optionally returning it as a dict.

        ``as_dict=True`` selects the CLI's JSON format and decodes its stdout,
        so no manifest file is created.
        """

        if as_dict:
            options = {**options, "format": "json"}
        arguments = build_command_arguments(
            "export", options, [target] if target is not None else ()
        )
        result = self.command(*arguments)
        if not as_dict:
            return result
        value = result.json()
        if not isinstance(value, dict):
            raise TypeError(
                "rotari export --format json returned a non-object JSON value"
            )
        return value

    def import_(
        self,
        manifest: Mapping[str, object],
        **options: object,
    ) -> CommandResult:
        """Import a workflow manifest dict without creating a manifest file."""

        arguments = build_command_arguments("import", options, ["-"])
        return self.command(*arguments, input_data=json.dumps(manifest))

    def change(
        self,
        target: Job | str | None = None,
        *,
        command: Sequence[str] | None = None,
        **options: object,
    ) -> CommandResult:
        """Edit a queued job or selection, optionally replacing one job's argv."""

        if target is not None:
            if not isinstance(target, (Job, str)):
                raise TypeError("change requires one Job or job ID")
            if "job_id" in options or "job_ids" in options:
                raise ValueError("target and job_id cannot be used together")
            options["job_id"] = self._job_ids("change", target)[0]
        positional = []
        if command is not None:
            if isinstance(command, (str, bytes)) or not command:
                raise ValueError("command must be a non-empty argument list")
            positional = ["--", *command]
        return self.command(*build_command_arguments("change", options, positional))

    def remove(
        self, target: Job | str | Sequence[Job | str] | None = None, **options: object
    ) -> CommandResult:
        """Remove selected jobs from the queue."""

        if target is not None:
            if "job_id" in options or "job_ids" in options:
                raise ValueError("target and job_ids cannot be used together")
            options["job_ids"] = self._job_ids("remove", target)
        return self.command(*build_command_arguments("remove", options))

    def copy(self, target: Run | str | None = None, **options: object) -> CommandResult:
        """Copy a saved run's jobs into the queue, without prompting to overwrite."""

        if target is not None:
            if "run_id" in options:
                raise ValueError("target and run_id cannot be used together")
            options["run_id"] = self._run_id("copy", target)
        return self.command(*build_command_arguments("copy", options), input_data="")

    def reset(self, **options: object) -> CommandResult:
        """Clear queued jobs for the next run without changing run state."""

        arguments = build_command_arguments("reset", options)
        return self.command(*arguments)

    def unlock(
        self,
        *,
        run_id: str | None = None,
        assume_stopped: bool = False,
        dry_run: bool = False,
        json: bool = False,
    ) -> CommandResult:
        """Recover an interrupted run, keeping the queue.

        Unknown coordinator ownership requires explicit ``assume_stopped``.
        ``dry_run`` reports permission and evidence without changing state;
        ``json`` returns machine-readable stdout, including refusal codes.
        Confirm first that the run's jobs have stopped. Rerun its failed and
        unfinished jobs afterwards with ``retry(run_id=...)``.
        """

        arguments = build_command_arguments(
            "unlock",
            {
                "run_id": run_id,
                "assume_stopped": assume_stopped,
                "dry_run": dry_run,
                "json": json,
            },
        )
        return self.command(*arguments)

    def check(self, **options: object) -> dict[str, object]:
        """Return the CLI project readiness report, including non-runnable states."""

        _reject_managed_json_option("check", options)
        arguments = build_command_arguments(
            "check", {**options, "json": True, "quiet": False}
        )
        result = self.command(*arguments, check=False)
        return self._decode_object(result, "check")

    def basedirs(self, **options: object) -> CommandResult:
        """List registered state directories as CLI text."""

        return self.command(*build_command_arguments("basedirs", options))

    def projects(self, **options: object) -> CommandResult:
        """List projects as CLI text, scoped by basedir but not project."""

        return self.command(*build_command_arguments("projects", options))

    def info(self, **options: object) -> dict[str, object]:
        """Return the resolved context and active run information."""

        return self._json_object("info", options)

    def status(self, **options: object) -> dict[str, object]:
        """Return recorded runs and attempt states in this basedir."""

        return self._json_object("status", options)

    def usage(self, **options: object) -> dict[str, object]:
        """Summarize resource usage by one or more keys, e.g. by=["script"]."""

        return self._json_object("usage", options)

    def host_report(self, **options: object) -> dict[str, object]:
        """Summarize per host how job attempts ended there across runs."""

        if "all" in options:
            raise TypeError(
                "host_report() lists every host; all applies to text output only"
            )
        return self._json_object("host-report", options)

    def runs(self, **options: object) -> list[dict[str, object]]:
        """List active, interrupted and recently finished runs."""

        return self._json_rows("runs", options)

    def jobs(self, **options: object) -> list[dict[str, object]]:
        """List unfinished and recently finished jobs."""

        if "format" in options or "wide" in options:
            raise TypeError("jobs() always returns JSON; use command() for text output")
        return self._json_rows("jobs", options)

    def notifications(self, **options: object) -> list[dict[str, object]]:
        """List inbox entries without marking them as read."""

        return self._json_rows("notifications", options)

    def lineage(
        self, target: Run | str | Sequence[Run | str] | None = None, **options: object
    ) -> dict[str, object] | list[dict[str, object]]:
        """List lineage, summarize one run or compare several runs in order."""

        if target is not None:
            if "run_id" in options or "run_ids" in options:
                raise ValueError("target and run_id cannot be used together")
            options["run_id"] = self._run_targets("lineage", target)
        if any(
            _cli_option_name(key) == "run-id" and value
            for key, value in options.items()
        ):
            return self._json_object("lineage", options)
        return self._json_rows("lineage", options)

    def notes(
        self,
        *,
        page: Run | str | None = None,
        search: str | None = None,
        all_basedirs: bool = False,
        config: str | None = None,
    ) -> dict[str, object]:
        """List notes by page, optionally across all basedirs.

        Here and in the methods below, ``page`` is a page such as
        ``"project/NAME"``, a run, a run ID, or an attempt ID.
        """

        return self._page_note(
            "notes",
            "list",
            page=page,
            search=search,
            all_basedirs=all_basedirs,
            config=config,
        )

    def show_note(
        self, note_id: str, *, page: Run | str | None = None, config: str | None = None
    ) -> dict[str, object]:
        """Return a note with every revision of its title and text."""

        return self._page_note("notes", "show", note_id, page=page, config=config)

    def add_note(
        self,
        text: str | None = None,
        *,
        page: Run | str | None = None,
        title: str | None = None,
        document: str | os.PathLike[str] | None = None,
        url: str | None = None,
        app: str | os.PathLike[str] | None = None,
        app_command: Sequence[str] | None = None,
        config: str | None = None,
    ) -> dict[str, object]:
        """Add a Markdown note, by default to the project's page.

        ``document`` is a file, or a directory with an ``index.html`` or
        ``index.md``, to copy into the note; ``url`` links it to a page
        elsewhere; ``app`` is a directory and ``app_command`` the program and
        arguments that serve an app from it, which the Web UI starts when a
        person asks it to. Each of the three may stand without ``text``. The
        result's ``warnings`` says what of a document will not show, or why an
        app will not start.
        """

        if text is None and document is None and url is None and app is None:
            raise ValueError("text, document, url, or app is required")
        return self._page_note(
            "notes",
            "add",
            *(() if text is None else (text,)),
            page=page,
            title=title,
            config=config,
            **_note_attachment(document, url, app, app_command),
        )

    def update_note(
        self,
        note_id: str,
        text: str | None = None,
        *,
        title: str | None = None,
        document: str | os.PathLike[str] | None = None,
        url: str | None = None,
        app: str | os.PathLike[str] | None = None,
        app_command: Sequence[str] | None = None,
        page: Run | str | None = None,
        config: str | None = None,
    ) -> dict[str, object]:
        """Replace what is given of a note; the old revision is kept."""

        if all(value is None for value in (text, title, document, url, app)):
            raise ValueError("text, title, document, url, or app is required")
        words = (note_id,) if text is None else (note_id, text)
        return self._page_note(
            "notes",
            "update",
            *words,
            page=page,
            title=title,
            config=config,
            **_note_attachment(document, url, app, app_command),
        )

    def append_note(
        self,
        note_id: str,
        text: str,
        *,
        page: Run | str | None = None,
        config: str | None = None,
    ) -> dict[str, object]:
        """Append a line to a note and return the updated note."""

        return self._page_note(
            "notes", "append", note_id, text, page=page, config=config
        )

    def remove_note(
        self, note_id: str, *, page: Run | str | None = None, config: str | None = None
    ) -> dict[str, object]:
        """Take a note off its page and return it as it was."""

        return self._page_note("notes", "remove", note_id, page=page, config=config)

    def stickies(
        self,
        *,
        page: Run | str | None = None,
        search: str | None = None,
        all_basedirs: bool = False,
        config: str | None = None,
    ) -> dict[str, object]:
        """List sticky notes by page, optionally across all basedirs."""

        return self._page_note(
            "stickies",
            "list",
            page=page,
            search=search,
            all_basedirs=all_basedirs,
            config=config,
        )

    def show_sticky(
        self, note_id: str, *, page: Run | str | None = None, config: str | None = None
    ) -> dict[str, object]:
        """Return a sticky note and its location."""

        return self._page_note("stickies", "show", note_id, page=page, config=config)

    def add_sticky(
        self,
        text: str,
        *,
        page: Run | str | None = None,
        notify: bool = False,
        config: str | None = None,
    ) -> dict[str, object]:
        """Add a sticky note and return the saved note and its location."""

        return self._page_note(
            "stickies", "add", text, page=page, notify=notify, config=config
        )

    def update_sticky(
        self,
        note_id: str,
        text: str,
        *,
        page: Run | str | None = None,
        config: str | None = None,
    ) -> dict[str, object]:
        """Replace a sticky note's text and return the updated note."""

        return self._page_note(
            "stickies", "update", note_id, text, page=page, config=config
        )

    def append_sticky(
        self,
        note_id: str,
        text: str,
        *,
        page: Run | str | None = None,
        config: str | None = None,
    ) -> dict[str, object]:
        """Append a line to a sticky note and return the updated note."""

        return self._page_note(
            "stickies", "append", note_id, text, page=page, config=config
        )

    def remove_sticky(
        self, note_id: str, *, page: Run | str | None = None, config: str | None = None
    ) -> dict[str, object]:
        """Delete a sticky note and return it as it was."""

        return self._page_note("stickies", "remove", note_id, page=page, config=config)

    def _page_note(
        self, command: str, action: str, *args: str, **options: object
    ) -> dict[str, object]:
        page = options.get("page")
        if isinstance(page, Run):
            options["page"] = page.id
        app_command = options.pop("app_command", None)
        words = ("--", *args) if args else ()
        if app_command:
            # Before "--" a word must not look like an option. The space is
            # trimmed from a note's text.
            before = (" " + word if word.startswith("-") else word for word in args)
            words = (*before, "--", *app_command)
        arguments = build_command_arguments(command, {**options, "json": True}, words)
        arguments.insert(1, action)
        return self._decode_object(self.command(*arguments), f"{command} {action}")

    def list_runs(self) -> list[Run]:
        """List the project's saved runs, the last started first."""

        from .handles import list_runs

        return list_runs(self)

    def get_run(self, name: str | None = None) -> Run:
        """Return the last started run, or the last one with this ID or name."""

        from .handles import get_run

        return get_run(self, name)

    def list_jobs(
        self, run: Run | str | None = None, *, failed: bool = False
    ) -> list[Job]:
        """List a run's jobs, or without a run the queued ones, in queue order.

        A job that calls a function is a ``FunctionJob``. An array's tasks are
        separate jobs in a run and one job in the queue.
        """

        from .handles import list_jobs

        return list_jobs(self, run, failed=failed)

    def get_job(self, name: str, run: Run | str | None = None) -> Job:
        """Return the job with this ID or name.

        Without a run, look in the last started run that has it, then in the queue.
        """

        from .handles import get_job

        return get_job(self, name, run)

    def get_function_jobs(
        self, name: str, run: Run | str | None = None
    ) -> FunctionJobs:
        """Return the jobs of one map_function call by their common name.

        That is the jobs' name without the number at its end.
        """

        from .handles import get_function_jobs

        return get_function_jobs(self, name, run)

    @overload
    def wait(self, selector: Run, **options: object) -> dict[str, object]: ...

    @overload
    def wait(
        self, selector: str | None = None, **options: object
    ) -> dict[str, object] | list[dict[str, object]]: ...

    @overload
    def wait(
        self, selector: Sequence[Run | str], **options: object
    ) -> list[dict[str, object]]: ...

    def wait(
        self,
        selector: Run | str | Sequence[Run | str] | None = None,
        **options: object,
    ) -> dict[str, object] | list[dict[str, object]]:
        """Wait for one or more runs; return summaries in selector order.

        With ``any=True`` the list holds only the runs that had ended when the
        first of them ended; the others keep running. A project selector (or
        no selector) can match concurrent runs: one summary is returned as a
        dict, multiple summaries as a list. A Run object always returns a dict.

        ``timeout`` is in seconds, where 0 does not wait, or text such as
        ``"5m"``. When it passes, the summaries are of the runs as they are then.
        """

        _reject_managed_json_option("wait", options)
        timeout = options.get("timeout")
        if isinstance(timeout, (int, float)) and timeout == 0:
            # For the command, 0 means no limit.
            options["timeout"] = "1ms"
        if selector is not None and options.get("run_id") is not None:
            raise ValueError("selector and run_id cannot be used together")
        many = isinstance(selector, Sequence) and not isinstance(selector, str)
        ids = self._run_targets("wait", selector)
        if many or isinstance(selector, Run):
            options = {**options, "run_id": ids, "json": True}
            positional: Sequence[str] = ()
        else:
            options = {**options, "json": True}
            positional = ids
        arguments = build_command_arguments("wait", options, positional)
        result = self.command(*arguments, check=False)
        summaries = self._wait_summaries(result, ids, many, bool(options.get("any")))
        if isinstance(selector, Run) and len(summaries) != 1:
            raise RotariError(result)
        return summaries if many or len(summaries) > 1 else summaries[0]

    def _run_id(self, operation: str, target: Run | str) -> str:
        if isinstance(target, Run):
            self._require_owner(target)
            return target.id
        if isinstance(target, str) and target:
            return target
        raise TypeError(f"{operation} targets must be Run objects or non-empty strings")

    def _run_targets(
        self, operation: str, selector: Run | str | Sequence[Run | str] | None
    ) -> list[str]:
        if selector is None:
            return []
        if isinstance(selector, (Run, str)):
            return [self._run_id(operation, selector)]
        if not isinstance(selector, Sequence):
            raise TypeError(
                f"{operation} targets must be Run objects or non-empty strings"
            )
        if not selector:
            raise ValueError(f"{operation} requires at least one run")
        return [self._run_id(operation, target) for target in selector]

    @staticmethod
    def _wait_summaries(
        result: CommandResult, ids: list[str], many: bool, first_end: bool = False
    ) -> list[dict[str, object]]:
        try:
            summaries = [
                json.loads(line) for line in result.stdout.splitlines() if line.strip()
            ]
        except json.JSONDecodeError:
            raise RotariError(result) from None
        if not summaries or (many and len(summaries) != len(ids) and not first_end):
            raise RotariError(result)
        if not all(isinstance(item, dict) for item in summaries):
            raise TypeError("rotari wait --json returned a non-object JSON value")
        if result.returncode and any(not item.get("run_id") for item in summaries):
            raise RotariError(result)
        if many:
            # Ended runs arrive in selector order; with any, some are absent.
            remaining = iter(ids)
            for summary in summaries:
                if summary.get("run_id") not in remaining:
                    raise ValueError("rotari wait returned runs out of order")
        return summaries

    @overload
    def show(
        self,
        target: Run | Job | None = None,
        *,
        run: Run | str | None = None,
        **options: object,
    ) -> dict[str, object]: ...

    @overload
    def show(
        self,
        target: Sequence[Run] | Sequence[Job],
        *,
        run: Run | str | None = None,
        **options: object,
    ) -> list[dict[str, object]]: ...

    def show(
        self,
        target: Run | Job | Sequence[Run] | Sequence[Job] | None = None,
        *,
        run: Run | str | None = None,
        **options: object,
    ) -> dict[str, object] | list[dict[str, object]]:
        """Query the CLI for a run or a job in the latest saved run."""

        _reject_managed_json_option("show", options)
        if target is None:
            if run is not None:
                raise ValueError("run requires a job target")
            return self._json_object("show", options)
        if isinstance(target, (Run, Job)):
            return self._show_target(target, run, options)
        if isinstance(target, (str, bytes)) or not isinstance(target, Sequence):
            raise TypeError("show target must be a Job, Run, or a list of them")
        targets = list(target)
        if not targets:
            raise ValueError("show requires at least one target")
        if len({type(item) for item in targets}) != 1:
            raise ValueError("show targets must all be jobs or all be runs")
        return [self._show_target(item, run, options) for item in targets]

    def _show_target(
        self, target: Run | Job, run: Run | str | None, options: Mapping[str, object]
    ) -> dict[str, object]:
        self._require_owner(target)
        if isinstance(target, Run):
            if run is not None or options.get("run_id") or options.get("job_ids"):
                raise ValueError(
                    "a run target cannot be combined with another selector"
                )
            return self._json_object("show", {**options, "run_id": target.id})
        if not isinstance(target, Job):
            raise TypeError("show target must be a Job or Run")
        if target.id is None:
            raise ValueError("job has no single ID (matrix addition)")
        if options.get("run_id") or options.get("job_ids"):
            raise ValueError("use run= to select the run for a job")
        if isinstance(run, Run):
            self._require_owner(run)
            run_id = run.id
        elif run is None:
            run_id = "latest"
        elif isinstance(run, str) and run:
            run_id = run
        else:
            raise TypeError("run must be a Run or non-empty run ID")
        return self._json_object(
            "show", {**options, "run_id": run_id, "job_ids": target.id}
        )

    def _json_command(
        self, command: str, options: Mapping[str, object]
    ) -> CommandResult:
        _reject_managed_json_option(command, options)
        arguments = build_command_arguments(command, {**options, "json": True})
        return self.command(*arguments)

    def _json_object(
        self, command: str, options: Mapping[str, object]
    ) -> dict[str, object]:
        return self._decode_object(self._json_command(command, options), command)

    def _json_rows(
        self, command: str, options: Mapping[str, object]
    ) -> list[dict[str, object]]:
        value = self._decode_json(self._json_command(command, options))
        if not isinstance(value, list) or not all(
            isinstance(row, dict) for row in value
        ):
            raise TypeError(f"rotari {command} --json did not return a list of objects")
        return value

    @staticmethod
    def _decode_json(result: CommandResult) -> object:
        try:
            return result.json()
        except json.JSONDecodeError:
            raise RotariError(result) from None

    @classmethod
    def _decode_object(cls, result: CommandResult, command: str) -> dict[str, object]:
        value = cls._decode_json(result)
        if not isinstance(value, dict):
            raise TypeError(f"rotari {command} --json returned a non-object JSON value")
        return value

    def _require_owner(self, target: Run | Job) -> None:
        owner = target._client
        if owner is not None and (
            owner.executable != self.executable
            or owner.basedir != self.basedir
            or owner.project != self.project
            or owner.cwd != self.cwd
            or owner.env != self.env
        ):
            raise ValueError("target belongs to a different Rotari project context")

    def as_completed(
        self, jobs: Iterable[JobT], timeout: float | None = None
    ) -> Iterator[JobT]:
        """Yield jobs as they end, with any result, those that have ended first.

        Raise ``TimeoutError`` if some have not ended ``timeout`` seconds after
        the iteration began.
        """

        from .handles import as_completed

        return as_completed(self, jobs, timeout)

    def cancel(
        self,
        target: Run | Job | str | Sequence[Job | str] | None = None,
        **options: object,
    ) -> CommandResult:
        """Cancel the project's active run or selected active jobs."""

        return self._control("cancel", target, options)

    def resubmit(
        self, target: Job | str | Sequence[Job | str] | None = None, **options: object
    ) -> CommandResult:
        """Run selected jobs of the active run again in the same run.

        Cancelled and failed jobs are resubmitted; pass ``cancel=True`` to stop
        running ones first, and ``executor_options`` to add options to their
        later attempts in this run. With ``executor_options``, jobs not yet
        submitted to their executor take the options for their next attempt
        in place, without stopping. Use ``dry_run=True`` to preview the
        actions and effective executor options without changing jobs.
        """

        return self._control("resubmit", target, options)

    def suspend(
        self, target: Job | str | Sequence[Job | str] | None = None, **options: object
    ) -> CommandResult:
        """Suspend selected running jobs."""

        return self._control("suspend", target, options)

    def resume(
        self, target: Job | str | Sequence[Job | str] | None = None, **options: object
    ) -> CommandResult:
        """Resume selected suspended jobs."""

        return self._control("resume", target, options)

    def _control(
        self, operation: str, target: object, options: Mapping[str, object]
    ) -> CommandResult:
        positional = self._control_targets(operation, target, options)
        if (
            operation == "cancel"
            and positional
            and not isinstance(target, Run)
            and options.get("wait")
        ):
            raise ValueError("wait is only available for whole-run cancellation")
        arguments = build_command_arguments(operation, options, positional)
        return self.command(*arguments)

    @staticmethod
    def _has_job_selection(options: Mapping[str, object]) -> bool:
        job_selectors = ("job_ids", "job_name", "stage", "matrix", "filter_state")
        return any(options.get(key) for key in job_selectors) or any(
            key.startswith("filter_") and value for key, value in options.items()
        )

    def _control_targets(
        self, operation: str, target: object, options: Mapping[str, object]
    ) -> list[str]:
        if isinstance(target, Run):
            if operation != "cancel" or self._has_job_selection(options):
                raise ValueError("run selection only supports whole-run cancellation")
            self._require_owner(target)
            return [target.id]
        if target is None:
            if (
                operation == "cancel"
                and self.project is None
                and not options.get("job_ids")
                and not options.get("run_id")
            ):
                raise ValueError("cancel() requires a project or explicit target")
            if operation != "cancel" and not self._has_job_selection(options):
                raise ValueError(f"{operation} requires a job selection")
            return []
        if self._has_job_selection(options):
            raise ValueError("target cannot be combined with another job selector")
        return self._job_ids(operation, target)

    def _job_ids(self, operation: str, target: object) -> list[str]:
        if isinstance(target, Sequence) and not isinstance(target, (str, bytes)):
            if not target:
                raise ValueError(f"{operation} requires at least one job")
            targets = target
        else:
            targets = [target]
        ids = []
        for item in targets:
            if isinstance(item, Job):
                self._require_owner(item)
                if item.id is None:
                    raise ValueError("job has no single ID (matrix addition)")
                ids.append(item.id)
            elif isinstance(item, str) and item:
                ids.append(item)
            else:
                raise TypeError("job control targets must be Job objects or IDs")
        return ids

    def _location_options(self, command_arguments: Sequence[str]) -> list[str]:
        command_spec = next(
            (
                item
                for item in CLI_SCHEMA["commands"]
                if item["name"] == command_arguments[0]
            ),
            None,
        )
        flags = (
            {item["name"] for item in command_spec.get("flags", ())}
            if command_spec is not None
            else set()
        )
        option_specs = {}
        if command_spec is not None:
            for item in command_spec.get("flags", ()):
                option_specs[item["name"]] = item
                if "short" in item:
                    option_specs[item["short"]] = item
        explicit_flags = set()
        arguments_iter = iter(command_arguments[1:])
        for argument in arguments_iter:
            if argument == "--":
                break
            if argument.startswith("-"):
                name = argument.split("=", 1)[0].lstrip("-")
                option_spec = option_specs.get(name)
                if option_spec is not None:
                    explicit_flags.add(option_spec["name"])
                    if option_spec.get("value_name") and "=" not in argument:
                        next(arguments_iter, None)
            elif command_arguments[0] in {"add", "change"}:
                break
        flags -= explicit_flags
        if command_arguments[0] in _PAGE_NOTE_COMMANDS and (
            len(command_arguments) < 2 or command_arguments[1] != "add"
        ):
            flags.discard("project-name")
        arguments: list[str] = []
        if self.basedir is not None and "basedir" in flags:
            arguments += ["--basedir", self.basedir]
        if self.project is not None and "project-name" in flags:
            arguments += ["--project-name", self.project]
        return arguments

    def _environment(self, argv: Sequence[str]) -> Mapping[str, str] | None:
        environ = os.environ if self.env is None else self.env
        if "ROTARI_JOB_ID" not in environ:
            return self.env
        options = argv[: argv.index("--")] if "--" in argv else argv
        named = {option.partition("=")[0] for option in options}
        if argv[1] not in _NEW_WORK_COMMANDS and not named & _TARGET_OPTIONS:
            return self.env
        return {
            name: value for name, value in environ.items() if name not in _JOB_VARIABLES
        }

    def _invoke(
        self, argv: Sequence[str], *, input_data: str | None = None
    ) -> CommandResult:
        warn_if_older(self.executable, self.cwd, self.env)
        process = subprocess.run(
            list(argv),
            cwd=self.cwd,
            env=self._environment(argv),
            capture_output=True,
            text=True,
            input=input_data,
            check=False,
        )
        return CommandResult(
            tuple(argv), process.returncode, process.stdout, process.stderr
        )


_install_cli_signatures()
