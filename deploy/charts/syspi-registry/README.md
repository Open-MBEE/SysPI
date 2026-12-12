# SysPI registry

Deploy a single HTTPS registry backed by a volume that supports hard links. Supply image.repository and image.tag for the image built from the SysPI Dockerfile. Use one replica only. The chart references existing Secrets and does not create credentials.

| Setting | Default | Purpose |
| --- | --- | --- |
| catalogSecret | syspi-catalog | Secret with catalog.json |
| tlsSecret | syspi-tls | Secret with tls.crt and tls.key |
| service.type | ClusterIP | Internal HTTPS service |
| service.port | 8443 | Service port |
| persistence.size | 10Gi | Retained PVC size |
| persistence.storageClass | empty | Cluster default |
| persistence.existingClaim | empty | Reuse a claim instead of creating one |
| imagePullSecrets | [] | Image pull Secret references |

Use a server certificate matching the service name. Restart the Deployment after rotating Secrets. See deploy/README.md in the SysPI source for bootstrap, deployment and backup instructions.
