"""Packs the four SDKs into release archives after their builds.

    py -3 sdk/package.py --out dist

Run from anywhere after sdk/cpp, sdk/csharp and sdk/python have built (their build.cmd). Writes
hexlm-sdk-<language>-<version>.zip for go, cpp, csharp and python, each holding one folder of
the same name. The four SDKs share one version; packing stops if their declarations disagree or
an input is missing.
"""

from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
import zipfile

SDK = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(SDK)

# Where each SDK declares its version: path under sdk/ and the pattern capturing it.
VERSION_SOURCES = {
    "go": ("go/hexlm/config.go", r'^const Version = "([^"]+)"$'),
    "cpp": ("cpp/src/session/client.h", r'kSdkVersion = "([^"]+)";$'),
    "cpp-cmake": ("cpp/CMakeLists.txt", r"^project\(hexlm_sdk VERSION (\S+) "),
    "csharp": ("csharp/src/HexLM.Sdk/HexLM.Sdk.csproj", r"^\s*<Version>([^<]+)</Version>$"),
    "python": ("python/src/hexlm/__init__.py", r'^__version__ = "([^"]+)"$'),
    "python-pyproject": ("python/pyproject.toml", r'^version = "([^"]+)"$'),
}


def sdk_version() -> str:
    """The one version every SDK declares; exits when they disagree."""
    found = {}
    for name, (path, pattern) in VERSION_SOURCES.items():
        with open(os.path.join(SDK, path), encoding="utf-8") as f:
            match = re.search(pattern, f.read(), re.MULTILINE)
        if not match:
            raise SystemExit(f"sdk/{path} declares no version")
        found[name] = match.group(1)
    if len(set(found.values())) != 1:
        raise SystemExit(f"SDK versions disagree: {found}")
    return next(iter(found.values()))


def need(path: str) -> str:
    if not os.path.isfile(path):
        raise SystemExit(f"missing build output {os.path.relpath(path, ROOT)}; run the builds first")
    return path


def go_files() -> list[tuple[str, str]]:
    """The tracked files of the Go module, as git has them."""
    listing = subprocess.run(
        ["git", "ls-files", "-z", "--", "sdk/go"], cwd=ROOT, capture_output=True, check=True
    ).stdout.decode("utf-8")
    files = [p for p in listing.split("\0") if p]
    if not files:
        raise SystemExit("git lists no files under sdk/go")
    return [(p[len("sdk/go/"):], os.path.join(ROOT, p)) for p in files]


def cpp_files() -> list[tuple[str, str]]:
    files = [("include/hexlm/hexlm.h", os.path.join(SDK, "cpp", "include", "hexlm", "hexlm.h"))]
    for arch in ("x64", "x86"):
        build = os.path.join(SDK, "cpp", "build", f"{arch}-release")
        for name in ("hexlm.dll", "hexlm.lib", "hexlm_static.lib"):
            files.append((f"{arch}/{name}", os.path.join(build, name)))
    return files


def csharp_files(version: str) -> list[tuple[str, str]]:
    name = f"HexLM.Sdk.{version}.nupkg"
    return [(name, os.path.join(SDK, "csharp", "build", "packages", name))]


def python_files(version: str) -> list[tuple[str, str]]:
    dist = os.path.join(SDK, "python", "build", "dist")
    names = [f"hexlm_sdk-{version}-py3-none-{tag}.whl" for tag in ("win_amd64", "win32")]
    return [(name, os.path.join(dist, name)) for name in names]


def write(out: str, language: str, version: str, files: list[tuple[str, str]]) -> str:
    folder = f"hexlm-sdk-{language}-{version}"
    files = files + [("LICENSE", os.path.join(ROOT, "LICENSE"))]
    path = os.path.join(out, folder + ".zip")
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        for name, source in sorted(files):
            z.write(need(source), f"{folder}/{name}")
    return path


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--out", required=True, help="directory to write the archives to")
    args = parser.parse_args(argv)
    version = sdk_version()
    os.makedirs(args.out, exist_ok=True)
    for language, files in (
        ("go", go_files()),
        ("cpp", cpp_files()),
        ("csharp", csharp_files(version)),
        ("python", python_files(version)),
    ):
        print(write(args.out, language, version, files))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
