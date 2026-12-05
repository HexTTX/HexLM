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

try:
    import tomllib
except ModuleNotFoundError:  # Python 3.10 fallback
    tomllib = None

PLATFORM_TAGS = {"x64": "win_amd64", "x86": "win32"}
HERE = os.path.dirname(os.path.abspath(__file__))
PACKAGE_DIR = os.path.join(HERE, "src", "hexlm")
PYPROJECT_PATH = os.path.join(HERE, "pyproject.toml")


def project_metadata() -> dict[str, object]:
    """Reads package metadata from pyproject.toml so wheel metadata stays in sync with it."""
    with open(PYPROJECT_PATH, "rb") as f:
        raw = f.read()
    if tomllib is not None:
        return tomllib.loads(raw.decode("utf-8"))["project"]

    text = raw.decode("utf-8")

    def field(key: str) -> str:
        match = re.search(rf'^{key}\s*=\s*"([^"]+)"$', text, re.MULTILINE)
        if not match:
            raise SystemExit(f"pyproject.toml missing {key}")
        return match.group(1)

    urls = dict(re.findall(r'^([A-Za-z0-9_-]+)\s*=\s*"(https?://[^"]+)"$', text, re.MULTILINE))
    classifiers = re.findall(r'^\s*"([^"]+::[^"]+)",?$', text, re.MULTILINE)
    lic = re.search(r'license\s*=\s*\{\s*text\s*=\s*"([^"]+)"\s*\}', text)
    author = re.search(r'authors\s*=\s*\[\s*\{\s*name\s*=\s*"([^"]+)"\s*\}\s*\]', text)
    return {
        "name": field("name"),
        "version": field("version"),
        "description": field("description"),
        "requires-python": field("requires-python"),
        "license": {"text": lic.group(1) if lic else "Apache-2.0"},
        "authors": [{"name": author.group(1) if author else "HexLM"}],
        "classifiers": classifiers,
        "urls": urls,
    }


def version() -> str:
    with open(os.path.join(PACKAGE_DIR, "__init__.py"), encoding="utf-8") as f:
        match = re.search(r'^__version__ = "([^"]+)"$', f.read(), re.MULTILINE)
    if not match:
        raise SystemExit("hexlm/__init__.py has no __version__")
    init_ver = match.group(1)
    pyproject_ver = str(project_metadata()["version"])
    if init_ver != pyproject_ver:
        raise SystemExit(f"version mismatch: __init__.py={init_ver} vs pyproject.toml={pyproject_ver}")
    return init_ver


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
    project = project_metadata()
    name = str(project["name"])
    ver = version()
    dist = name.replace("-", "_")
    info = f"{dist}-{ver}.dist-info"
    entries: list[tuple[str, bytes]] = []
    for entry_name, path in package_files():
        with open(path, "rb") as f:
            entries.append((entry_name, f.read()))
    with open(dll, "rb") as f:
        entries.append(("hexlm/hexlm.dll", f.read()))
    authors = project.get("authors") or []
    author = ", ".join(a["name"] for a in authors if isinstance(a, dict) and a.get("name"))
    lic_obj = project.get("license")
    license_text = lic_obj.get("text", "") if isinstance(lic_obj, dict) else str(lic_obj or "")
    lines = [
        "Metadata-Version: 2.1",
        f"Name: {name}",
        f"Version: {ver}",
        f"Summary: {project['description']}",
    ]
    if author:
        lines.append(f"Author: {author}")
    if license_text:
        lines.append(f"License: {license_text}")
    urls = project.get("urls") or {}
    if isinstance(urls, dict):
        for label, url in urls.items():
            lines.append(f"Project-URL: {label}, {url}")
    lines.append(f"Requires-Python: {project['requires-python']}")
    for classifier in project.get("classifiers") or []:
        lines.append(f"Classifier: {classifier}")
    metadata = "\n".join(lines) + "\n"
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
