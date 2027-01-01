"""The public object API delegates to the CLI without fetching attributes."""

import inspect
import json
import os
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from typing import Any, cast
from unittest.mock import patch

import pytest
from rotari import Job, Rotari, RotariError, Run
from rotari.client import CommandResult


def response(text="", code=0):
    return type("Completed", (), {"stdout": text, "stderr": "", "returncode": code})()


def client_objects():
    client = Rotari("rotari", basedir="state", project="demo")
    with patch(
        "subprocess.run", return_value=response("added project=demo job_id=job-1\n")
    ):
        job = client.add(["true"], job_name="one")
    with patch("subprocess.run", return_value=response("  Run ID: run-1\n")):
        run = client.run(async_=True)
    return client, job, run


def test_objects_keep_client_without_implicit_cli_calls():
    client, job, run = client_objects()
    with patch("subprocess.run") as invoke:
        assert job.id == "job-1"
        assert run.id == "run-1"
        assert job.name == "one"
        assert run.name is None
        assert job._client is client
        assert run._client is client
        invoke.assert_not_called()


def test_check_returns_json_even_when_not_runnable():
    client = Rotari("rotari", project="demo")
    payload = {"project": "demo", "runnable": False, "queued": 0}
    with patch(
        "subprocess.run", return_value=response(json.dumps(payload), 1)
    ) as invoke:
        assert client.check(deep=True, quiet=True) == payload
    assert invoke.call_args.args[0] == [
        "rotari",
        "check",
        "--project-name",
        "demo",
        "--json",
        "--deep",
    ]
    with patch("subprocess.run", return_value=response("", 1)):
        try:
            client.check()
        except RotariError:
            pass
        else:
            raise AssertionError("missing check JSON was accepted")


def test_retry_returns_new_run_and_object_methods_delegate():
    client, job, run = client_objects()
    with patch("subprocess.run", return_value=response("  Run ID: run-2\n")) as invoke:
        retried = client.retry(
            run_name="fixed", async_=True, quiet=True, use_resubmit_options=True
        )
    assert retried.id == "run-2"
    assert retried.run_name == "fixed"
    assert "--use-resubmit-options" in invoke.call_args.args[0]
    assert "--quiet" not in invoke.call_args.args[0]
    assert "--quiet=false" in invoke.call_args.args[0]
    with patch(
        "subprocess.run", return_value=response('{"run_id":"run-1"}\n')
    ) as invoke:
        assert run.wait()["run_id"] == "run-1"
    assert invoke.call_args.args[0][-3:] == ["--run-id", "run-1", "--json"]
    with patch("subprocess.run", return_value=response('{"run_id":"run-1"}')) as invoke:
        assert run.show()["run_id"] == "run-1"
    assert invoke.call_args.args[0][-3:] == ["--run-id", "run-1", "--json"]
    with patch("subprocess.run", return_value=response('{"job_id":"job-1"}')) as invoke:
        assert job.show(run=run)["job_id"] == "job-1"
    assert invoke.call_args.args[0][-5:] == [
        "--run-id",
        "run-1",
        "--job-id",
        "job-1",
        "--json",
    ]


def test_change_supports_repeatable_safe_environment_updates():
    client, job, _ = client_objects()
    with patch(
        "subprocess.run", return_value=response("changed queue=demo job=job-1\n")
    ) as invoke:
        client.change(job, set_env=["MODE=eval", "SEED=42", "TOKEN=a=b"])
    assert invoke.call_args.args[0] == [
        "rotari",
        "change",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--job-id",
        "job-1",
        "--set-env",
        "MODE=eval",
        "--set-env",
        "SEED=42",
        "--set-env",
        "TOKEN=a=b",
    ]


def test_objects_can_be_used_with_an_equivalently_configured_client():
    _, job, run = client_objects()
    sibling = Rotari("rotari", basedir="state", project="demo")
    with patch("subprocess.run", return_value=response('{"job_id":"job-1"}')):
        assert sibling.show(job) == {"job_id": "job-1"}
    with patch("subprocess.run", return_value=response('{"run_id":"run-1"}')):
        assert sibling.wait(run) == {"run_id": "run-1"}


def test_wait_list_order_and_failure_and_single_compatibility():
    client, _, run = client_objects()
    output = (
        "\n".join(
            json.dumps(item)
            for item in (
                {"run_id": "run-1", "exit_code": 2},
                {"run_id": "run-2", "exit_code": 0},
            )
        )
        + "\n"
    )
    with patch("subprocess.run", return_value=response(output, 2)) as invoke:
        result = client.wait([run, "run-2"])
    assert [item["run_id"] for item in result] == ["run-1", "run-2"]
    assert invoke.call_args.args[0][-5:] == [
        "--run-id",
        "run-1",
        "--run-id",
        "run-2",
        "--json",
    ]
    with patch("subprocess.run", return_value=response('{"run_id":"run-2"}')) as invoke:
        assert client.wait("nightly")["run_id"] == "run-2"
    assert invoke.call_args.args[0][-2:] == ["--json", "nightly"]
    with patch("subprocess.run", return_value=response(output.splitlines()[0], 1)):
        try:
            client.wait([run, "run-2"])
        except RotariError:
            pass
        else:
            raise AssertionError("partial wait results were accepted")

    bad_order = '{"run_id":"run-2"}\n{"run_id":"run-1"}\n'
    with patch("subprocess.run", return_value=response(bad_order)):
        try:
            client.wait([run, "run-2"])
        except ValueError:
            pass
        else:
            raise AssertionError("out-of-order wait results were accepted")
    with patch("subprocess.run", return_value=response("no JSON", 1)):
        try:
            client.wait(run)
        except RotariError:
            pass
        else:
            raise AssertionError("invalid wait JSON was accepted")


def test_wait_any_returns_only_the_runs_that_ended():
    client, _, run = client_objects()
    with patch(
        "subprocess.run", return_value=response('{"run_id":"run-3","exit_code":1}\n', 1)
    ) as invoke:
        result = client.wait([run, "run-2", "run-3"], any=True)
    assert [item["run_id"] for item in result] == ["run-3"]
    assert "--any" in invoke.call_args.args[0]
    both = '{"run_id":"run-1"}\n{"run_id":"run-3"}\n'
    with patch("subprocess.run", return_value=response(both)):
        assert len(client.wait([run, "run-2", "run-3"], any=True)) == 2
    for bad in ('{"run_id":"run-3"}\n{"run_id":"run-1"}\n', '{"run_id":"other"}\n'):
        with (
            patch("subprocess.run", return_value=response(bad)),
            pytest.raises(ValueError, match="out of order"),
        ):
            client.wait([run, "run-2", "run-3"], any=True)
    with (
        patch("subprocess.run", return_value=response("", 1)),
        pytest.raises(RotariError),
    ):
        client.wait([run, "run-2"], any=True)


def test_show_list_uses_latest_run_and_keeps_order():
    client, job, run = client_objects()
    another = Job(
        job.args, 0, job.stdout, job.stderr, "job-2", "two", ("false",), client
    )

    def get_result(argv, **kwargs):
        return response(json.dumps({"job_id": argv[argv.index("--job-id") + 1]}))

    with patch("subprocess.run", side_effect=get_result) as invoke:
        result = client.show([another, job])
    assert [item["job_id"] for item in result] == ["job-2", "job-1"]
    assert all(
        call.args[0][-5:-3] == ["--run-id", "latest"] for call in invoke.call_args_list
    )

    def get_run(argv, **kwargs):
        return response(json.dumps({"run_id": argv[argv.index("--run-id") + 1]}))

    other_run = Run(run.args, 0, "", "", "run-2", None, client)
    with patch("subprocess.run", side_effect=get_run):
        assert [item["run_id"] for item in client.show([run, other_run])] == [
            "run-1",
            "run-2",
        ]


def test_control_run_jobs_and_object_shortcuts():
    client, job, run = client_objects()
    other = Job(job.args, 0, "", "", "job-2", None, ("true",), client)
    cases = [
        (lambda: client.cancel(), "cancel", []),
        (lambda: run.cancel(wait=True), "cancel", ["--wait", "run-1"]),
        (lambda: client.cancel([job, other]), "cancel", ["job-1", "job-2"]),
        (lambda: job.cancel(), "cancel", ["job-1"]),
        (lambda: job.suspend(), "suspend", ["job-1"]),
        (lambda: client.suspend([job, other]), "suspend", ["job-1", "job-2"]),
        (lambda: job.resume(), "resume", ["job-1"]),
        (lambda: job.resubmit(), "resubmit", ["job-1"]),
        (lambda: job.resubmit(dry_run=True), "resubmit", ["--dry-run", "job-1"]),
        (
            lambda: client.resubmit([job, other], cancel=True),
            "resubmit",
            ["--cancel", "job-1", "job-2"],
        ),
        (lambda: client.resume([job, other]), "resume", ["job-1", "job-2"]),
    ]
    for action, command, ending in cases:
        with patch("subprocess.run", return_value=response("ok")) as invoke:
            assert isinstance(action(), CommandResult)
        argv = invoke.call_args.args[0]
        assert argv[:4] == ["rotari", command, "--basedir", "state"]
        assert argv[6:] == ending, (action, argv)

    with patch("subprocess.run", return_value=response("ok")) as invoke:
        client.cancel(job_ids=["job-1", "job-2"])
    assert invoke.call_args.args[0][-4:] == ["--job-id", "job-1", "--job-id", "job-2"]
    with patch("subprocess.run", return_value=response("ok")) as invoke:
        Rotari().cancel(run_id="20261215-000000-1234abcd")
    assert invoke.call_args.args[0][-2:] == ["--run-id", "20261215-000000-1234abcd"]
    with patch("subprocess.run", return_value=response("ok")) as invoke:
        client.suspend(stage="train", yes=True)
    assert invoke.call_args.args[0][-3:] == ["--stage", "train", "--yes"]
    with patch("subprocess.run", return_value=response("ok")) as invoke:
        client.resubmit(job, executor_options=["--exclude=node12"])
    assert invoke.call_args.args[0][-3:] == [
        "--executor-option",
        "--exclude=node12",
        "job-1",
    ]
    with patch("subprocess.run", return_value=response("ok")) as invoke:
        client.change(job, executor_options=["--partition=b", "--exclude=gpu12"])
    assert invoke.call_args.args[0][-5:] == [
        "job-1",
        "--executor-option",
        "--partition=b",
        "--executor-option",
        "--exclude=gpu12",
    ]


def test_invalid_targets_never_invoke_cli():
    client, job, run = client_objects()
    foreign = Rotari(project="other")
    missing = Job(job.args, 0, "", "", None, None, ("true",), client)
    cases = [
        (ValueError, lambda: client.wait([])),
        (ValueError, lambda: client.wait(run, run_id="run-2")),
        (TypeError, lambda: client.wait(cast(Any, job))),
        (TypeError, lambda: client.wait(cast(Any, [run, job]))),
        (TypeError, lambda: client.wait(cast(Any, [job, run]))),
        (ValueError, lambda: client.show([])),
        (ValueError, lambda: client.show(cast(Any, [job, run]))),
        (ValueError, lambda: client.show(cast(Any, [run, job]))),
        (ValueError, lambda: client.show(missing)),
        (ValueError, lambda: client.show(run, run=run)),
        (ValueError, lambda: client.show(job, run_id="run-2")),
        (TypeError, lambda: client.cancel(cast(Any, [job, run]))),
        (TypeError, lambda: client.cancel(cast(Any, [run, job]))),
        (ValueError, lambda: client.cancel(job, wait=True)),
        (ValueError, lambda: client.cancel(run, job_ids=["job-2"])),
        (ValueError, lambda: client.cancel(job, stage="train")),
        (ValueError, lambda: client.cancel(missing)),
        (ValueError, lambda: client.cancel([])),
        (ValueError, lambda: client.suspend()),
        (ValueError, lambda: client.resubmit()),
        (ValueError, lambda: client.resubmit(cast(Any, run))),
        (TypeError, lambda: client.suspend(cast(Any, [job, run]))),
        (TypeError, lambda: client.resume(cast(Any, [run, job]))),
        (ValueError, lambda: client.resume(cast(Any, run))),
        (ValueError, lambda: foreign.show(job)),
        (ValueError, lambda: foreign.show([job])),
        (ValueError, lambda: foreign.cancel(run)),
        (ValueError, lambda: foreign.wait(run)),
        (ValueError, lambda: foreign.copy(run)),
        (ValueError, lambda: foreign.lineage([run])),
        (ValueError, lambda: foreign.change(job, timeout="10s")),
        (ValueError, lambda: foreign.remove([job])),
        (ValueError, lambda: client.change(missing, timeout="10s")),
        (ValueError, lambda: client.change(job, command=[])),
        (ValueError, lambda: client.change(job, command="echo hi")),
        (ValueError, lambda: client.change(job, job_id="job-2")),
        (ValueError, lambda: client.remove([])),
        (ValueError, lambda: client.remove(job, job_ids=["job-2"])),
        (ValueError, lambda: client.copy(run, run_id="run-2")),
        (ValueError, lambda: client.lineage([])),
        (ValueError, lambda: client.lineage(run, run_id="run-2")),
        (TypeError, lambda: client.copy(run, run_ids=["run-2"])),
        (TypeError, lambda: client.remove(job, misspelled=True)),
        (ValueError, lambda: Rotari().cancel()),
    ]
    with patch("subprocess.run") as invoke:
        for expected, action in cases:
            try:
                action()
            except expected:
                pass
            else:
                raise AssertionError(f"{action} did not reject invalid target")
        invoke.assert_not_called()


def test_signatures_expose_target_and_cli_flags():
    for method in (
        Rotari.cancel,
        Rotari.resubmit,
        Rotari.suspend,
        Rotari.resume,
        Rotari.show,
    ):
        assert "target" in inspect.signature(method).parameters
    assert "run" in inspect.signature(Rotari.show).parameters
    assert "basedirs" not in inspect.signature(Rotari.show).parameters
    assert "masterdir" not in inspect.signature(Rotari.show).parameters
    assert "deep" in inspect.signature(Rotari.check).parameters


def test_json_output_options_are_managed_by_python_api():
    client, _, run = client_objects()
    cases = [
        lambda: client.check(json=False),
        lambda: client.wait(run, json=False),
        lambda: client.show(run, json=False),
        lambda: client.jobs(format="%s"),
        lambda: client.jobs(wide=True),
    ]
    with patch("subprocess.run") as invoke:
        for action in cases:
            with pytest.raises(TypeError, match="always returns JSON"):
                action()
        invoke.assert_not_called()

    for method in (Rotari.check, Rotari.wait, Rotari.show):
        assert "json" not in inspect.signature(method).parameters


@pytest.mark.parametrize(
    "method",
    [
        Rotari.info,
        Rotari.status,
        Rotari.jobs,
        Rotari.runs,
        Rotari.lineage,
        Rotari.usage,
        Rotari.host_report,
        Rotari.notifications,
    ],
)
def test_queries_require_structured_output(method):
    assert "json" not in inspect.signature(method).parameters
    with patch("subprocess.run", return_value=response("not json")) as invoke:
        with pytest.raises(TypeError, match="always returns JSON"):
            method(Rotari(), json=False)
        invoke.assert_not_called()
        with pytest.raises(RotariError) as error:
            method(Rotari())
        assert error.value.result.stdout == "not json"
        assert "--json" in error.value.result.args


def test_listing_checks_row_types_and_preserves_cli_errors():
    client = Rotari()
    with (
        patch("subprocess.run", return_value=response('[{}, "invalid"]')),
        pytest.raises(TypeError, match="list of objects"),
    ):
        client.jobs()
    with (
        patch("subprocess.run", return_value=response("[]", 1)),
        pytest.raises(RotariError) as error,
    ):
        client.runs()
    assert error.value.result.returncode == 1


def test_require_readable_paths_are_passed_one_value_each():
    client, job, _ = client_objects()
    with patch(
        "subprocess.run", return_value=response("added project=demo job_id=job-2\n")
    ) as invoke:
        client.add(["true"], require_readable=["/shared/data", "-in"])
    assert invoke.call_args.args[0][-6:] == [
        "--require-readable",
        "/shared/data",
        "--require-readable",
        "-in",
        "--",
        "true",
    ]
    with patch("subprocess.run", return_value=response()):
        cleared = client.change(job, clear_require_readable=True)
    assert cleared.args[-3:] == ("--job-id", "job-1", "--clear-require-readable")


def test_queue_edits_keep_job_arguments_separate_from_options():
    client, job, run = client_objects()
    command = ["echo", "--basedir", "elsewhere", "two words"]
    with patch("subprocess.run", return_value=response()) as invoke:
        changed = client.change(job, command=command, require_written=["a", "b"])
        removed = client.remove([job, "job-2"], dry_run=True)
        copied = client.copy(run, failed=True, to_project="other")
        assert invoke.call_args.kwargs["input"] == ""
    assert changed.args == (
        "rotari",
        "change",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--job-id",
        "job-1",
        "--require-written",
        "a",
        "--require-written",
        "b",
        "--",
        *command,
    )
    assert removed.args[-5:] == ("--job-id", "job-1", "--job-id", "job-2", "--dry-run")
    assert copied.args[-5:] == (
        "--run-id",
        "run-1",
        "--to-project",
        "other",
        "--failed",
    )


def test_real_cli_scoped_listing_commands_when_binary_is_available(tmp_path):
    binary = os.environ.get("ROTARI_TEST_BINARY")
    if binary is None:
        pytest.skip("ROTARI_TEST_BINARY is not set")
    env = {
        **os.environ,
        "HOME": str(tmp_path),
        "XDG_CONFIG_HOME": str(tmp_path / "config"),
        "XDG_STATE_HOME": str(tmp_path / "xdg-state"),
        "ROTARI_MASTERDIR": str(tmp_path / "registry"),
        "ROTARI_QUIET": "true",
    }
    clients = [
        Rotari(
            binary, basedir=tmp_path / "state", project="demo", cwd=tmp_path, env=env
        ),
        Rotari(
            binary, basedir=tmp_path / "state", project="sibling", cwd=tmp_path, env=env
        ),
        Rotari(
            binary,
            basedir=tmp_path / "elsewhere",
            project="external",
            cwd=tmp_path,
            env=env,
        ),
    ]
    runs = []
    for client in clients:
        client.add(["true"])
        runs.append(client.run())
    client, sibling, external = clients

    assert client.info()["project"] == "demo"
    assert [row["run_id"] for row in client.runs(finished=True)] == [runs[0].id]
    assert [row["run_id"] for row in client.jobs(success=True)] == [runs[0].id]
    assert client.jobs(failed=True) == []
    assert client.status(run_id=runs[0].id)["runs"][0]["state"] == "succeeded"
    report = client.usage(by=["project", "script"], attempts=True, run_id=runs[0].id)
    assert report["groups"][0]["attempt_list"][0]["run_id"] == runs[0].id
    assert client.lineage()[0]["run"]["run_id"] == runs[0].id
    hosts = client.host_report(since="1d")
    assert hosts["runs"] >= 1
    assert isinstance(hosts["hosts"], list)
    assert client.lineage(runs[0])["counts"]["succeeded"] == 1

    basedirs = client.basedirs().stdout
    assert client.basedir in basedirs
    assert external.basedir in basedirs
    projects = client.projects().stdout
    assert "demo" in projects
    assert "sibling" in projects
    assert "external" not in projects
    listed_runs = client.command("runs").stdout
    assert runs[0].id in listed_runs
    assert runs[1].id not in listed_runs
    assert runs[2].id not in listed_runs
    assert client.command("show", "--json").json()["run_id"] == runs[0].id

    projects = client.command("projects", "--basedir", external.basedir).stdout
    assert "external" in projects
    assert "demo" not in projects
    for command in ("runs", "show"):
        result = client.command(
            command,
            "--basedir",
            external.basedir,
            "--project-name",
            external.project,
            *(["--json"] if command == "show" else []),
        )
        assert runs[2].id in result.stdout
        assert runs[0].id not in result.stdout
    assert sibling.command("runs").stdout != listed_runs


def test_real_cli_queue_edits_and_stickies(tmp_path):
    binary = os.environ.get("ROTARI_TEST_BINARY")
    if binary is None:
        pytest.skip("ROTARI_TEST_BINARY is not set")
    client = Rotari(
        binary,
        basedir=tmp_path / "state",
        project="demo",
        cwd=tmp_path,
        env={
            **os.environ,
            "HOME": str(tmp_path),
            "XDG_CONFIG_HOME": str(tmp_path / "config"),
            "XDG_STATE_HOME": str(tmp_path / "xdg-state"),
            "ROTARI_MASTERDIR": str(tmp_path / "registry"),
        },
    )
    job = client.add(["false"])
    extra = client.add(["false"])
    replacement = ["echo", "--project-name", "two words"]
    client.change(job, command=replacement, set_job_name="changed")
    assert client.show(queue=True)["commands"]["commands"][0]["command"] == replacement
    preview = client.remove(extra, dry_run=True)
    assert client.check()["queued"] == 2
    client.remove(extra, if_revision=preview.stdout.split("revision=")[1].strip())
    first = client.run()
    client.copy(first)
    assert client.check()["queued"] == 1
    with pytest.raises(RotariError, match="--append or --overwrite"):
        client.copy(first)
    client.reset(dry_run=True)
    second = client.run()
    comparison = client.lineage([second, first.id])
    assert comparison["from"]["run_id"] == second.id
    assert comparison["to"]["run_id"] == first.id

    saved = client.add_sticky("--literal text", notify=True)
    assert saved["page"] == "project/demo"
    updated = client.append_sticky(saved["note"]["id"], "second line")
    assert updated["note"]["text"] == "--literal text\nsecond line"
    assert client.stickies(search="second")["pages"][0]["notes"] == [updated["note"]]
    assert any(
        "--literal text" in row["body"] for row in client.notifications(unread=True)
    )
    sticky = saved["note"]["id"]
    assert client.update_sticky(sticky, "-replaced")["note"]["text"] == "-replaced"
    assert client.show_sticky(sticky)["note"]["text"] == "-replaced"
    client.remove_sticky(sticky)
    assert client.stickies()["pages"] == []

    note = client.add_note("--literal **text**", title="Results")
    assert note["page"] == "project/demo"
    note_id = note["note"]["id"]
    client.append_note(note_id, "-second line")
    assert client.update_note(note_id, title="")["note"].get("title") is None
    shown = client.show_note(note_id)
    assert shown["note"]["text"] == "--literal **text**\n-second line"
    assert [item["revision"] for item in shown["revisions"]] == [1, 2, 3]
    with pytest.raises(ValueError, match="text, title, document, url, or app"):
        client.update_note(note_id)
    with pytest.raises(ValueError, match="text, document, url, or app"):
        client.add_note()
    report = tmp_path / "report"
    report.mkdir()
    (report / "index.md").write_text("![plot](plot.png)")
    with_pages = client.update_note(note_id, document=report)
    assert with_pages["note"]["document"]["entry"] == "index.md"
    assert "plot.png" in with_pages["warnings"][0]
    linked = client.update_note(note_id, url="https://example.com/run")
    assert linked["note"]["url"] == "https://example.com/run"
    assert "document" not in linked["note"]
    with_app = client.update_note(
        note_id, "-what it shows", app=report, app_command=["python3", "--", "app.py"]
    )
    assert with_app["note"]["app"]["command"] == ["python3", "--", "app.py"]
    assert with_app["note"]["text"] == "-what it shows"
    assert "url" not in with_app["note"]
    with pytest.raises(ValueError, match="go together"):
        client.add_note(app=report)
    with pytest.raises(TypeError, match="is a list"):
        client.add_note(app=report, app_command="python3 app.py")
    on_run = first.add_note("why", title="On the run")
    assert on_run["page"] == f"project/demo/run/{first.id}"
    assert first.notes() == [on_run["note"]]
    assert client.notes(page=first, search="RUN why")["pages"][0]["notes"] == [
        on_run["note"]
    ]
    client.remove_note(on_run["note"]["id"])
    assert first.notes() == []
    assert len(client.notes()["pages"]) == 1


def test_real_cli_concurrent_project_wait(tmp_path):
    binary = os.environ.get("ROTARI_TEST_BINARY")
    if binary is None:
        pytest.skip("ROTARI_TEST_BINARY is not set")
    client = Rotari(
        binary,
        basedir=tmp_path / "state",
        project="concurrent",
        cwd=tmp_path,
        env={
            **os.environ,
            "HOME": str(tmp_path),
            "XDG_CONFIG_HOME": str(tmp_path / "config"),
            "XDG_STATE_HOME": str(tmp_path / "xdg-state"),
            "ROTARI_MASTERDIR": str(tmp_path / "master"),
            "ROTARI_QUIET": "true",
        },
    )
    gates = [tmp_path / "first.release", tmp_path / "second.release"]
    runs = []
    with ThreadPoolExecutor(max_workers=1) as pool:
        try:
            for gate in gates:
                client.add(
                    [
                        "sh",
                        "-c",
                        'until test -f "$1"; do sleep 0.05; done',
                        "gate",
                        str(gate),
                    ]
                )
                runs.append(client.run(async_=True))
            check = client.check()
            assert set(check["active_runs"]) == {run.id for run in runs}
            shown = client.show()
            assert {run["run_id"] for run in shown["runs"]} == {run.id for run in runs}
            waiting = pool.submit(client.wait, timeout="15s")
            deadline = time.monotonic() + 10
            while not all(
                status["state"] == "attached"
                for status in (run.show()["client_status"] for run in runs)
            ):
                if time.monotonic() >= deadline:
                    pytest.fail("project wait did not attach to both active runs")
                time.sleep(0.05)
            for gate in gates:
                gate.touch()
            summaries = waiting.result(timeout=15)
            assert isinstance(summaries, list)
            assert {summary["run_id"] for summary in summaries} == {
                run.id for run in runs
            }
            assert all(summary["exit_code"] == 0 for summary in summaries)
        finally:
            for gate in gates:
                gate.touch()
            for run in runs:
                run.wait(timeout="15s")


def test_real_cli_job_lifecycle_when_binary_is_available():
    binary = os.environ.get("ROTARI_TEST_BINARY")
    if binary is None:
        return
    with tempfile.TemporaryDirectory() as directory:
        client = Rotari(
            binary,
            basedir=os.path.join(directory, "state"),
            project="demo",
            env={
                **os.environ,
                "ROTARI_MASTERDIR": os.path.join(directory, "registry"),
                "ROTARI_QUIET": "true",
            },
        )
        job = client.add(["sh", "-c", "sleep 10"], job_name="long")
        assert client.check()["runnable"] is True
        run = client.run(async_=True)
        view = job.show(run=run)
        assert view["job_id"] == job.id
        jobs = view["jobs"]
        assert isinstance(jobs, list)
        assert jobs[0]["job"]["id"] == job.id
        job.cancel()
        summary = run.wait(timeout="15s")
        assert summary["run_id"] == run.id
        assert client.show(job)["run_id"] == run.id
        # The summary can appear just before the supervisor releases the
        # project's active-run lock. Retry only that transition, boundedly.
        for _ in range(30):
            try:
                new_job = client.add(["true"])
                break
            except RotariError as error:
                if "is running" not in str(error):
                    raise
        else:
            raise AssertionError("run stayed active after writing its summary")
        try:
            new_job.show()
        except RotariError:
            pass
        else:
            raise AssertionError("latest run silently fell back to the queue")
        try:
            client.show(new_job, run=run)
        except RotariError:
            pass
        else:
            raise AssertionError("run view accepted a job absent from the run")


def test_probe_requirements_are_passed_to_add_and_change():
    client, job, _ = client_objects()
    with patch(
        "subprocess.run", return_value=response("added project=demo job_id=job-2\n")
    ) as invoke:
        client.add(["true"], require_gpus=0, require_free=["/scratch=50G", "t=1M"])
    assert invoke.call_args.args[0][-8:] == [
        "--require-gpus",
        "0",
        "--require-free",
        "/scratch=50G",
        "--require-free",
        "t=1M",
        "--",
        "true",
    ]
    with patch("subprocess.run", return_value=response()):
        cleared = client.change(job, clear_require_gpus=True)
    assert cleared.args[-3:] == ("--job-id", "job-1", "--clear-require-gpus")
