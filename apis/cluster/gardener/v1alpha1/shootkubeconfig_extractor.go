package v1alpha1

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reference"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
)

// ShootNameIfReady extracts a Shoot's name, its external name, once the
// Shoot is Ready. Until then the reference stays unresolved, so a
// ShootKubeconfig created together with its cluster waits for it instead of
// failing against the API.
func ShootNameIfReady() reference.ExtractValueFn {
	return func(mg resource.Managed) string {
		if mg.GetCondition(v2.TypeReady).Status != corev1.ConditionTrue {
			return ""
		}
		return meta.GetExternalName(mg)
	}
}
