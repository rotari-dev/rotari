"""Python functions as rotari jobs."""

from __future__ import annotations

import functools
import hashlib
import inspect
import io
import json
import os
import pathlib
import pickle
import shutil
import sys
import types
import uuid
from collections.abc import Callable, Iterable, Iterator, Mapping, Sequence
from dataclasses import dataclass, field, fields

from .client import Job, Rotari, Run, UnknownOption

CALL_FILE = "call.pkl"
RESULT_FILE = "function-result.pkl"
DETAILS_FILE = "call.json"
_RUNNER = ("-m", "rotari._function_job")

# These start several tasks from one command, or add nothing to run.
_REFUSED_OPTIONS = (
    "array",
    "array_concurrency",
    "matrix",
    "matrix_exclude",
    "dry_run",
)
_NEEDS_CLOUDPICKLE = (
    "without cloudpickle, only functions and classes that the job can import can be "
    "saved, not those of the running script or notebook, lambdas, or nested "
    "functions; move it to a module, or: pip install cloudpickle"
)
# Keyed by whether add_function, and not map_function, adds the job.
_ARGUMENTS_HINT = {
    True: "The function's own arguments go in args=(...) and kwargs={...}",
    False: "To fix arguments of the function, use functools.partial",
}

Call = tuple[Sequence[object], Mapping[str, object]]


@dataclass(frozen=True)
class FunctionJob(Job):
    """A job that calls a function, from add_function or map_function.

    ``result`` returns the function's value; a map_function job returns the list
    of its items' values.
    """

    # The number of items a map_function job has, else None.
    _items: int | None = field(default=None, repr=False)

    def _value(self, values: list[object]) -> object:
        return values[0] if self._items is None else values

    def _saved_at(self) -> float:
        """Return when the job's call was saved, in seconds since the epoch."""

        return pathlib.Path(self.command[3], CALL_FILE).stat().st_mtime


@dataclass(frozen=True)
class FunctionJobs:
    """The jobs of one map_function call, in the order of its items.

    It can be used as a sequence of the jobs, such as in ``as_completed``.
    """

    name: str
    jobs: tuple[FunctionJob, ...]
    _client: Rotari = field(repr=False, compare=False)

    def __iter__(self) -> Iterator[FunctionJob]:
        return iter(self.jobs)

    def __len__(self) -> int:
        return len(self.jobs)

    def __getitem__(self, index: int) -> FunctionJob:
        return self.jobs[index]

    def done(self) -> bool:
        """Return whether all the jobs have ended, with any result."""

        from .handles import finished

        return finished(self._client, self.jobs, self.jobs[0]._run_id)

    def results(
        self,
        timeout: float | None = None,
        *,
        run: Run | str | None = None,
        return_exceptions: bool = False,
    ) -> list[object]:
        """Return every item's value, in order.

        Wait until all the jobs have ended, as ``Job.result`` does. The
        first failure is raised, unless ``return_exceptions=True`` puts each
        exception in its item's place.
        """

        from .results import outcomes

        values = []
        for ended in outcomes(self._client, self.jobs, run, timeout):
            for value, error in ended:
                if error is not None and not return_exceptions:
                    raise error
                values.append(value if error is None else error)
        return values


def function_jobs(
    jobs: Iterable[Job], name: str, client: Rotari
) -> FunctionJobs | None:
    """Collect the jobs of the map_function call with this name."""

    parts = {}
    for job in jobs:
        details = _details(job) if isinstance(job, FunctionJob) else {}
        if details.get("map_name") == name:
            parts[details["part"]] = job
            expected = details["parts"]
    if not parts:
        return None
    if len(parts) != expected:
        raise ValueError(f"only {len(parts)} of {expected} jobs of {name} are left")
    return FunctionJobs(name, tuple(parts[index] for index in sorted(parts)), client)


def function_job(job: Job) -> FunctionJob | None:
    """Return a job as a FunctionJob if its command calls a saved function."""

    if job.command[1:3] != _RUNNER or len(job.command) != 5:
        return None
    values = {item.name: getattr(job, item.name) for item in fields(Job)}
    return FunctionJob(**values, _items=_details(job).get("items"))


def _details(job: Job) -> dict:
    """Read what listing needs, without unpickling the call."""

    try:
        text = pathlib.Path(job.command[3], DETAILS_FILE).read_text(encoding="utf-8")
    except FileNotFoundError:
        return {}
    return json.loads(text)


def file_digest(path: str) -> str | None:
    try:
        return hashlib.sha256(pathlib.Path(path).read_bytes()).hexdigest()
    except OSError:
        return None


def dumps(value: object) -> bytes:
    try:
        import cloudpickle
    except ImportError:
        return pickle.dumps(value)
    return cloudpickle.dumps(value)


def write_file(path: pathlib.Path, data: bytes) -> None:
    """Write through a temporary file, so that a reader never sees a part."""

    temporary = path.with_name(f".{path.name}.{os.getpid()}")
    temporary.write_bytes(data)
    temporary.replace(path)


def add_function(
    client: Rotari,
    function: Callable[..., object],
    args: Sequence[object],
    kwargs: Mapping[str, object] | None,
    options: Mapping[str, object],
) -> FunctionJob:
    if isinstance(args, (str, bytes)) or not isinstance(args, Sequence):
        raise TypeError("args must be a sequence of arguments, such as (value,)")
    job_id = uuid.uuid4().hex
    name = _function_name(function)
    keywords = dict(kwargs or {})
    values = [short(value) for value in args]
    values += [f"{key}={short(value)}" for key, value in keywords.items()]
    label = f"{name}({', '.join(values)})"
    options = {"job_name": f"{_job_name(name)}-{job_id[:6]}", **options}
    return _add(client, function, [(tuple(args), keywords)], label, job_id, options)


def map_function(
    client: Rotari,
    function: Callable[..., object],
    items: Iterable[object],
    num_jobs: int,
    num_workers: int,
    options: Mapping[str, object],
) -> FunctionJobs:
    for option, number in (("num_jobs", num_jobs), ("num_workers", num_workers)):
        if isinstance(number, bool) or not isinstance(number, int):
            raise TypeError(f"{option} must be an integer")
        if number < 1:
            raise ValueError(f"{option} must be at least 1")
    items = list(items)
    if not items:
        raise ValueError("map_function requires at least one item")
    name = _function_name(function)
    prefix = (
        str(options.get("job_name") or "")
        or f"{_job_name(name)}-{uuid.uuid4().hex[:6]}"
    )
    num_jobs = min(num_jobs, len(items))
    jobs: list[FunctionJob] = []
    try:
        for index in range(num_jobs):
            start = len(items) * index // num_jobs
            end = len(items) * (index + 1) // num_jobs
            label = f"{name}(items {start}-{end - 1} of {len(items)})"
            calls = [((item,), {}) for item in items[start:end]]
            job_options = {**options, "job_name": f"{prefix}-{index}"}
            job_id = uuid.uuid4().hex
            details = {
                "map_name": prefix,
                "part": index,
                "parts": num_jobs,
                "items": end - start,
            }
            jobs.append(
                _add(
                    client,
                    function,
                    calls,
                    label,
                    job_id,
                    job_options,
                    start,
                    num_workers,
                    details,
                )
            )
    except BaseException:
        if jobs:
            client.remove(jobs)
            for job in jobs:
                shutil.rmtree(job.command[3])
        raise
    return FunctionJobs(prefix, tuple(jobs), client)


def _add(
    client: Rotari,
    function: Callable[..., object],
    calls: Sequence[Call],
    label: str,
    job_id: str,
    options: Mapping[str, object],
    first_item: int | None = None,
    num_workers: int = 1,
    details: Mapping[str, object] | None = None,
) -> FunctionJob:
    refused = [name for name in _REFUSED_OPTIONS if options.get(name)]
    if refused:
        raise TypeError(f"function jobs do not support: {', '.join(refused)}")
    if not callable(function):
        raise TypeError("function must be callable")
    target = _underlying(function)
    by_value = not _importable(target)
    try:
        file = inspect.getsourcefile(_defined(function))  # type: ignore[arg-type]
    except TypeError:
        file = None
    file = os.path.abspath(file) if file and os.path.isfile(file) else None
    saved = {
        "calls": _dumps((function, list(calls))),
        "num_workers": num_workers,
        "mapped": first_item is not None,
        "first_item": first_item or 0,
        "by_value": by_value,
        "origin": origin(function),
        "source_file": file,
        "source_digest": file_digest(file) if file else None,
        "sys_path": [os.path.abspath(path) for path in sys.path],
    }
    basedir = pathlib.Path(client.cwd or ".", str(client.info()["basedir"]))
    directory = basedir.absolute() / "functions" / job_id
    directory.mkdir(parents=True)
    try:
        write_file(directory / CALL_FILE, pickle.dumps(saved))
        write_file(directory / DETAILS_FILE, json.dumps(details or {}).encode())
        command = [sys.executable, *_RUNNER, str(directory), label]
        try:
            added = client.add(command, **options)
        except UnknownOption as error:
            raise TypeError(f"{error}. {_ARGUMENTS_HINT[first_item is None]}") from None
        job = function_job(added)
        assert job is not None
        return job
    except BaseException:
        shutil.rmtree(directory)
        raise


def _underlying(function: Callable[..., object]) -> object:
    """Return the function or class whose code runs."""

    while isinstance(function, functools.partial):
        function = function.func
    function = getattr(function, "__func__", function)
    named = isinstance(function, (type, types.FunctionType, types.BuiltinFunctionType))
    return function if named else type(function)


def _defined(function: Callable[..., object]) -> object:
    """Return what the user wrote, under decorators that keep a reference to it."""

    target = _underlying(function)
    return inspect.unwrap(target) if callable(target) else target


def _importable(target: object) -> bool:
    """Report whether pickling saves only the target's name, not its code."""

    module = getattr(target, "__module__", None)
    if module == "__main__":
        return False
    found: object = sys.modules.get(module or "")
    for part in getattr(target, "__qualname__", "").split("."):
        found = getattr(found, part, None)
    found = getattr(found, "__func__", found)
    # A C function may name no module, and is always saved by name.
    return found is target or isinstance(target, types.BuiltinFunctionType)


class _ImportablePickler(pickle.Pickler):
    """Refuse what pickle would save by a name the job cannot import."""

    def persistent_id(self, value: object) -> None:
        if (
            isinstance(value, (type, types.FunctionType))
            and value.__module__ == "__main__"
        ):
            raise TypeError(f"cannot save {value.__qualname__}: {_NEEDS_CLOUDPICKLE}")


def _dumps(value: object) -> bytes:
    try:
        import cloudpickle
    except ImportError:
        buffer = io.BytesIO()
        try:
            _ImportablePickler(buffer).dump(value)
        except (pickle.PicklingError, AttributeError) as error:
            raise TypeError(f"{error}: {_NEEDS_CLOUDPICKLE}") from error
        return buffer.getvalue()
    return cloudpickle.dumps(value)


def _function_name(function: Callable[..., object]) -> str:
    return str(getattr(_underlying(function), "__qualname__", "function"))


def _job_name(name: str) -> str:
    last = name.rsplit(".", 1)[-1]
    return last.strip("<>")


def short(value: object) -> str:
    """Show plain values; others by type, as a repr can be long or odd."""

    if value is None or isinstance(value, (bool, int, float, str)):
        text = repr(value)
        return text if len(text) <= 40 else f"{text[:37]}..."
    return f"<{type(value).__name__}>"


def describe(value: object) -> str:
    """Give a value's type, and its content if it is small and plain or a dict."""

    if value is None:
        return "None"
    text = _content_text(value)
    return _size_text(value) if text is None else f"{type(value).__name__}: {text}"


def _size_text(value: object) -> str:
    """Give a value's type and its shape or length, if it has one."""

    name = type(value).__name__
    try:
        shape = getattr(value, "shape", None)
        if shape is not None and tuple(shape) == ():
            return f"{name}: {short(value.item())}"  # type: ignore[attr-defined]
        if shape is not None:
            dtype = getattr(value, "dtype", None)
            return f"{name} (shape {tuple(shape)}{f', {dtype}' if dtype else ''})"
        return f"{name} (length {len(value)})"  # type: ignore[arg-type]
    except Exception:
        # Any object may come here; describing it must not fail its call.
        return name


def _small_text(value: object) -> str | None:
    text = repr(value) if _is_plain(value, 50) else None
    return text if text is not None and len(text) <= 200 else None


def _content_text(value: object) -> str | None:
    """Show a small plain value whole, and any other dict by its entries."""

    text = _small_text(value)
    if text is not None or type(value) is not dict:
        return text
    entries: list[str] = []
    length = 0
    for key, item in value.items():
        if len(entries) == 20 or length > 400:
            entries.append("...")
            break
        entries.append(f"{_entry_text(key)}: {_entry_text(item)}")
        length += len(entries[-1])
    return f"{{{', '.join(entries)}}}"


def _entry_text(value: object) -> str:
    if type(value) is str and len(value) > 80:
        # Long paths often differ only at their end.
        return repr(f"{value[:30]}...{value[-47:]}")
    text = _small_text(value)
    if text is not None and len(text) <= 100:
        return text
    return f"<{_size_text(value)}>"


def call_text(
    function: Callable[..., object],
    args: Sequence[object],
    kwargs: Mapping[str, object],
) -> str:
    """Show a call as it would be written, with large arguments described."""

    def text(value: object) -> str:
        return _content_text(value) or f"<{describe(value)}>"

    values = [text(value) for value in args]
    values += [f"{key}={text(value)}" for key, value in kwargs.items()]
    return f"{_function_name(function)}({', '.join(values)})"


def origin(function: Callable[..., object]) -> str:
    """Name a function with its module and the file and line that define it."""

    target = _defined(function)
    module = getattr(target, "__module__", None)
    name = getattr(target, "__qualname__", "function")
    text = f"{module}.{name}" if module else name
    if isinstance(target, types.FunctionType):
        code = target.__code__
        return f"{text}, {code.co_filename}:{code.co_firstlineno}"
    try:
        return f"{text}, {inspect.getsourcefile(target)}"  # type: ignore[arg-type]
    except (TypeError, OSError):
        return text


def _is_plain(value: object, limit: int) -> bool:
    """Report whether value is built of a few basic values, so its repr is safe."""

    if type(value) in (type(None), bool, int, float, complex):
        return True
    if type(value) in (str, bytes):
        return len(value) <= 200  # type: ignore[arg-type]
    if type(value) in (pathlib.PosixPath, pathlib.WindowsPath):
        return len(str(value)) <= 200
    if type(value) not in (list, tuple, set, frozenset, dict):
        return False
    if len(value) > limit:  # type: ignore[arg-type]
        return False
    items = [*value, *value.values()] if isinstance(value, dict) else list(value)  # type: ignore[call-overload]
    return limit > 1 and all(_is_plain(item, limit // 2) for item in items)
