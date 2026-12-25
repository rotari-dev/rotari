"""Write tableview/index.html of the static demo: a link into its page of tabs.

The page opens the demo's run page with the Table viewer's snapshot of one table
beside it, so that links to the former separate Table viewer demo still work.
"""

from __future__ import annotations

import argparse
import html
import json
from pathlib import Path
from urllib.parse import urlencode


def snapshot_of(tableview: Path, name: str) -> str:
    """Return the directory name of the one snapshot whose table is called name."""
    marker = '"name":' + json.dumps(name)
    found = [
        page.parent.name
        for page in tableview.glob("*/index.html")
        if marker in page.read_text(encoding="utf-8")
    ]
    if len(found) != 1:
        raise SystemExit(f"expected one snapshot of {name}, found {len(found)}")
    return found[0]


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", type=Path)
    parser.add_argument("run", help="PROJECT/run/RUN_ID of the page to open")
    parser.add_argument("table", help="file name of the table")
    args = parser.parse_args()
    tableview = args.site / "tableview"
    if not (args.site / "project" / args.run / "index.html").is_file():
        raise SystemExit(f"the site has no page project/{args.run}")
    # Relative to _views/, since the site is published in a directory.
    target = "../_views/#" + urlencode(
        {
            "page": f"../project/{args.run}/",
            "open": f"../tableview/{snapshot_of(tableview, args.table)}/",
            "name": "Table viewer",
        }
    )
    link = html.escape(target)
    (tableview / "index.html").write_text(
        f"""<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <title>Table viewer demo · rotari</title>
    <meta http-equiv="refresh" content="0; url={link}" />
  </head>
  <body><p><a href="{link}">Open the Table viewer demo</a></p></body>
</html>
""",
        encoding="utf-8",
    )


if __name__ == "__main__":
    main()
