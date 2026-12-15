---
template: home.html
title: SysPI — SysML Package Installer
hide:
  - navigation
  - toc
---

# SysPI

SysPI is a command-line package manager for KerML and SysML v2 project-interchange packages.
The binary is `syspi`. It is independent of
[OpenSysML](https://github.com/Open-MBEE/OpenSysML), whose tools read what SysPI installs
under `lib/`.

<div class="syspi-cards" markdown>

<div class="syspi-card" markdown>
### No index needed

A package is a tagged repository holding `.project.json` (KerML 1.1 §10.3). SysPI lists
tags and exports trees through your own `git`, `svn` or `hg`, so your credentials and
proxies apply.
</div>

<div class="syspi-card" markdown>
### Standard identities

Every package is named by an ECMA-427 Package-URL. Nothing host- or tool-specific is
written to `.project.json`, the lock or the installed tree.
</div>

<div class="syspi-card" markdown>
### Verified before use

Checksums, revisions, digests, path confinement and size bounds are checked before any
model content is read or written under `lib/`.
</div>

<div class="syspi-card" markdown>
### Reproducible locks

`.project.lock.json` records the whole transitive closure with revisions and SHA-256
digests. Its bytes are deterministic, so a fresh clone reproduces it exactly.
</div>

<div class="syspi-card" markdown>
### Works offline

Every command runs without a network when the lock and `lib/` already satisfy the
project. `syspi verify` checks an installation without contacting anything.
</div>

<div class="syspi-card" markdown>
### Archives and registries

Install `.kpar` archives from a path or URL, build byte-identical archives with
`syspi bundle`, and publish them to an artifact host or a SysPI registry.
</div>

</div>

## Where to go next

| To do this | Read |
| --- | --- |
| Get the `syspi` binary | [Install](install.md) |
| Create a project and add a dependency | [Quick start](quickstart.md) |
| Look up a command and its flags | [Commands](commands.md) |
| Understand identities, the lock and the install layout | [Packages, identities, locks](packages.md) |
| Serve or use a private registry, or export a delivery | [Registry and delivery](registry.md) |

SysPI is licensed under Apache-2.0 and developed at
[Open-MBEE/SysPI](https://github.com/Open-MBEE/SysPI).
