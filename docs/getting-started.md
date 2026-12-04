# Getting started

This guide installs the provider, gives it a Cleura user to act as, and creates a first resource.

## 1. The Cleura user

The provider calls the Cleura REST API as a Cleura account user: it logs in with that user's username and password, and logs in again by itself whenever its token expires.
Create a dedicated user for it in the Cleura Control Panel rather than using a person's account:
its privileges and IP restrictions can then be set for the provider alone, and nobody's logout or password change breaks it.

**Privileges.**
The provider has been tested with a user that has account-wide **OpenStack: Full**, which shoots and shoot kubeconfigs need: the provider creates and changes resources, so Read is not enough.
That user also had Users: Full, Monitoring: Full and Invoice: Read, and was not an account admin.

The minimum privileges for the other kinds (projects, OpenStack users and role assignments, authentication configurations and the volume recovery service) have not been verified yet, nor whether OpenStack Full granted on a single project is enough.
Check a user's privileges with `cleura user get <username>`.

**No two-factor authentication.**
The provider logs in without a person, so the user must not have two-factor authentication (SMS or WebAuthn).
Protect it with IP restrictions instead.
If your organization requires two-factor authentication on every user, give the provider a token instead of a password; see [Using a token instead of a password](#using-a-token-instead-of-a-password).

**IP restrictions.**
If the user has IP restrictions, the API refuses every call that does not come from an allowed address.
Allow the egress addresses of the Kubernetes cluster that runs the provider.

## 2. Install Crossplane and the provider

Install Crossplane 2.x by following [the Crossplane installation guide](https://docs.crossplane.io/latest/get-started/install/).

Then install the provider package from the Upbound registry:

```yaml
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: provider-cleura
spec:
  package: xpkg.upbound.io/cleura/provider-cleura:v0.0.1
```

Wait until `kubectl get providers` shows it `HEALTHY`; its CRDs are then installed.

To run a change of your own instead, run the provider from a checkout of this repository, against the cluster your current kubeconfig points at:

```console
kubectl apply -f package/crds   # the provider's CRDs
make run                        # builds the provider and runs it on this machine
```

## 3. Authenticate

The provider reads its credentials from a Secret that holds one JSON document:

```json
{
  "cloud": "public",
  "region": "Sto2",
  "project_id": "<OpenStack project ID>",
  "username": "<Cleura username>",
  "password": "<password>"
}
```

| Key | Required | Meaning |
| --- | --- | --- |
| `cloud` | yes | `public`, `compliant`, or the name of a private cloud. |
| `url` | private clouds only | The private cloud's API URL. Public and compliant use their known URLs. |
| `region` | yes | The region, such as `Sto2`. It is case-sensitive: use it exactly as Cleura spells it. |
| `project_id` | yes | The OpenStack project that resources go into unless they name another one. |
| `username` | yes | The Cleura user from step 1. |
| `password` | yes, or `token` | The user's password. The provider logs in with it, and again whenever its token expires. If both are set, the password is used. |
| `token` | only without `password` | An API token for the user; see [Using a token instead of a password](#using-a-token-instead-of-a-password). |

### Create the Secret

The password is read from the terminal without being shown, and goes straight into the cluster:

```console
read -rs CLEURA_PASSWORD
jq -nc --arg password "$CLEURA_PASSWORD" \
  '{cloud: "public", region: "Sto2", project_id: "<project ID>", username: "<username>", password: $password}' \
  | kubectl create secret generic example-creds -n crossplane-system \
      --from-file=credentials=/dev/stdin --dry-run=client -o yaml \
  | kubectl apply -f -
unset CLEURA_PASSWORD
```

For a private cloud, add `url: "<API URL>"` and set `cloud` to its name.
The same command updates the Secret when it is run again, for example after the password is changed.

### Point a ProviderConfig at the Secret

Each managed resource names a provider config in `spec.providerConfigRef`; when it names none, it uses the one called `default`.
For namespaced resources (API groups ending in `.m.crossplane.io`) that is the `ClusterProviderConfig` named `default`, shared by all namespaces:

```yaml
apiVersion: cleura.m.crossplane.io/v1beta1
kind: ClusterProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      name: example-creds
      namespace: crossplane-system
      key: credentials
```

A namespaced `ProviderConfig` in the same group serves only resources in its own namespace, which lets each team use its own Cleura user.
Cluster-scoped resources use `ProviderConfig` in the `cleura.crossplane.io` group.
All three are in [`examples/namespaced/providerconfig`](https://github.com/cleura/crossplane-provider-cleura/tree/main/examples/namespaced/providerconfig) and [`examples/cluster/providerconfig`](https://github.com/cleura/crossplane-provider-cleura/tree/main/examples/cluster/providerconfig).

### How the provider stays logged in

The provider logs in once for each set of credentials and shares the token among all resources that use them.
Cleura invalidates a token after one hour without use, and the provider checks its token at most once a minute; when the API no longer accepts it, the provider logs in again.
So the provider stays logged in through restarts, upgrades and quiet periods, such as a ProviderConfig without resources.

If a login is refused, because of a wrong password or a user with two-factor authentication, the affected resources show the reason with `SYNCED False`.
The provider then waits five minutes before trying the same password again, so a wrong password cannot lock the user; a changed password in the Secret is tried right away.

### Using a token instead of a password

Users with two-factor authentication cannot log in without a person, so for them, put a `token` in the Secret instead of `password`:

```console
cleura login --profile crossplane -u <username> --region Sto2 --project-id <project ID>

cleura config get-credentials --profile crossplane \
  | jq -c '{cloud, region, project_id, username, token}
           + (if .cloud == "public" or .cloud == "compliant" then {} else {url: .endpoint} end)' \
  | kubectl create secret generic example-creds -n crossplane-system \
      --from-file=credentials=/dev/stdin --dry-run=client -o yaml \
  | kubectl apply -f -
```

The token stays valid as long as the provider uses it at least once an hour, which it does while it runs and has resources to reconcile.
After an hour without use, for example while the provider is stopped, the token is invalid: every resource then shows an authentication error until the Secret holds a new one.
Run both commands again to replace it; the provider reads the Secret on every reconcile, so nothing has to be restarted.

## 4. Create a resource

A Gardener cluster, and a Secret with an admin kubeconfig for it:

```yaml
apiVersion: gardener.cleura.m.crossplane.io/v1alpha1
kind: Shoot
metadata:
  name: my-cluster
  namespace: crossplane-system
spec:
  forProvider:
    kubernetesVersion: "1.35.10"   # a version Cleura offers in the region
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

```console
kubectl apply -f my-cluster.yaml
kubectl get managed -n crossplane-system
```

The shoot goes into the ProviderConfig's `project_id`.
A resource exists in Cleura once it shows `SYNCED True`, and is usable once it shows `READY True`; a new shoot takes several minutes.
The ShootKubeconfig waits until the shoot is Ready, then writes the kubeconfig to the Secret `my-cluster-kubeconfig`; see [shoot-kubeconfig.md](https://github.com/cleura/crossplane-provider-cleura/blob/main/docs/shoot-kubeconfig.md) for how it is renewed.
If `SYNCED` stays `False`, `kubectl describe` shows the API's answer, such as an expired token or a missing privilege.

Deleting a managed resource deletes what it created in Cleura.
To keep the Cleura resource, leave `Delete` out of `spec.managementPolicies`, for example `["Observe", "Create", "Update", "LateInitialize"]`, before deleting the managed resource.
