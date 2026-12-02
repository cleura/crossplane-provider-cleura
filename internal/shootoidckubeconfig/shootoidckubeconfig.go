// Package shootoidckubeconfig keeps the OIDC kubeconfig of a Gardener shoot
// cluster in the status, and optionally the connection Secret, of a
// ShootOIDCKubeconfig.
//
// The kind is hand-written because the Terraform provider offers it only as
// the data source cleura_gardener_shoot_oidc_kubeconfig, and Upjet generates
// only resources. Nothing is created in Cleura: the API returns the current
// kubeconfig on every read, so each reconcile fetches and publishes it.
//
// The cluster-scoped and namespaced controllers share this package; each
// provides an Accessor for its API types.
package shootoidckubeconfig

import (
	"context"

	"net/http"
	"sort"
	"strings"
	"time"

	capi "github.com/cleura/cleura-client-go/api"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/pkg/errors"
	"k8s.io/utils/ptr"

	"github.com/cleura/crossplane-provider-cleura/internal/clients"
)

// SecretKey is the connection Secret key holding the kubeconfig.
const SecretKey = "kubeconfig"

// Target selects the kubeconfig.
type Target struct {
	ShootName   string
	ProjectID   string
	IssuerAlias string
	Audience    string
	// AuthenticationConfigurationName, if set, is the configuration the
	// cluster must use.
	AuthenticationConfigurationName string
}

// Fetched is a kubeconfig as the API returned it.
type Fetched struct {
	// Target with the project and configuration that were used.
	Target
	IssuerURL  string
	Kubeconfig string
}

// Accessor reads and writes the scope-specific API types.
type Accessor interface {
	Target(mg resource.Managed) (Target, error)
	SetFetched(mg resource.Managed, f Fetched)
	// HasKubeconfig reports whether the status holds a kubeconfig.
	HasKubeconfig(mg resource.Managed) bool
}

// Fetcher fetches OIDC kubeconfigs.
type Fetcher interface {
	Fetch(ctx context.Context, t Target) (Fetched, error)
}

type external struct {
	acc            Accessor
	fetcher        Fetcher
	defaultProject string
}

// NewExternal returns the client that reconciles one resource.
func NewExternal(acc Accessor, fetcher Fetcher, defaultProject string) managed.ExternalClient {
	return &external{acc: acc, fetcher: fetcher, defaultProject: defaultProject}
}

// Observe fetches the kubeconfig and returns it for publishing. The resource
// always exists and is up to date once fetched: there is nothing to create
// or change in Cleura, and the reconciler publishes the connection details
// of every observation.
func (e *external) Observe(ctx context.Context, mg resource.Managed) (managed.ExternalObservation, error) {
	if meta.WasDeleted(mg) {
		// Nothing to clean up in Cleura; the Secret is garbage-collected.
		return managed.ExternalObservation{ResourceExists: false}, nil
	}
	t, err := e.acc.Target(mg)
	if err != nil {
		return managed.ExternalObservation{}, err
	}
	if t.ShootName == "" {
		return managed.ExternalObservation{}, errors.New("spec.forProvider.shootName is not set; if it comes from shootNameRef or shootNameSelector, the Shoot is not Ready yet")
	}
	if t.ProjectID == "" {
		t.ProjectID = e.defaultProject
	}
	if t.ProjectID == "" {
		return managed.ExternalObservation{}, errors.New("spec.forProvider.projectId is not set, and the ProviderConfig has no project_id")
	}
	f, err := e.fetcher.Fetch(ctx, t)
	if err != nil {
		return managed.ExternalObservation{}, err
	}
	e.acc.SetFetched(mg, f)
	mg.SetConditions(xpv2.Available())
	return managed.ExternalObservation{
		ResourceExists:    true,
		ResourceUpToDate:  true,
		ConnectionDetails: managed.ConnectionDetails{SecretKey: []byte(f.Kubeconfig)},
	}, nil
}

// Create, Update and Delete do nothing: Observe reports the resource as
// existing and up to date whenever the kubeconfig can be fetched, and there is
// nothing in Cleura to delete.
func (e *external) Create(context.Context, resource.Managed) (managed.ExternalCreation, error) {
	return managed.ExternalCreation{}, nil
}

func (e *external) Update(context.Context, resource.Managed) (managed.ExternalUpdate, error) {
	return managed.ExternalUpdate{}, nil
}

func (e *external) Delete(context.Context, resource.Managed) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, nil
}

func (e *external) Disconnect(context.Context) error { return nil }

// firstPassRequeue is how soon a resource is looked at again when its status
// holds no kubeconfig after a successful reconcile.
const firstPassRequeue = time.Second

// NextReconcile returns when an up-to-date resource is looked at again.
//
// On the first successful reconcile the reconciler adds its finalizer with an
// update that replaces the object, and with it the status Observe just set.
// Later reconciles keep the status, but would come only after the poll
// interval, as nothing in the spec changed. Until the status holds a
// kubeconfig, the resource is therefore looked at again right away.
func NextReconcile(acc Accessor) func(mg resource.Managed, pollInterval time.Duration) time.Duration {
	return func(mg resource.Managed, pollInterval time.Duration) time.Duration {
		if !acc.HasKubeconfig(mg) && firstPassRequeue < pollInterval {
			return firstPassRequeue
		}
		return pollInterval
	}
}

// apiFetcher fetches kubeconfigs through the Cleura API, with the same checks
// as the Terraform data source.
type apiFetcher struct {
	api *clients.API
}

func (a apiFetcher) Fetch(ctx context.Context, t Target) (Fetched, error) {
	configName, err := a.configurationName(ctx, t)
	if err != nil {
		return Fetched{}, err
	}
	t.AuthenticationConfigurationName = configName
	key, issuerURL, err := a.audience(ctx, configName, t.IssuerAlias, t.Audience)
	if err != nil {
		return Fetched{}, err
	}
	kc, err := a.api.Client.GardenerIdentityProviderGetShootOidcKubeConfigWithResponse(ctx, a.api.Cloud, a.api.Region, t.ProjectID, t.ShootName, t.IssuerAlias, key)
	if err != nil {
		return Fetched{}, errors.Wrap(err, "cannot fetch the OIDC kubeconfig")
	}
	switch {
	case kc.StatusCode() == http.StatusConflict:
		return Fetched{}, apiError("cannot fetch the OIDC kubeconfig yet: the cluster is still applying its authentication configuration, and is retried", kc.StatusCode(), kc.Body)
	case kc.StatusCode() != http.StatusOK || kc.JSON200 == nil || kc.JSON200.Kubeconfig == "":
		return Fetched{}, apiError("cannot fetch the OIDC kubeconfig", kc.StatusCode(), kc.Body)
	}
	return Fetched{Target: t, IssuerURL: issuerURL, Kubeconfig: kc.JSON200.Kubeconfig}, nil
}

// configurationName returns the authentication configuration the cluster
// uses, and checks it against the one the target names, if any.
func (a apiFetcher) configurationName(ctx context.Context, t Target) (string, error) {
	shoot, err := a.api.Client.GardenerGetShootWithResponse(ctx, a.api.Cloud, a.api.Region, t.ProjectID, t.ShootName)
	if err != nil {
		return "", errors.Wrap(err, "cannot read the cluster")
	}
	switch {
	case shoot.StatusCode() == http.StatusNotFound:
		return "", errors.Errorf("no shoot named %q in project %s", t.ShootName, t.ProjectID)
	case shoot.StatusCode() != http.StatusOK || shoot.JSON200 == nil:
		return "", apiError("cannot read the cluster", shoot.StatusCode(), shoot.Body)
	}
	name := ptr.Deref(shoot.JSON200.Kubernetes.AuthenticationConfigurationName, "")
	if name == "" {
		return "", errors.Errorf("cluster %q has no authentication configuration; set authenticationConfigurationName on the Shoot", t.ShootName)
	}
	if t.AuthenticationConfigurationName != "" && t.AuthenticationConfigurationName != name {
		return "", errors.Errorf("cluster %q uses the authentication configuration %q, not %q", t.ShootName, name, t.AuthenticationConfigurationName)
	}
	return name, nil
}

// audience returns the key the kubeconfig endpoint addresses the audience by,
// and the issuer's URL.
func (a apiFetcher) audience(ctx context.Context, configName, alias, audience string) (key, issuerURL string, err error) {
	issuers, err := a.api.Client.GardenerIdentityProviderListIssuersForAuthenticationConfigurationWithResponse(ctx, a.api.Cloud, configName)
	if err != nil {
		return "", "", errors.Wrap(err, "cannot read the authentication configuration's issuers")
	}
	if issuers.StatusCode() != http.StatusOK || issuers.JSON200 == nil {
		return "", "", apiError("cannot read the authentication configuration's issuers", issuers.StatusCode(), issuers.Body)
	}
	return audienceKey(*issuers.JSON200, configName, alias, audience)
}

// audienceKey finds the key the kubeconfig endpoint addresses an audience by,
// and the issuer's URL. When the issuer or audience is not part of the
// configuration, the error lists what is.
func audienceKey(issuers []capi.GardenerIdentityProviderIssuerReference, configName, alias, audience string) (key, url string, err error) {
	aliases := make([]string, 0, len(issuers))
	for _, iss := range issuers {
		aliases = append(aliases, iss.Alias)
		if iss.Alias != alias {
			continue
		}
		names := make([]string, 0, len(iss.Audiences))
		for _, a := range iss.Audiences {
			if a.Name == audience {
				return a.Key, iss.Url, nil
			}
			names = append(names, a.Name)
		}
		sort.Strings(names)
		return "", "", errors.Errorf("issuer %q of authentication configuration %q has no audience %q; its audiences are: %s",
			alias, configName, audience, strings.Join(names, ", "))
	}
	sort.Strings(aliases)
	return "", "", errors.Errorf("authentication configuration %q has no issuer %q; its issuers are: %s",
		configName, alias, strings.Join(aliases, ", "))
}

func apiError(msg string, status int, body []byte) error {
	return errors.Errorf("%s: API status %d: %s", msg, status, strings.TrimSpace(string(body)))
}
