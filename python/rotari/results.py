"""What jobs ended with: the values of function jobs, or why a job failed."""

from __future__ import annotations

import pathlib
import pickle
import time
from collections.abc import Mapping, Sequence
from concurrent.futures import CancelledError

from .client import Job, JobError, Rotari, Run
from .functions import RESULT_FILE, FunctionJob
from .handles import items_of, last_run_with, wait_for

# The value of a call or job, or what it raised.
Outcome = tuple[object, BaseException | None]

_LOG_LINES = 10
_LOG_BYTES = 4000


class JobCancelled(CancelledError):
    """Tell a cancelled job from a function that raised CancelledError."""


def outcomes(
    client: Rotari,
    jobs: Sequence[Job],
    run: Run | str | None,
    timeout: float | None,
) -> list[list[Outcome]]:
    """Wait for the jobs; return each one's outcomes.

    A map_function job has one for each item, an array one for each task.
    """

    run = run or jobs[0]._run_id
    if run is None:
        run = last_run_with(client, jobs)
        if run is None:
            raise ValueError(
                f"job {jobs[0].name} has not been run; start it with run()"
            )
    run_id = client._run_id("result", run)
    shown = wait_for(client, jobs, run_id, timeout)
    return [
        [
            outcome
            for item in items_of(shown, job)
            for outcome in _item_outcomes(client, shown, item, job)
        ]
        for job in jobs
    ]


def run_results(run: Run, timeout: float | None, return_exceptions: bool) -> list:
    jobs = run.list_jobs()
    results: list[object] = []
    for job, ended in zip(
        jobs, outcomes(run._project(), jobs, run, timeout), strict=True
    ):
        error = next((error for _, error in ended if error is not None), None)
        if error is not None and not return_exceptions:
            raise error
        values = [value for value, _ in ended]
        results.append(job._value(values) if error is None else error)
    return results


def _item_outcomes(
    client: Rotari, shown: Mapping, item: Mapping, job: Job
) -> list[Outcome]:
    succeeded = item["state"] == "succeeded"
    if not isinstance(job, FunctionJob):
        return [(None, None if succeeded else _failure(client, shown, item))]
    directory = _attempt_directory(client, shown, item)
    path = directory / RESULT_FILE if directory else None
    # NFS may show a file that the job's host wrote just now only after a while.
    # The job has written it if it succeeded or exits as for a failed call.
    deadline = time.monotonic() + (2 if item.get("exit_code") in (0, 1) else 0)
    while path and not path.is_file() and time.monotonic() < deadline:
        time.sleep(0.1)
    results = pickle.loads(path.read_bytes()) if path and path.is_file() else None
    if results is None or (not succeeded and all(result[0] for result in results)):
        # Killed, never started, or failed by a check outside the function.
        return [(None, _failure(client, shown, item))] * (job._items or 1)
    return [_load(*result) for result in results]


def _failure(client: Rotari, shown: Mapping, item: Mapping) -> BaseException:
    """Say how a job ended, with the end of its log."""

    name = item["job"].get("name")
    text = f"job {name} ({item['job_id']})" if name else f"job {item['job_id']}"
    text += f": {item['status']}"
    code = item.get("exit_code")
    if code is not None:
        text += f", exit code {code}"
    if item.get("message"):
        text += f": {item['message']}"
    if item["state"] == "cancelled":
        return JobCancelled(text)
    log = _log_end(_attempt_directory(client, shown, item))
    return JobError(text + (f"\nIts log ends with:\n{log}" if log else ""), code)


def _log_end(directory: pathlib.Path | None) -> str:
    # Where the job keeps the two apart, stderr says more about a failure.
    for name in ("output", "stderr"):
        path = directory / name if directory else None
        if path is None or not path.is_file():
            continue
        with path.open("rb") as stream:
            size = stream.seek(0, 2)
            stream.seek(max(0, size - _LOG_BYTES))
            text = stream.read().decode("utf-8", "replace")
        lines = text.rstrip().splitlines()[-_LOG_LINES:]
        # A log may hold control characters that would change the terminal.
        return "\n".join(
            "".join(char for char in line if char.isprintable() or char == "\t")
            for line in lines
        )
    return ""


def _attempt_directory(
    client: Rotari, shown: Mapping, item: Mapping
) -> pathlib.Path | None:
    attempt = item.get("attempt_id")
    if not attempt:
        return None
    relative = pathlib.Path(item["job_id"], "attempts", attempt)
    directory = pathlib.Path(shown["run_dir"]) / relative
    if not directory.is_dir():
        # A carried job's attempt is in the run that executed it.
        origin = client.command("show", attempt, "--json").json()
        run = client.command("show", "--run-id", origin["run_id"], "--json").json()
        directory = pathlib.Path(run["run_dir"], origin["job_id"], "attempts") / attempt
    return directory


def _load(succeeded: bool, data: bytes | None, text: str | None) -> Outcome:
    if succeeded:
        return pickle.loads(data or b""), None
    remote = JobError(f"the function failed in its job:\n{text}", 1)
    try:
        error = pickle.loads(data) if data is not None else None
    except Exception:
        error = None
    if not isinstance(error, BaseException):
        return None, remote
    error.__cause__ = remote
    return None, error
