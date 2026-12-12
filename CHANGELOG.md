# Changelog

All notable changes to SysPI are recorded here, in [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
form; SysPI follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html) and each release's tag
equals its version, as `.project.json` requires of the packages it installs.

## 0.6.0 - 2026-12-12

### Added

- Add authenticated GET /v1/packages discovery for registry clients. Each account sees only packages and versions it can read, ordered by package identity and descending semantic version.

## 0.5.0 - 2026-12-12

### Added

- Publish verified KPARs to named registries with namespace permissions and persistent, immutable releases. Deploy a single registry with Docker Compose or Helm.

### Fixed

- Support publishing KPAR releases in Windows registry storage directories with paths longer than 260 characters.

## 0.4.0 - 2026-12-12

### Added

- Add an HTTPS KPAR catalog and download service with per-release reader lists, client certificates, and personal access tokens.

### Fixed

- `syspi dependency-sources` exports the models of an editable project that lies inside another
  editable project once, under the inner project, instead of a second time under the outer one.
- Require installed KPARs to match the lock during offline update previews, including transitive HTTPS dependencies.
- Preserve named install constraints and permit offline updates of installed registry packages.
- Verify hosted checksum pins before delivery and protect model indexes from being overwritten.
- Resolve deeper WASI preopens across unavailable ancestors and keep installed registry archives private.
- The WASI build works again in a workspace the host preopens below the root, such as
  `/work/project`: `syspi verify` and `syspi dependency-sources` failed there in 0.3.1 with
  `lstat /work`, because resolving the project path read directories above the preopen.

## 0.3.1 - 2026-12-11

### Fixed

- `syspi dependency-sources` reads dependency models in place instead of staging them in a
  temporary directory: the WASI build no longer needs a writable temporary directory, and two
  archive members whose paths differ only by case keep their own text on a case-insensitive
  filesystem. It also takes `-offline` and `-q`, as every project command does.
- `syspi bundle` without `-index` no longer indexes the name of a connector end as a root
  declaration: in a `.kerml` file, `connector e1 references a to e2 references b;` and the same
  form of `succession` and `binding` declare no name of their own.
- Decode file URLs for local packages, preserve local KPAR version pins, and resolve relative usages from their declaring editable project.
- Keep installed trees that still contain editable dependencies, including when a linked path names the source.
- Continue pruning unused archives when an editable directory cannot be resolved.

## 0.3.0 - 2026-11-30

### Added

- Add a `dependency-sources` command for editors to read verified SysML and KerML sources from the locked graph, including dependencies of metadata-only packages and one copy per installed source.
- Publish a checksummed `syspi-wasip1-wasm.wasm` release asset for offline verification and model source export in WASI hosts.
- Publish `syspi` to PyPI as platform wheels carrying the release binary, so `pip install syspi` installs the command on Linux, macOS and Windows without Go or a download at install time; `python -m syspi` runs it too.

### Changed

- The changelog-fragment check skips a release pull request into `main`, whose fragments the release commit has already folded into `CHANGELOG.md`.

### Removed

- The unused `Archive.Extract` and its `confinedTo` helper: archives are installed as `.kpar` files and read in place, so nothing but tests unpacked one.
- The unused `version.Sort` helper; nothing in the module called it.

### Fixed

- `syspi bundle` without `-index` now indexes the names and short names of every declaration at
  the root of a `.sysml` or `.kerml` file (KerML 1.1 Table 13, Note 1), not only the names of
  packages that start a line: short names (`package <v> Vehicle`), KerML namespaces, definitions,
  usages, types and features at the root, several declarations on one line, and a declaration
  after a closing brace. Braces and keywords inside notes, comments, string values and quoted
  names no longer mislead it, and escape sequences in a quoted name are resolved.
- Provision Mercurial and Subversion in Windows CI from pinned upstream MSIs and verify the extracted executables before running the VCS tests.

## 0.2.0 - 2026-11-18

### Added

- A `.kpar` hosted at any http(s) URL can be named by an ECMA-427 Package-URL with the Annex B.3.5 `download_url` qualifier and an optional `checksum` (`pkg:generic/<name>[@<version>]?download_url=<url>[&checksum=<algorithm>:<hex>[,…]]`, percent-encoded; md5, sha1, sha224, sha256, sha384, sha512 and the sha3 family). The archive is fetched as a plain `.kpar` URL is, every declared checksum is verified before it is opened — a mismatch installs nothing — and it installs as `lib/<publisher>-<name>_<version>.kpar` with the archive's SHA-256 in the lock; `vcs_url` and `download_url` exclude each other, and `syspi add` writes the canonical form into `.project.json`.
- Accept a model exporter's index when bundling and publish verified KPARs to HTTPS artifact hosts that support conditional PUT.
- Prune VCS candidates using known constraints before export and reuse verified candidate metadata within a lock run.
- `syspi list [-json]` prints the locked packages in resource order with version, kind or VCS, revision, path under `lib/` and whether that installed copy is present; standard libraries and local directories are listed as recorded but never installed. It reads only the lock and `lib/`.
- `syspi remove <resource>…` drops a usage from `.project.json` (matched by its canonical identity, as `add` matches), re-resolves and re-locks what remains, and removes from `lib/` only the installed copies no remaining package of the closure needs — never a directory the lock did not place there, never one whose contents no longer match the lock. A package another locked package still uses stays, and the message names who uses it.
- Resolve transitive version conflicts by trying other matching repository tags while preferring compatible locked versions.
- A user name is accepted before the host of a `<vcs>+ssh://` location —
  `git+ssh://git@github.com/owner/repo@1.0.0`, `hg+ssh://…`, `svn+ssh://…` — so an SSH remote no
  longer needs a `User` entry in `ssh_config`. It is the SSH login, part of the identity
  (`…git%2Bssh:%2F%2Fgit%40github.com%2F…` in `.project.json` and the lock) and of the address
  the VCS executable is given. A password anywhere, and a user name on any other transport,
  stay refused.
- `syspi update [<resource>…]` re-resolves the named (or all) usages to the highest version their constraints allow, ignoring the lock — the one command that moves a lock entry — installs, rewrites the lock and removes the copies the moved entries left under `lib/`; `syspi outdated [-json] [<resource>…]` reports what `update` would move (`name old -> new`) and writes nothing.
- `syspi verify` checks every lock entry's installed copy under `lib/` against the lock — `.project.json`, the checksums `.meta.json` records, the tree or `.kpar` SHA-256, the usages it declares — and that every usage of `.project.json` is locked; it prints every discrepancy, exits 1 on any, contacts no repository and writes nothing.

### Changed

- `syspi publish` prints the canonical `pkg:generic/<name>@<version>?checksum=sha256:…&download_url=…` usage of the uploaded archive instead of a bare SHA-256.

### Removed

- A `.project.lock.json` is read exactly as this tool writes it: a repository `resource` in a non-canonical spelling (`pkg:git/…`, a bare `<vcs>+<transport>://…`) or a `usage` given as a bare string is refused with the canonical form, instead of being translated as pre-release locks were.

### Fixed

- The Windows CI and release gates install `hg` and `sliksvn` one Chocolatey package at a time, retry a failed install and trust only the binary on disk, so a transient feed error no longer slips through a `choco` that exits 0 and surfaces as `svn: command not found` later.
- Write one checksum object per KPAR member as required by the published KerML interchange schema and continue verifying legacy checksum arrays.
- A candidate reused within a `syspi lock` run claims its `lib/` slot again, so two packages installing under one name with different contents are still reported.
- Preserve the declared metamodel, `includesDerived` and `includesImplied` in KPAR bundles and require a versioned OMG SysML metamodel URI when bundling textual SysML models.

## 0.1.0 - 2026-10-30

### Added

- Releases publish `syspi-<os>-<arch>.tar.gz` (`.zip` on Windows) for Linux, macOS and Windows on amd64 and arm64, each holding `syspi` and `LICENSE`, with `SHA256SUMS.txt` signed keyless by the release workflow (`SHA256SUMS.txt.bundle`); the tag publishes nothing until the repository gate is green on all three systems. `install.sh` (Linux, macOS) and `install.ps1` (Windows) install a release after checking the download against the manifest and the installed binary against the tag.
- The `syspi` command: `init`, `add`, `install`, `sync`, `lock`, `bundle` and `version` for KerML / SysML v2 project-interchange packages — any git, svn or hg repository with `.project.json` at a tag, a local directory, a local or remote `.kpar` file, or an OMG standard-library IRI. Packages are verified before use, installed under `lib/<publisher>-<name>_<version>` beside `.project.json` and recorded in a deterministic `.project.lock.json` with a VCS-neutral tree hash.

### Changed

- Package identities are ECMA-427 Package-URLs: a repository package is `pkg:generic/<name>?vcs_url=<vcs>+<transport>://<host>/<path>[@<version>][#<subpath>]` with the Annex B.3.5 `vcs_url` qualifier percent-encoded (`<name>` is the repository's last path segment, `<version>` a tag naming a semantic version). `pkg:git/<host>/<path>[@<version>][#<subpath>]` and the bare `<vcs>+<transport>://…` notation are accepted as input and normalised to it; `syspi add` writes the canonical form into `.project.json`. `<vcs>+file:///path` addresses a repository on this machine. A plain `http(s)` IRI is only dereferenced as a project interchange file (KerML 1.1 §10.3 Table 12). Other spellings (`pkg:svn/…`, `pkg:hg/…`, clone URLs such as `https://host/path.git@v`, `git@host:path`, `file:///path@v`) are refused with a message naming the accepted ones.

### Fixed

- `syspi -h` names the ECMA-427 identity grammar and the two input spellings it normalises, instead of the refused `pkg:<vcs>/<host>/<path>` form.
- A drive letter in a `file://` resource is only a drive on Windows; on Linux and macOS `file:///C:/tools.kpar` names the directory `C:` again. The Windows spellings are documented, and the lock-rollback test runs on Windows too.
- On Windows, a repository on this machine is accepted as `git+file:///C:/path` (and `git+file://C:/path`), `file://` resources with a drive letter resolve, and the suite runs on Windows; CI gates on Windows with hg and svn installed.
