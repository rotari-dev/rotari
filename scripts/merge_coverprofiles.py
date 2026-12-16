#!/usr/bin/env python3
"""Merge Go coverage profiles into one.

CI combines the profile `go test -coverprofile` writes for in-process tests
with the one `go tool covdata textfmt` writes for the rotari binaries the
conformance tests run. A block in several profiles appears once in the
result: in set mode it is covered if any profile covered it, in count and
atomic mode its counts add up. Profiles of different modes are an error.

Usage: merge_coverprofiles.py -o OUT PROFILE...
"""

import argparse
import sys


class ProfileError(Exception):
    pass


def merge(paths):
    mode = None
    blocks = {}
    for path in paths:
        with open(path, encoding="utf-8") as profile:
            lines = profile.read().splitlines()
        if not lines or not lines[0].startswith("mode: "):
            raise ProfileError(f"{path}: missing 'mode:' header")
        this_mode = lines[0][len("mode: ") :].strip()
        if this_mode not in ("set", "count", "atomic"):
            raise ProfileError(f"{path}: unknown mode {this_mode!r}")
        if mode is None:
            mode = this_mode
        elif mode != this_mode:
            raise ProfileError(f"{path}: mode {this_mode!r} differs from {mode!r}")
        for number, line in enumerate(lines[1:], start=2):
            if not line.strip():
                continue
            key, _, count = line.rpartition(" ")
            if not key or not count.isdigit():
                raise ProfileError(f"{path}:{number}: malformed block {line!r}")
            count = int(count)
            if key in blocks:
                if mode == "set":
                    blocks[key] = max(blocks[key], count)
                else:
                    blocks[key] += count
            else:
                blocks[key] = count
    if mode is None:
        raise ProfileError("no profiles given")
    return mode, blocks


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("-o", "--output", required=True)
    parser.add_argument("profiles", nargs="+")
    args = parser.parse_args(argv)
    try:
        mode, blocks = merge(args.profiles)
    except (OSError, ProfileError) as error:
        print(f"merge_coverprofiles: {error}", file=sys.stderr)
        return 1
    with open(args.output, "w", encoding="utf-8") as out:
        out.write(f"mode: {mode}\n")
        for key, count in blocks.items():
            out.write(f"{key} {count}\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
