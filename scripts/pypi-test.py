#!/usr/bin/env python3
"""Tests the PyPI wheels without the network or a published release.

    python3 scripts/pypi-test.py

Builds a fake release with build-release-artifacts.sh, turns it into wheels with
build-pypi-wheels.py, checks every wheel's contents, and installs this machine's wheel
into a fresh virtual environment (pip --no-index) to run `syspi` and `python -m syspi`.
Needs: Go, bash (Git for Windows has it) and python3 with venv.
"""

from __future__ import annotations

import base64
import hashlib
import importlib.util
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
BUILD = ROOT / "scripts" / "build-pypi-wheels.py"
TAG = "v9.9.1"
VERSION = "9.9.1"
EPOCH = "1700000000"

failures = 0


def check(name: str, ok: bool, detail: str = "") -> bool:
    global failures
    if ok:
        print(f"ok   {name}")
    else:
        failures += 1
        print(f"FAIL {name}{': ' + detail if detail else ''}", file=sys.stderr)
    return ok


def run(*argv: str | os.PathLike, env: dict[str, str] | None = None) -> subprocess.CompletedProcess:
    return subprocess.run([str(a) for a in argv], env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)


def load_builder():
    sys.dont_write_bytecode = True
    spec = importlib.util.spec_from_file_location("build_pypi_wheels", BUILD)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def host_platform() -> str:
    goos = subprocess.check_output(["go", "env", "GOOS"], text=True).strip()
    goarch = subprocess.check_output(["go", "env", "GOARCH"], text=True).strip()
    return f"{goos}-{goarch}"


def main() -> int:
    builder = load_builder()
    env = dict(os.environ, SOURCE_DATE_EPOCH=EPOCH)
    work = pathlib.Path(tempfile.mkdtemp(prefix="syspi-pypi-test-"))
    try:
        # --- versions ---------------------------------------------------------
        for tag, want in [("v1.2.3", "1.2.3"), ("v0.3.0-rc.1", "0.3.0rc1"), ("v1.0.0-beta2", "1.0.0b2"), ("v1.0.0-alpha.3", "1.0.0a3")]:
            check(f"version of {tag}", builder.pep440(tag) == want, builder.pep440(tag))
        for tag in ["1.2.3", "v1.2", "v1.2.3-snapshot", "v1.2.3+build"]:
            try:
                builder.pep440(tag)
                check(f"tag {tag} refused", False, "accepted")
            except SystemExit:
                check(f"tag {tag} refused", True)

        # --- build ------------------------------------------------------------
        dist = work / "dist"
        # Looked up on PATH: Windows would otherwise run System32's WSL launcher instead of Git's bash.
        bash = shutil.which("bash")
        if bash is None:
            sys.exit("pypi-test: bash is not on PATH")
        built = run(bash, ROOT / "scripts" / "build-release-artifacts.sh", TAG, dist, env=env)
        if not check("fake release built", built.returncode == 0, built.stdout):
            return 1
        wheels = work / "wheels"
        built = run(sys.executable, BUILD, TAG, dist, wheels, env=env)
        if not check("wheels built", built.returncode == 0, built.stdout):
            return 1
        names = sorted(p.name for p in wheels.iterdir())
        want = sorted(f"syspi-{VERSION}-py3-none-{tag}.whl" for tag in builder.PLATFORMS.values())
        check("one wheel per release platform", names == want, str(names))

        again = work / "wheels-again"
        run(sys.executable, BUILD, TAG, dist, again, env=env)
        check("wheels are byte-reproducible", all((again / n).read_bytes() == (wheels / n).read_bytes() for n in names))

        # --- contents ---------------------------------------------------------
        sums = builder.manifest(dist)
        for platform, tag in builder.PLATFORMS.items():
            exe = ".exe" if platform.startswith("windows-") else ""
            script = f"syspi-{VERSION}.data/scripts/syspi{exe}"
            info = f"syspi-{VERSION}.dist-info"
            with zipfile.ZipFile(wheels / f"syspi-{VERSION}-py3-none-{tag}.whl") as z:
                members = set(z.namelist())
                expected = {script, "syspi/__init__.py", "syspi/__main__.py", f"{info}/METADATA", f"{info}/WHEEL", f"{info}/RECORD", f"{info}/licenses/LICENSE"}
                check(f"{platform}: members", members == expected, str(sorted(members)))
                check(f"{platform}: binary is the release archive's", z.read(script) == builder.release_binary(dist, platform, sums))
                check(f"{platform}: binary is executable", (z.getinfo(script).external_attr >> 16) & 0o111 == 0o111)
                wheel = z.read(f"{info}/WHEEL").decode()
                check(f"{platform}: tags", sorted(l[5:] for l in wheel.splitlines() if l.startswith("Tag: ")) == sorted(f"py3-none-{p}" for p in tag.split(".")), wheel)
                check(f"{platform}: version", f"\nVersion: {VERSION}\n" in z.read(f"{info}/METADATA").decode())
                record_ok = True
                listed = set()
                for line in z.read(f"{info}/RECORD").decode().splitlines():
                    name, digest, size = line.rsplit(",", 2)
                    listed.add(name)
                    if name.endswith("/RECORD"):
                        continue
                    data = z.read(name)
                    actual = "sha256=" + base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=").decode()
                    record_ok = record_ok and digest == actual and int(size) == len(data)
                check(f"{platform}: RECORD", record_ok and listed == members)

        # --- refusals ---------------------------------------------------------
        tampered = work / "tampered"
        shutil.copytree(dist, tampered)
        with open(tampered / "syspi-linux-amd64.tar.gz", "ab") as f:
            f.write(b"\0")
        refused = run(sys.executable, BUILD, TAG, tampered, work / "none", env=env)
        check("archive not matching the manifest refused", refused.returncode != 0 and "does not match SHA256SUMS.txt" in refused.stdout, refused.stdout)
        refused = run(sys.executable, BUILD, "v9.9.2", dist, work / "none", env=env)
        check("binaries of another tag refused", refused.returncode != 0 and "not stamped with v9.9.2" in refused.stdout, refused.stdout)

        # --- install ----------------------------------------------------------
        host = host_platform()
        if host not in builder.PLATFORMS:
            print(f"skip install: no wheel is published for {host}")
        else:
            venv = work / "venv"
            made = run(sys.executable, "-m", "venv", venv)
            if check("virtual environment created", made.returncode == 0, made.stdout):
                scripts = venv / ("Scripts" if os.name == "nt" else "bin")
                python = scripts / ("python.exe" if os.name == "nt" else "python")
                installed = run(python, "-m", "pip", "install", "--no-index", "--find-links", wheels, f"syspi=={VERSION}")
                if check("pip installs this machine's wheel", installed.returncode == 0, installed.stdout):
                    out = run(scripts / ("syspi.exe" if os.name == "nt" else "syspi"), "version")
                    check("syspi runs from the scripts directory", out.returncode == 0 and out.stdout.strip() == f"syspi {TAG}", out.stdout)
                    out = run(python, "-m", "syspi", "version")
                    check("python -m syspi runs it", out.returncode == 0 and out.stdout.strip() == f"syspi {TAG}", out.stdout)
                    out = run(python, "-m", "syspi", "no-such-command")
                    check("python -m syspi passes the exit status on", out.returncode not in (0, None), out.stdout)
                    # A user-site copy beside the environment's one: the module must find its own binary.
                    exe = "syspi.exe" if os.name == "nt" else "syspi"
                    user_env = {**os.environ, "PYTHONUSERBASE": str(work / "userbase")}
                    probe = "import sysconfig as s; u = s.get_preferred_scheme('user'); print(s.get_path('purelib', scheme=u)); print(s.get_path('scripts', scheme=u))"
                    user_lib, user_scripts = (pathlib.Path(l) for l in run(python, "-c", probe, env=user_env).stdout.splitlines()[-2:])
                    shutil.copytree(ROOT / "packaging" / "pypi" / "syspi", user_lib / "syspi")
                    user_scripts.mkdir(parents=True)
                    shutil.copy2(scripts / exe, user_scripts / exe)
                    user_env["PYTHONPATH"] = str(user_lib)
                    out = run(python, "-c", "import syspi; print(syspi.find_syspi_bin())", env=user_env)
                    found = out.stdout.strip().splitlines()[-1] if out.stdout.strip() else ""
                    check("a user install runs its own binary", out.returncode == 0 and os.path.normcase(found) == os.path.normcase(str(user_scripts / exe)), out.stdout)
                    gone = run(python, "-m", "pip", "uninstall", "-y", "syspi")
                    check("pip uninstalls it", gone.returncode == 0 and not (scripts / ("syspi.exe" if os.name == "nt" else "syspi")).exists(), gone.stdout)
    finally:
        shutil.rmtree(work, ignore_errors=True)
    if failures:
        print(f"pypi-test: {failures} failure(s)", file=sys.stderr)
        return 1
    print("pypi-test: all passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
