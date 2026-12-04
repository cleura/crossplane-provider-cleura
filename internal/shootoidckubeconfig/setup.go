package shootoidckubeconfig

import (
	"context"

	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/cleura/crossplane-provider-cleura/internal/clients"
	"github.com/cleura/crossplane-provider-cleura/internal/handwritten"
)

// Kind describes one scope's ShootOIDCKubeconfig API types.
type Kind struct {
	handwritten.Kind
	Accessor Accessor
}

// options leave the management policies at crossplane-runtime's defaults:
// every combination makes sense, Observe alone included, because Observe is
// all this kind does.
func (k Kind) options(mgr ctrl.Manager) handwritten.Options {
	return handwritten.Options{
		Connector:  &connector{kube: mgr.GetClient(), acc: k.Accessor},
		Reconciler: []managed.ReconcilerOption{managed.WithPollIntervalHook(NextReconcile(k.Accessor))},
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

type connector struct {
	kube client.Client
	acc  Accessor
}

func (c *connector) Connect(ctx context.Context, mg resource.Managed) (managed.ExternalClient, error) {
	api, err := clients.NewAPI(ctx, c.kube, mg)
	if err != nil {
		return nil, err
	}
	return NewExternal(c.acc, apiFetcher{api: api}, api.ProjectID), nil
}
