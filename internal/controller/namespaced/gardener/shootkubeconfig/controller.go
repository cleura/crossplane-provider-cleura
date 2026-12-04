// Package shootkubeconfig reconciles namespaced ShootKubeconfigs. It is
// hand-written; the logic is shared with the cluster-scoped kind in
// internal/shootkubeconfig.
package shootkubeconfig

import (
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	tjcontroller "github.com/crossplane/upjet/v2/pkg/controller"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/cleura/crossplane-provider-cleura/apis/namespaced/gardener/v1alpha1"
	"github.com/cleura/crossplane-provider-cleura/internal/handwritten"
	"github.com/cleura/crossplane-provider-cleura/internal/shootkubeconfig"
)

var kind = shootkubeconfig.Kind{
	Kind: handwritten.Kind{
		GVK:    v1alpha1.ShootKubeconfig_GroupVersionKind,
		Object: &v1alpha1.ShootKubeconfig{},
		List:   &v1alpha1.ShootKubeconfigList{},
	},
	Accessor: accessor{},
}

// Setup adds a controller that reconciles ShootKubeconfig managed resources.
func Setup(mgr ctrl.Manager, o tjcontroller.Options) error {
	return shootkubeconfig.Setup(mgr, o, kind)
}

// SetupGated adds the controller once the ShootKubeconfig CRD is installed.
func SetupGated(mgr ctrl.Manager, o tjcontroller.Options) error {
	return shootkubeconfig.SetupGated(mgr, o, kind)
}

type accessor struct{}

func get(mg resource.Managed) (*v1alpha1.ShootKubeconfig, error) {
	cr, ok := mg.(*v1alpha1.ShootKubeconfig)
	if !ok {
		return nil, errors.Errorf("managed resource is a %T, not a ShootKubeconfig", mg)
	}
	return cr, nil
}

func (accessor) Spec(mg resource.Managed) (shootkubeconfig.Spec, error) {
	cr, err := get(mg)
	if err != nil {
		return shootkubeconfig.Spec{}, err
	}
	p := cr.Spec.ForProvider
	return shootkubeconfig.Spec{
		Target: shootkubeconfig.Target{
			ShootName:         ptr.Deref(p.ShootName, ""),
			ProjectID:         ptr.Deref(p.ProjectID, ""),
			ExpirationSeconds: ptr.Deref(p.ExpirationSeconds, 0),
		},
		RenewBefore: time.Duration(ptr.Deref(p.RenewBeforeExpirySeconds, 0)) * time.Second,
	}, nil
}

func (accessor) Issued(mg resource.Managed) (*shootkubeconfig.Issued, error) {
	cr, err := get(mg)
	if err != nil {
		return nil, err
	}
	o := cr.Status.AtProvider
	if o.ExpiresAt == nil {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339, *o.ExpiresAt)
	if err != nil {
		return nil, errors.Wrap(err, "cannot parse status.atProvider.expiresAt")
	}
	return &shootkubeconfig.Issued{
		Target: shootkubeconfig.Target{
			ShootName:         ptr.Deref(o.ShootName, ""),
			ProjectID:         ptr.Deref(o.ProjectID, ""),
			ExpirationSeconds: ptr.Deref(o.ExpirationSeconds, 0),
		},
		ExpiresAt: at,
	}, nil
}

func (accessor) SetIssued(mg resource.Managed, i shootkubeconfig.Issued) {
	cr, err := get(mg)
	if err != nil {
		return
	}
	cr.Status.AtProvider = v1alpha1.ShootKubeconfigObservation{
		ID:                ptr.To(i.ProjectID + "/" + i.ShootName),
		ShootName:         ptr.To(i.ShootName),
		ProjectID:         ptr.To(i.ProjectID),
		ExpirationSeconds: ptr.To(i.ExpirationSeconds),
		ExpiresAt:         ptr.To(i.ExpiresAt.UTC().Format(time.RFC3339)),
	}
}

func (accessor) SecretRef(mg resource.Managed) *types.NamespacedName {
	ref := mg.(resource.LocalConnectionSecretWriterTo).GetWriteConnectionSecretToReference()
	if ref == nil {
		return nil
	}
	return &types.NamespacedName{Namespace: mg.GetNamespace(), Name: ref.Name}
}
