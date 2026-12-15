# Contributing to SysPI

## Development setup

- Go 1.25 (`go.mod` pins the toolchain)
- `git`; `mercurial` and `subversion` for the full test suite

```sh
git clone https://github.com/Open-MBEE/SysPI.git
cd SysPI
go build ./...
go test ./...
```

## Workflow

The repository follows git-flow:

- `develop` is the integration branch and the default branch. Every `feat/`, `fix/`, `docs/`,
  `ci/` and `test/` branch is cut from `develop`, and its pull request targets `develop`.
- `main` is the release branch; release tags (`v*`) are created there.

1. Create a branch from `develop`: `git checkout -b feat/my-change origin/develop`.
2. Make focused changes with Conventional Commit messages (`<type>(<scope>): <description>`;
   types `feat`, `fix`, `docs`, `test`, `refactor`, `chore`).
3. Add a changelog fragment: `changes/unreleased/<slug>.<section>.md` with the list item(s) only
   (see `changes/README.md`). Do not edit `CHANGELOG.md`.
4. Run the gate: `go build ./... && go vet ./... && test -z "$(gofmt -l .)" && SYSPI_REQUIRE_VCS=1 go test ./...`.
5. Open a **draft** pull request against `develop`; mark it ready for review once CI is green.
6. Respond to review; a maintainer merges.

## Pull request guidelines

- Include tests for new behaviour; the end-to-end suite in `tests/e2e` is the acceptance gate.
- Update `README.md` / `docs/` when a format, command or contract changes.
- Keep pull requests to one feature or fix.
- Never rebase or force-push a branch that has a pull request; merge `develop` into it instead.

## Documentation site

`docs/` is published at <https://open-mbee.github.io/SysPI/> with MkDocs (`mkdocs.yml`; the
landing page template and brand styles are under `overrides/`). The Pages workflow
(`.github/workflows/pages.yml`) builds the site on every pull request that touches it and
publishes it on every push to `develop`. To preview locally:

```sh
python3 -m pip install -r docs-requirements.txt
python3 -m mkdocs serve            # http://127.0.0.1:8000
python3 -m mkdocs build --strict   # what CI runs; a broken link fails
```

A new page goes in `nav` in `mkdocs.yml`. Colours, logo and typeface follow the
[OpenMBEE brand guidelines](https://www.openmbee.org/brand.html).

## Releases

1. On a `release/x.y.z` branch from `develop`, run `python3 scripts/changelog.py release x.y.z`:
   it folds `changes/unreleased/` into a dated `## x.y.z` section of `CHANGELOG.md` and deletes
   the fragments. Open the pull request against `develop` and merge it.
2. Merge `develop` into `main` and tag `vx.y.z` on `main`; the tag equals the version, as the
   `.project.json` convention requires of the packages SysPI installs.
3. The release workflow (`.github/workflows/release.yml`) runs the gate on Linux, macOS and
   Windows, builds `syspi-<os>-<arch>.tar.gz` (`.zip` on Windows) for amd64 and arm64 with
   `scripts/build-release-artifacts.sh`, signs `SHA256SUMS.txt` with cosign (keyless; the
   identity is the workflow on the tag), creates the GitHub release with the changelog section
   as its notes, then installs it on all three systems with `install.sh` / `install.ps1`.
   A tag without a `CHANGELOG.md` section publishes nothing.
4. The same workflow then wraps those binaries into one wheel per platform
   (`scripts/build-pypi-wheels.py`), publishes them to PyPI as `syspi` with trusted publishing
   (PyPI project `syspi`, publisher `Open-MBEE/SysPI`, workflow `release.yml`, environment
   `pypi`; no token is stored) and installs the version from PyPI on all three systems. A tag
   `vX.Y.Z` publishes `X.Y.Z`; `vX.Y.Z-rc.N` (`alpha`, `beta`) publishes the pre-release
   `X.Y.ZrcN`, which pip installs only on request. The GitHub release is created first, so a
   failed PyPI job can be re-run alone.

`scripts/install-test.sh` runs the installers against a fake release served locally; CI runs it
on every pull request, and `scripts/pypi-test.py` does the same for the wheels. To rehearse a release locally: `scripts/build-release-artifacts.sh v0.0.0-rc dist`.

## Licence

By contributing you agree that your contributions are licensed under the Apache License 2.0.
