# SPDX-License-Identifier: Apache-2.0
"""The syspi command-line tool, installed as a prebuilt binary.

The wheel puts the `syspi` executable in the environment's scripts directory;
`python -m syspi` runs the same binary when that directory is not on PATH.
"""

from __future__ import annotations

import os
import sys
import sysconfig

__all__ = ["find_syspi_bin"]


def find_syspi_bin() -> str:
    """Return the path of the syspi executable this package was installed with."""
    name = "syspi" + (".exe" if os.name == "nt" else "")
    here = os.path.dirname(os.path.abspath(__file__))
    environment = os.path.join(sysconfig.get_path("scripts"), name)
    user_scheme = sysconfig.get_preferred_scheme("user") if hasattr(sysconfig, "get_preferred_scheme") else f"{os.name}_user"
    user = os.path.join(sysconfig.get_path("scripts", scheme=user_scheme), name)
    # The scripts directory of the install this module came from goes first, so a
    # `pip install --user` copy is not shadowed by an older environment-wide one.
    user_site = sysconfig.get_path("purelib", scheme=user_scheme)
    in_user_site = os.path.normcase(os.path.dirname(here)) == os.path.normcase(os.path.abspath(user_site))
    candidates = [user, environment] if in_user_site else [environment, user]
    # `pip install --target` puts scripts in <target>/bin.
    candidates.append(os.path.join(os.path.dirname(here), "bin", name))
    for path in candidates:
        if os.path.isfile(path):
            return path
    raise FileNotFoundError("syspi executable not found; looked in: " + ", ".join(candidates))


def main() -> None:
    try:
        binary = find_syspi_bin()
    except FileNotFoundError as err:
        sys.exit(f"syspi: {err}")
    argv = [binary, *sys.argv[1:]]
    if os.name == "nt":
        import subprocess

        try:
            sys.exit(subprocess.run(argv, check=False).returncode)
        except KeyboardInterrupt:
            sys.exit(130)
    os.execv(binary, argv)
