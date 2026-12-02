package shootkubeconfig

import (
	"context"
	"net/http"
	"time"

	capi "github.com/cleura/cleura-client-go/api"
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	xpfeature "github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/statemetrics"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/sets"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cleura/crossplane-provider-cleura/internal/clients"
	"github.com/cleura/crossplane-provider-cleura/internal/features"
)

// Kind describes one scope's ShootKubeconfig API types.
type Kind struct {
	GVK      schema.GroupVersionKind
	Object   client.Object
	List     resource.ManagedList
	Accessor Accessor
}

// Setup adds a controller that reconciles the kind's managed resources.
func Setup(mgr ctrl.Manager, o tjcontroller.Options, k Kind) error {
	name := managed.ControllerName(k.GVK.String())
	opts := []managed.ReconcilerOption{
		managed.WithExternalConnector(&connector{kube: mgr.GetClient(), acc: k.Accessor}),
		managed.WithLogger(o.Logger.WithValues("controller", name)),
		// As in the generated controllers: crossplane-runtime's recorder
		// still takes the old events API.
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorderFor(name))), //nolint:staticcheck // see above
		// The external name has no meaning here: nothing in Cleura can be
		// looked up by it.
		managed.WithInitializers(),
		managed.WithPollInterval(o.PollInterval),
		managed.WithPollIntervalHook(NextReconcile(k.Accessor, time.Now)),
	}
	if o.Features.Enabled(features.EnableBetaManagementPolicies) {
		opts = append(opts,
			managed.WithManagementPolicies(),
			managed.WithReconcilerSupportedManagementPolicies(supportedManagementPolicies()))
	}
	if o.MetricOptions != nil {
		opts = append(opts, managed.WithMetricRecorder(o.MetricOptions.MRMetrics))
	}
	if o.MetricOptions != nil && o.MetricOptions.MRStateMetrics != nil {
		r := statemetrics.NewMRStateRecorder(mgr.GetClient(), o.Logger, o.MetricOptions.MRStateMetrics, k.List, o.MetricOptions.PollStateMetricInterval)
		if err := mgr.Add(r); err != nil {
			return errors.Wrapf(err, "cannot register MR state metrics recorder for %s", k.GVK.Kind)
		}
	}
	if o.Features.Enabled(xpfeature.EnableAlphaChangeLogs) {
		opts = append(opts, managed.WithChangeLogger(o.ChangeLogOptions.ChangeLogger))
	}

	r := managed.NewReconciler(mgr, resource.ManagedKind(k.GVK), opts...)
	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(k.Object).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

// SetupGated adds the controller once the kind's CRD is installed.
func SetupGated(mgr ctrl.Manager, o tjcontroller.Options, k Kind) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o, k); err != nil {
			mgr.GetLogger().Error(err, "unable to setup reconciler", "gvk", k.GVK.String())
		}
	}, k.GVK)
	return nil
}

// supportedManagementPolicies are the policies that make sense for a
// credential: Observe alone would only watch a kubeconfig nobody issues, and
// without Create none is ever issued. Without Update, the first kubeconfig is
// never renewed.
func supportedManagementPolicies() []sets.Set[xpv2.ManagementAction] {
	var policies []sets.Set[xpv2.ManagementAction]
	for _, base := range [][]xpv2.ManagementAction{
		{xpv2.ManagementActionObserve, xpv2.ManagementActionCreate},
		{xpv2.ManagementActionObserve, xpv2.ManagementActionCreate, xpv2.ManagementActionDelete},
		{xpv2.ManagementActionObserve, xpv2.ManagementActionCreate, xpv2.ManagementActionUpdate},
		{xpv2.ManagementActionObserve, xpv2.ManagementActionCreate, xpv2.ManagementActionUpdate, xpv2.ManagementActionDelete},
	} {
		policies = append(policies,
			sets.New(base...),
			sets.New(append(base, xpv2.ManagementActionLateInitialize)...))
	}
	return append(policies, sets.New(xpv2.ManagementActionAll), sets.New[xpv2.ManagementAction]())
}

type connector struct {
	kube client.Client
	acc  Accessor
}

func (c *connector) Connect(ctx context.Context, mg resource.Managed) (managed.ExternalClient, error) {
	api, err := clients.NewAPI(ctx, c.kube, mg)
	if err != nil {
		return nil, err
	}
	return NewExternal(c.kube, c.acc, apiIssuer{api: api}, api.ProjectID, time.Now), nil
}

// apiIssuer issues kubeconfigs through the Cleura API.
type apiIssuer struct {
	api *clients.API
}

func (i apiIssuer) Issue(ctx context.Context, t Target) ([]byte, time.Time, error) {
	resp, err := i.api.Client.GardenerCreateShootAdminKubeConfigV3WithResponse(ctx, i.api.Cloud, i.api.Region, t.ProjectID, t.ShootName,
		capi.GardenerCreateShootAdminKubeConfigV3JSONRequestBody{ExpirationSeconds: int(t.ExpirationSeconds)})
	if err != nil {
		return nil, time.Time{}, errors.Wrap(err, "cannot issue a kubeconfig")
	}
	if resp.StatusCode() != http.StatusCreated && resp.StatusCode() != http.StatusOK {
		return nil, time.Time{}, issueErrorDetail(resp.StatusCode(), t, string(resp.Body))
	}
	if resp.JSON201 == nil || resp.JSON201.Kubeconfig == "" {
		return nil, time.Time{}, errors.New("cannot issue a kubeconfig: the API returned none")
	}
	return []byte(resp.JSON201.Kubeconfig), resp.JSON201.ExpiresAt, nil
}
