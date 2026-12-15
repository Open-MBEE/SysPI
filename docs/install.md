# Install

SysPI is one binary, `syspi`. It needs `git` on `PATH`, plus `svn` or `hg` for packages
hosted in Subversion or Mercurial.

## With pip

From [PyPI](https://pypi.org/project/syspi/), on Linux, macOS and Windows (x86-64 and arm64).
It needs Python 3.8 or later.

```sh
pip install syspi        # or: pipx install syspi, uv tool install syspi
```

The wheel carries the release's `syspi` binary for your platform. Nothing is downloaded or
compiled at install time. If the scripts directory is not on `PATH`, run `python -m syspi`.

## With the installer script

=== "Linux and macOS"

    ```sh
    curl -fsSL https://raw.githubusercontent.com/Open-MBEE/SysPI/main/install.sh | sh
    ```

=== "Windows (PowerShell)"

    ```powershell
    irm https://raw.githubusercontent.com/Open-MBEE/SysPI/main/install.ps1 | iex
    ```

Both install the latest release for this machine, check the archive against the release's
`SHA256SUMS.txt`, and run the binary once to confirm its version.

| | `install.sh` | `install.ps1` |
| --- | --- | --- |
| Installs to | `/usr/local/bin` or `~/.local/bin` | `%LOCALAPPDATA%\Programs\SysPI` |
| Pick a version | `--version v0.6.0` | `-Version v0.6.0` |
| Pick a directory | `--prefix`, `--bin-dir` | `-InstallDir` |
| Check the signature | `--verify-signature` | `-VerifySignature` |
| Show what would happen | `--dry-run` | `-DryRun` |

For a piped run, set `SYSPI_VERSION`, `SYSPI_PREFIX` (or `SYSPI_INSTALL_DIR` on Windows) and
`SYSPI_DOWNLOAD_BASE` in the environment. `install.sh --help` lists every option.

!!! note "What the checksum proves"
    The checksum comes from the same place as the archive, so it guards against a corrupt or
    partial download only. Against a replaced release, verify the signature. This needs
    [cosign](https://docs.sigstore.dev/cosign/system_config/installation/).

## From a release archive

Each [release](https://github.com/Open-MBEE/SysPI/releases) attaches
`syspi-<os>-<arch>.tar.gz` (`.zip` on Windows) for Linux, macOS and Windows on amd64 and
arm64, with `SHA256SUMS.txt` and its keyless cosign signature `SHA256SUMS.txt.bundle`.
Verify the manifest by hand, replacing `v0.6.0` with the release tag:

```sh
cosign verify-blob SHA256SUMS.txt --bundle SHA256SUMS.txt.bundle \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity https://github.com/Open-MBEE/SysPI/.github/workflows/release.yml@refs/tags/v0.6.0
```

## From source

With Go 1.25 or later:

```sh
go install github.com/Open-MBEE/SysPI/cmd/syspi@latest
```

## Check the install

```sh
syspi version
```

Next: the [quick start](quickstart.md).
