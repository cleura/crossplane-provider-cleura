package shootkubeconfig

import (
	"testing"

	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"k8s.io/apimachinery/pkg/types"

	"github.com/cleura/crossplane-provider-cleura/apis/cluster/gardener/v1alpha1"
)

// The shared logic is tested with the namespaced kind; the cluster-scoped
// accessor differs only in where the connection Secret lives.
func TestSecretRefUsesTheReferencedNamespace(t *testing.T) {
	cr := &v1alpha1.ShootKubeconfig{}
	if got := (accessor{}).SecretRef(cr); got != nil {
		t.Errorf("SecretRef() = %v, want nil without writeConnectionSecretToRef", got)
	}
	cr.Spec.WriteConnectionSecretToReference = &v2.SecretReference{Name: "kc", Namespace: "crossplane-system"}
	want := types.NamespacedName{Namespace: "crossplane-system", Name: "kc"}
	if got := (accessor{}).SecretRef(cr); got == nil || *got != want {
		t.Errorf("SecretRef() = %v, want %v", got, want)
	}
}
