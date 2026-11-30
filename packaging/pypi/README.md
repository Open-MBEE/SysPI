# SysPI — SysML Package Installer

`syspi` resolves, verifies, installs and locks KerML / SysML v2 project-interchange packages
(KerML 1.1 §10.3): a package is a git, Subversion or Mercurial repository with `.project.json`
at a tag, or a `.kpar` archive at an http(s) URL.

This distribution is the `syspi` command itself, prebuilt: each wheel carries the release
binary for its platform (Linux, macOS and Windows on x86-64 and arm64), the same bytes as the
archives attached to the [GitHub release](https://github.com/Open-MBEE/SysPI/releases).
Nothing is downloaded or compiled at install time, and it has no Python dependencies.

```sh
pip install syspi        # or: pipx install syspi, uv tool install syspi
syspi version
syspi help
```

When the environment's scripts directory is not on `PATH`, `python -m syspi` runs the same
binary.

`syspi` drives your own `git` (and `svn` / `hg` for packages hosted there), which must be on
`PATH`.

Documentation, the package format and the issue tracker are in the
[repository](https://github.com/Open-MBEE/SysPI).
