# Cleura provider for Crossplane

`provider-cleura` is a [Crossplane](https://crossplane.io/) provider that manages Cleura resources through the Cleura REST API.
It is published as `xpkg.upbound.io/cleura/provider-cleura` and requires Crossplane 2.x.

## Resources

Every kind is available as a namespaced resource (API groups ending in `.m.crossplane.io`) and as a cluster-scoped resource.

| Kind | API group | Description |
| --- | --- | --- |
| `Shoot` | `gardener` | A Gardener Kubernetes cluster. |
| `AuthenticationConfiguration` | `gardener` | The OIDC issuers that clusters accept sign-ins from. |
| `ShootKubeconfig` | `gardener` | An admin kubeconfig for a cluster, stored in a Secret and renewed before it expires. |
| `ShootOIDCKubeconfig` | `gardener` | A kubeconfig that signs users in to a cluster through an OIDC issuer. |
| `Project` | `openstack` | An OpenStack project. |
| `User` | `openstack` | An OpenStack user. |
| `RoleAssignment` | `openstack` | A role of an OpenStack user in a project. |
| `VolumeRecoveryService` | `openstack` | The Cleura Recovery service for a block volume. |

Most kinds are generated with [Upjet](https://github.com/crossplane/upjet) from the [Cleura Terraform provider](https://github.com/cleura/terraform-provider-cleura).

## Documentation

- [Getting started](docs/getting-started.md): installation, credentials, provider configurations and a first cluster.
- [Shoot kubeconfigs](docs/shoot-kubeconfig.md)
- [OIDC kubeconfigs](docs/shoot-oidc-kubeconfig.md)
- [Changelog](CHANGELOG.md)
- [Development](DEVELOPMENT.md)

## Reporting issues

Report bugs and request features by opening an [issue](https://github.com/cleura/crossplane-provider-cleura/issues).
