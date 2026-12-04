package clients

import (
	"context"
	"encoding/json"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/upjet/v2/pkg/terraform"

	clusterv1beta1 "github.com/cleura/crossplane-provider-cleura/apis/cluster/v1beta1"
	namespacedv1beta1 "github.com/cleura/crossplane-provider-cleura/apis/namespaced/v1beta1"
)

const (
	// error messages
	errNoProviderConfig     = "no providerConfigRef provided"
	errGetProviderConfig    = "cannot get referenced ProviderConfig"
	errTrackUsage           = "cannot track ProviderConfig usage"
	errExtractCredentials   = "cannot extract credentials"
	errUnmarshalCredentials = "cannot unmarshal cleura credentials as JSON"
)

// keyUsername is the credentials key of the Cleura username.
const keyUsername = "username"

// credentialKeys are the keys of the ProviderConfig credentials JSON that are
// passed to the Terraform provider configuration attribute of the same name;
// keys that are absent or empty stay unset. The credentials may hold a
// password instead of a token: the provider then logs in itself, and passes
// the resulting token (see withToken).
var credentialKeys = []string{"cloud", "region", "url", "project_id", keyUsername, "token"}

// TerraformSetupBuilder builds Terraform a terraform.SetupFn function which
// returns Terraform provider setup configuration
func TerraformSetupBuilder(version, providerSource, providerVersion string, frameworkProvider fwprovider.Provider) terraform.SetupFn {
	return func(ctx context.Context, client client.Client, mg resource.Managed) (terraform.Setup, error) {
		ps := terraform.Setup{
			Version: version,
			Requirement: terraform.ProviderRequirement{
				Source:  providerSource,
				Version: providerVersion,
			},
			FrameworkProvider: frameworkProvider,
		}

		creds, err := GetCredentials(ctx, client, mg)
		if err != nil {
			return terraform.Setup{}, err
		}

		// Set credentials in Terraform provider configuration. The provider's
		// last-resort fallback to the cleura CLI is for workstations; in the
		// controller every setting comes from the ProviderConfig.
		ps.Configuration = map[string]any{
			"use_cli": false,
		}
		for _, k := range credentialKeys {
			if v := creds[k]; v != "" {
				ps.Configuration[k] = v
			}
		}
		return ps, nil
	}
}

// GetCredentials returns the settings in the credentials of the managed
// resource's ProviderConfig, keyed as in credentialKeys, and records that the
// resource uses the ProviderConfig.
func GetCredentials(ctx context.Context, kube client.Client, mg resource.Managed) (map[string]string, error) {
	pcSpec, err := resolveProviderConfig(ctx, kube, mg)
	if err != nil {
		return nil, errors.Wrap(err, "cannot resolve provider config")
	}
	data, err := resource.CommonCredentialExtractor(ctx, pcSpec.Credentials.Source, kube, pcSpec.Credentials.CommonCredentialSelectors)
	if err != nil {
		return nil, errors.Wrap(err, errExtractCredentials)
	}
	creds := map[string]string{}
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, errors.Wrap(err, errUnmarshalCredentials)
	}
	return withToken(ctx, tokens, creds)
}

// withToken replaces a password in the credentials with a token: the one the
// provider holds for the user while the API accepts it, or a new one from a
// login. A password takes precedence over a token. Credentials without a
// password are returned as they are.
func withToken(ctx context.Context, src *tokenSource, creds map[string]string) (map[string]string, error) {
	password := creds["password"]
	if password == "" {
		return creds, nil
	}
	delete(creds, "password")
	if creds[keyUsername] == "" {
		return nil, errors.New("the ProviderConfig credentials hold a password but no username")
	}
	url, err := apiURL(creds)
	if err != nil {
		return nil, err
	}
	token, err := src.Token(ctx, url, creds[keyUsername], password)
	if err != nil {
		return nil, err
	}
	creds["token"] = token
	return creds, nil
}

func toSharedPCSpec(pc *clusterv1beta1.ProviderConfig) (*namespacedv1beta1.ProviderConfigSpec, error) {
	if pc == nil {
		return nil, nil
	}
	data, err := json.Marshal(pc.Spec)
	if err != nil {
		return nil, err
	}

	var mSpec namespacedv1beta1.ProviderConfigSpec
	err = json.Unmarshal(data, &mSpec)
	return &mSpec, err
}

func resolveProviderConfig(ctx context.Context, crClient client.Client, mg resource.Managed) (*namespacedv1beta1.ProviderConfigSpec, error) {
	switch managed := mg.(type) {
	case resource.LegacyManaged: //nolint:staticcheck // still handling cluster-scoped behavior
		return resolveLegacy(ctx, crClient, managed)
	case resource.ModernManaged:
		return resolveModern(ctx, crClient, managed)
	default:
		return nil, errors.New("resource is not a managed resource")
	}
}

func resolveLegacy(ctx context.Context, client client.Client, mg resource.LegacyManaged) (*namespacedv1beta1.ProviderConfigSpec, error) { //nolint:staticcheck // still handling cluster-scoped behavior
	configRef := mg.GetProviderConfigReference()
	if configRef == nil {
		return nil, errors.New(errNoProviderConfig)
	}
	pc := &clusterv1beta1.ProviderConfig{}
	if err := client.Get(ctx, types.NamespacedName{Name: configRef.Name}, pc); err != nil {
		return nil, errors.Wrap(err, errGetProviderConfig)
	}

	t := resource.NewLegacyProviderConfigUsageTracker(client, &clusterv1beta1.ProviderConfigUsage{})
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}

	return toSharedPCSpec(pc)
}

func resolveModern(ctx context.Context, crClient client.Client, mg resource.ModernManaged) (*namespacedv1beta1.ProviderConfigSpec, error) {
	configRef := mg.GetProviderConfigReference()
	if configRef == nil {
		return nil, errors.New(errNoProviderConfig)
	}

	pcRuntimeObj, err := crClient.Scheme().New(namespacedv1beta1.SchemeGroupVersion.WithKind(configRef.Kind))
	if err != nil {
		return nil, errors.Wrap(err, "unknown GVK for ProviderConfig")
	}
	pcObj, ok := pcRuntimeObj.(client.Object)
	if !ok {
		// This indicates a programming error, types are not properly generated
		return nil, errors.New(" is not an Object")
	}

	// Namespace will be ignored if the PC is a cluster-scoped type
	if err := crClient.Get(ctx, types.NamespacedName{Name: configRef.Name, Namespace: mg.GetNamespace()}, pcObj); err != nil {
		return nil, errors.Wrap(err, errGetProviderConfig)
	}

	var pcSpec namespacedv1beta1.ProviderConfigSpec
	pcu := &namespacedv1beta1.ProviderConfigUsage{}
	switch pc := pcObj.(type) {
	case *namespacedv1beta1.ProviderConfig:
		pcSpec = pc.Spec
		if pcSpec.Credentials.SecretRef != nil {
			pcSpec.Credentials.SecretRef.Namespace = mg.GetNamespace()
		}
	case *namespacedv1beta1.ClusterProviderConfig:
		pcSpec = pc.Spec
	default:
		return nil, errors.New("unknown provider config type")
	}
	t := resource.NewProviderConfigUsageTracker(crClient, pcu)
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}
	return &pcSpec, nil
}
