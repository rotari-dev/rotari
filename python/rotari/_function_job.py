"""Run the function calls that Rotari.add_function() or map_function() saved.

A job runs ``python -m rotari._function_job DIRECTORY LABEL``. LABEL only makes
the job's command readable.

Sonar reports the use of DIRECTORY as path traversal and the loading of its
pickle as unsafe. Both are intended, and marked NOSONAR: add_function() made
DIRECTORY in the state directory and wrote it into the job's command, and whoever
can change either can already make the job run any command.
"""

from __future__ import annotations

import contextlib
import io
import multiprocessing
import os
import pathlib
import pickle
import shutil
import sys
import time
import traceback
from concurrent.futures import ProcessPoolExecutor, as_completed
from concurrent.futures.process import BrokenProcessPool

from .functions import (
    CALL_FILE,
    RESULT_FILE,
    call_text,
    describe,
    dumps,
    file_digest,
    origin,
    write_file,
)

ALLOW_STALE = "ROTARI_FUNCTION_ALLOW_STALE"
WORKER_DIED = (
    "a worker process died, perhaps out of memory; calls without a result were "
    "stopped or not started"
)

# Whether the call succeeded, its pickled value or exception, and a traceback.
Result = tuple[bool, bytes | None, str | None]


def _log(message: str) -> None:
    print(f"rotari: {message}", file=sys.stderr, flush=True)


def _heading(text: str) -> None:
    """Separate the items' output, in both logs when stdout has its own."""

    line = f"===== rotari: {text} ====="
    print(line, file=sys.stderr, flush=True)
    if not os.path.sameopenfile(1, 2):
        print(line, flush=True)


def _started_by_earlier_run(directory: pathlib.Path) -> bool:
    run_id = os.environ.get("ROTARI_RUN_ID", "")
    marker = directory / "first-run"
    try:
        with marker.open("x", encoding="utf-8") as stream:  # NOSONAR
            stream.write(run_id)
    except FileExistsError:
        return marker.read_text(encoding="utf-8") != run_id  # NOSONAR
    return False


def _check_source(saved: dict, directory: pathlib.Path, smoke: bool) -> None:
    """Say which code runs; refuse to rerun saved code that has been edited."""

    earlier = not smoke and _started_by_earlier_run(directory)
    file = saved["source_file"]
    if file is None:
        return
    if file_digest(file) == saved["source_digest"]:
        return
    if not saved["by_value"]:
        _log(f"{file} changed after the job was added; running its current code")
    elif earlier and os.environ.get(ALLOW_STALE) != "1":
        sys.exit(
            f"rotari: {file} changed after the job was added, but this job would "
            "rerun the code saved then. Add the function again to run the current "
            f"code, or set {ALLOW_STALE}=1 to rerun the saved code."
        )
    else:
        _log(f"{file} changed after the job was added; running the code saved then")


def _call(function, args, kwargs) -> Result:
    started = time.monotonic()
    try:
        value = function(*args, **kwargs)
        seconds = time.monotonic() - started
        data = dumps(value)
        _heading(f"returned {describe(value)} in {seconds:.1f} s")
        return True, data, None
    except (Exception, SystemExit) as error:
        text = traceback.format_exc()
        # Before the traceback, so that a log's last lines say what was raised.
        _heading(f"failed after {time.monotonic() - started:.1f} s")
        print(text, end="", file=sys.stderr, flush=True)
        try:
            return False, dumps(error), text
        except Exception:
            return False, None, text


class _Calls:
    """The saved calls of one job; each worker process loads its own."""

    def __init__(self, directory: pathlib.Path, saved: dict) -> None:
        added = saved["sys_path"]
        sys.path[:] = [*added, *(path for path in sys.path if path not in added)]
        self.function, self.calls = pickle.loads(saved["calls"])
        self.mapped = saved["mapped"]
        self.first_item = saved["first_item"]
        # Calls that succeeded are kept until the job succeeds, so that a retry
        # runs only the others. A smoke trial leaves nothing for the real run.
        self.done = directory / "done"
        self.keep = len(self.calls) > 1 and os.environ.get("ROTARI_SMOKE") != "1"
        if self.keep:
            self.done.mkdir(exist_ok=True)  # NOSONAR

    def item(self, index: int) -> str:
        return f"item {self.first_item + index}"

    def earlier(self, index: int) -> Result | None:
        path = self.done / str(index)
        if not self.keep or not path.exists():
            return None
        _heading(f"{self.item(index)}: skipped, already succeeded")
        return True, path.read_bytes(), None

    def run(self, index: int) -> Result:
        args, kwargs = self.calls[index]
        prefix = f"{self.item(index)}: " if self.mapped else ""
        _heading(f"{prefix}{call_text(self.function, args, kwargs)}")
        result = _call(self.function, args, kwargs)
        if self.keep and result[0]:
            write_file(self.done / str(index), result[1])
        return result

    def forget(self) -> None:
        if self.keep:
            for index in range(len(self.calls)):
                (self.done / str(index)).unlink(missing_ok=True)


_worker_calls: _Calls


def _start_worker(directory: pathlib.Path) -> None:
    global _worker_calls
    _flush_lines()
    saved = pickle.loads((directory / CALL_FILE).read_bytes())
    _worker_calls = _Calls(directory, saved)


def _run_in_worker(index: int, logs: list[pathlib.Path]) -> Result:
    """Run one call with this process's stdout and stderr in the item's logs."""

    files = [os.open(path, os.O_WRONLY | os.O_CREAT | os.O_APPEND) for path in logs]
    os.dup2(files[0], 1)
    os.dup2(files[-1], 2)
    for file in files:
        os.close(file)
    result = _worker_calls.run(index)
    sys.stdout.flush()
    sys.stderr.flush()
    return result


def _run_parallel(
    calls: _Calls,
    directory: pathlib.Path,
    job_dir: pathlib.Path,
    indices: list[int],
    num_workers: int,
) -> dict[int, Result]:
    """Run calls in worker processes; log each one's output when it ends."""

    items = job_dir / "items"
    items.mkdir(exist_ok=True)
    names = ["output"] if os.path.sameopenfile(1, 2) else ["stdout", "stderr"]
    results = {}
    # A forked worker could not use CUDA or threads that this process started.
    with ProcessPoolExecutor(
        min(num_workers, len(indices)),
        mp_context=multiprocessing.get_context("spawn"),
        initializer=_start_worker,
        initargs=(directory,),
    ) as pool:
        futures = {}
        for index in indices:
            number = calls.first_item + index
            logs = [items / f"{number}.{name}" for name in names]
            try:
                futures[pool.submit(_run_in_worker, index, logs)] = index, logs
            except BrokenProcessPool:
                results[index] = False, None, WORKER_DIED
        for future in as_completed(futures):
            index, logs = futures[future]
            try:
                results[index] = future.result()
            except BrokenProcessPool:
                results[index] = False, None, WORKER_DIED
            for path, stream in zip(logs, (sys.stdout, sys.stderr), strict=False):
                if path.exists():
                    stream.flush()
                    with path.open("rb") as source:
                        shutil.copyfileobj(source, stream.buffer)
                    stream.flush()
                    path.unlink()
    if any(result[2] == WORKER_DIED for result in results.values()):
        _heading(WORKER_DIED)
    # On NFS, a file that a call's leftover process has open keeps a name here.
    with contextlib.suppress(OSError):
        items.rmdir()
    return results


def _check_resources(num_workers: int) -> None:
    cpus = os.environ.get("ROTARI_CPU_COUNT", "")
    if cpus.isdigit() and int(cpus) < num_workers:
        _log(f"warning: {num_workers} workers share the job's {cpus} CPUs")
    gpus = os.environ.get("ROTARI_GPU_COUNT", "")
    if gpus.isdigit() and int(gpus) > 0:
        _log(
            f"warning: all {num_workers} workers see the same {gpus} GPUs; "
            "to give each its own, use more jobs instead of workers"
        )


def _flush_lines() -> None:
    """Show output as it is printed, not when a buffer fills."""

    if isinstance(sys.stdout, io.TextIOWrapper):
        sys.stdout.reconfigure(line_buffering=True)


def main() -> int:
    _flush_lines()
    directory = pathlib.Path(sys.argv[1])
    job_dir = pathlib.Path(os.environ.get("ROTARI_JOB_DIR", ""))
    for path in (directory / CALL_FILE, job_dir):
        if not path.is_absolute() or not path.exists():
            sys.exit(
                f"rotari: {path} is not on this host; function jobs need the state "
                "directory on a filesystem shared with the host they run on"
            )
    saved = pickle.loads((directory / CALL_FILE).read_bytes())  # NOSONAR
    _check_source(saved, directory, os.environ.get("ROTARI_SMOKE") == "1")
    calls = _Calls(directory, saved)
    if saved["by_value"]:
        # Saved code no longer knows its file.
        _heading(f"function {saved['origin']} (code saved when added)")
    else:
        _heading(f"function {origin(calls.function)} (imported)")

    count = len(calls.calls)
    num_workers = saved["num_workers"]
    if num_workers == 1:
        results = {i: calls.earlier(i) or calls.run(i) for i in range(count)}
    else:
        _check_resources(num_workers)
        earlier = {index: calls.earlier(index) for index in range(count)}
        results = {index: result for index, result in earlier.items() if result}
        rest = [index for index in range(count) if index not in results]
        if rest:
            results |= _run_parallel(calls, directory, job_dir, rest, num_workers)
    ordered = [results[index] for index in range(count)]
    write_file(job_dir / RESULT_FILE, pickle.dumps(ordered))
    failed = sum(not result[0] for result in ordered)
    if failed and count > 1:
        _heading(f"{failed} of {count} calls failed")
    if not failed:
        calls.forget()
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
