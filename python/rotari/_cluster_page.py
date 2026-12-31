"""Tell the workers of a cluster where its page is, for their logs.

The page is on the host of the script that made the cluster, which has no log in
rotari; its workers do. The script writes the address beside what else it keeps for
them, and each worker prints it once.
"""

from __future__ import annotations

import pathlib
import socket
import sys
import threading

_CHECK_INTERVAL = 2


def page_line(name: str, address: str) -> str:
    """Return the line that rotari's Web UI reads (``web_app_logs.js``)."""

    return f"rotari: {name}'s page: {address} on {socket.gethostname()}"


def print_page(path: str) -> None:
    """Print the line once the script has written it to ``path``, without waiting."""

    threading.Thread(target=_print_page, args=(path,), daemon=True).start()


def _print_page(path: str) -> None:
    pause = threading.Event()
    while True:
        try:
            line = pathlib.Path(path).read_text(encoding="utf-8")
        except FileNotFoundError:
            # Not known yet, or gone with the cluster, with which the worker ends.
            pause.wait(_CHECK_INTERVAL)
            continue
        except OSError as error:
            line = f"rotari: cannot read where the cluster's page is: {error}"
        print(line, file=sys.stderr, flush=True)
        return
