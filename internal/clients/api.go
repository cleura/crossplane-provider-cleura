package clients

import (
	"context"
	"strings"

	"github.com/cleura/cleura-client-go/cleura"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/pkg/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// API is a Cleura REST API client with the location settings of the
// ProviderConfig it was built from. Hand-written controllers use it; the
// generated ones reach the API through the Terraform provider.
type API struct {
	Client *cleura.Client
	// Cloud is the Gardener region tag in API paths, such as "public".
	Cloud string
	// Region is the OpenStack region tag in API paths, such as "sto2".
	Region string
	// ProjectID is the default OpenStack project; it may be empty.
	ProjectID string
}

// NewAPI builds an API client from the managed resource's ProviderConfig. It
// applies the same defaults and requirements as the Terraform provider, so a
// ProviderConfig behaves alike for generated and hand-written kinds.
func NewAPI(ctx context.Context, kube client.Client, mg resource.Managed) (*API, error) {
	creds, err := GetCredentials(ctx, kube, mg)
	if err != nil {
		return nil, err
	}
	return newAPI(creds)
}

func newAPI(creds map[string]string) (*API, error) {
	var missing []string
	for _, k := range []string{"cloud", "region", keyUsername} {
		if creds[k] == "" {
			missing = append(missing, k)
		}
	}
	if creds["token"] == "" {
		missing = append(missing, "password (or token)")
	}
	if len(missing) > 0 {
		return nil, errors.Errorf("the ProviderConfig credentials lack %s", strings.Join(missing, ", "))
	}
	url, err := apiURL(creds)
	if err != nil {
		return nil, err
	}
	c, err := cleura.NewClientWithCredentials(url, creds[keyUsername], creds["token"])
	if err != nil {
		return nil, errors.Wrap(err, "cannot create the Cleura API client")
	}
	return &API{Client: c, Cloud: creds["cloud"], Region: creds["region"], ProjectID: creds["project_id"]}, nil
}

// apiURL returns the API URL of the credentials: url if set, otherwise the
// known URL of the cloud.
func apiURL(creds map[string]string) (string, error) {
	if u := creds["url"]; u != "" {
		return u, nil
	}
	u, err := cleura.DefaultAPIURL(creds["cloud"])
	if err != nil {
		return "", errors.Wrap(err, "cannot choose the Cleura API URL; set url in the ProviderConfig credentials")
	}
	return u, nil
}
