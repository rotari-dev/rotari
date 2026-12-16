import os
import tempfile
import unittest

import merge_coverprofiles


class MergeTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)

    def write(self, name, text):
        path = os.path.join(self.dir.name, name)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        return path

    def test_set_mode_covers_a_block_any_profile_covered(self):
        a = self.write("a", "mode: set\nm/a.go:1.1,2.2 1 0\nm/a.go:3.1,4.2 2 1\n")
        b = self.write("b", "mode: set\nm/a.go:1.1,2.2 1 1\nm/b.go:1.1,2.2 3 0\n")
        mode, blocks = merge_coverprofiles.merge([a, b])
        self.assertEqual(mode, "set")
        self.assertEqual(
            blocks,
            {"m/a.go:1.1,2.2 1": 1, "m/a.go:3.1,4.2 2": 1, "m/b.go:1.1,2.2 3": 0},
        )

    def test_count_mode_adds_counts(self):
        a = self.write("a", "mode: count\nm/a.go:1.1,2.2 1 2\n")
        b = self.write("b", "mode: count\nm/a.go:1.1,2.2 1 3\n")
        self.assertEqual(merge_coverprofiles.merge([a, b])[1], {"m/a.go:1.1,2.2 1": 5})

    def test_rejects_mixed_modes(self):
        a = self.write("a", "mode: set\n")
        b = self.write("b", "mode: atomic\n")
        with self.assertRaisesRegex(merge_coverprofiles.ProfileError, "differs"):
            merge_coverprofiles.merge([a, b])

    def test_rejects_missing_header_and_malformed_blocks(self):
        with self.assertRaisesRegex(merge_coverprofiles.ProfileError, "mode"):
            merge_coverprofiles.merge([self.write("a", "m/a.go:1.1,2.2 1 0\n")])
        with self.assertRaisesRegex(merge_coverprofiles.ProfileError, "malformed"):
            merge_coverprofiles.merge(
                [self.write("b", "mode: set\nm/a.go:1.1,2.2 1 x\n")]
            )

    def test_main_writes_merged_profile_and_reports_errors(self):
        a = self.write("a", "mode: set\nm/a.go:1.1,2.2 1 0\n")
        b = self.write("b", "mode: set\nm/a.go:1.1,2.2 1 1\n")
        out = os.path.join(self.dir.name, "out")
        self.assertEqual(merge_coverprofiles.main(["-o", out, a, b]), 0)
        with open(out, encoding="utf-8") as f:
            self.assertEqual(f.read(), "mode: set\nm/a.go:1.1,2.2 1 1\n")
        missing = os.path.join(self.dir.name, "missing")
        self.assertEqual(merge_coverprofiles.main(["-o", out, missing]), 1)


if __name__ == "__main__":
    unittest.main()
