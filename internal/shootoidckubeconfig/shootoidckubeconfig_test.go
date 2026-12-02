package shootoidckubeconfig

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cleura/cleura-client-go/cleura"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource/fake"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/cleura/crossplane-provider-cleura/internal/clients"
)

// testKubeconfig is the kubeconfig the fakes return.
const testKubeconfig = "apiVersion: v1"

type fakeAccessor struct {
	target  Target
	fetched *Fetched
}

func (a *fakeAccessor) Target(resource.Managed) (Target, error)  { return a.target, nil }
func (a *fakeAccessor) SetFetched(_ resource.Managed, f Fetched) { a.fetched = &f }
func (a *fakeAccessor) HasKubeconfig(resource.Managed) bool      { return a.fetched != nil }

type fakeFetcher struct {
	got Target
	err error
}

func (f *fakeFetcher) Fetch(_ context.Context, t Target) (Fetched, error) {
	f.got = t
	if f.err != nil {
		return Fetched{}, f.err
	}
	return Fetched{Target: t, IssuerURL: "https://issuer", Kubeconfig: testKubeconfig}, nil
}

func TestObserve(t *testing.T) {
	target := Target{ShootName: "my-cluster", IssuerAlias: "corp", Audience: "kubernetes"}

	t.Run("FetchesAndPublishes", func(t *testing.T) {
		acc, f, mg := &fakeAccessor{target: target}, &fakeFetcher{}, &fake.Managed{}
		obs, err := NewExternal(acc, f, "p1").Observe(context.Background(), mg)
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		if !obs.ResourceExists || !obs.ResourceUpToDate {
			t.Errorf("Observe() = %+v, want an existing, up-to-date resource", obs)
		}
		if string(obs.ConnectionDetails[SecretKey]) != testKubeconfig {
			t.Errorf("connection details = %v, want the kubeconfig under %q", obs.ConnectionDetails, SecretKey)
		}
		if f.got.ProjectID != "p1" {
			t.Errorf("fetched for project %q, want the ProviderConfig's p1", f.got.ProjectID)
		}
		if acc.fetched == nil || acc.fetched.Kubeconfig != testKubeconfig {
			t.Errorf("status = %+v, want the fetched kubeconfig recorded", acc.fetched)
		}
		if c := mg.GetCondition(xpv2.TypeReady); c.Status != corev1.ConditionTrue {
			t.Errorf("Ready = %s, want True", c.Status)
		}
	})

	t.Run("ProjectFromSpecWins", func(t *testing.T) {
		withProject := target
		withProject.ProjectID = "p2"
		f := &fakeFetcher{}
		if _, err := NewExternal(&fakeAccessor{target: withProject}, f, "p1").Observe(context.Background(), &fake.Managed{}); err != nil {
			t.Fatal(err)
		}
		if f.got.ProjectID != "p2" {
			t.Errorf("fetched for project %q, want p2 from the spec", f.got.ProjectID)
		}
	})

	t.Run("FetchErrorIsReturned", func(t *testing.T) {
		acc := &fakeAccessor{target: target}
		_, err := NewExternal(acc, &fakeFetcher{err: errors.New("boom")}, "p1").Observe(context.Background(), &fake.Managed{})
		if err == nil || acc.fetched != nil {
			t.Errorf("Observe() error = %v, status = %+v; want the error and no status change", err, acc.fetched)
		}
	})

	t.Run("NoShootName", func(t *testing.T) {
		_, err := NewExternal(&fakeAccessor{target: Target{IssuerAlias: "corp", Audience: "k"}}, &fakeFetcher{}, "p1").Observe(context.Background(), &fake.Managed{})
		if err == nil || !strings.Contains(err.Error(), "not Ready yet") {
			t.Errorf("Observe() error = %v, want it to explain the unresolved reference", err)
		}
	})

	t.Run("NoProject", func(t *testing.T) {
		_, err := NewExternal(&fakeAccessor{target: target}, &fakeFetcher{}, "").Observe(context.Background(), &fake.Managed{})
		if err == nil || !strings.Contains(err.Error(), "project_id") {
			t.Errorf("Observe() error = %v, want it to name the missing project", err)
		}
	})

	t.Run("DeletedSkipsTheAPI", func(t *testing.T) {
		mg := &fake.Managed{}
		now := metav1.Now()
		mg.SetDeletionTimestamp(&now)
		f := &fakeFetcher{err: errors.New("must not be called")}
		obs, err := NewExternal(&fakeAccessor{target: target}, f, "p1").Observe(context.Background(), mg)
		if err != nil || obs.ResourceExists {
			t.Errorf("Observe() = %+v, %v; want a missing resource without calling the API", obs, err)
		}
	})
}

// api is a fake Cleura API for one shoot, my-cluster in project p1.
type api struct {
	shootStatus int
	shootBody   string
	issuers     string
	kcStatus    int
	kcBody      string
}

func (a api) serve(t *testing.T) *clients.API {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-AUTH-TOKEN") != "tok" {
			t.Errorf("%s is not authenticated with the ProviderConfig token", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/gardener/v2/public/shoots/sto2/p1/my-cluster":
			w.WriteHeader(a.shootStatus)
			_, _ = w.Write([]byte(a.shootBody))
		case "/gardener/v2/public/authentication-configurations/corp-sso/issuers":
			_, _ = w.Write([]byte(a.issuers))
		case "/gardener/v2/public/shoots/sto2/p1/my-cluster/kubeconfig/corp/aud-key-1":
			w.WriteHeader(a.kcStatus)
			_, _ = w.Write([]byte(a.kcBody))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := cleura.NewClientWithCredentials(srv.URL, "u", "tok")
	if err != nil {
		t.Fatal(err)
	}
	return &clients.API{Client: c, Cloud: "public", Region: "sto2"}
}

const (
	shootWithConfig = `{"name":"my-cluster","kubernetes":{"version":"1.35.10","authentication_configuration_name":"corp-sso"}}`
	issuers         = `[{"alias":"corp","url":"https://sso.example.com/realms/kube","audiences":[{"name":"kubernetes","key":"aud-key-1"},{"name":"other","key":"aud-key-2"}]}]`
)

func TestAPIFetcher(t *testing.T) {
	target := Target{ShootName: "my-cluster", ProjectID: "p1", IssuerAlias: "corp", Audience: "kubernetes"}
	ok := api{shootStatus: 200, shootBody: shootWithConfig, issuers: issuers, kcStatus: 200, kcBody: `{"kubeconfig":"apiVersion: v1"}`}
	cases := map[string]struct {
		api     api
		target  func(Target) Target
		wantErr string
	}{
		"Fetched": {api: ok},
		"ExpectedConfiguration": {
			api:    ok,
			target: func(t Target) Target { t.AuthenticationConfigurationName = "corp-sso"; return t },
		},
		"OtherConfiguration": {
			api:     ok,
			target:  func(t Target) Target { t.AuthenticationConfigurationName = "other"; return t },
			wantErr: `uses the authentication configuration "corp-sso", not "other"`,
		},
		"ShootNotFound": {
			api:     api{shootStatus: 404, shootBody: `{"message":"not found"}`},
			wantErr: `no shoot named "my-cluster" in project p1`,
		},
		"NoConfiguration": {
			api:     api{shootStatus: 200, shootBody: `{"name":"my-cluster","kubernetes":{"version":"1.35.10"}}`},
			wantErr: "has no authentication configuration",
		},
		"UnknownIssuer": {
			api:     ok,
			target:  func(t Target) Target { t.IssuerAlias = "github"; return t },
			wantErr: `has no issuer "github"; its issuers are: corp`,
		},
		"UnknownAudience": {
			api:     ok,
			target:  func(t Target) Target { t.Audience = "nope"; return t },
			wantErr: `has no audience "nope"; its audiences are: kubernetes, other`,
		},
		"StillApplying": {
			api:     api{shootStatus: 200, shootBody: shootWithConfig, issuers: issuers, kcStatus: 409, kcBody: `{"message":"reconciling"}`},
			wantErr: "still applying its authentication configuration",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tgt := target
			if tc.target != nil {
				tgt = tc.target(tgt)
			}
			got, err := apiFetcher{api: tc.api.serve(t)}.Fetch(context.Background(), tgt)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Fetch() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Fetch() error = %v", err)
			}
			if got.Kubeconfig != testKubeconfig || got.IssuerURL != "https://sso.example.com/realms/kube" || got.AuthenticationConfigurationName != "corp-sso" {
				t.Errorf("Fetch() = %+v, want the kubeconfig, issuer URL and configuration", got)
			}
		})
	}
}

func TestNextReconcile(t *testing.T) {
	acc := &fakeAccessor{}
	next := NextReconcile(acc)
	if got := next(&fake.Managed{}, 10*time.Minute); got != time.Second {
		t.Errorf("without a kubeconfig in the status: next = %s, want 1s", got)
	}
	acc.fetched = &Fetched{Kubeconfig: testKubeconfig}
	if got := next(&fake.Managed{}, 10*time.Minute); got != 10*time.Minute {
		t.Errorf("with a kubeconfig in the status: next = %s, want the poll interval", got)
	}
	acc.fetched = nil
	if got := next(&fake.Managed{}, 500*time.Millisecond); got != 500*time.Millisecond {
		t.Errorf("with a shorter poll interval: next = %s, want the poll interval", got)
	}
}
