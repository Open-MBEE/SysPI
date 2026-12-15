# Quick start

This page creates a project, adds one dependency from GitHub, and checks the result. It
takes about five minutes and needs `syspi` ([install](install.md)) and `git`.

## 1. Create a project

```console
$ mkdir rover && cd rover
$ syspi init -publisher acme -name rover
initialised acme-rover_0.1.0 in . (.project.json, .meta.json)
```

`.project.json` is the KerML project manifest. SysPI records dependencies in its `usage`
list.

## 2. Add a dependency

```console
$ syspi add pkg:git/github.com/MBSE4U/sysmod-sysmlv2@5.1.5
pkg:generic/sysmod-sysmlv2?vcs_url=git%2Bhttps:%2F%2Fgithub.com%2FMBSE4U%2Fsysmod-sysmlv2: tag 5.1.5: .meta.json records no checksum for 48 of 52 files; their integrity rests on the tree hash
installed sysmod 5.1.5 (git 5.1.5 07286ecd2128b64f53fc3d05aee811e98b991a85) -> lib/mbse4u-sysmod_5.1.5
1 package(s) locked: 1 installed, 0 already present, 0 not installed (standard libraries and local directories); .project.lock.json updated
```

`add` did four things:

1. Wrote the usage to `.project.json` in its canonical Package-URL form.
2. Resolved tag `5.1.5` through your own `git` and exported the tagged tree.
3. Verified the tree and installed it under `lib/`.
4. Wrote `.project.lock.json` with the revision and SHA-256.

The project now looks like this:

```
.meta.json
.project.json
.project.lock.json
lib/
  mbse4u-sysmod_5.1.5/
```

`@5.1.5` is an exact constraint. To accept a range, pass a constraint as a second argument,
for example `syspi add pkg:git/github.com/MBSE4U/sysmod-sysmlv2 "^5.1.0"`. Exact, caret
(`^1.2.0`), tilde (`~1.2.0`) and comparison ranges (`>=1.2.0 <2.0.0`) are accepted.

## 3. Inspect and verify

```console
$ syspi list
RESOURCE                                                                                   VERSION  KIND  REVISION                                  PATH                     STATE
pkg:generic/sysmod-sysmlv2?vcs_url=git%2Bhttps:%2F%2Fgithub.com%2FMBSE4U%2Fsysmod-sysmlv2  5.1.5    git   07286ecd2128b64f53fc3d05aee811e98b991a85  lib/mbse4u-sysmod_5.1.5  present
$ syspi verify
1 package(s) checked against .project.lock.json: no discrepancy
```

`verify` works offline and exits with status 1 on any discrepancy, so it suits CI.

## 4. Reproduce it elsewhere

Commit `.project.json` and `.project.lock.json`. Leave `lib/` out of version control. On a
fresh clone:

```sh
syspi install
```

`install` reads the lock and fetches exactly the recorded revisions.

## 5. Use the packages

[OpenSysML](https://github.com/Open-MBEE/OpenSysML) reads `lib/` next to `.project.json` on
its own, with no flags:

```sh
sysml -validate Rover.sysml
```

## Keep dependencies current

```sh
syspi outdated     # report what update would move; writes nothing
syspi update       # move usages to the highest version their constraints allow
syspi remove <resource>
```

## Next

- [Commands](commands.md) lists every command and flag.
- [Packages, identities, locks](packages.md) explains the identity grammar, other sources
  (Subversion, Mercurial, `.kpar` archives, local directories) and credentials.
