import io
import os
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout

import release_notes

FRAGMENT = "---\nkind: {kind}\n{extra}---\n{body}\n"


class ReleaseNotesTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)
        self.root = self.dir.name
        self.fragments = os.path.join(self.root, "changes", "unreleased")
        os.makedirs(self.fragments)
        os.makedirs(os.path.join(self.root, "docs"))
        self.changelog = os.path.join(self.root, "docs", "CHANGELOG.md")
        self.write_changelog(release_notes.CHANGELOG_INTRO)

    def write_changelog(self, text):
        with open(self.changelog, "w", encoding="utf-8") as f:
            f.write(text)

    def read_changelog(self):
        with open(self.changelog, encoding="utf-8") as f:
            return f.read()

    def fragment(self, name, kind="added", body="Something new.", extra=""):
        path = os.path.join(self.fragments, name)
        with open(path, "w", encoding="utf-8") as f:
            f.write(FRAGMENT.format(kind=kind, extra=extra, body=body))
        return path

    def run_main(self, *args):
        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            code = release_notes.main(["--root", self.root, *args])
        return code, out.getvalue(), err.getvalue()

    def test_parses_fragment(self):
        path = self.fragment(
            "a.md",
            kind="fixed",
            extra="interfaces: [cli, web]\n",
            body="Line one.\nLine two.",
        )
        self.assertEqual(
            release_notes.parse_fragment(path),
            ("fixed", ["cli", "web"], "Line one.\nLine two."),
        )

    def test_interfaces_are_optional(self):
        path = self.fragment("a.md")
        self.assertEqual(
            release_notes.parse_fragment(path), ("added", [], "Something new.")
        )

    def test_rejects_bad_fragments(self):
        cases = {
            "kind 'new' is not": dict(kind="new"),
            "interface 'gui' is not": dict(extra="interfaces: [gui]\n"),
            "interface 'cli' given twice": dict(extra="interfaces: [cli, cli]\n"),
            "is not a list": dict(extra="interfaces: cli\n"),
            "unknown header field 'title'": dict(extra="title: x\n"),
            "'kind' given twice": dict(extra="kind: fixed\n"),
            "no text after the header": dict(body="  \n"),
            "control character U\\+001B": dict(body="red \x1b[31m"),
            "control character U\\+202E": dict(body="abc‮def"),
            "more than 1000": dict(body="x" * 1001),
        }
        for message, kwargs in cases.items():
            with self.subTest(message):
                path = self.fragment("a.md", **kwargs)
                with self.assertRaisesRegex(release_notes.NotesError, message):
                    release_notes.parse_fragment(path)

    def test_rejects_missing_header(self):
        path = os.path.join(self.fragments, "a.md")
        for text, message in [
            ("Just text.\n", "must start with"),
            ("---\nkind: added\nNo end.\n", "no closing"),
            ("---\ninterfaces: [cli]\n---\nText.\n", "no 'kind'"),
            ("---\nkind added\n---\nText.\n", "not 'key: value'"),
        ]:
            with self.subTest(text):
                with open(path, "w", encoding="utf-8") as f:
                    f.write(text)
                with self.assertRaisesRegex(release_notes.NotesError, message):
                    release_notes.parse_fragment(path)

    def test_rejects_non_utf8(self):
        path = os.path.join(self.fragments, "a.md")
        with open(path, "wb") as f:
            f.write(b"---\nkind: added\n---\n\xff\n")
        with self.assertRaisesRegex(release_notes.NotesError, "not UTF-8"):
            release_notes.parse_fragment(path)

    def test_rejects_stray_files_but_keeps_gitkeep(self):
        open(os.path.join(self.fragments, ".gitkeep"), "w").close()
        self.assertEqual(release_notes.fragment_paths(self.fragments), [])
        for name in ("Notes.md", "a.txt", "-a.md"):
            with self.subTest(name):
                path = os.path.join(self.fragments, name)
                open(path, "w").close()
                with self.assertRaisesRegex(release_notes.NotesError, "not a fragment"):
                    release_notes.fragment_paths(self.fragments)
                os.remove(path)

    def test_missing_fragment_directory_is_an_error(self):
        os.rmdir(self.fragments)
        code, _out, err = self.run_main("check")
        self.assertEqual(code, 1)
        self.assertIn("does not exist", err)

    def test_collect_writes_section_and_removes_fragments(self):
        self.fragment(
            "b-fix.md", kind="fixed", extra="interfaces: [web]\n", body="Fixed a thing."
        )
        self.fragment(
            "a-new.md", body="Added one.\nWith a second line.\n\nAnd a paragraph."
        )
        self.fragment(
            "c-break.md",
            kind="breaking",
            extra="interfaces: [cli, python]\n",
            body="Removed `--old`.",
        )
        code, out, err = self.run_main("collect", "v0.1.37", "--date", "2026-12-16")
        self.assertEqual((code, err), (0, ""), err)
        self.assertIn("collected 3 fragment(s)", out)
        self.assertEqual(os.listdir(self.fragments), [])
        self.assertEqual(
            self.read_changelog(),
            release_notes.CHANGELOG_INTRO + "\n## v0.1.37 — 2026-12-16\n\n"
            "### Breaking\n\n- **CLI, Python client:** Removed `--old`.\n\n"
            "### Added\n\n- Added one.\n  With a second line.\n\n  And a paragraph.\n\n"
            "### Fixed\n\n- **Web UI:** Fixed a thing.\n",
        )

    def test_collect_puts_newest_first_and_extract_reads_each(self):
        self.fragment("a.md", body="First.")
        self.assertEqual(
            self.run_main("collect", "v0.1.37", "--date", "2026-12-16")[0], 0
        )
        self.fragment("b.md", kind="changed", body="Second.")
        self.assertEqual(
            self.run_main("collect", "v0.1.38", "--date", "2026-12-20")[0], 0
        )
        text = self.read_changelog()
        self.assertLess(text.index("## v0.1.38"), text.index("## v0.1.37"))
        self.assertEqual(
            self.run_main("extract", "v0.1.38"), (0, "### Changed\n\n- Second.\n", "")
        )
        self.assertEqual(
            self.run_main("extract", "v0.1.37"), (0, "### Added\n\n- First.\n", "")
        )

    def test_collect_refuses_and_changes_nothing(self):
        self.fragment("a.md")
        self.assertEqual(
            self.run_main("collect", "v0.1.37", "--date", "2026-12-16")[0], 0
        )
        before = self.read_changelog()
        self.fragment("b.md")
        for args, message in [
            (("collect", "v0.1.37"), "already has notes for v0.1.37"),
            (("collect", "v0.1.36"), "not newer than v0.1.37"),
            (("collect", "0.1.38"), "not of the form vX.Y.Z"),
            (("collect", "v0.1.38-rc1"), "not of the form vX.Y.Z"),
            (
                ("collect", "v0.1.38", "--date", "16/12/2026"),
                "not of the form YYYY-MM-DD",
            ),
            (
                ("collect", "v0.1.38", "--date", "2026-02-30"),
                "not of the form YYYY-MM-DD",
            ),
        ]:
            with self.subTest(args):
                code, _out, err = self.run_main(*args)
                self.assertEqual(code, 1)
                self.assertIn(message, err)
                self.assertEqual(self.read_changelog(), before)
                self.assertEqual(os.listdir(self.fragments), ["b.md"])

    def test_collect_refuses_without_fragments(self):
        code, _out, err = self.run_main("collect", "v0.1.37")
        self.assertEqual(code, 1)
        self.assertIn("no fragments", err)
        self.assertEqual(self.read_changelog(), release_notes.CHANGELOG_INTRO)

    def test_collect_refuses_bad_fragment_and_changes_nothing(self):
        self.fragment("a.md")
        self.fragment("b.md", kind="nope")
        code, _out, err = self.run_main("collect", "v0.1.37")
        self.assertEqual(code, 1)
        self.assertIn("kind 'nope'", err)
        self.assertEqual(sorted(os.listdir(self.fragments)), ["a.md", "b.md"])
        self.assertEqual(self.read_changelog(), release_notes.CHANGELOG_INTRO)

    def test_extract_refuses_missing_or_empty_notes(self):
        code, out, err = self.run_main("extract", "v0.1.37")
        self.assertEqual((code, out), (1, ""))
        self.assertIn("no notes for v0.1.37", err)
        self.write_changelog(
            release_notes.CHANGELOG_INTRO + "\n## v0.1.37 — 2026-12-16\n\n"
        )
        code, out, err = self.run_main("extract", "v0.1.37")
        self.assertEqual((code, out), (1, ""))
        self.assertIn("empty", err)

    def test_rejects_malformed_changelog_heading(self):
        self.write_changelog(release_notes.CHANGELOG_INTRO + "\n## Unreleased\n\n- x\n")
        code, _out, err = self.run_main("extract", "v0.1.37")
        self.assertEqual(code, 1)
        self.assertIn("is not '## vX.Y.Z — DATE'", err)

    def test_body_heading_does_not_end_section(self):
        self.fragment("a.md", body="Intro.\n## Not a heading")
        self.assertEqual(
            self.run_main("collect", "v0.1.37", "--date", "2026-12-16")[0], 0
        )
        self.assertEqual(
            self.run_main("extract", "v0.1.37"),
            (0, "### Added\n\n- Intro.\n  ## Not a heading\n", ""),
        )

    def test_check_counts_fragments(self):
        self.fragment("a.md")
        self.assertEqual(self.run_main("check"), (0, "1 fragment(s) OK\n", ""))


if __name__ == "__main__":
    unittest.main()
