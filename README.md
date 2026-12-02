# Provider Cleura

`provider-cleura` is a [Crossplane](https://crossplane.io/) provider
cleura that is built using [Upjet](https://github.com/crossplane/upjet) code
generation tools and exposes XRM-conformant managed resources for the Cleura
API.

## Resources

Most kinds are generated from the [Cleura Terraform provider](https://github.com/cleura/terraform-provider-cleura).
`ShootKubeconfig`, which keeps an admin kubeconfig for a Gardener cluster in a Secret, is hand-written; see [docs/shoot-kubeconfig.md](docs/shoot-kubeconfig.md).

## Getting Started

This cleura serves as a starting point for generating a new [Crossplane Provider](https://docs.crossplane.io/latest/packages/providers/) using the [`upjet`](https://github.com/crossplane/upjet) tooling. Please follow the guide linked below to generate a new Provider:

https://github.com/crossplane/upjet/blob/main/docs/generating-a-provider.md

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

## Report a Bug

For filing bugs, suggesting improvements, or requesting new features, please
open an [issue](https://github.com/cleura/crossplane-provider-cleura/issues).
