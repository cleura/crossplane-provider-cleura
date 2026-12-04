# Changelog

## v0.0.2

This release adds documentation and examples to the Upbound Marketplace listing.
The managed resources and their behavior are unchanged from v0.0.1.

### Changed

- **Documentation.** The getting-started guide is the readme of the Marketplace listing.
  It covers the Cleura user and the privileges each kind requires, installation, credentials, provider configurations, session handling, creating clusters in other projects, and deleting resources.
  The guides for `ShootKubeconfig` and `ShootOIDCKubeconfig` are attached to the listing as well.
- **Examples.** The package contains an example for every kind, shown on the kind's Marketplace page.
- **Example credentials.** The example Secret is named `cleura-credentials` instead of `example-creds`.
- **Releases.** Each release is published to `xpkg.upbound.io/cleura/provider-cleura` and as a GitHub release, with the corresponding section of this changelog as its release notes.

## v0.0.1

The first release of the Cleura provider for Crossplane, based on the Cleura Terraform provider v0.4.1.
The package is published as `xpkg.upbound.io/cleura/provider-cleura:v0.0.1` for linux/amd64 and linux/arm64, and requires Crossplane 2.x.

### Added

- **Managed resources**, each available as a namespaced and a cluster-scoped resource:
  - Gardener: `Shoot` and `AuthenticationConfiguration`.
  - OpenStack: `Project`, `User`, `RoleAssignment` and `VolumeRecoveryService`.
- **`ShootKubeconfig`**: an admin kubeconfig for a Gardener cluster, stored in a Secret and renewed before it expires.
- **`ShootOIDCKubeconfig`**: a kubeconfig that signs users in to a Gardener cluster through an OIDC issuer, stored in the resource status and optionally in a Secret.
- **Password authentication.** The provider logs in with a username and password, and logs in again when Cleura invalidates its token after one hour without use.
  An API token can be used instead, for users with two-factor authentication.
- **Provider configurations**: `ClusterProviderConfig` and `ProviderConfig` for namespaced resources, and `ProviderConfig` for cluster-scoped resources.
