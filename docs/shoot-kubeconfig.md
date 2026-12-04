# Shoot kubeconfigs

A `ShootKubeconfig` issues an admin kubeconfig for a Gardener cluster (shoot), stores it in a Secret, and issues a new kubeconfig before the current one expires.

## Usage

```yaml
apiVersion: gardener.cleura.m.crossplane.io/v1alpha1
kind: ShootKubeconfig
metadata:
  name: my-cluster-admin
  namespace: crossplane-system
spec:
  forProvider:
    shootNameRef:
      name: my-cluster
    expirationSeconds: 3600
    renewBeforeExpirySeconds: 600
  writeConnectionSecretToRef:
    name: my-cluster-kubeconfig
```

| Field | Description |
| --- | --- |
| `shootName` | The name of the cluster. Use it for a cluster that is not managed by the provider. |
| `shootNameRef`, `shootNameSelector` | A `Shoot` managed by the provider. The reference resolves when the `Shoot` is ready, so a `ShootKubeconfig` created together with its cluster waits for the cluster. |
| `projectId` | The project of the cluster. Defaults to the `project_id` of the provider configuration. It must match the project of the cluster; otherwise, the API reports that the cluster does not exist. |
| `expirationSeconds` | The validity of each kubeconfig, in seconds. Default: 3600. Minimum: 600. |
| `renewBeforeExpirySeconds` | How long before expiry a new kubeconfig is issued, in seconds. Default: 600. Must be less than `expirationSeconds`. |
| `writeConnectionSecretToRef` | Required. The Secret that receives the kubeconfig. |

The kubeconfig is stored under the key `kubeconfig`, the key that provider-kubernetes and provider-helm read by default.

A new kubeconfig is issued when:

- the renewal time is reached;
- the Secret no longer contains a kubeconfig;
- `shootName`, `projectId` or `expirationSeconds` changes.

A change to `renewBeforeExpirySeconds` only reschedules the next renewal.

`status.atProvider` records the cluster, the project and the expiry time of the current kubeconfig.
`kubectl get shootkubeconfig` displays the cluster and the expiry time.

## Issuing a kubeconfig without renewal

To issue a single kubeconfig that is not renewed, remove `Update` from the management policies:

```yaml
spec:
  managementPolicies: ["Observe", "Create", "Delete"]
```

The provider then issues one kubeconfig and does not apply later changes to the spec.
When the kubeconfig expires, the resource's `Ready` condition becomes `False` with the reason `Expired`, and the Secret retains the expired kubeconfig.
To obtain a new kubeconfig, recreate the resource or add `Update` to the management policies.

## Limitations

The Cleura API issues admin kubeconfigs, but does not support looking up, reissuing or revoking them.
This results in the following limitations:

- **Kubeconfigs cannot be revoked.** A replaced kubeconfig, and the last kubeconfig after the resource is deleted, remain valid until they expire.
  `expirationSeconds` is the only limit on how long a disclosed kubeconfig can be used; keep it short.
- **The resource status is the only record of the current kubeconfig.** If the resource is recreated, or restored without its status, the provider issues a new kubeconfig.
  The previous kubeconfig remains valid until it expires.
- **Every kubeconfig grants cluster admin access.**
- **Consumers must reread the Secret.** provider-kubernetes and provider-helm read the Secret on every reconciliation.
  Applications that read a kubeconfig only at startup lose access when it expires.
