#!/usr/bin/env python3
"""List the plans under development/ by status, with the work each has left.

Each plan.md has a line `Status: WORD`, followed by free text, and may have a
line `Remaining: TEXT` in the same paragraph (see development/README.md).
Exits 1 when a plan has no such status.
"""

from __future__ import annotations

import argparse
import pathlib
import re
import sys

STATUSES = ("active", "proposed", "done", "dropped", "superseded")
STATUS = re.compile(r"^Status: [a-z]+\b")
FIELD = re.compile(r"^(\*\*)?[A-Z][a-z]+( [a-z]+)?:")


def read_plan(path: pathlib.Path) -> tuple[str, str]:
    """Return the plan's status, or "" if it has no valid one, and what remains."""
    lines = path.read_text(encoding="utf-8").splitlines()
    start = next((i for i, line in enumerate(lines) if STATUS.match(line)), None)
    if start is None:
        return "", ""
    status = lines[start].split()[1].rstrip(".,;:")
    remaining: list[str] = []
    for line in lines[start + 1 :]:
        if not line.strip():
            break
        if line.startswith("Remaining: "):
            remaining = [line.removeprefix("Remaining: ")]
        elif remaining:
            if FIELD.match(line):
                break
            remaining.append(line.strip())
    return (status if status in STATUSES else ""), " ".join(remaining)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "status", nargs="*", help=f"list only these: {', '.join(STATUSES)}"
    )
    parser.add_argument(
        "--remaining", action="store_true", help="list only plans with work left"
    )
    args = parser.parse_args()
    if unknown := set(args.status) - set(STATUSES):
        parser.error(f"unknown status: {', '.join(sorted(unknown))}")

    development = pathlib.Path(__file__).resolve().parent.parent / "development"
    plans = {
        path.parent.name: read_plan(path)
        for path in sorted(development.glob("*/plan.md"))
    }
    for status in STATUSES:
        if args.status and status not in args.status:
            continue
        for name, (plan_status, remaining) in plans.items():
            if plan_status != status or (args.remaining and not remaining):
                continue
            print(f"{status:<10}  {name}")
            if remaining:
                print(f"{'':<12}Remaining: {remaining}")

    invalid = [name for name, (status, _) in plans.items() if not status]
    for name in invalid:
        print(
            f"development/{name}/plan.md: no line `Status: WORD` with one of: "
            f"{', '.join(STATUSES)}",
            file=sys.stderr,
        )
    return 1 if invalid else 0


if __name__ == "__main__":
    raise SystemExit(main())
