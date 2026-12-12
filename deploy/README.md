# Deploy the SysPI registry

Run commands from the SysPI source root. Use one registry process per storage volume. On Linux, storage must support hard links and directory sync. On Windows, the registry uses a write-through move without replacement. The registry acknowledges a release only after committing its verified archive as `published-<sha256>.kpar`.

With namespaces configured, startup validates stored releases and applies current namespace read grants. Invalid or duplicate releases stop startup. Static catalog entries keep their explicit readers, including entries with release-shaped filenames. Without namespaces the registry loads only the static catalog.

## Local Docker Compose

Prerequisites are Docker Compose v2 and Go 1.25.11 or later. Bootstrap runs once. It refuses to replace deploy/local. The development certificate is valid for localhost and 127.0.0.1 for one year. Keep the entire local directory private. Only the TLS and config subdirectories are mounted. The raw client token stays on the host.

```powershell
go run ./deploy/bootstrap
docker compose up --build --wait
curl.exe --cacert deploy/local/tls/tls.crt -fsS https://127.0.0.1:18444/healthz
```

For an offline build with dependencies already cached, run `go mod vendor -o docker-vendor` before building. Refresh that directory whenever go.mod changes. The default image is syspi-registry:dev. Compose binds only to loopback. The optional SYSPI_BIND and SYSPI_PORT settings change the binding. Match the certificate and client URL to any new address.

In Kotar configure a registry named local at https://127.0.0.1:18444 with the absolute path to deploy/local/tls/tls.crt and the token in deploy/local/token.txt. The example account can publish and read the test namespace only. For the standalone CLI use the generated client profile from this directory.

```powershell
go build -o ./bin/syspi.exe ./cmd/syspi
$env:SYSPI_REGISTRY_CONFIG = (Resolve-Path deploy/local/client.json).Path
$env:SYSPI_LOCAL_TOKEN = (Get-Content deploy/local/token.txt -Raw).Trim()
./bin/syspi.exe publish --preview --registry local ./sensor.kpar
./bin/syspi.exe publish ./sensor.kpar --registry local
```

Stop with `docker compose down`. Preserve the named volume. Back up /data together with the catalog and TLS configuration. Do not use the generated development credentials in production.

## Permissions and updates

A minimal catalog.json for a private namespace follows. Replace both placeholders with different lowercase SHA-256 hashes of random bearer tokens. Hash the exact token without a trailing newline. Do not store plaintext tokens in the catalog.

```json
{
  "principals": {
    "ci": {"tokenSha256":"<publisher-token-digest>"},
    "consumer": {"tokenSha256":"<reader-token-digest>"}
  },
  "namespaces": {
    "example": {"publishers":["ci"],"readers":["ci","consumer"]}
  },
  "entries": []
}
```

Namespace names must match the KPAR publisher. Write permission alone does not grant read permission. Removing a namespace hides its dynamic releases without deleting them. Restart the service after changing credentials, TLS files or access rules. Publishing a release requires no restart. Reserve published-<sha256>.kpar filenames for the service. After a crash, inspect leftover .upload-*.kpar files while the service is stopped. These temporary files are never served.

## Kubernetes

Build and push the image to a repository accessible to the cluster using your usual release process. Use an immutable image tag, a server certificate valid for the Service DNS name or the external TLS endpoint, and a separate production catalog. The chart expects existing Kubernetes Secrets. It never embeds tokens or keys. Replace the example repository, tag and paths below.

```sh
kubectl create namespace syspi
kubectl -n syspi create secret tls syspi-tls --cert=server.crt --key=server.key
kubectl -n syspi create secret generic syspi-catalog --from-file=catalog.json=./catalog.json
helm upgrade --install registry deploy/charts/syspi-registry -n syspi \
  --set image.repository=registry.example.org/tools/syspi-registry \
  --set-string image.tag=build-001 --wait
kubectl -n syspi rollout status deployment/registry-syspi
```

The internal HTTPS endpoint is https://registry-syspi.syspi.svc:8443. Use a certificate with that DNS name. Expose it externally only through a suitable HTTPS or TLS passthrough route. Restart the Deployment after rotating Secrets. Keep a single replica and Recreate strategy. The default 10 GiB ReadWriteOnce PVC is retained at uninstall. To reuse a retained volume set persistence.existingClaim to its name. Ensure UID/GID 65532 can write it. Test backup and restore before using the service for shared releases.

## Package discovery

Authenticated GET /v1/packages returns an array of objects with a package
identity and its readable versions, newest semantic version first. Packages
without a readable release are omitted. Write permission alone does not
grant discovery. Older registries support direct lookups via /v1/versions.
