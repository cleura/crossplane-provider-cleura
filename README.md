# Provider Cleura

`provider-cleura` is a [Crossplane](https://crossplane.io/) provider
cleura that is built using [Upjet](https://github.com/crossplane/upjet) code
generation tools and exposes XRM-conformant managed resources for the Cleura
API.

## Resources

Most kinds are generated from the [Cleura Terraform provider](https://github.com/cleura/terraform-provider-cleura).
Two kinds are hand-written:

- `ShootKubeconfig` keeps an admin kubeconfig for a Gardener cluster in a Secret; see [docs/shoot-kubeconfig.md](docs/shoot-kubeconfig.md).
- `ShootOIDCKubeconfig` keeps the kubeconfig that signs people in to a Gardener cluster through an OIDC issuer; see [docs/shoot-oidc-kubeconfig.md](docs/shoot-oidc-kubeconfig.md).

## Getting Started

[docs/getting-started.md](docs/getting-started.md) covers installing the provider, the Cleura user it needs, and how to give it credentials.

## Developing

Run code-generation pipeline:
```console
go run cmd/generator/main.go "$PWD"
```

Run against a Kubernetes cluster:

```console
make run
```

Build, push, and install:

```console
make all
```

Build binary:

```console
make build
```

## Releasing

1. Add a section for the version to [CHANGELOG.md](CHANGELOG.md), such as `## v0.1.0`, and merge it to `main`.
2. Tag `main` with the version and push the tag:

   ```console
   git tag v0.1.0 && git push origin v0.1.0
   ```

The Release workflow pushes the package to `xpkg.upbound.io/cleura/provider-cleura`, attaches the docs and the changelog section for the Upbound Marketplace, and creates the GitHub release.

## Report a Bug

For filing bugs, suggesting improvements, or requesting new features, please
open an [issue](https://github.com/cleura/crossplane-provider-cleura/issues).
