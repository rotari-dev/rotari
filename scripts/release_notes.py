#!/usr/bin/env python3
"""Keep rotari's release notes: fragments in changes/unreleased/, history in docs/CHANGELOG.md.

Each change users can see adds one fragment, changes/unreleased/<slug>.md:

    ---
    kind: added
    interfaces: [cli, web]
    ---
    `rotari tableview` keeps the column layout between sessions.

`kind` is one of breaking, added, changed, fixed. `interfaces` is optional, any of
cli, server, web, python, mcp. The body is Markdown for users, at most a few lines.
changes/README.md describes the format for contributors.

Usage:
    release_notes.py check                 check every fragment
    release_notes.py collect vX.Y.Z        move the fragments into docs/CHANGELOG.md
    release_notes.py extract vX.Y.Z        print that version's notes (for the GitHub release)

`collect` and `extract` refuse, with a message, rather than write or print empty notes.
"""

import argparse
import datetime
import os
import re
import sys
import unicodedata

KINDS = ("breaking", "added", "changed", "fixed")
KIND_HEADINGS = {
    "breaking": "Breaking",
    "added": "Added",
    "changed": "Changed",
    "fixed": "Fixed",
}
INTERFACES = {
    "cli": "CLI",
    "server": "Server",
    "web": "Web UI",
    "python": "Python client",
    "mcp": "MCP",
}
# Files in the fragment directory that are not fragments.
KEEP_FILES = (".gitkeep",)
SLUG = re.compile(r"^[a-z0-9][a-z0-9-]*\.md$")
VERSION = re.compile(r"^v(\d+)\.(\d+)\.(\d+)$")
HEADING = re.compile(r"^## (v\d+\.\d+\.\d+) — (\d{4}-\d{2}-\d{2})$")
MAX_BODY = 1000
# Bidirectional overrides and isolates, which make text read other than it is stored.
BIDI_CONTROLS = set("\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069")

CHANGELOG_INTRO = """# Changelog

What changed in each rotari release, newest first. The same notes are on each
[GitHub release](https://github.com/rotari-dev/rotari/releases). Releases up to
v0.1.36 have no notes; their GitHub releases link the commits they contain.
"""


class NotesError(Exception):
    pass


def parse_version(text):
    match = VERSION.match(text)
    if not match:
        raise NotesError(f"version {text!r} is not of the form vX.Y.Z")
    return tuple(int(part) for part in match.groups())


def check_text(path, text):
    for char in text:
        if char == "\n":
            continue
        if unicodedata.category(char) == "Cc" or char in BIDI_CONTROLS:
            raise NotesError(f"{path}: contains control character U+{ord(char):04X}")


def parse_fragment(path):
    """Return (kind, interfaces, body) of the fragment at path."""
    try:
        with open(path, encoding="utf-8") as f:
            text = f.read()
    except UnicodeDecodeError as err:
        raise NotesError(f"{path}: not UTF-8: {err}") from err
    check_text(path, text)
    lines = text.split("\n")
    if not lines or lines[0] != "---":
        raise NotesError(f"{path}: must start with a '---' line")
    try:
        end = lines.index("---", 1)
    except ValueError as err:
        raise NotesError(f"{path}: header has no closing '---' line") from err
    fields = {}
    for line in lines[1:end]:
        key, sep, value = line.partition(":")
        key, value = key.strip(), value.strip()
        if not sep or not key:
            raise NotesError(f"{path}: header line {line!r} is not 'key: value'")
        if key not in ("kind", "interfaces"):
            raise NotesError(f"{path}: unknown header field {key!r}")
        if key in fields:
            raise NotesError(f"{path}: header field {key!r} given twice")
        fields[key] = value
    kind = fields.get("kind")
    if kind is None:
        raise NotesError(f"{path}: header has no 'kind'")
    if kind not in KINDS:
        raise NotesError(f"{path}: kind {kind!r} is not one of {', '.join(KINDS)}")
    interfaces = []
    if "interfaces" in fields:
        value = fields["interfaces"]
        if not (value.startswith("[") and value.endswith("]")):
            raise NotesError(
                f"{path}: interfaces {value!r} is not a list like [cli, web]"
            )
        for name in value[1:-1].split(","):
            name = name.strip()
            if name not in INTERFACES:
                raise NotesError(
                    f"{path}: interface {name!r} is not one of {', '.join(INTERFACES)}"
                )
            if name in interfaces:
                raise NotesError(f"{path}: interface {name!r} given twice")
            interfaces.append(name)
    body = "\n".join(lines[end + 1 :]).strip()
    if not body:
        raise NotesError(f"{path}: has no text after the header")
    if len(body) > MAX_BODY:
        raise NotesError(
            f"{path}: text is {len(body)} characters, more than {MAX_BODY}"
        )
    return kind, interfaces, body


def fragment_paths(directory):
    if not os.path.isdir(directory):
        raise NotesError(f"{directory}: fragment directory does not exist")
    paths = []
    for name in sorted(os.listdir(directory)):
        if name in KEEP_FILES:
            continue
        path = os.path.join(directory, name)
        if not SLUG.match(name) or not os.path.isfile(path):
            raise NotesError(
                f"{path}: not a fragment; name fragments like some-change.md "
                "(lowercase letters, digits, and '-')"
            )
        paths.append(path)
    return paths


def load_fragments(directory):
    return [(path, *parse_fragment(path)) for path in fragment_paths(directory)]


def render_section(version, date, fragments):
    out = [f"## {version} — {date}", ""]
    for kind in KINDS:
        items = [f for f in fragments if f[1] == kind]
        if not items:
            continue
        out += [f"### {KIND_HEADINGS[kind]}", ""]
        for _path, _kind, interfaces, body in items:
            prefix = ""
            if interfaces:
                prefix = "**" + ", ".join(INTERFACES[i] for i in interfaces) + ":** "
            body_lines = body.split("\n")
            out.append("- " + prefix + body_lines[0])
            out += ["  " + line if line else "" for line in body_lines[1:]]
        out.append("")
    return "\n".join(out)


def read_changelog(path):
    if not os.path.isfile(path):
        raise NotesError(f"{path}: changelog does not exist")
    with open(path, encoding="utf-8") as f:
        return f.read()


def sections(text):
    """Return the changelog's (version, start, end) line ranges, headings included."""
    lines = text.split("\n")
    found = []
    for i, line in enumerate(lines):
        if line.startswith("## "):
            match = HEADING.match(line)
            if not match:
                raise NotesError(
                    f"changelog line {i + 1}: heading {line!r} is not '## vX.Y.Z — DATE'"
                )
            if found:
                found[-1][2] = i
            found.append([match.group(1), i, len(lines)])
    return lines, found


def collect(version, date, fragment_dir, changelog_path):
    new = parse_version(version)
    try:
        if datetime.datetime.strptime(date, "%Y-%m-%d").strftime("%Y-%m-%d") != date:
            raise ValueError(date)
    except ValueError as err:
        raise NotesError(f"date {date!r} is not of the form YYYY-MM-DD") from err
    text = read_changelog(changelog_path)
    lines, found = sections(text)
    for existing, _start, _end in found:
        if existing == version:
            raise NotesError(f"{changelog_path}: already has notes for {version}")
    if found and new <= parse_version(found[0][0]):
        raise NotesError(
            f"{version} is not newer than {found[0][0]}, the newest in {changelog_path}"
        )
    fragments = load_fragments(fragment_dir)
    if not fragments:
        raise NotesError(f"{fragment_dir}: no fragments to collect for {version}")
    section = render_section(version, date, fragments).split("\n")
    at = found[0][1] if found else len(lines)
    if not found:
        while lines and lines[-1] == "":
            lines.pop()
        lines.append("")
        at = len(lines)
    updated = "\n".join(lines[:at] + section + lines[at:]).rstrip("\n") + "\n"
    with open(changelog_path, "w", encoding="utf-8") as f:
        f.write(updated)
    for path, *_ in fragments:
        os.remove(path)
    return [path for path, *_ in fragments]


def extract(version, changelog_path):
    parse_version(version)
    lines, found = sections(read_changelog(changelog_path))
    for existing, start, end in found:
        if existing == version:
            body = "\n".join(lines[start + 1 : end]).strip()
            if not body:
                raise NotesError(f"{changelog_path}: notes for {version} are empty")
            return body + "\n"
    raise NotesError(
        f"{changelog_path}: no notes for {version}; run "
        f"'scripts/release_notes.py collect {version}' and commit before tagging"
    )


def main(argv=None):
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument(
        "--root", default=root, help="repository root (default: this script's)"
    )
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("check", help="check every fragment")
    p = sub.add_parser("collect", help="move the fragments into docs/CHANGELOG.md")
    p.add_argument("version")
    p.add_argument("--date", help="release date, YYYY-MM-DD (default: today in UTC)")
    p = sub.add_parser("extract", help="print a version's notes")
    p.add_argument("version")
    args = parser.parse_args(argv)
    fragment_dir = os.path.join(args.root, "changes", "unreleased")
    changelog = os.path.join(args.root, "docs", "CHANGELOG.md")
    try:
        if args.command == "check":
            fragments = load_fragments(fragment_dir)
            print(f"{len(fragments)} fragment(s) OK")
        elif args.command == "collect":
            date = args.date or datetime.datetime.now(datetime.timezone.utc).strftime(
                "%Y-%m-%d"
            )
            removed = collect(args.version, date, fragment_dir, changelog)
            print(
                f"collected {len(removed)} fragment(s) into {changelog} for {args.version}"
            )
        else:
            sys.stdout.write(extract(args.version, changelog))
    except (NotesError, OSError) as err:
        print(f"release_notes.py: {err}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
