package clients

import (
	"strings"
	"testing"

	capi "github.com/cleura/cleura-client-go/api"
)

func TestNewAPI(t *testing.T) {
	full := map[string]string{"cloud": "public", "region": "sto2", keyUsername: "u", "token": "t", "project_id": "p"}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for key, val := range full {
			m[key] = val
		}
		m[k] = v
		return m
	}
	cases := map[string]struct {
		creds   map[string]string
		wantErr string
		wantURL string
	}{
		"DefaultURLForPublicCloud": {creds: full, wantURL: "https://rest.cleura.cloud/"},
		"ExplicitURL":              {creds: with("url", "https://example.test"), wantURL: "https://example.test/"},
		"PrivateCloudWithoutURL":   {creds: with("cloud", "private"), wantErr: "set url"},
		"MissingToken":             {creds: with("token", ""), wantErr: "lack password (or token)"},
		"MissingRegion":            {creds: with("region", ""), wantErr: "lack region"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := newAPI(tc.creds)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("newAPI() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("newAPI() error = %v", err)
			}
			if server := got.Client.ClientInterface.(*capi.Client).Server; server != tc.wantURL {
				t.Errorf("server = %q, want %q", server, tc.wantURL)
			}
			if got.Cloud != tc.creds["cloud"] || got.Region != "sto2" || got.ProjectID != "p" {
				t.Errorf("newAPI() = %+v, want the location settings of the credentials", got)
			}
		})
	}
}
