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
		r.References["authentication_configuration_name"] = ujconfig.Reference{
			TerraformName: "cleura_gardener_authentication_configuration",
		}
	})

	p.AddResourceConfigurator("cleura_gardener_authentication_configuration", func(r *ujconfig.Resource) {
		r.ShortGroup = "gardener"
		r.Kind = "AuthenticationConfiguration"
		// The scraper takes these two from prose bullets in the Terraform
		// docs' introduction, cut off mid-sentence. certificate_authority
		// falls back to its schema description; issuers has none in the
		// CRD, so it gets the schema's text here.
		delete(r.MetaResource.ArgumentDocs, "certificate_authority")
		r.MetaResource.ArgumentDocs["issuers"] = "The identity providers, keyed by alias: 3 to 32 lowercase " +
			"letters, digits and hyphens. The alias is part of the user and group names a cluster sees " +
			"(oidc:<alias>:) and selects the issuer when fetching a kubeconfig."
	})
}
