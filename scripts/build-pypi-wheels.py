#!/usr/bin/env python3
"""Build the PyPI wheels of syspi from the release archives.

    python3 scripts/build-pypi-wheels.py <tag> <dist directory> <wheel directory>

<dist directory> is what scripts/build-release-artifacts.sh wrote: each archive is checked
against SHA256SUMS.txt, and its syspi[.exe] becomes the script of one platform wheel
(syspi-<version>-py3-none-<platform>.whl), so `pip install syspi` installs the release
binary and nothing is downloaded or built at install time. The wheels also carry the small
`syspi` module behind `python -m syspi` (packaging/pypi). Standard library only; the wheels
are byte-reproducible for a given SOURCE_DATE_EPOCH (default: the commit date of HEAD).
"""

from __future__ import annotations

import base64
import hashlib
import io
import os
import pathlib
import re
import subprocess
import sys
import tarfile
import time
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
PACKAGE = ROOT / "packaging" / "pypi"
NAME = "syspi"

# Release platform -> wheel platform tag. The builds are static (CGO_ENABLED=0), so one Linux
# binary serves glibc and musl; Go 1.25 needs macOS 12.
PLATFORMS = {
    "linux-amd64": "manylinux_2_17_x86_64.manylinux2014_x86_64.musllinux_1_1_x86_64",
    "linux-arm64": "manylinux_2_17_aarch64.manylinux2014_aarch64.musllinux_1_1_aarch64",
    "darwin-amd64": "macosx_12_0_x86_64",
    "darwin-arm64": "macosx_12_0_arm64",
    "windows-amd64": "win_amd64",
    "windows-arm64": "win_arm64",
}

TAG = re.compile(r"^v(\d+)\.(\d+)\.(\d+)(?:-(alpha|beta|rc)\.?(\d+))?$")
PRE = {"alpha": "a", "beta": "b", "rc": "rc"}


def pep440(tag: str) -> str:
    """The PEP 440 version of a release tag: v1.2.3 -> 1.2.3, v1.2.3-rc.1 -> 1.2.3rc1."""
    m = TAG.match(tag)
    if not m:
        sys.exit(f"build-pypi-wheels: tag {tag} is not vX.Y.Z or vX.Y.Z-(alpha|beta|rc).N; PyPI cannot carry it")
    major, minor, patch, pre, n = m.groups()
    version = f"{int(major)}.{int(minor)}.{int(patch)}"
    return version + (f"{PRE[pre]}{int(n)}" if pre else "")


def manifest(dist: pathlib.Path) -> dict[str, str]:
    sums: dict[str, str] = {}
    for line in (dist / "SHA256SUMS.txt").read_text(encoding="utf-8").splitlines():
        digest, name = line.split(None, 1)
        if name in sums:
            sys.exit(f"build-pypi-wheels: SHA256SUMS.txt lists {name} more than once")
        sums[name] = digest
    return sums


def release_binary(dist: pathlib.Path, platform: str, sums: dict[str, str]) -> bytes:
    """syspi[.exe] from the platform's archive, after the archive matched the manifest."""
    windows = platform.startswith("windows-")
    archive = f"{NAME}-{platform}" + (".zip" if windows else ".tar.gz")
    if archive not in sums:
        sys.exit(f"build-pypi-wheels: SHA256SUMS.txt does not list {archive}")
    data = (dist / archive).read_bytes()
    if hashlib.sha256(data).hexdigest() != sums[archive]:
        sys.exit(f"build-pypi-wheels: {archive} does not match SHA256SUMS.txt")
    if windows:
        with zipfile.ZipFile(io.BytesIO(data)) as z:
            return z.read(f"{NAME}.exe")
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as t:
        member = t.extractfile(NAME)
        if member is None:
            sys.exit(f"build-pypi-wheels: {archive} holds no {NAME}")
        return member.read()


def metadata(version: str) -> str:
    readme = (PACKAGE / "README.md").read_text(encoding="utf-8")
    headers = [
        "Metadata-Version: 2.4",
        f"Name: {NAME}",
        f"Version: {version}",
        "Summary: SysML Package Installer: resolve, verify, install and lock KerML / SysML v2 packages",
        "Author: Open-MBEE",
        "License-Expression: Apache-2.0",
        "License-File: LICENSE",
        "Keywords: sysml,sysmlv2,kerml,mbse,systems-engineering,package-manager",
        "Classifier: Development Status :: 4 - Beta",
        "Classifier: Environment :: Console",
        "Classifier: Intended Audience :: Developers",
        "Classifier: Intended Audience :: Science/Research",
        "Classifier: Operating System :: MacOS",
        "Classifier: Operating System :: Microsoft :: Windows",
        "Classifier: Operating System :: POSIX :: Linux",
        "Classifier: Programming Language :: Go",
        "Classifier: Programming Language :: Python :: 3",
        "Classifier: Topic :: Scientific/Engineering",
        "Classifier: Topic :: Software Development :: Build Tools",
        "Project-URL: Homepage, https://github.com/Open-MBEE/SysPI",
        "Project-URL: Repository, https://github.com/Open-MBEE/SysPI",
        "Project-URL: Changelog, https://github.com/Open-MBEE/SysPI/blob/main/CHANGELOG.md",
        "Project-URL: Issues, https://github.com/Open-MBEE/SysPI/issues",
        "Requires-Python: >=3.8",
        "Description-Content-Type: text/markdown",
    ]
    return "\n".join(headers) + "\n\n" + readme


def build_wheel(out: pathlib.Path, version: str, platform: str, binary: bytes, mtime: tuple[int, ...]) -> pathlib.Path:
    tag = f"py3-none-{PLATFORMS[platform]}"
    info = f"{NAME}-{version}.dist-info"
    exe = ".exe" if platform.startswith("windows-") else ""
    wheel_tags = "".join(f"Tag: py3-none-{p}\n" for p in PLATFORMS[platform].split("."))
    files: list[tuple[str, bytes, int]] = [
        (f"{NAME}-{version}.data/scripts/{NAME}{exe}", binary, 0o755),
        (f"{NAME}/__init__.py", (PACKAGE / NAME / "__init__.py").read_bytes(), 0o644),
        (f"{NAME}/__main__.py", (PACKAGE / NAME / "__main__.py").read_bytes(), 0o644),
        (f"{info}/METADATA", metadata(version).encode(), 0o644),
        (f"{info}/WHEEL", f"Wheel-Version: 1.0\nGenerator: syspi build-pypi-wheels\nRoot-Is-Purelib: false\n{wheel_tags}".encode(), 0o644),
        (f"{info}/licenses/LICENSE", (ROOT / "LICENSE").read_bytes(), 0o644),
    ]
    record = "".join(
        f"{name},sha256={base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b'=').decode()},{len(data)}\n"
        for name, data, _ in files
    )
    files.append((f"{info}/RECORD", (record + f"{info}/RECORD,,\n").encode(), 0o644))

    path = out / f"{NAME}-{version}-{tag}.whl"
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for name, data, mode in files:
            entry = zipfile.ZipInfo(name, date_time=mtime)  # type: ignore[arg-type]
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.create_system = 3  # Unix, so the mode below is read on every host
            entry.external_attr = (0o100000 | mode) << 16
            z.writestr(entry, data)
    return path


def source_date_epoch() -> int:
    if os.environ.get("SOURCE_DATE_EPOCH"):
        return int(os.environ["SOURCE_DATE_EPOCH"])
    try:
        return int(subprocess.check_output(["git", "log", "-1", "--format=%ct"], cwd=ROOT, text=True).strip())
    except (OSError, subprocess.CalledProcessError, ValueError):
        return int(time.time())


def main(argv: list[str]) -> int:
    if len(argv) != 4:
        print("usage: build-pypi-wheels.py <tag> <dist directory> <wheel directory>", file=sys.stderr)
        return 2
    tag, dist, out = argv[1], pathlib.Path(argv[2]), pathlib.Path(argv[3])
    version = pep440(tag)
    # ZIP timestamps start in 1980.
    mtime = time.gmtime(max(source_date_epoch(), 315532800))[:6]
    sums = manifest(dist)
    out.mkdir(parents=True, exist_ok=True)
    for platform in PLATFORMS:
        binary = release_binary(dist, platform, sums)
        # Go does not record -ldflags in the build info, so the stamp is looked for in the bytes.
        if tag.encode() not in binary:
            sys.exit(f"build-pypi-wheels: the {platform} binary is not stamped with {tag}")
        print(f"built {build_wheel(out, version, platform, binary, mtime).name}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
