"""Find runs and jobs that another process, or an earlier one, started."""

from __future__ import annotations

import time
from collections.abc import Iterator, Mapping, Sequence

from .client import Job, Rotari, Run
from .functions import FunctionJob, FunctionJobs, function_job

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


def get_job(client: Rotari, name: str, run: Run | str | None) -> Job:
    for jobs in _searched(client, run):
        for job in jobs:
            if name in (job.id, job.name):
                return job
    raise ValueError(f"no job {name!r}{_where(run)}")


def get_function_jobs(client: Rotari, name: str, run: Run | str | None) -> FunctionJobs:
    for jobs in _searched(client, run):
        parts = FunctionJobs.find(jobs, name, client)
        if parts is not None:
            return parts
    raise ValueError(f"no map_function jobs {name!r}{_where(run)}")


def last_run_with(client: Rotari, jobs: Sequence[FunctionJob]) -> str | None:
    # Older runs cannot have the jobs; allow for clocks that differ.
    since = time.gmtime(jobs[0].saved_at() - 3600)
    oldest = time.strftime("%Y-%m-%dT%H:%M:%SZ", since)
    wanted = {job.id for job in jobs}
    for row in _run_rows(client):
        if str(row["started_at"]) < oldest:
            return None
        run_id = str(row["run_id"])
        if wanted <= {job.id for job in list_jobs(client, run_id, failed=False)}:
            return run_id
    return None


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
