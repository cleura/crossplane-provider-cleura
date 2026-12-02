// Package shootoidckubeconfig reconciles namespaced ShootOIDCKubeconfigs. It
// is hand-written; the logic is shared with the cluster-scoped kind in
// internal/shootoidckubeconfig.
package shootoidckubeconfig

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	"github.com/pkg/errors"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/cleura/crossplane-provider-cleura/apis/namespaced/gardener/v1alpha1"
	"github.com/cleura/crossplane-provider-cleura/internal/handwritten"
	"github.com/cleura/crossplane-provider-cleura/internal/shootoidckubeconfig"
)

var kind = shootoidckubeconfig.Kind{
	Kind: handwritten.Kind{
		GVK:    v1alpha1.ShootOIDCKubeconfig_GroupVersionKind,
		Object: &v1alpha1.ShootOIDCKubeconfig{},
		List:   &v1alpha1.ShootOIDCKubeconfigList{},
	},
	Accessor: accessor{},
}

// Setup adds a controller that reconciles ShootOIDCKubeconfig managed resources.
func Setup(mgr ctrl.Manager, o tjcontroller.Options) error {
	return shootoidckubeconfig.Setup(mgr, o, kind)
}

// SetupGated adds the controller once the ShootOIDCKubeconfig CRD is installed.
func SetupGated(mgr ctrl.Manager, o tjcontroller.Options) error {
	return shootoidckubeconfig.SetupGated(mgr, o, kind)
}

type accessor struct{}

func get(mg resource.Managed) (*v1alpha1.ShootOIDCKubeconfig, error) {
	cr, ok := mg.(*v1alpha1.ShootOIDCKubeconfig)
	if !ok {
		return nil, errors.Errorf("managed resource is a %T, not a ShootOIDCKubeconfig", mg)
	}
	return cr, nil
}

func (accessor) Target(mg resource.Managed) (shootoidckubeconfig.Target, error) {
	cr, err := get(mg)
	if err != nil {
		return shootoidckubeconfig.Target{}, err
	}
	p := cr.Spec.ForProvider
	return shootoidckubeconfig.Target{
		ShootName:                       ptr.Deref(p.ShootName, ""),
		ProjectID:                       ptr.Deref(p.ProjectID, ""),
		IssuerAlias:                     p.IssuerAlias,
		Audience:                        p.Audience,
		AuthenticationConfigurationName: ptr.Deref(p.AuthenticationConfigurationName, ""),
	}, nil
}

func (accessor) SetFetched(mg resource.Managed, f shootoidckubeconfig.Fetched) {
	cr, err := get(mg)
	if err != nil {
		return
	}
	cr.Status.AtProvider = v1alpha1.ShootOIDCKubeconfigObservation{
		ID:                              ptr.To(f.ProjectID + "/" + f.ShootName + "/" + f.IssuerAlias + "/" + f.Audience),
		ProjectID:                       ptr.To(f.ProjectID),
		AuthenticationConfigurationName: ptr.To(f.AuthenticationConfigurationName),
		IssuerURL:                       ptr.To(f.IssuerURL),
		Kubeconfig:                      ptr.To(f.Kubeconfig),
	}
}

func (accessor) HasKubeconfig(mg resource.Managed) bool {
	cr, err := get(mg)
	return err == nil && ptr.Deref(cr.Status.AtProvider.Kubeconfig, "") != ""
}
