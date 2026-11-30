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
    candidates = [os.path.join(sysconfig.get_path("scripts"), name)]
    # `pip install --user` and `pip install --target` put scripts elsewhere.
    user_scheme = sysconfig.get_preferred_scheme("user") if hasattr(sysconfig, "get_preferred_scheme") else f"{os.name}_user"
    candidates.append(os.path.join(sysconfig.get_path("scripts", scheme=user_scheme), name))
    candidates.append(os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "bin", name))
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
