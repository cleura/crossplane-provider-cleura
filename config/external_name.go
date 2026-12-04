package config

import (
	"context"
	"strings"

	"github.com/crossplane/upjet/v2/pkg/config"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	"github.com/pkg/errors"
)

// ExternalNameConfigs contains all external name configurations for this
// provider.
var ExternalNameConfigs = map[string]config.ExternalName{
	// Import with the shoot name; the project comes from spec.forProvider.projectId
	// or the ProviderConfig: my-cluster
	"cleura_gardener_shoot": shootName(),
	// Import with the configuration name: corp-sso
	"cleura_gardener_authentication_configuration": config.NameAsIdentifier,
	// Import with the OpenStack project ID: 0b1c3e5f7a9d4b2c8e6f1a3b5c7d9e0f
	"cleura_openstack_project": config.IdentifierFromProvider,
	// Import with the OpenStack user ID: 4f6a8c0e2b4d4f6a8c0e2b4d6f8a0c2e
	"cleura_openstack_user": config.IdentifierFromProvider,
	// Import with <user_id>/<project_id>
	"cleura_openstack_role_assignment": config.IdentifierFromProvider,
	// Import with the volume ID: 6c1b3a5e-7f9d-4b2c-8e6f-1a3b5c7d9e0f
	"cleura_openstack_volume_recovery_service": config.IdentifierFromProvider,
}

// shootName uses the shoot name as the external name. The Terraform ID is
// <project_id>/<shoot_name>, so a shoot is found by name even when its
// creation outlives upjet's async operation deadline, instead of being
// created a second time.
func shootName() config.ExternalName {
	e := config.NameAsIdentifier
	e.GetIDFn = func(_ context.Context, externalName string, parameters map[string]any, setup map[string]any) (string, error) {
		projectID, _ := parameters["project_id"].(string)
		if projectID == "" {
			// setup is terraform.Setup.Map(); the provider configuration
			// built from the ProviderConfig sits under "configuration".
			configuration, _ := setup["configuration"].(terraform.ProviderConfiguration)
			projectID, _ = configuration["project_id"].(string)
		}
		if projectID == "" {
			return "", errors.New("project_id is set neither in spec.forProvider nor in the ProviderConfig")
		}
		return projectID + "/" + externalName, nil
	}
	e.GetExternalNameFn = func(tfstate map[string]any) (string, error) {
		id, ok := tfstate["id"].(string)
		if !ok || id == "" {
			return "", errors.New("cannot find id in tfstate")
		}
		_, name, ok := strings.Cut(id, "/")
		if !ok || name == "" {
			return "", errors.Errorf("id %q is not of the form <project_id>/<shoot_name>", id)
		}
		return name, nil
	}
	return e
}

// ExternalNameConfigurations applies all external name configs listed in the
// table ExternalNameConfigs and sets the version of those resources to v1beta1
// assuming they will be tested.
func ExternalNameConfigurations() config.ResourceOption {
	return func(r *config.Resource) {
		if e, ok := ExternalNameConfigs[r.Name]; ok {
			r.ExternalName = e
		}
	}
}

// ExternalNameConfigured returns the list of all resources whose external name
// is configured manually.
func ExternalNameConfigured() []string {
	l := make([]string, len(ExternalNameConfigs))
	i := 0
	for name := range ExternalNameConfigs {
		// $ is added to match the exact string since the format is regex.
		l[i] = name + "$"
		i++
	}
	return l
}
