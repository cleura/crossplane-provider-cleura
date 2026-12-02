package v1alpha1

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/reference"
)

// NameIfReady extracts an AuthenticationConfiguration's name, its external
// name, once it is Ready. A ShootOIDCKubeconfig created together with its
// configuration then waits for it.
func NameIfReady() reference.ExtractValueFn {
	// The same rule as for shoots: the external name, once Ready.
	return ShootNameIfReady()
}
