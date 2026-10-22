package config

import (
	// Note(turkenh): we are importing this to embed provider schema document
	_ "embed"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"

	cleura "github.com/cleura/terraform-provider-cleura/provider"

	"github.com/cleura/crossplane-provider-cleura/config/gardener"
	"github.com/cleura/crossplane-provider-cleura/config/openstack"
	"github.com/cleura/crossplane-provider-cleura/internal/version"
)

const (
	resourcePrefix = "cleura"
	modulePath     = "github.com/cleura/crossplane-provider-cleura"
)

//go:embed schema.json
var providerSchema string

//go:embed provider-metadata.yaml
var providerMetadata string

// GetProvider returns provider configuration
func GetProvider() *ujconfig.Provider {
	pc := ujconfig.NewProvider([]byte(providerSchema), resourcePrefix, modulePath, []byte(providerMetadata),
		ujconfig.WithRootGroup("cleura.crossplane.io"),
		withTerraformPluginFramework(),
		ujconfig.WithFeaturesPackage("internal/features"),
		ujconfig.WithDefaultResourceOptions(
			ExternalNameConfigurations(),
		))

	for _, configure := range []func(provider *ujconfig.Provider){
		// add custom config functions
		gardener.Configure,
		openstack.Configure,
	} {
		configure(pc)
	}

	pc.ConfigureResources()
	return pc
}

// GetProviderNamespaced returns the namespaced provider configuration
func GetProviderNamespaced() *ujconfig.Provider {
	pc := ujconfig.NewProvider([]byte(providerSchema), resourcePrefix, modulePath, []byte(providerMetadata),
		ujconfig.WithRootGroup("cleura.m.crossplane.io"),
		withTerraformPluginFramework(),
		ujconfig.WithFeaturesPackage("internal/features"),
		ujconfig.WithDefaultResourceOptions(
			ExternalNameConfigurations(),
		),
		ujconfig.WithExampleManifestConfiguration(ujconfig.ExampleManifestConfiguration{
			ManagedResourceNamespace: "crossplane-system",
		}))

	for _, configure := range []func(provider *ujconfig.Provider){
		// add custom config functions
		gardener.Configure,
		openstack.Configure,
	} {
		configure(pc)
	}

	pc.ConfigureResources()
	return pc
}

// withTerraformPluginFramework serves every configured resource in-process
// through the Cleura provider, which is built on the Terraform Plugin
// Framework. The CLI-based include list must stay empty: upjet refuses a
// resource that appears in more than one include list, and its default
// includes everything.
func withTerraformPluginFramework() ujconfig.ProviderOption {
	return func(p *ujconfig.Provider) {
		ujconfig.WithIncludeList(nil)(p)
		ujconfig.WithTerraformPluginFrameworkIncludeList(ExternalNameConfigured())(p)
		ujconfig.WithTerraformPluginFrameworkProvider(cleura.New(version.Version)())(p)
	}
}
