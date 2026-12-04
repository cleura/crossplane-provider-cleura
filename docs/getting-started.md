# Getting started

This guide describes how to install the Cleura provider for Crossplane, configure its credentials, and create a first resource.

## Prerequisites

- A Kubernetes cluster with Crossplane 2.x. See the [Crossplane installation guide](https://docs.crossplane.io/latest/get-started/install/).
- A Cleura user for the provider, as described below.

### Cleura user

The provider calls the Cleura REST API as a Cleura user.
It logs in with the user's username and password, and logs in again automatically when its token expires.

Create a dedicated user for the provider in the Cleura Control Panel.
A dedicated user has privileges and IP restrictions that apply to the provider only, and is not affected when a person logs out or changes their password.

The user requires the following:

- **Privileges:** the OpenStack privilege that the managed kinds require, as listed in the following table.
  The provider creates, changes and deletes resources, so read access is not sufficient.
  Run `cleura user get <username>` to list the privileges of a user.
- **No two-factor authentication:** the provider logs in without user interaction, so password login is not possible for a user with two-factor authentication (SMS or WebAuthn).
  If two-factor authentication is mandatory in your organization, configure the provider with an API token instead; see [Authenticating with a token](#authenticating-with-a-token).
- **IP restrictions (recommended):** restrict the user to the egress IP addresses of the Kubernetes cluster that runs the provider.
  The API rejects requests from any other address.

| Kinds | Required OpenStack privilege |
| --- | --- |
| `Shoot`, `ShootKubeconfig`, `ShootOIDCKubeconfig`, `AuthenticationConfiguration` | **Full** access to each project that contains managed clusters (project access), or **Full** on the account |
| `User`, `RoleAssignment` | **Full** on the account |

## Installation

Install the provider package:

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-cleura
spec:
  package: xpkg.upbound.io/cleura/provider-cleura:v0.0.2
```

The provider is ready when `kubectl get providers` reports it as `HEALTHY`.
Its custom resource definitions are then installed.

## Configuration

### Credentials

The provider reads its credentials from a Kubernetes Secret that contains one JSON document:

```json
{
  "cloud": "public",
  "region": "Sto2",
  "project_id": "<OpenStack project ID>",
  "username": "<Cleura username>",
  "password": "<password>"
}
```

| Key | Required | Description |
| --- | --- | --- |
| `cloud` | Yes | `public`, `compliant`, or the name of a private cloud. |
| `url` | Private clouds only | The API URL of the private cloud. The URLs of the public and compliant clouds are built in. |
| `region` | Yes | The region, for example `Sto2`. The value is case-sensitive. |
| `project_id` | Yes | The default OpenStack project. Resources that do not specify a project are created in this project. |
| `username` | Yes | The username of the Cleura user. |
| `password` | Yes, unless `token` is set | The password of the Cleura user. If both `password` and `token` are set, `password` is used. |
| `token` | Only if `password` is not set | A Cleura API token. See [Authenticating with a token](#authenticating-with-a-token). |

The following commands create the Secret without displaying the password or writing it to disk:

```console
read -rs CLEURA_PASSWORD
jq -nc --arg password "$CLEURA_PASSWORD" \
  '{cloud: "public", region: "Sto2", project_id: "<project ID>", username: "<username>", password: $password}' \
  | kubectl create secret generic cleura-credentials -n crossplane-system \
      --from-file=credentials=/dev/stdin --dry-run=client -o yaml \
  | kubectl apply -f -
unset CLEURA_PASSWORD
```

For a private cloud, set `cloud` to the name of the cloud and add `url: "<API URL>"`.
Run the same commands again to update the Secret, for example after a password change.
The provider reads the Secret on every reconciliation, so it does not need to be restarted.

### Provider configurations

Every managed resource uses a provider configuration, named in `spec.providerConfigRef`.
If a resource does not name one, it uses the provider configuration named `default`.

| Kind | API group | Scope | Used by |
| --- | --- | --- | --- |
| `ClusterProviderConfig` | `cleura.m.crossplane.io` | Cluster | Namespaced resources in any namespace |
| `ProviderConfig` | `cleura.m.crossplane.io` | Namespace | Namespaced resources in the same namespace |
| `ProviderConfig` | `cleura.crossplane.io` | Cluster | Cluster-scoped resources |

Namespaced resources belong to API groups that end in `.m.crossplane.io`.
A namespaced `ProviderConfig` allows each namespace, for example each team, to use its own Cleura user.

The following `ClusterProviderConfig` serves all namespaced resources that do not name a provider configuration:

```yaml
apiVersion: cleura.m.crossplane.io/v1beta1
kind: ClusterProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      name: cleura-credentials
      namespace: crossplane-system
      key: credentials
```

### Session handling

The provider logs in once for each set of credentials and shares the resulting token among all resources that use those credentials.
Cleura invalidates a token after one hour without use.
The provider validates its token at most once a minute and logs in again when the token is no longer accepted.
The provider therefore remains authenticated across restarts, upgrades and periods without activity.

If Cleura rejects a login, for example because of an incorrect password or because the user has two-factor authentication, the affected resources report the reason in the `Synced` condition.
The provider does not retry a rejected password for five minutes, to prevent the user from being locked.
An updated password in the Secret is used immediately.

### Authenticating with a token

For a user with two-factor authentication, store an API token in the Secret instead of a password.
The following commands log in with the Cleura CLI and store the resulting token:

```console
cleura login --profile crossplane -u <username> --region Sto2 --project-id <project ID>

cleura config get-credentials --profile crossplane \
  | jq -c '{cloud, region, project_id, username, token}
           + (if .cloud == "public" or .cloud == "compliant" then {} else {url: .endpoint} end)' \
  | kubectl create secret generic cleura-credentials -n crossplane-system \
      --from-file=credentials=/dev/stdin --dry-run=client -o yaml \
  | kubectl apply -f -
```

A token remains valid as long as it is used at least once an hour.
The provider uses it while it is running and manages resources with it.
If the token is not used for an hour, for example while the provider is stopped, Cleura invalidates it, and all resources that use it report an authentication error.
Run the commands again to store a new token.

## Creating resources

The following manifest creates a Gardener cluster and a Secret that contains an admin kubeconfig for it:

```yaml
apiVersion: gardener.cleura.m.crossplane.io/v1alpha1
kind: Shoot
metadata:
  name: my-cluster
  namespace: crossplane-system
spec:
  forProvider:
    kubernetesVersion: "1.35.10"
    shootProvider:
      infrastructureConfig:
        floatingPoolName: ext-net
      loadBalancerProvider: amphora
      workers:
      - name: default
        machine:
          type: b.2c4gb
          imageName: gardenlinux
          imageVersion: 1877.28.0
        volumeSize: 50Gi
        minimum: 2
        maximum: 3
---
apiVersion: gardener.cleura.m.crossplane.io/v1alpha1
kind: ShootKubeconfig
metadata:
  name: my-cluster-admin
  namespace: crossplane-system
spec:
  forProvider:
    shootNameRef:
      name: my-cluster
  writeConnectionSecretToRef:
    name: my-cluster-kubeconfig
```

`kubernetesVersion` must be a version that Cleura offers in the region.

```console
kubectl apply -f my-cluster.yaml
kubectl get managed -n crossplane-system
```

A resource exists in Cleura when its `SYNCED` column is `True`, and is ready for use when its `READY` column is `True`.
Creating a cluster takes several minutes.
The `ShootKubeconfig` waits until the cluster is ready, and then writes the kubeconfig to the Secret `my-cluster-kubeconfig`.
See [Shoot kubeconfigs](https://github.com/cleura/crossplane-provider-cleura/blob/main/docs/shoot-kubeconfig.md) for how the kubeconfig is renewed.

If `SYNCED` remains `False`, run `kubectl describe` on the resource; its conditions contain the error returned by the Cleura API, for example an expired token or a missing privilege.

### Projects

A resource is created in the `project_id` of its provider configuration, unless it specifies a project itself.
Set `spec.forProvider.projectId` to create a cluster in another project:

```yaml
spec:
  forProvider:
    projectId: <OpenStack project ID>
```

Alternatively, `projectIdRef` or `projectIdSelector` refers to a `Project` managed by the provider.
The Cleura user requires privileges in every project that it manages resources in.
If the user has no access to the project, the API reports the project as not found, and the resource reports that the external resource does not exist.
The project of an existing cluster cannot be changed.

A `ShootKubeconfig` or `ShootOIDCKubeconfig` for a cluster in another project must specify the same `projectId` as the cluster.

## Deleting resources

Deleting a managed resource deletes the corresponding resource in Cleura.
To keep the resource in Cleura, remove `Delete` from `spec.managementPolicies` before deleting the managed resource, for example:

```yaml
spec:
  managementPolicies: ["Observe", "Create", "Update", "LateInitialize"]
```
