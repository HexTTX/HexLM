"""Builds the hexlm-sdk wheel for one architecture with the standard library alone.

    py -3 build_wheel.py --arch x64 --dll ..\\cpp\\build\\x64-release\\hexlm.dll --out build\\dist

The wheel holds the hexlm package from src/ and the given hexlm.dll. Entries are sorted and dated
1980-01-01, so one Python gives the same bytes for the same inputs; another Python's zlib may
compress them differently.
"""

from __future__ import annotations

import argparse
import base64
import hashlib
import os
import re
import sys
import zipfile

NAME = "hexlm-sdk"
SUMMARY = "HexLM terminal SDK for Python on Windows x86 and x64."
AUTHOR = "HexLM"
LICENSE = "Apache-2.0"
REPOSITORY_URL = "https://github.com/HexTTX/HexLM"
REQUIRES_PYTHON = ">=3.10"
PLATFORM_TAGS = {"x64": "win_amd64", "x86": "win32"}
HERE = os.path.dirname(os.path.abspath(__file__))
PACKAGE_DIR = os.path.join(HERE, "src", "hexlm")


def version() -> str:
    with open(os.path.join(PACKAGE_DIR, "__init__.py"), encoding="utf-8") as f:
        match = re.search(r'^__version__ = "([^"]+)"$', f.read(), re.MULTILINE)
    if not match:
        raise SystemExit("hexlm/__init__.py has no __version__")
    return match.group(1)


def package_files() -> list[tuple[str, str]]:
    """The package's sources as (archive name, path); the DLL comes from --dll instead."""
    files = []
    for name in sorted(os.listdir(PACKAGE_DIR)):
        if name.endswith(".py") or name == "py.typed":
            files.append((f"hexlm/{name}", os.path.join(PACKAGE_DIR, name)))
    return files


def record_line(name: str, data: bytes) -> str:
    digest = base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=").decode()
    return f"{name},sha256={digest},{len(data)}"


def build(arch: str, dll: str, out: str) -> str:
    """Writes the wheel and returns its path."""
    tag = f"py3-none-{PLATFORM_TAGS[arch]}"
    ver = version()
    dist = NAME.replace("-", "_")
    info = f"{dist}-{ver}.dist-info"
    entries: list[tuple[str, bytes]] = []
    for name, path in package_files():
        with open(path, "rb") as f:
            entries.append((name, f.read()))
    with open(dll, "rb") as f:
        entries.append(("hexlm/hexlm.dll", f.read()))
    metadata = (
        "Metadata-Version: 2.1\n"
        f"Name: {NAME}\n"
        f"Version: {ver}\n"
        f"Summary: {SUMMARY}\n"
        f"Author: {AUTHOR}\n"
        f"License: {LICENSE}\n"
        f"Project-URL: Homepage, {REPOSITORY_URL}\n"
        f"Project-URL: Repository, {REPOSITORY_URL}\n"
        f"Requires-Python: {REQUIRES_PYTHON}\n"
        "Classifier: License :: OSI Approved :: Apache Software License\n"
        "Classifier: Operating System :: Microsoft :: Windows\n"
        "Classifier: Programming Language :: Python :: 3\n"
    )
    wheel = (
        "Wheel-Version: 1.0\n"
        "Generator: hexlm build_wheel.py\n"
        "Root-Is-Purelib: false\n"
        f"Tag: {tag}\n"
    )
    entries.append((f"{info}/METADATA", metadata.encode()))
    entries.append((f"{info}/WHEEL", wheel.encode()))
    record = [record_line(name, data) for name, data in entries]
    record.append(f"{info}/RECORD,,")
    entries.append((f"{info}/RECORD", ("\n".join(record) + "\n").encode()))

    os.makedirs(out, exist_ok=True)
    path = os.path.join(out, f"{dist}-{ver}-{tag}.whl")
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data in entries:
            item = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
            item.compress_type = zipfile.ZIP_DEFLATED
            item.external_attr = 0o644 << 16
            z.writestr(item, data)
    return path


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--arch", choices=sorted(PLATFORM_TAGS), required=True)
    parser.add_argument("--dll", required=True, help="hexlm.dll built for --arch")
    parser.add_argument("--out", required=True, help="directory to write the wheel to")
    args = parser.parse_args(argv)
    print(build(args.arch, args.dll, args.out))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
