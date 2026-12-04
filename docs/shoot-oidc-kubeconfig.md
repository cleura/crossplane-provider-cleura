# OIDC kubeconfigs

A `ShootOIDCKubeconfig` retrieves the kubeconfig that signs users in to a Gardener cluster (shoot) through an OIDC issuer.
It keeps the kubeconfig current in its status and, optionally, in a Secret.

The kubeconfig contains no credentials.
It contains the address and CA certificate of the cluster's API server, and runs [kubelogin](https://github.com/int128/kubelogin) (`kubectl oidc-login`), which signs the user in through the issuer.
It is therefore suitable for distribution to people, for example through a developer portal such as Backstage.
It is not suitable for controllers and automation; use a [`ShootKubeconfig`](https://github.com/cleura/crossplane-provider-cleura/blob/main/docs/shoot-kubeconfig.md) for those.

## Prerequisites

1. An `AuthenticationConfiguration` that lists the OIDC issuers the cluster accepts.
   Each issuer has an alias and one or more audiences (OIDC client IDs).
2. The `Shoot` refers to the configuration with `authenticationConfigurationName`, `authenticationConfigurationNameRef` or `authenticationConfigurationNameSelector`.
   Attaching or detaching a configuration updates the cluster in place.
3. The issuer has a public client with the client ID of the audience.

## Usage

```yaml
apiVersion: gardener.cleura.m.crossplane.io/v1alpha1
kind: ShootOIDCKubeconfig
metadata:
  name: my-cluster-oidc
  namespace: crossplane-system
spec:
  forProvider:
    shootNameRef:
      name: my-cluster
    issuerAlias: corp
    audience: kubernetes
  writeConnectionSecretToRef:
    name: my-cluster-oidc-kubeconfig
```

| Field | Description |
| --- | --- |
| `shootName` | The name of the cluster. Use it for a cluster that is not managed by the provider. |
| `shootNameRef`, `shootNameSelector` | A `Shoot` managed by the provider. The reference resolves when the `Shoot` is ready. |
| `issuerAlias` | The alias of an issuer in the cluster's authentication configuration. |
| `audience` | One of the issuer's audiences. |
| `authenticationConfigurationName`, `authenticationConfigurationNameRef`, `authenticationConfigurationNameSelector` | Optional. The authentication configuration the cluster must use. The resource waits until the configuration is ready, and reports an error if the cluster uses a different configuration. |
| `projectId` | The project of the cluster. Defaults to the `project_id` of the provider configuration. |
| `writeConnectionSecretToRef` | Optional. A Secret that receives the kubeconfig under the key `kubeconfig`. |

The kubeconfig is available in `status.atProvider.kubeconfig`.
The status also contains the issuer URL and the name of the cluster's authentication configuration.
The provider retrieves the kubeconfig on every poll, so changes such as a rotated CA certificate are applied automatically.

The resource creates nothing in Cleura.
Deleting it deletes only its Secret, and `managementPolicies: ["Observe"]` is equivalent to the default.

If the kubeconfig cannot be retrieved, the `Synced` condition is `False` and states the reason:

- the cluster has no authentication configuration;
- the issuer alias or the audience does not exist in the configuration (the message lists the existing ones);
- the cluster is still applying its authentication configuration (the provider retries).

## Use with Backstage

A Composition can create a `Shoot`, its `AuthenticationConfiguration` and a `ShootOIDCKubeconfig`, and copy `status.atProvider.kubeconfig` to the status of the composite resource.
Backstage can then display the kubeconfig through its Kubernetes or Crossplane plugins.
As the kubeconfig contains no credentials, it can be displayed to everyone with access to the cluster, and Backstage requires no access to Secrets.

The example [`examples/composition/oidc-cluster`](https://github.com/cleura/crossplane-provider-cleura/tree/main/examples/composition/oidc-cluster) implements this with function-patch-and-transform.

An `AuthenticationConfiguration` belongs to the Cleura account, not to a Kubernetes namespace.
Give each configuration a name that is unique across all namespaces, or share one configuration between clusters.
