# SysPI registry

Registry-backed dependencies use a namespaced generic package URL in the OMG
project manifest, for example `pkg:generic/example/power` with a
`versionConstraint` of `>=0.1.2`. The namespace matches the SysPI KPAR
publisher and the package name matches the archived project name.

Set `SYSPI_REGISTRY_CONFIG` to a JSON file with an ordered `registries` array.
Each entry takes a required HTTPS `url` and optional `ca` PEM path. For a PAT,
set `tokenEnv` to the name of the environment variable containing the token.
For client certificates, supply the `certificate` and `key` PEM paths. Paths in
client configuration are relative to the CLI working directory unless absolute.

Run `syspi add pkg:generic/example/power ">=0.1.2"` in a project.
`syspi install example/power` adds an unconstrained dependency. Without a
package argument, `syspi install` uses the existing project manifest. The first
configured registry that exposes any version owns discovery for that identity.
The lock records the selected registry, exact version and archive SHA-256.
Reinstalling a locked archive downloads that version from the recorded registry.

## Serve a repository

Build `./cmd/syspi-registry` and pass `-catalog`, `-storage`, `-tls-cert`,
and `-tls-key`. Use `-client-ca` to trust client certificates issued by a CA.
The catalog contains an `entries` array and a `principals` object. Each entry
has `package`, `version`, a storage-relative `path`, `sha256`, and a
`readers` array of principal names. Each principal has a `tokenSha256`,
a `certificateSha256` for the DER-encoded client leaf certificate, or both.
Use high-entropy PATs. Users with no grant receive no version listing and
cannot download the archive.

Operators stage immutable KPARs in the storage directory and update the
catalog before restarting the service. Catalog entries are verified at
startup. The service exposes authenticated version discovery and download.

## Delivery

Run `syspi delivery -o delivery.zip <project-directory>` after installing
the dependencies. The ZIP contains the root KPAR, the openable root workspace,
the existing lockfile and the pinned archives under `lib/`. The export
checks every locked dependency offline. Use registry or HTTPS archives for
portable deliveries. Editable directories, local-path archives and installed
VCS trees need to be published as KPARs before using this command.
