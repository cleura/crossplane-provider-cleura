# Changelog

## v0.0.2

This release improves what the Upbound Marketplace shows for the provider.
The provider itself is unchanged from v0.0.1.

### Changed

- **The Marketplace's Readme tab is the getting-started guide**: installing, the Cleura user, the credentials Secret, the `ClusterProviderConfig` and `ProviderConfig` kinds, and a first Shoot with its kubeconfig.
  The guides for `ShootKubeconfig` and `ShootOIDCKubeconfig` are attached too.
- **Every kind has an example on its Marketplace page.**
  The package now carries the generated examples as well as the hand-written ones.
  `AuthenticationConfiguration` has hand-written examples for both scopes, because the generated ones keep Terraform's snake_case field names inside `issuers`.
- **Links in the docs are full GitHub URLs**, so they work on the Marketplace too.
- **A release is made by pushing a `v*` tag**, as in the Terraform provider: the package is pushed to `xpkg.upbound.io/cleura/provider-cleura`, and the GitHub release is created with this changelog's section as its notes.

## v0.0.1

The first release of the Crossplane provider for Cleura, built on the Cleura Terraform provider v0.4.1.
It is published as `xpkg.upbound.io/cleura/provider-cleura:v0.0.1` for linux/amd64 and linux/arm64, and needs Crossplane 2.

### Added

- **Managed resources in both scopes**: namespaced (API groups ending in `.m.crossplane.io`) and cluster-scoped.
  - Gardener: `Shoot` and `AuthenticationConfiguration`.
  - OpenStack: `Project`, `User`, `RoleAssignment` and `VolumeRecoveryService`.
- **`ShootKubeconfig`**: an admin kubeconfig for a Gardener cluster in a connection Secret, issued again before it expires.
- **`ShootOIDCKubeconfig`**: the kubeconfig that signs people in to a cluster through an OIDC issuer, in the resource's status and optionally a Secret, for portals such as Backstage.
- **Logging in with a username and password.**
  The provider logs in by itself and again whenever Cleura invalidates its token, which happens after an hour without use.
  A token can be given instead, for users with two-factor authentication.
- **`ClusterProviderConfig` and `ProviderConfig`** for namespaced resources, and `ProviderConfig` for cluster-scoped ones.
