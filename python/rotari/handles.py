"""Find runs and jobs that another process, or an earlier one, started."""

from __future__ import annotations

import time
from collections.abc import Iterable, Iterator, Mapping, Sequence

from ._binary_version import unexpected_answer
from .client import Job, JobError, JobT, Rotari, Run
from .functions import (
    FunctionJob,
    FunctionJobs,
    function_job,
    function_jobs,
)

# rotari runs lists only recently finished runs unless told otherwise.
_ALL_TIME = "876000h"


def _run_rows(client: Rotari) -> list[dict[str, object]]:
    """Return the project's runs, the last started first."""

    # Without a project or state directory, runs would list those of others too.
    info = client.info()
    location = {"basedir": info["basedir"], "project_name": info["project"]}
    if not info["project_exists"]:
        return []
    rows = client._json_rows("runs", {**location, "since": _ALL_TIME})
    started = client._started_runs

    def order(row: Mapping[str, object]) -> tuple[str, int]:
        # Start times have whole seconds; prefer the order of this client's runs.
        run_id = str(row["run_id"])
        position = started.index(run_id) if run_id in started else -1
        return str(row["started_at"]), position

    return sorted(rows, key=order, reverse=True)


def list_runs(client: Rotari) -> list[Run]:
    return [
        Run(
            (),
            0,
            "",
            "",
            id=str(row["run_id"]),
            name=_text(row.get("run_name")),
            _client=client,
            state=_text(row.get("lifecycle")),
        )
        for row in _run_rows(client)
    ]


def get_run(client: Rotari, name: str | None) -> Run:
    runs = list_runs(client)
    for run in runs:
        if name is None or name in (run.id, run.name):
            return run
    raise ValueError("the project has no run" if name is None else f"no run {name!r}")


def list_jobs(client: Rotari, run: Run | str | None, *, failed: bool) -> list[Job]:
    if run is None:
        if failed:
            raise ValueError("failed requires a run")
        if not client.info()["project_exists"]:
            return []
        shown = client._json_object("show", {"queue": True})
        commands = shown["commands"]
        items = commands.get("commands") if isinstance(commands, dict) else None
        return [_job(client, item, "queued", None) for item in items or ()]
    run_id = client._run_id("list_jobs", run)
    shown = client._json_object("show", {"run_id": run_id, "failed": failed})
    items = shown.get("jobs") or ()
    run_id = str(shown["run_id"])
    return [_job(client, item["job"], item["state"], run_id) for item in items]  # type: ignore[attr-defined]


def discard_queued(client: Rotari, command: Sequence[str]) -> bool:
    """Remove the jobs with this command from the queue; tell whether it had any."""

    jobs = list_jobs(client, None, failed=False)
    queued = [job for job in jobs if job.command == tuple(command)]
    if queued:
        client.remove(queued)
    return bool(queued)


def get_job(client: Rotari, name: str, run: Run | str | None) -> Job:
    for jobs in _searched(client, run):
        for job in jobs:
            if name in (job.id, job.name):
                return job
    raise ValueError(f"no job {name!r}{_where(run)}")


def get_function_jobs(client: Rotari, name: str, run: Run | str | None) -> FunctionJobs:
    for jobs in _searched(client, run):
        parts = function_jobs(jobs, name, client)
        if parts is not None:
            return parts
    raise ValueError(f"no map_function jobs {name!r}{_where(run)}")


def last_run_with(client: Rotari, jobs: Sequence[Job]) -> str | None:
    oldest = ""
    if isinstance(jobs[0], FunctionJob):
        # Older runs cannot have the job; allow for clocks that differ.
        since = time.gmtime(jobs[0]._saved_at() - 3600)
        oldest = time.strftime("%Y-%m-%dT%H:%M:%SZ", since)
    for row in _run_rows(client):
        if str(row["started_at"]) < oldest:
            return None
        run_id = str(row["run_id"])
        shown = client._json_object("show", {"run_id": run_id})
        if all(items_of(shown, job) for job in jobs):
            return run_id
    return None


def finished(client: Rotari, jobs: Sequence[Job], run_id: str | None) -> bool:
    run_id = run_id or last_run_with(client, jobs)
    if run_id is None:
        return False
    shown = client._json_object("show", {"run_id": run_id})
    return not _unfinished(shown, jobs)


def current_states(client: Rotari, job: Job, run_id: str | None) -> list[str]:
    """Return the job's state, or those of an array's tasks; none if not run."""

    run_id = run_id or last_run_with(client, [job])
    if run_id is None:
        return []
    shown = client._json_object("show", {"run_id": run_id})
    return [str(item["state"]) for item in _required_items(shown, job)]


def wait_for(
    client: Rotari, jobs: Sequence[Job], run_id: str, timeout: float | None
) -> dict[str, object]:
    """Wait until the jobs have ended; return the run as show gives it.

    Unlike rotari wait, interrupting this does not cancel the run.
    """

    clock = _Clock(timeout)
    while True:
        shown, unfinished = _poll(client, jobs, run_id)
        if not unfinished:
            return shown
        clock.pause(unfinished, len(jobs))


def as_completed(
    client: Rotari, jobs: Iterable[JobT], timeout: float | None
) -> Iterator[JobT]:
    clock = _Clock(timeout)
    jobs = list(jobs)
    total = len(jobs)
    waiting: dict[str, list[JobT]] = {}
    # Usually one run has them all, and one search finds it.
    pinned = any(job._run_id for job in jobs)
    common = last_run_with(client, jobs) if jobs and not pinned else None
    for job in jobs:
        client._require_owner(job)
        run_id = common or job._run_id or last_run_with(client, [job])
        if run_id is None:
            raise ValueError(f"job {job.name} has not been run; start it with run()")
        waiting.setdefault(run_id, []).append(job)
    while waiting:
        left: list[Job] = []
        for run_id, group in list(waiting.items()):
            _, unfinished = _poll(client, group, run_id)
            ended = [job for job in group if job not in unfinished]
            if unfinished:
                waiting[run_id] = [job for job in group if job in unfinished]
                left += unfinished
            else:
                del waiting[run_id]
            yield from ended
        if left:
            clock.pause(left, total)


class _Clock:
    """Space the polls of one wait, and end it at its timeout."""

    def __init__(self, timeout: float | None) -> None:
        self._deadline = None if timeout is None else time.monotonic() + timeout
        self._pause = 0.1

    def pause(self, unfinished: Sequence[Job], total: int) -> None:
        if self._deadline is not None:
            left = self._deadline - time.monotonic()
            if left <= 0:
                names = ", ".join(str(job.name or job.id) for job in unfinished[:3])
                more = ", ..." if len(unfinished) > 3 else ""
                raise TimeoutError(
                    f"{len(unfinished)} of {total} jobs have not ended: {names}{more}"
                )
            self._pause = min(self._pause, left)
        time.sleep(self._pause)
        self._pause = min(self._pause * 1.5, 5)


def _poll(
    client: Rotari, jobs: Sequence[JobT], run_id: str
) -> tuple[dict[str, object], list[JobT]]:
    """Return the run as show gives it, and the jobs it may still finish."""

    shown = client._json_object("show", {"run_id": run_id})
    unfinished = _unfinished(shown, jobs)
    if not unfinished or shown.get("lifecycle") == "running":
        return shown, unfinished
    # The run has ended since, or was interrupted; wait then says how to
    # continue it.
    summary = client.wait([run_id])[0]
    shown = client._json_object("show", {"run_id": run_id})
    if summary.get("message") and _unfinished(shown, jobs):
        raise JobError(summary["message"])
    return shown, []


def _unfinished(shown: Mapping[str, object], jobs: Sequence[JobT]) -> list[JobT]:
    return [
        job
        for job in jobs
        if not all(item.get("finished") for item in _required_items(shown, job))
    ]


def items_of(shown: Mapping[str, object], job: Job) -> list[Mapping]:
    """Return the job's entry in a run, or those of an array's tasks."""

    if job.id is None:
        raise ValueError(
            "a matrix has no single job; use the jobs that list_jobs() returns"
        )
    items: Iterable[Mapping] = shown.get("jobs") or ()  # type: ignore[assignment]
    try:
        return [
            item
            for item in items
            if job.id in (item["job_id"], item["job"].get("array_group"))
        ]
    except KeyError as error:
        client = job._project()
        raise unexpected_answer(
            client.executable, client.cwd, client.env, error.args[0]
        ) from error


def _required_items(shown: Mapping[str, object], job: Job) -> list[Mapping]:
    items = items_of(shown, job)
    if not items:
        raise ValueError(f"job {job.name} is not in run {shown['run_id']}")
    return items


def _searched(client: Rotari, run: Run | str | None) -> Iterator[Sequence[Job]]:
    if run is not None:
        yield list_jobs(client, run, failed=False)
        return
    for candidate in list_runs(client):
        yield candidate.list_jobs()
    yield list_jobs(client, None, failed=False)


def _where(run: Run | str | None) -> str:
    if run is None:
        return " in the project's runs or queue"
    return f" in run {run.id if isinstance(run, Run) else run}"


def _job(client: Rotari, item: Mapping, state: str, run_id: str | None) -> Job:
    job = Job(
        (),
        0,
        "",
        "",
        id=item["id"],
        name=_text(item.get("name")),
        command=tuple(item["command"]),
        _client=client,
        state=state,
        _run_id=run_id,
    )
    return function_job(job) or job


def _text(value: object) -> str | None:
    return str(value) if value else None
