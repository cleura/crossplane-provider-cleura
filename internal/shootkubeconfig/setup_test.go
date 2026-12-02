package shootkubeconfig

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cleura/cleura-client-go/cleura"

	"github.com/cleura/crossplane-provider-cleura/internal/clients"
)

func TestAPIIssuer(t *testing.T) {
	expires := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	target := Target{ShootName: "my-cluster", ProjectID: "p1", ExpirationSeconds: 3600}
	cases := map[string]struct {
		status  int
		body    string
		wantErr string
	}{
		"Issued": {
			status: http.StatusCreated,
			body:   `{"kubeconfig":"apiVersion: v1","expires_at":"2026-12-03T10:00:00Z"}`,
		},
		"ShootNotFound": {
			status:  http.StatusNotFound,
			body:    `{"message":"not found"}`,
			wantErr: `no shoot named "my-cluster" in project p1`,
		},
		"EmptyKubeconfig": {
			status:  http.StatusCreated,
			body:    `{"kubeconfig":"","expires_at":"2026-12-03T10:00:00Z"}`,
			wantErr: "the API returned none",
		},
		"ServerError": {
			status:  http.StatusInternalServerError,
			body:    `{"message":"boom"}`,
			wantErr: "API status 500",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if want := "/gardener/v3/public/shoots/sto2/p1/my-cluster/admin-kubeconfig"; r.Method != http.MethodPost || r.URL.Path != want {
					t.Errorf("request = %s %s, want POST %s", r.Method, r.URL.Path, want)
				}
				if r.Header.Get("X-AUTH-TOKEN") != "t" {
					t.Error("request is not authenticated with the ProviderConfig token")
				}
				b, _ := io.ReadAll(r.Body)
				var req map[string]any
				if err := json.Unmarshal(b, &req); err != nil || req["expiration_seconds"] != float64(3600) {
					t.Errorf("request body = %s, want expiration_seconds 3600", b)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c, err := cleura.NewClientWithCredentials(srv.URL, "u", "t")
			if err != nil {
				t.Fatal(err)
			}
			kubeconfig, at, err := apiIssuer{api: &clients.API{Client: c, Cloud: "public", Region: "sto2"}}.Issue(context.Background(), target)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Issue() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Issue() error = %v", err)
			}
			if string(kubeconfig) != "apiVersion: v1" || !at.Equal(expires) {
				t.Errorf("Issue() = %q, %s; want the kubeconfig and expiry from the API", kubeconfig, at)
			}
		})
	}
}
