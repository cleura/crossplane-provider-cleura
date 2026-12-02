package openstack

import (
	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
)

// Configure configures the openstack group
func Configure(p *ujconfig.Provider) {
	p.AddResourceConfigurator("cleura_openstack_project", func(r *ujconfig.Resource) {
		r.ShortGroup = "openstack"
		r.Kind = "Project"
	})

	p.AddResourceConfigurator("cleura_openstack_user", func(r *ujconfig.Resource) {
		r.ShortGroup = "openstack"
		r.Kind = "User"
		// The write-only password exists for Terraform 1.11+, which keeps it
		// out of state. Crossplane reads the password from a Secret through
		// passwordSecretRef instead.
		delete(r.TerraformResource.Schema, "password_wo")
		delete(r.TerraformResource.Schema, "password_wo_version")
	})

	p.AddResourceConfigurator("cleura_openstack_role_assignment", func(r *ujconfig.Resource) {
		r.ShortGroup = "openstack"
		r.Kind = "RoleAssignment"
		r.References["user_id"] = ujconfig.Reference{
			TerraformName: "cleura_openstack_user",
		}
		r.References["project_id"] = ujconfig.Reference{
			TerraformName: "cleura_openstack_project",
		}
	})

	p.AddResourceConfigurator("cleura_openstack_volume_recovery_service", func(r *ujconfig.Resource) {
		r.ShortGroup = "openstack"
		r.Kind = "VolumeRecoveryService"
		// Deleting waits up to 30 minutes for the service to stop, so the
		// volume can be deleted afterwards.
		r.UseAsync = true
		r.References["project_id"] = ujconfig.Reference{
			TerraformName: "cleura_openstack_project",
		}
	})
}
