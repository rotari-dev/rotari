#!/usr/bin/env python3
"""Generate schema-backed Python client option documentation."""

from __future__ import annotations

import argparse
import inspect
import pathlib
import re
from typing import Any

from rotari.client import (
    Rotari,
    _include_signature_flag,
    _python_option_name,
    _takes_mapping,
)
from rotari.generated_cli import CLI_SCHEMA

BEGIN = "<!-- BEGIN GENERATED CLI OPTIONS -->"
END = "<!-- END GENERATED CLI OPTIONS -->"
COMMANDS = (
    "add",
    "change",
    "remove",
    "copy",
    "run",
    "retry",
    "notes",
    "reset",
    "wait",
    "show",
    "info",
    "basedirs",
    "projects",
    "runs",
    "jobs",
    "status",
    "lineage",
    "usage",
    "notifications",
    "stickies",
)


def option_type(flag: dict[str, Any]) -> str:
    if _takes_mapping(flag):
        return "dict or Sequence[str]"
    if flag.get("repeated"):
        return "Sequence[str]"
    if "value_name" not in flag:
        return "bool"
    return "str"


def render_table(command: dict[str, Any]) -> str:
    rows = [
        "| Option | Value | Description |",
        "| --- | --- | --- |",
    ]
    for flag in command.get("flags", ()):
        if not _include_signature_flag(command["name"], flag):
            continue
        description = flag.get("description", "")
        if flag.get("values"):
            description += f" (choices: {', '.join(flag['values'])})"
        description = description.replace("|", "\\|")
        if flag.get("repeated") and "may be repeated" not in description.lower():
            description += " May be repeated."
        rows.append(
            f"| `{_python_option_name(command['name'], flag['name'])}` | `{option_type(flag)}` | "
            f"{description} |"
        )
    return "\n".join(rows)


def render_signature(name: str) -> str:
    signature = inspect.signature(getattr(Rotari(), name), eval_str=True)
    # The generated, unannotated flags are documented in the table below.
    parameters = [
        param
        for param in signature.parameters.values()
        if param.annotation is not inspect.Parameter.empty
    ]
    if len(parameters) != len(signature.parameters):
        parameters.append(
            inspect.Parameter(
                "options", inspect.Parameter.VAR_KEYWORD, annotation=object
            )
        )
    return f"Rotari.{name}{signature.replace(parameters=parameters)}".replace("'", "")


def render() -> str:
    sections = [BEGIN, ""]
    for name in COMMANDS:
        command = next(item for item in CLI_SCHEMA["commands"] if item["name"] == name)
        description = command["description"]
        methods = (name,)
        if name in ("notes", "stickies"):
            note = {"notes": "note", "stickies": "sticky"}[name]
            verbs = ("show", "add", "update", "append", "remove")
            methods += tuple(f"{verb}_{note}" for verb in verbs)
        if name == "basedirs":
            description = "list registered state directories as CLI text"
        sections.extend(
            [
                f"## `Rotari.{name}`",
                "",
                "```python",
                *(render_signature(method) for method in methods),
                "```",
                "",
                description[0].upper() + description[1:] + ".",
                "",
                render_table(command),
                "",
            ]
        )
    sections.extend([END, ""])
    return "\n".join(sections)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    docs_path = pathlib.Path(__file__).resolve().parents[1] / "docs" / "python-api.md"
    contents = docs_path.read_text(encoding="utf-8")
    pattern = re.compile(rf"{re.escape(BEGIN)}.*?{re.escape(END)}", re.DOTALL)
    replacement = render().rstrip()
    updated, count = pattern.subn(replacement, contents, count=1)
    if count != 1:
        raise SystemExit("python-api.md must contain exactly one generated marker pair")
    if args.check:
        if updated != contents:
            raise SystemExit("python-api.md is out of sync; run this script")
    else:
        docs_path.write_text(updated, encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
