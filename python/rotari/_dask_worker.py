"""Run a Dask worker that can import what the script that started it can.

Dask sends a function of a module by name only, and a module beside the script is
not importable elsewhere.
"""

from __future__ import annotations

import json
import os
import pathlib
import sys

from ._cluster_page import print_page


def main() -> None:
    # The first argument is a file with the script's sys.path, and the second one where
    # the script says where its page is; Dask takes the rest.
    # dask_cluster made the file and wrote its path into the job's own command.
    search_path = pathlib.Path(sys.argv.pop(1))
    added = json.loads(search_path.read_text(encoding="utf-8"))  # NOSONAR
    print_page(sys.argv.pop(1))
    sys.path[:] = [*added, *(path for path in sys.path if path not in added)]

    # As Dask's nanny does: threads_per_worker says how many threads a worker uses.
    for library in ("OMP", "MKL", "OPENBLAS"):
        os.environ.setdefault(f"{library}_NUM_THREADS", "1")

    from distributed.cli.dask_worker import main as run_worker

    run_worker()


if __name__ == "__main__":
    main()
