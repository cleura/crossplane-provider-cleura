package gardener

import (
	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

// Configure configures the gardener group
func Configure(p *ujconfig.Provider) {
	p.AddResourceConfigurator("cleura_gardener_shoot", func(r *ujconfig.Resource) {
		r.ShortGroup = "gardener"
		r.Kind = "Shoot"
		// Creating or deleting a shoot takes many minutes; run them in the
		// background instead of blocking a reconcile worker.
		r.UseAsync = true
		r.References["project_id"] = ujconfig.Reference{
			TerraformName: "cleura_openstack_project",
		}
	})
}
