# OIDC kubeconfigs

A `ShootOIDCKubeconfig` fetches the kubeconfig that signs in to a Gardener shoot cluster through an OIDC issuer, and keeps it current in its status and, optionally, in a Secret.
The kubeconfig holds no credentials: it names the cluster's API server and CA, and runs [kubelogin](https://github.com/int128/kubelogin) (`kubectl oidc-login`), which signs the person in through the issuer.
That makes it the kubeconfig to hand out to people, for example through a portal such as Backstage; controllers cannot use it, and use a [ShootKubeconfig](https://github.com/cleura/crossplane-provider-cleura/blob/main/docs/shoot-kubeconfig.md) instead.

Examples are in [`examples/namespaced/gardener/shootoidckubeconfig.yaml`](https://github.com/cleura/crossplane-provider-cleura/blob/main/examples/namespaced/gardener/shootoidckubeconfig.yaml) and [`examples/cluster/gardener/shootoidckubeconfig.yaml`](https://github.com/cleura/crossplane-provider-cleura/blob/main/examples/cluster/gardener/shootoidckubeconfig.yaml).

## Before you start

The cluster must use an authentication configuration:

1. An `AuthenticationConfiguration` lists the issuers the cluster accepts, each under an alias, with its audiences: the OIDC client IDs.
2. The `Shoot` names it in `authenticationConfigurationName`, or references it with `authenticationConfigurationNameRef`.
   Attaching or detaching it updates the cluster in place.
3. The issuer needs a public client with that client ID that people can sign in with.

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
      name: my-cluster          # a Shoot managed by this provider
    issuerAlias: corp           # a key of the configuration's issuers
    audience: kubernetes        # one of that issuer's audiences
  writeConnectionSecretToRef:   # optional
    name: my-cluster-oidc-kubeconfig
```

- The kubeconfig is in `status.atProvider.kubeconfig`, and, if `writeConnectionSecretToRef` is set, in that Secret under the key `kubeconfig`.
  The status also has the issuer's URL and the configuration the cluster uses.
- It is fetched again at every poll, so a rotated CA or a changed issuer reaches it without any action.
- `shootNameRef` and `shootNameSelector` resolve once the Shoot is Ready.
  `shootName` takes a shoot that is not managed by this provider.
- `authenticationConfigurationName`, or its reference or selector, is optional.
  Set it to wait until that configuration is Ready, and to fail if the cluster uses another one.
- `projectId` defaults to the ProviderConfig's `project_id`.
- Nothing is created in Cleura, and deleting the resource deletes only its Secret.
  `managementPolicies: ["Observe"]` therefore works as well as the default.

When the kubeconfig cannot be fetched, the resource is not Synced, and the condition says why:
the cluster has no authentication configuration, the issuer alias or audience is not in it (the message lists those that are), or the cluster is still applying its configuration, which is retried.

## Using it from Backstage

Platform teams that put Backstage in front of Crossplane usually offer a composite resource, such as a "cluster", that Backstage creates.
A Composition can compose the `Shoot`, its `AuthenticationConfiguration` and a `ShootOIDCKubeconfig`, and copy `status.atProvider.kubeconfig` into the composite's status, where Backstage's Kubernetes or Crossplane plugins can show it.
Because the kubeconfig holds no credentials, it can be shown to anyone who may see the cluster, and Backstage needs no access to Secrets.

[`examples/composition/oidc-cluster`](https://github.com/cleura/crossplane-provider-cleura/tree/main/examples/composition/oidc-cluster) does this with function-patch-and-transform.
Keep in mind that an `AuthenticationConfiguration` belongs to the whole Cleura account: give each one a name that is unique across namespaces, or share one configuration between clusters.

## Why this kind is hand-written

In the Terraform provider, the OIDC kubeconfig is the data source `cleura_gardener_shoot_oidc_kubeconfig`, and Upjet generates only resources.
The kind therefore follows the [ShootKubeconfig](https://github.com/cleura/crossplane-provider-cleura/blob/main/docs/shoot-kubeconfig.md) pattern, but it works around no gap in the Cleura API: the API returns the current kubeconfig on every read.
Its field names are those of the data source.

- API types: `apis/{cluster,namespaced}/gardener/v1alpha1/shootoidckubeconfig_*.go`.
- Logic, shared by both scopes: `internal/shootoidckubeconfig`.
- Per-scope controllers: `internal/controller/{cluster,namespaced}/gardener/shootoidckubeconfig`, set up through `internal/handwritten` like the ShootKubeconfig controllers.
