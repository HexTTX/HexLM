"""Builds both wheels and tests each in a fresh virtual environment of every local Python.

    py -3 check.py [--native-root ..\\cpp\\build] [--python PATH ...] [--require-both]

Every Python 3.10+ the py launcher lists, or each --python given instead, gets the wheel of its
bitness installed from the file alone (no index), then runs tests/ against the installed
package, so a file missing from the wheel fails here. A bitness with no interpreter is a warning,
or an error with --require-both. HEXLM_TEST_SERVER must name hexlm-testserver.exe.
"""

from __future__ import annotations

import argparse
import os
import re
import shutil
import subprocess
import sys

import build_wheel

HERE = os.path.dirname(os.path.abspath(__file__))
BUILD = os.path.join(HERE, "build")
TESTS = os.path.join(HERE, "tests")


_PROBE = "import struct, sys; print(struct.calcsize('P') * 8, *sys.version_info[:2])"


def describe(path: str) -> tuple[str, str, str] | None:
    """(version, arch, path) of the interpreter at `path`, or None below 3.10."""
    probe = subprocess.run(
        [path, "-c", _PROBE], capture_output=True, text=True, check=True
    ).stdout.split()
    bits, major, minor = (int(x) for x in probe)
    if (major, minor) < (3, 10):
        return None
    return f"{major}.{minor}", "x64" if bits == 64 else "x86", path


def interpreters(paths: list[str]) -> list[tuple[str, str, str]]:
    """The interpreters at `paths`, or every Python 3.10+ the py launcher knows."""
    if not paths:
        listing = subprocess.run(["py", "-0p"], capture_output=True, text=True, check=True).stdout
        paths = re.findall(r"^\s*-V:\S+\s+\*?\s*(.+?python\.exe)\s*$", listing, re.MULTILINE)
    return [found for found in map(describe, paths) if found is not None]


def run(args: list[str], **kwargs: object) -> int:
    print("+", " ".join(args), flush=True)
    return subprocess.run(args, **kwargs).returncode  # type: ignore[call-overload]


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--native-root", default=os.path.join(HERE, "..", "cpp", "build"))
    parser.add_argument("--python", action="append", default=[], help="interpreter to test with")
    parser.add_argument("--require-both", action="store_true",
                        help="fail unless both x64 and x86 were tested")
    args = parser.parse_args(argv)
    server = os.environ.get("HEXLM_TEST_SERVER", "")
    if not os.path.isfile(server):
        print("HEXLM_TEST_SERVER does not name the test server", file=sys.stderr)
        return 1

    wheels = {}
    for arch in ("x64", "x86"):
        dll = os.path.join(args.native_root, f"{arch}-release", "hexlm.dll")
        wheels[arch] = build_wheel.build(arch, dll, os.path.join(BUILD, "dist"))
        print("built", wheels[arch])

    results = []
    for ver, arch, python in interpreters(args.python):
        venv = os.path.join(BUILD, f"venv-{ver}-{arch}")
        shutil.rmtree(venv, ignore_errors=True)
        exe = os.path.join(venv, "Scripts", "python.exe")
        ok = (
            run([python, "-m", "venv", venv]) == 0
            and run([exe, "-m", "pip", "install", "--no-index", "--disable-pip-version-check",
                     "--quiet", wheels[arch]]) == 0
            and run([exe, "-m", "unittest", "discover", "-s", TESTS, "-t", TESTS],
                    cwd=TESTS) == 0
        )
        results.append((ver, arch, ok))

    for ver, arch, ok in results:
        print(f"{'PASS' if ok else 'FAIL'} Python {ver} {arch}")
    missing = [arch for arch in ("x64", "x86") if not any(a == arch for _, a, _ in results)]
    for arch in missing:
        level = "ERROR" if args.require_both else "WARNING"
        print(f"{level}: no {arch} Python 3.10+ found; the {arch} wheel was built, not tested")
    if args.require_both and missing:
        return 1
    return 0 if results and all(ok for _, _, ok in results) else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
