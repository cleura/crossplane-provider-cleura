package openstack

import (
	"encoding/json"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/fieldpath"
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
		// Upjet drops the sentences of the password docs that mention
		// Terraform, and splits one at the dot of "1.11", which leaves a
		// fragment that recommends password_wo, which the CRD does not have.
		// The scraped doc is dropped, and the schema's description replaced.
		delete(r.MetaResource.ArgumentDocs, "password")
		r.TerraformResource.Schema["password"].Description = "Password for the user, 8 to 1024 characters. " +
			"Changing it updates the password in place. The API accepts letters, numbers, space and " +
			"these special characters: @ # ! £ & ? < > ; : . - [ ] ( ) { } + % \" ' = ^ * $. " +
			"It does not accept /, so a password from openssl rand -base64 is rejected; use openssl rand -hex instead."
		usePassword(r)
	})

	p.AddResourceConfigurator("cleura_openstack_role_assignment", func(r *ujconfig.Resource) {
		r.ShortGroup = "openstack"
		r.Kind = "RoleAssignment"
		// Its example creates a user, with the same password_wo.
		usePassword(r)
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
		// The scraper takes immutable from a prose bullet in the Terraform
		// docs' introduction, cut off mid-sentence; the schema description
		// is used instead.
		delete(r.MetaResource.ArgumentDocs, "immutable")
		r.References["project_id"] = ujconfig.Reference{
			TerraformName: "cleura_openstack_project",
		}
	})
}

// usePassword rewrites the resource's scraped examples, and the users they
// depend on, to set password instead of password_wo and password_wo_version,
// which the CRD does not have. The example generator turns password into
// passwordSecretRef.
func usePassword(r *ujconfig.Resource) {
	for i := range r.MetaResource.Examples {
		e := &r.MetaResource.Examples[i]
		if r.Name == "cleura_openstack_user" {
			if m, ok := withPassword(e.Manifest); ok {
				e.Manifest = m
				var params map[string]any
				if err := json.Unmarshal([]byte(m), &params); err == nil {
					e.Paved = *fieldpath.Pave(params)
				}
			}
		}
		for k, dep := range e.Dependencies {
			if !strings.HasPrefix(k, "cleura_openstack_user.") {
				continue
			}
			if m, ok := withPassword(dep); ok {
				e.Dependencies[k] = m
			}
		}
	}
}

// withPassword rewrites one example manifest. It reports false for a
// manifest without password_wo, or one it cannot parse.
func withPassword(manifest string) (string, bool) {
	m := map[string]any{}
	if err := json.Unmarshal([]byte(manifest), &m); err != nil {
		return "", false
	}
	v, ok := m["password_wo"]
	if !ok {
		return "", false
	}
	m["password"] = v
	delete(m, "password_wo")
	delete(m, "password_wo_version")
	out, err := json.Marshal(m)
	if err != nil {
		return "", false
	}
	return string(out), true
}
