"""Whether the ``rotari`` executable is as new as this package.

A package installed from a source checkout has no executable of its own, and runs
whatever PATH has.
"""

from __future__ import annotations

import importlib.metadata
import re
import shutil
import subprocess
import threading
import warnings
from collections.abc import Mapping

_TIMEOUT = 10.0
_checked: set[str] = set()
_lock = threading.Lock()


def _package_version() -> str | None:
    try:
        return importlib.metadata.version("rotari")
    except importlib.metadata.PackageNotFoundError:
        return None


def _release(version: str) -> tuple[int, ...] | None:
    """The numbers of a version, or None for a build that has none, such as ``dev``."""

    match = re.match(r"v?(\d+)\.(\d+)\.(\d+)", version)
    return tuple(int(part) for part in match.groups()) if match else None


def _executable_version(
    executable: str, cwd: str | None, env: Mapping[str, str] | None
) -> str | None:
    """What ``rotari version`` says, or None; the caller's own command shows why.

    For a development build that is its module version, if it has one.
    """

    try:
        shown = subprocess.run(
            [executable, "version"],
            cwd=cwd,
            env=env,
            capture_output=True,
            text=True,
            errors="replace",
            timeout=_TIMEOUT,
            check=True,
        ).stdout
    except (OSError, subprocess.SubprocessError):
        return None
    match = re.search(r"^Module version: (.+)", shown, re.MULTILINE) or re.match(
        r"rotari (.+)", shown
    )
    return match[1].strip() if match else None


def _located(executable: str, env: Mapping[str, str] | None) -> str:
    path = None if env is None else env.get("PATH")
    return shutil.which(executable, path=path) or executable


def warn_if_older(
    executable: str, cwd: str | None, env: Mapping[str, str] | None
) -> None:
    """Warn, once for each executable, if it is an older release than this package."""

    located = _located(executable, env)
    with _lock:
        if located in _checked:
            return
        _checked.add(located)
    package = _package_version()
    wanted = _release(package) if package else None
    if wanted is None:
        return
    version = _executable_version(executable, cwd, env)
    found = _release(version) if version else None
    if found is not None and found < wanted:
        warnings.warn(
            f"{located} is rotari {version}, older than this Python package "
            f"({package}), and may not work with it. Update it, or give another "
            "one with Rotari(executable=...).",
            RuntimeWarning,
            stacklevel=2,
        )


def unexpected_answer(
    executable: str, cwd: str | None, env: Mapping[str, str] | None, missing: object
) -> RuntimeError:
    """The error for an answer of the executable that lacks ``missing``."""

    version = _executable_version(executable, cwd, env) or "of unknown version"
    return RuntimeError(
        f"{_located(executable, env)} (rotari {version}) gave an answer without "
        f"{missing!r}, which this Python package "
        f"({_package_version() or 'of unknown version'}) needs. They may be of "
        "different versions: update both, or give another executable with "
        "Rotari(executable=...)."
    )
