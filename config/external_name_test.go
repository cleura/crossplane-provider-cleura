package config

import (
	"context"
	"testing"

	"github.com/crossplane/upjet/v2/pkg/terraform"
)

func TestShootNameID(t *testing.T) {
	e := shootName()
	cases := map[string]struct {
		parameters    map[string]any
		configuration terraform.ProviderConfiguration
		want          string
		wantErr       bool
	}{
		"ProjectFromSpec": {
			parameters:    map[string]any{"project_id": "spec-project"},
			configuration: terraform.ProviderConfiguration{"project_id": "default-project"},
			want:          "spec-project/my-cluster",
		},
		"ProjectFromProviderConfig": {
			parameters:    map[string]any{},
			configuration: terraform.ProviderConfiguration{"project_id": "default-project"},
			want:          "default-project/my-cluster",
		},
		"NoProject": {
			parameters:    map[string]any{},
			configuration: terraform.ProviderConfiguration{},
			wantErr:       true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// Upjet passes the whole setup, as Setup.Map() renders it.
			setup := terraform.Setup{Configuration: tc.configuration}.Map()
			got, err := e.GetIDFn(context.Background(), "my-cluster", tc.parameters, setup)
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetIDFn() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("GetIDFn() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShootNameExternalName(t *testing.T) {
	e := shootName()
	cases := map[string]struct {
		tfstate map[string]any
		want    string
		wantErr bool
	}{
		"FromID":        {tfstate: map[string]any{"id": "project/my-cluster"}, want: "my-cluster"},
		"MissingID":     {tfstate: map[string]any{}, wantErr: true},
		"MalformedID":   {tfstate: map[string]any{"id": "my-cluster"}, wantErr: true},
		"EmptyNamePart": {tfstate: map[string]any{"id": "project/"}, wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := e.GetExternalNameFn(tc.tfstate)
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetExternalNameFn() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("GetExternalNameFn() = %q, want %q", got, tc.want)
			}
		})
	}
}
