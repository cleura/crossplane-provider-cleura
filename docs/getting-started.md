# Getting started

This guide installs the provider, gives it a Cleura user to act as, and creates a first resource.

## 1. The Cleura user

The provider calls the Cleura REST API as a Cleura account user, with that user's username and API token.
Create a dedicated user for it in the Cleura Control Panel rather than using a person's account:
its privileges and IP restrictions can then be set for the provider alone, and nobody's logout or password change breaks it.

**Privileges.**
The provider has been tested with a user that has account-wide **OpenStack: Full**, which shoots and shoot kubeconfigs need: the provider creates and changes resources, so Read is not enough.
That user also had Users: Full, Monitoring: Full and Invoice: Read, and was not an account admin.

The minimum privileges for the other kinds (projects, OpenStack users and role assignments, authentication configurations and the volume recovery service) have not been verified yet, nor whether OpenStack Full granted on a single project is enough.
Check a user's privileges with `cleura user get <username>`.

**Two-factor authentication.**
The provider never logs in; it only uses a token you give it (see step 3).
How you get that token depends on the user's second factor:

| User's 2FA | How to get a token |
| --- | --- |
| None | `cleura login`, interactively, or non-interactively with `CLEURA_API_PASSWORD` set. |
| SMS | `cleura login` from an interactive terminal; it prompts for the code. |
| WebAuthn | Create an API token in the Control Panel, and store it with `cleura login --token-stdin`. |

To refresh the token automatically, from a job (step 3), the user must be single-factor, because only then can a login run without a person.
Protect such a user with IP restrictions instead.

**IP restrictions.**
If the user has IP restrictions, the API refuses every call that does not come from an allowed address.
Allow the egress addresses of the Kubernetes cluster that runs the provider, and of wherever the token is refreshed.

## 2. Install Crossplane and the provider

Install Crossplane 2.x by following [the Crossplane installation guide](https://docs.crossplane.io/latest/get-started/install/).

No provider package is published yet; the registry it will be published to is still being decided.
Until then, run the provider from a checkout of this repository, against the cluster your current kubeconfig points at:

```console
kubectl apply -f package/crds   # the provider's CRDs
make run                        # builds the provider and runs it on this machine
```

Alternatively, build a package with `make build` and push it to a registry of your own.
[`examples/install.yaml`](../examples/install.yaml) shows the `Provider` object that installs a package once one is published.

## 3. Authenticate

The provider reads its credentials from a Secret that holds one JSON document:

```json
{
  "cloud": "public",
  "region": "Sto2",
  "project_id": "<OpenStack project ID>",
  "username": "<Cleura username>",
  "token": "<API token>"
}
```

| Key | Required | Meaning |
| --- | --- | --- |
| `cloud` | yes | `public`, `compliant`, or the name of a private cloud. |
| `url` | private clouds only | The private cloud's API URL. Public and compliant use their known URLs. |
| `region` | yes | The region, such as `Sto2`. It is case-sensitive: use it exactly as Cleura spells it. |
| `project_id` | yes | The OpenStack project that resources go into unless they name another one. |
| `username` | yes | The Cleura user from step 1. |
| `token` | yes | An API token for that user. |

### Create the Secret from the cleura CLI

Log in once as the provider's user, in a profile of its own, then turn the stored credentials into the Secret.
The token goes straight from the CLI into the cluster and is never printed:

```console
cleura login --profile crossplane -u <username> --region Sto2 --project-id <project ID>

cleura config get-credentials --profile crossplane \
  | jq -c '{cloud, region, project_id, username, token}
           + (if .cloud == "public" or .cloud == "compliant" then {} else {url: .endpoint} end)' \
  | kubectl create secret generic example-creds -n crossplane-system \
      --from-file=credentials=/dev/stdin --dry-run=client -o yaml \
  | kubectl apply -f -
```

The same command updates the Secret when it is run again.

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
All three are in [`examples/namespaced/providerconfig`](../examples/namespaced/providerconfig) and [`examples/cluster/providerconfig`](../examples/cluster/providerconfig).

### Keep the token fresh

Cleura API tokens are short-lived (the Terraform provider warns about tokens older than 20 hours), and the API has no long-lived credential such as an API key or a service account.
When the token expires, every resource stops reconciling with an authentication error until the Secret holds a new one.
The provider reads the Secret on every reconcile, so updating it is all that is needed; nothing has to be restarted.

- By hand: run `cleura login --profile crossplane` and the Secret command above again.
- Automatically: run both on a schedule, at least every few hours, for example from a CI pipeline, with the password of a single-factor user in `CLEURA_API_PASSWORD`.
  `cleura login` reads it without prompting.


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
The ShootKubeconfig waits until the shoot is Ready, then writes the kubeconfig to the Secret `my-cluster-kubeconfig`; see [shoot-kubeconfig.md](shoot-kubeconfig.md) for how it is renewed.
If `SYNCED` stays `False`, `kubectl describe` shows the API's answer, such as an expired token or a missing privilege.

Deleting a managed resource deletes what it created in Cleura.
To keep the Cleura resource, leave `Delete` out of `spec.managementPolicies`, for example `["Observe", "Create", "Update", "LateInitialize"]`, before deleting the managed resource.
