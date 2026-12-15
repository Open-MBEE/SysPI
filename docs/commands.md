# Commands

```
syspi <command> [flags] [arguments]
```

`syspi <command> -h` prints the flags of a command. `syspi version` prints the version.

## Common flags

The project commands (`add`, `remove`, `update`, `outdated`, `install`, `sync`, `lock`,
`verify`, `list`, `dependency-sources`) take these flags:

| Flag | Meaning |
| --- | --- |
| `-C <dir>` | Project directory holding `.project.json`. Default: the current directory. |
| `-offline` | Never contact a repository or server. The lock and `lib/` must already satisfy the project. |
| `-q` | Print only errors. |

## Project commands

| Command | What it does |
| --- | --- |
| `syspi init [-C dir] [-publisher P] [-name N] [-version V]` | Write `.project.json` and `.meta.json` for a new package. The name defaults to the directory name, the version to `0.1.0`. |
| `syspi add <resource>[@<version>] [<versionConstraint>]` | Add a usage to `.project.json`, then resolve, install and lock. |
| `syspi remove <resource>...` | Drop a usage, re-lock, and remove from `lib/` what nothing else needs. |
| `syspi update [<resource>...]` | Move the named usages, or all of them, to the highest version their constraints allow. Install and re-lock. |
| `syspi outdated [-json] [<resource>...]` | Report what `update` would move. Writes nothing. |
| `syspi install [publisher/package]` | Resolve `.project.json` and the lock, and install what is missing or changed. With a `publisher/package` argument, add that registry package first. |
| `syspi sync` | Same as `install`. |
| `syspi lock [publisher/package]` | Resolve and write `.project.lock.json` without installing. |
| `syspi verify` | Check every installed copy under `lib/` against the lock, offline. Exit status 1 on any discrepancy. Writes nothing. |
| `syspi list [-json]` | Print the locked packages, where each is in `lib/`, and whether it is present. |
| `syspi dependency-sources` | Print verified dependency model sources (`.sysml` and `.kerml`) as JSON, for editors. |

`update` is the one command that moves a lock entry the dependency graph could keep. Every
other command prefers the locked version. See
[Lock file](packages.md#lock-file) for the resolution rules.

## Packaging commands

| Command | What it does |
| --- | --- |
| `syspi bundle [-o out.kpar] [-tag T] [-index index.json] <dir>` | Build a deterministic `.kpar` from a project directory. See [Bundle reproducibility](packages.md#bundle-reproducibility). |
| `syspi publish <archive.kpar> <https-url.kpar>` | Verify the archive and upload it to an artifact host that accepts a conditional HTTPS PUT. See [Publish a KPAR](packages.md#publish-a-kpar). |
| `syspi publish [--registry NAME] [--preview] [--sha256 DIGEST] <archive.kpar>` | Verify the archive and publish it to a configured registry. See [Publish to a configured registry](registry.md#publish-to-a-configured-registry). |
| `syspi delivery -o delivery.zip [-index index.json] <project-directory>` | Export a verified project and its locked KPAR archives to one ZIP. See [Delivery](registry.md#delivery). |

## Resources

A resource names a package. The canonical form is an ECMA-427 Package-URL:

```
pkg:generic/<name>?vcs_url=<vcs>%2B<transport>:%2F%2F[<user>%40]<host>%2F<path>[%40<version>][%23<subpath>]
```

Two shorter spellings are accepted as input and normalised to it:

| Input | Meaning |
| --- | --- |
| `pkg:git/<host>/<path>[@<version>][#<subpath>]` | git over https |
| `<vcs>+<transport>://[<user>@]<host>/<path>[@<version>][#<subpath>]` | Any of `git`, `svn`, `hg`, for example `git+ssh://git@github.com/owner/repo@1.0.0` |

A `.kpar` hosted at an http(s) URL is named by its URL, or by a Package-URL with the
`download_url` qualifier and an optional `checksum`:

```
pkg:generic/<name>[@<version>]?download_url=https:%2F%2F<host>%2F<path>[&checksum=sha256:<hex>]
```

The full grammar is in [Identity grammar](packages.md#identity-grammar).

## Environment

| Variable | Used by | Meaning |
| --- | --- | --- |
| `SOURCE_DATE_EPOCH` | `bundle` | The `created` timestamp of the archive. |
| `SYSPI_REGISTRY_CONFIG` | registry commands | Path to the JSON registry configuration. See [Registry and delivery](registry.md). |
| `NETRC` | HTTP and svn | Path to the netrc file read for credentials. Default `~/.netrc`. |
| `HTTPS_PROXY`, `NO_PROXY` | HTTP | Proxy settings. |

Credentials are covered in [Credentials](packages.md#credentials).
