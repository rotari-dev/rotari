import inspect
import json
import os
from unittest.mock import patch

import pytest
from rotari import Job, Rotari, RotariError, Run
from rotari.client import build_command_arguments


@pytest.fixture(autouse=True)
def _no_version_check():
    """The tests here count the calls of the executable; test_binary_version.py has it."""

    with patch("rotari.client.warn_if_older"):
        yield


def completed(stdout="", stderr="", returncode=0):
    return type(
        "Completed",
        (),
        {
            "stdout": stdout,
            "stderr": stderr,
            "returncode": returncode,
        },
    )()


@pytest.mark.parametrize("basedir", [None, "state"])
@pytest.mark.parametrize("project", [None, "demo"])
@pytest.mark.parametrize(
    ("command", "supports_basedir", "supports_project"),
    [
        ("basedirs", False, False),
        ("projects", True, False),
        ("runs", True, True),
        ("show", True, True),
    ],
)
def test_command_injects_only_supported_location_options(
    command, supports_basedir, supports_project, basedir, project
):
    client = Rotari("rotari", basedir=basedir, project=project)
    expected = ["rotari", command]
    if supports_basedir and basedir is not None:
        expected += ["--basedir", basedir]
    if supports_project and project is not None:
        expected += ["--project-name", project]
    with patch("subprocess.run", return_value=completed("output")) as run:
        result = client.command(command)

    assert run.call_args.args[0] == expected
    assert result.args == tuple(expected)
    assert result.stdout == "output"


@pytest.mark.parametrize("command", ["projects", "runs", "show"])
@pytest.mark.parametrize("equals", [False, True])
def test_command_preserves_explicit_location_overrides(command, equals):
    overrides = ["--basedir=other-state"] if equals else ["--basedir", "other-state"]
    if command != "projects":
        overrides += ["--project-name=other"] if equals else ["--project-name", "other"]
    with patch("subprocess.run", return_value=completed()) as run:
        Rotari("rotari", basedir="state", project="demo").command(command, *overrides)

    assert run.call_args.args[0] == ["rotari", command, *overrides]


@pytest.mark.parametrize(
    ("explicit", "defaults"),
    [
        (["--basedir", "other"], ["--project-name", "demo"]),
        (["--project-name=other"], ["--basedir", "state"]),
        (["-basedir=other"], ["--project-name", "demo"]),
        (["-b", "other"], ["--project-name", "demo"]),
        (["-p", "other"], ["--basedir", "state"]),
        (["basedir"], ["--basedir", "state", "--project-name", "demo"]),
        (["--", "--basedir=other"], ["--basedir", "state", "--project-name", "demo"]),
    ],
)
def test_command_preserves_location_defaults_not_overridden(explicit, defaults):
    with patch("subprocess.run", return_value=completed()) as run:
        Rotari(basedir="state", project="demo").command("show", *explicit)

    assert run.call_args.args[0] == ["rotari", "show", *defaults, *explicit]


@pytest.mark.parametrize(
    "arguments",
    [
        ["add", "--job-name", "--basedir", "true"],
        ["add", "--job-name", "-p", "true"],
        ["add", "echo", "--basedir", "other"],
        ["change", "--job-name", "--project-name", "echo", "-b", "other"],
        ["show", "--stream", "--basedir"],
    ],
)
def test_command_does_not_treat_option_values_or_job_arguments_as_locations(arguments):
    with patch("subprocess.run", return_value=completed()) as run:
        Rotari(basedir="state", project="demo").command(*arguments)
    assert run.call_args.args[0] == [
        "rotari",
        arguments[0],
        "--basedir",
        "state",
        "--project-name",
        "demo",
        *arguments[1:],
    ]


def test_add_builds_safe_argv_with_location_options():
    client = Rotari("rotari", basedir="state", project="demo")
    output = (
        "added project=demo job_id=job-1 job_name=train "
        "command=[./train.sh --epochs 3]\n"
    )
    with patch("subprocess.run", return_value=completed(output)) as run:
        job = client.add(
            ["./train.sh", "--epochs", "3"],
            job_name="train",
            env=["GPU=0"],
            assume_cpus=8,
        )

    assert isinstance(job, Job)
    assert job.id == job.job_id == "job-1"
    assert job.name == job.job_name == "train"
    assert job.command == ("./train.sh", "--epochs", "3")
    assert job.args == tuple(run.call_args.args[0])
    assert job.returncode == 0

    assert run.call_args.args[0] == [
        "rotari",
        "add",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--quiet=false",
        "--env",
        "GPU=0",
        "--job-name",
        "train",
        "--assume-cpus",
        "8",
        "--",
        "./train.sh",
        "--epochs",
        "3",
    ]
    assert "shell" not in run.call_args.kwargs
    assert run.call_args.kwargs["check"] is False


def test_show_decodes_machine_readable_output():
    payload = {"run_id": "run-1", "summary": {"status": "finished"}}
    with patch("subprocess.run", return_value=completed(json.dumps(payload))):
        result = Rotari(basedir="state").show(run_id="run-1")

    assert result == payload


def test_export_can_decode_a_manifest_without_writing_a_file():
    payload = {"version": 1, "jobs": [{"name": "train", "command": ["./train.sh"]}]}
    with patch("subprocess.run", return_value=completed(json.dumps(payload))) as run:
        result = Rotari(basedir="state", project="demo").export(as_dict=True)

    assert result == payload
    assert run.call_args.args[0] == [
        "rotari",
        "export",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--format",
        "json",
    ]


def test_import_accepts_a_manifest_dict_without_writing_a_file():
    manifest = {"version": 1, "jobs": [{"name": "train", "command": ["true"]}]}
    with patch("subprocess.run", return_value=completed()) as run:
        Rotari(basedir="state", project="demo").import_(
            manifest, overwrite=True, dry_run=True
        )

    assert run.call_args.args[0] == [
        "rotari",
        "import",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--overwrite",
        "--dry-run",
        "-",
    ]
    assert json.loads(run.call_args.kwargs["input"]) == manifest


def test_reset_builds_location_aware_argv():
    with patch("subprocess.run", return_value=completed()) as run:
        Rotari("rotari", basedir="state", project="demo").reset()

    assert run.call_args.args[0] == [
        "rotari",
        "reset",
        "--basedir",
        "state",
        "--project-name",
        "demo",
    ]


def test_unlock_builds_location_aware_argv():
    with patch("subprocess.run", return_value=completed()) as run:
        Rotari("rotari", basedir="state", project="demo").unlock(run_id="run-1")

    assert run.call_args.args[0] == [
        "rotari",
        "unlock",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--run-id",
        "run-1",
    ]


def test_continue_run_targets_existing_run_and_returns_handle():
    client = Rotari("rotari", basedir="state", project="demo")
    output = "=== Run finished ===\n  Project: demo\n  Run: run-1\n  Exit code: 0\n"
    with patch("subprocess.run", return_value=completed(output)) as run:
        result = client.continue_run("run-1", async_=True, assume_stopped=True)

    assert run.call_args.args[0] == [
        "rotari",
        "continue",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--run-id",
        "run-1",
        "--assume-stopped",
        "--async",
    ]
    assert isinstance(result, Run)
    assert result.id == "run-1"


def test_continue_run_dry_run_returns_command_result():
    output = '{"run_id":"run-1","allowed":true}'
    with patch("subprocess.run", return_value=completed(output)) as run:
        result = Rotari("rotari", basedir="state", project="demo").continue_run(
            run_id="run-1", dry_run=True, json=True
        )

    assert run.call_args.args[0] == [
        "rotari",
        "continue",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--run-id",
        "run-1",
        "--dry-run",
        "--json",
    ]
    assert result.stdout == output


def test_unlock_projects_ownership_attestation_and_preview():
    with patch("subprocess.run", return_value=completed('{"allowed": false}')) as run:
        result = Rotari("rotari", basedir="state", project="demo").unlock(
            run_id="run-1", assume_stopped=True, dry_run=True, json=True
        )

    assert run.call_args.args[0] == [
        "rotari",
        "unlock",
        "--basedir",
        "state",
        "--project-name",
        "demo",
        "--run-id",
        "run-1",
        "--assume-stopped",
        "--dry-run",
        "--json",
    ]
    assert result.stdout == '{"allowed": false}'


def test_unlock_refusal_preserves_machine_readable_evidence():
    output = '{"allowed": false, "refusal_code": "coordinator_unknown"}'
    with patch(
        "subprocess.run",
        return_value=completed(output, stderr="coordinator_unknown", returncode=1),
    ):
        with pytest.raises(RotariError) as error:
            Rotari("rotari", basedir="state", project="demo").unlock(json=True)

    assert error.value.result.returncode == 1
    assert error.value.result.stdout == output


def test_unlock_real_cli_ownership_and_preview(tmp_path):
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
            "ROTARI_MASTERDIR": str(tmp_path / "master"),
            "ROTARI_QUIET": "true",
        },
    )
    client.add(["true"])
    project = tmp_path / "state" / "projects" / "demo"
    run_id = "20261020-120000-00000000"
    run = project / "runs" / run_id
    run.mkdir(parents=True)
    (run / "context.json").write_text("{}")
    (run / "commands.json").write_text('{"commands": []}')
    (project / "meta.json").write_text(
        json.dumps({"phase": "running", "last_run_id": run_id})
    )
    queue = (project / "queue.json").read_bytes()

    preview = client.unlock(dry_run=True, json=True).json()
    assert preview["allowed"] is False
    assert preview["refusal_code"] == "coordinator_unknown"
    assert preview["execution_checked"] is False
    assert (run / "context.json").read_text() == "{}"
    with pytest.raises(RotariError) as error:
        client.unlock(json=True)
    assert error.value.result.json()["refusal_code"] == "coordinator_unknown"

    applied = client.unlock(assume_stopped=True, json=True).json()
    assert applied["allowed"] is True
    assert applied["applied"] is True
    assert applied["execution_checked"] is False
    assert (project / "queue.json").read_bytes() == queue
    assert (
        json.loads((run / "context.json").read_text())["recovery"]["assume_stopped"]
        is True
    )

    # New local identities permit repair from verified process-group termination,
    # independently of the terminal outcome.
    client.run()
    meta_path = project / "meta.json"
    meta = json.loads(meta_path.read_text())
    completed_run = project / "runs" / meta["last_run_id"]
    summary_path = completed_run / "summary.json"
    summary = summary_path.read_bytes()
    meta["phase"] = "running"
    meta_path.write_text(json.dumps(meta))
    client.add(["false"])
    queue = (project / "queue.json").read_bytes()
    preview = client.unlock(dry_run=True, json=True).json()
    assert preview["action"] == "finalize"
    assert preview["repair"]["complete"] is True
    assert preview["allowed"] is True
    assert preview["execution_checked"] is True
    assert all(unit["state"] == "stopped" for unit in preview["repair"]["executions"])
    applied = client.unlock(json=True).json()
    assert applied["action"] == "finalize"
    assert applied["applied"] is True
    repaired_meta = json.loads(meta_path.read_text())
    assert repaired_meta["phase"] == "finished"
    assert repaired_meta["updated_at"] == json.loads(summary)["finished_at"]
    assert summary_path.read_bytes() == summary
    assert (project / "queue.json").read_bytes() == queue


def test_run_environment_from_config_and_explicit_mode(tmp_path):
    binary = os.environ.get("ROTARI_TEST_BINARY")
    if binary is None:
        pytest.skip("ROTARI_TEST_BINARY is not set")
    client = Rotari(
        binary,
        basedir=tmp_path / "state",
        project="demo",
        cwd=tmp_path,
        env={
            "PATH": os.environ["PATH"],
            "HOME": str(tmp_path),
            "ROTARI_MASTERDIR": str(tmp_path / "master"),
            "XDG_STATE_HOME": str(tmp_path / "xdg-state"),
            "CALLER": "python",
        },
    )
    client.add(["sh", "-c", 'echo "$CALLER:$DATA" >> trace'])
    (tmp_path / ".rotari.toml").write_text(
        '[environment]\nmode = "NONE"\nset = {DATA = "$CALLER"}\n'
    )
    first = client.run()
    client.run(run_id=first.id, env="ALL")
    assert (tmp_path / "trace").read_text() == ":$CALLER\npython:$CALLER\n"


def test_run_builds_options_from_schema():
    output = (
        "=== Run started ===\n  Project: demo\n  Run: nightly (run-2)\n"
        "\nCheck status:\n  rotari show --run-id run-2\n"
    )
    with patch("subprocess.run", return_value=completed(output)) as run:
        result = Rotari("rotari").run(
            run_id="run-1", run_name="nightly", async_=True, job_ids=["job-1"]
        )

    assert isinstance(result, Run)
    assert result.id == result.run_id == "run-2"
    assert result.name == result.run_name == "nightly"
    assert result.args == tuple(run.call_args.args[0])

    assert run.call_args.args[0] == [
        "rotari",
        "run",
        "--quiet=false",
        "--run-id",
        "run-1",
        "--run-name",
        "nightly",
        "--job-id",
        "job-1",
        "--async",
    ]


@pytest.mark.parametrize("command", ["run", "retry"])
def test_run_expected_written_options_are_repeatable(command):
    with patch("subprocess.run", return_value=completed("  Run ID: run-2\n")) as run:
        client = Rotari("rotari")
        getattr(client, command)(
            watch_dir=["results"],
            expect_written=["results/*.csv", "/tmp/output.json"],
        )

    assert run.call_args.args[0] == [
        "rotari",
        command,
        "--quiet=false",
        "--watch-dir",
        "results",
        "--expect-written",
        "results/*.csv",
        "--expect-written",
        "/tmp/output.json",
    ]


def test_run_passes_false_for_boolean_value_flag():
    with patch("subprocess.run", return_value=completed("  Run ID: run-2\n")) as run:
        Rotari().run(partial_array=False)

    argv = run.call_args.args[0]
    assert "--partial-array=false" in argv
    assert "false" not in argv


@pytest.mark.parametrize(
    ("command", "option", "value", "arguments"),
    [
        ("add", "env", {"LR": 0.1, "TOKEN": "a=b"}, ["LR=0.1", "TOKEN=a=b"]),
        ("add", "env", {}, []),
        ("add", "tag", {"idea": 1}, ["idea=1"]),
        ("add", "require_free", {"/scratch": "50G"}, ["/scratch=50G"]),
        ("change", "set_env", {"SEED": 1}, ["SEED=1"]),
        ("show", "filter_tag", {"idea": 1}, ["idea=1"]),
        ("run", "smoke_env", {"STEPS": 1}, ["STEPS=1"]),
        ("run", "tag_concurrency", {"idea": 2}, ["idea=2"]),
    ],
)
def test_options_of_pairs_take_a_dict(command, option, value, arguments):
    flag = "--" + option.replace("_", "-")
    expected = [word for item in arguments for word in (flag, item)]
    assert build_command_arguments(command, {option: value}) == [command, *expected]


@pytest.mark.parametrize(
    ("command", "option", "value", "error", "message"),
    [
        ("add", "env", {"A": None}, TypeError, "env: the value of 'A' is None"),
        ("add", "env", {"A": True}, TypeError, "env: the value of 'A' is True"),
        ("add", "env", {"A=B": "1"}, ValueError, "contains '='"),
        ("run", "env", {"A": "1"}, TypeError, "env does not take a dict"),
        ("add", "matrix", {"LR": [1, 2]}, TypeError, "matrix does not take a dict"),
        (
            "add",
            "executor_options",
            {"--mem": "1G"},
            TypeError,
            "executor_options does not take a dict",
        ),
    ],
)
def test_unusable_dicts_are_refused(command, option, value, error, message):
    with pytest.raises(error, match=message):
        build_command_arguments(command, {option: value})


def test_unknown_options_are_rejected_before_invoking_cli():
    client = Rotari()
    with patch("subprocess.run") as run:
        with pytest.raises(TypeError, match="job-nam"):
            client.add(["true"], job_nam="train")
        run.assert_not_called()


def test_json_receipts_use_identifiers_not_embedded_command_text():
    client = Rotari()
    add = {"schema_version": 1, "job_id": "job-1", "command": ["job_id=not-an-id"]}
    with patch("subprocess.run", return_value=completed(json.dumps(add))):
        assert client.add(["job_id=not-an-id"], json=True).id == "job-1"
    run = {"schema_version": 1, "run_id": "run-2", "message": "run_id=not-an-id"}
    with patch("subprocess.run", return_value=completed(json.dumps(run))):
        assert client.run(json=True).id == "run-2"
        assert client.retry(json=True).id == "run-2"
    error = {"schema_version": 1, "exit_code": 2, "message": "invalid selector"}
    with patch(
        "subprocess.run", return_value=completed(json.dumps(error), returncode=2)
    ):
        with pytest.raises(RotariError):
            client.wait("invalid")


def test_sync_run_uses_new_run_id_from_progress_not_source_run():
    output = (
        "=== Run started ===\n  Project: demo\n  Run ID: run-2\n"
        "=== Run finished ===\n  Run: nightly (run-2)\n"
    )
    with patch("subprocess.run", return_value=completed(output)):
        result = Rotari().run(run_id="run-1", run_name="nightly")

    assert result.run_id == "run-2"
    assert result.stdout == output


def test_quiet_does_not_hide_ids_and_matrix_does_not_claim_one_id():
    with patch(
        "subprocess.run",
        return_value=completed("added project=demo jobs=2 command=[true]\n"),
    ) as run:
        job = Rotari().add(["true"], job_name="train", matrix=["SEED=1,2"], quiet=True)
    assert job.id is None
    assert job.name is None
    assert job.command == ("true",)
    assert "--quiet" not in run.call_args.args[0]

    output = (
        "=== Run started ===\n  Run: run-3\n"
        "\nCheck status:\n  rotari show --run-id run-3\n"
    )
    with patch("subprocess.run", return_value=completed(output)) as run:
        result = Rotari().run(async_=True, quiet=True)
    assert result.run_id == "run-3"
    assert "--quiet" not in run.call_args.args[0]


def test_failed_run_exposes_started_id_on_error_result():
    client = Rotari()
    with patch(
        "subprocess.run",
        return_value=completed("=== Run started ===\n  Run ID: run-3\n", returncode=1),
    ):
        with pytest.raises(RotariError) as error:
            client.run()
    assert error.value.result.run_id == "run-3"


def test_missing_ids_do_not_silently_produce_unidentified_objects():
    client = Rotari()
    with patch("subprocess.run", return_value=completed("no job ID")):
        with pytest.raises(ValueError, match="job ID"):
            client.add(["true"])

    with patch("subprocess.run", return_value=completed("no run ID")):
        with pytest.raises(ValueError, match="run ID"):
            client.run()


def test_wait_returns_failed_run_summary_instead_of_raising():
    payload = {"run_id": "run-1", "status": "failed", "exit_code": 2}
    with patch(
        "subprocess.run", return_value=completed(json.dumps(payload), returncode=2)
    ):
        result = Rotari().wait("nightly")

    assert result == payload


def test_wait_until_failure_returns_the_running_runs_failures():
    payload = {
        "run_id": "run-1",
        "status": "running",
        "failures": [{"kind": "timeout", "cause": "timeout", "count": 1}],
    }
    with patch(
        "subprocess.run", return_value=completed(json.dumps(payload), returncode=1)
    ) as run:
        result = Rotari().wait("run-1", until_failure=True)

    assert result == payload
    assert run.call_args.args[0] == [
        "rotari",
        "wait",
        "--until-failure",
        "--json",
        "run-1",
    ]


def test_wait_without_selector_lets_cli_find_the_active_run():
    payload = {"run_id": "run-1", "status": "finished", "exit_code": 0}
    with patch("subprocess.run", return_value=completed(json.dumps(payload))) as run:
        result = Rotari(basedir="state", project="build").wait()

    assert result == payload
    assert run.call_args.args[0] == [
        "rotari",
        "wait",
        "--basedir",
        "state",
        "--project-name",
        "build",
        "--json",
    ]


@pytest.mark.parametrize("selector", [None, "build"])
def test_wait_project_preserves_all_concurrent_results(selector):
    payloads = [
        {"run_id": "run-1", "status": "failed", "exit_code": 2},
        {"run_id": "run-2", "status": "finished", "exit_code": 0},
    ]
    output = "\n".join(json.dumps(payload) for payload in payloads)
    with patch("subprocess.run", return_value=completed(output, returncode=2)):
        result = Rotari(project="build").wait(selector)
    assert result == payloads


def test_command_raises_for_cli_errors():
    client = Rotari()
    with patch(
        "subprocess.run", return_value=completed(stderr="bad option", returncode=1)
    ):
        with pytest.raises(RotariError) as error:
            client.command("show")
    assert error.value.result.returncode == 1


def test_cli_signatures_are_generated_from_schema():
    run_signature = inspect.signature(Rotari.run)
    add_signature = inspect.signature(Rotari.add)
    wait_signature = inspect.signature(Rotari.wait)
    export_signature = inspect.signature(Rotari.export)

    assert "run_id" in run_signature.parameters
    assert "partial_array" in run_signature.parameters
    assert "executor_options" in add_signature.parameters
    assert "selector" in wait_signature.parameters
    assert "target" in export_signature.parameters
    assert "as_dict" in export_signature.parameters
    assert "manifest" in inspect.signature(Rotari.import_).parameters


@pytest.mark.parametrize("name", ["first", "lr 0.1 (try 2)"])
def test_real_cli_reports_the_id_of_a_named_run(tmp_path, name):
    binary = os.environ.get("ROTARI_TEST_BINARY")
    if binary is None:
        pytest.skip("ROTARI_TEST_BINARY is not set")
    env = {**os.environ, "ROTARI_MASTERDIR": str(tmp_path / "master")}
    client = Rotari(
        binary, basedir=tmp_path / "state", project="demo", cwd=tmp_path, env=env
    )
    client.add(["false"])
    run = client.run(run_name=name, async_=True)
    assert run.wait()["run_id"] == run.id
    retried = client.retry(run_name=name, async_=True)
    assert retried.wait()["run_id"] == retried.id != run.id


def test_bundled_executable_is_used_only_if_path_has_none(tmp_path):
    bundled = tmp_path / "bundled"
    on_path = tmp_path / "bin" / "rotari"
    on_path.parent.mkdir()
    env = {"PATH": str(on_path.parent)}
    with patch("rotari._cli._bundled_binary", return_value=bundled):
        assert Rotari(env=env).executable == str(bundled)
        assert Rotari("other", env=env).executable == "other"
        on_path.touch(mode=0o755)
        assert Rotari(env=env).executable == "rotari"


def test_add_refuses_a_string_as_the_command():
    with pytest.raises(TypeError, match="list of arguments"):
        Rotari().add("python train.py")


def test_unknown_option_of_add_mentions_executor_options():
    with pytest.raises(TypeError, match=r"partition; .*executor_options="):
        Rotari().add(["true"], partition="gpu")


def test_a_job_is_the_default_target_only_of_commands_without_one():
    environ = {"ROTARI_JOB_ID": "a", "ROTARI_RUN_ID": "r", "ROTARI_PROJECT_NAME": "p"}
    kept = {"ROTARI_PROJECT_NAME": "p"}
    client = Rotari("rotari", env=environ)
    for arguments, expected in (
        (("show",), environ),
        (("show", "--queue"), kept),
        (("show", "--run-id=x"), kept),
        (("cancel", "--job-id", "x"), kept),
        (("add", "--", "true"), kept),
        (("change", "--timeout=5s", "--", "x", "--job-id"), environ),
    ):
        with patch("subprocess.run", return_value=completed()) as run:
            client.command(*arguments)
        assert run.call_args.kwargs["env"] == expected
