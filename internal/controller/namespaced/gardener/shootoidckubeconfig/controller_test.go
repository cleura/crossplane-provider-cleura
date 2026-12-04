package shootoidckubeconfig

import (
	"testing"

	"k8s.io/utils/ptr"

	"github.com/cleura/crossplane-provider-cleura/apis/namespaced/gardener/v1alpha1"
	"github.com/cleura/crossplane-provider-cleura/internal/shootoidckubeconfig"
)

func TestAccessor(t *testing.T) {
	cr := &v1alpha1.ShootOIDCKubeconfig{}
	cr.Spec.ForProvider = v1alpha1.ShootOIDCKubeconfigParameters{
		ShootName:                       ptr.To("my-cluster"),
		IssuerAlias:                     "corp",
		Audience:                        "kubernetes",
		AuthenticationConfigurationName: ptr.To("corp-sso"),
	}
	got, err := accessor{}.Target(cr)
	if err != nil {
		t.Fatal(err)
	}
	want := shootoidckubeconfig.Target{ShootName: "my-cluster", IssuerAlias: "corp", Audience: "kubernetes", AuthenticationConfigurationName: "corp-sso"}
	if got != want {
		t.Errorf("Target() = %+v, want %+v; an empty projectId is left to the ProviderConfig", got, want)
	}

	if (accessor{}).HasKubeconfig(cr) {
		t.Error("HasKubeconfig() = true before anything was fetched")
	}
	want.ProjectID = "p1"
	accessor{}.SetFetched(cr, shootoidckubeconfig.Fetched{Target: want, IssuerURL: "https://issuer", Kubeconfig: "apiVersion: v1"})
	o := cr.Status.AtProvider
	if ptr.Deref(o.ID, "") != "p1/my-cluster/corp/kubernetes" || ptr.Deref(o.Kubeconfig, "") != "apiVersion: v1" ||
		ptr.Deref(o.IssuerURL, "") != "https://issuer" || ptr.Deref(o.AuthenticationConfigurationName, "") != "corp-sso" || ptr.Deref(o.ProjectID, "") != "p1" {
		t.Errorf("status.atProvider = %+v, want the fetched kubeconfig and what it was fetched for", o)
	}
	if !(accessor{}).HasKubeconfig(cr) {
		t.Error("HasKubeconfig() = false after a fetch")
	}
}
