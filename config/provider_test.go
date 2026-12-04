package config

import (
	"sort"
	"testing"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/google/go-cmp/cmp"
)

func TestProvidersServeResourcesInProcess(t *testing.T) {
	want := []string{
		"cleura_gardener_authentication_configuration",
		"cleura_gardener_shoot",
		"cleura_openstack_project",
		"cleura_openstack_role_assignment",
		"cleura_openstack_user",
		"cleura_openstack_volume_recovery_service",
	}
	for name, get := range map[string]func() *ujconfig.Provider{
		"cluster":    GetProvider,
		"namespaced": GetProviderNamespaced,
	} {
		t.Run(name, func(t *testing.T) {
			p := get()
			got := make([]string, 0, len(p.Resources))
			for n, r := range p.Resources {
				got = append(got, n)
				if !r.ShouldUseTerraformPluginFrameworkClient() {
					t.Errorf("%s is not served through the Terraform Plugin Framework client", n)
				}
			}
			sort.Strings(got)
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("resources (-want +got):\n%s", diff)
			}
		})
	}
}
