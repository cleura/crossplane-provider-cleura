package shootkubeconfig

import (
	"context"
	"net/http"
	"time"

	capi "github.com/cleura/cleura-client-go/api"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/util/sets"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cleura/crossplane-provider-cleura/internal/clients"
	"github.com/cleura/crossplane-provider-cleura/internal/handwritten"
)

// Kind describes one scope's ShootKubeconfig API types.
type Kind struct {
	handwritten.Kind
	Accessor Accessor
}

func (k Kind) options(mgr ctrl.Manager) handwritten.Options {
	return handwritten.Options{
		Connector:          &connector{kube: mgr.GetClient(), acc: k.Accessor},
		Reconciler:         []managed.ReconcilerOption{managed.WithPollIntervalHook(NextReconcile(k.Accessor, time.Now))},
		ManagementPolicies: managed.WithReconcilerSupportedManagementPolicies(supportedManagementPolicies()),
	}
}

// Setup adds a controller that reconciles the kind's managed resources.
func Setup(mgr ctrl.Manager, o tjcontroller.Options, k Kind) error {
	return handwritten.Setup(mgr, o, k.Kind, k.options(mgr))
}

// SetupGated adds the controller once the kind's CRD is installed.
func SetupGated(mgr ctrl.Manager, o tjcontroller.Options, k Kind) error {
	return handwritten.SetupGated(mgr, o, k.Kind, k.options(mgr))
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
