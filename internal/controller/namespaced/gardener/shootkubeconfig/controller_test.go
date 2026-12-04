package shootkubeconfig

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/cleura/crossplane-provider-cleura/apis/namespaced/gardener/v1alpha1"
	"github.com/cleura/crossplane-provider-cleura/internal/shootkubeconfig"
)

var now = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// fakeIssuer issues "kubeconfig-<n>", valid for the requested time from now.
type fakeIssuer struct {
	calls []shootkubeconfig.Target
}

func (f *fakeIssuer) Issue(_ context.Context, t shootkubeconfig.Target) ([]byte, time.Time, error) {
	f.calls = append(f.calls, t)
	return []byte("kubeconfig-" + string(rune('0'+len(f.calls)))), now.Add(time.Duration(t.ExpirationSeconds) * time.Second), nil
}

func newKubeconfig() *v1alpha1.ShootKubeconfig {
	cr := &v1alpha1.ShootKubeconfig{ObjectMeta: metav1.ObjectMeta{Name: "admin", Namespace: "team-a"}}
	cr.Spec.ForProvider = v1alpha1.ShootKubeconfigParameters{
		ShootName:                ptr.To("my-cluster"),
		ExpirationSeconds:        ptr.To(int64(3600)),
		RenewBeforeExpirySeconds: ptr.To(int64(600)),
	}
	cr.Spec.WriteConnectionSecretToReference = &v2.LocalSecretReference{Name: "my-cluster-kubeconfig"}
	return cr
}

func newClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	s := runtime.NewScheme()
	if err := corev1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.SchemeBuilder.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).WithStatusSubresource(&v1alpha1.ShootKubeconfig{}).Build()
}

func secret(kubeconfig string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "my-cluster-kubeconfig", Namespace: "team-a"},
		Data:       map[string][]byte{shootkubeconfig.SecretKey: []byte(kubeconfig)},
	}
}

// issued returns cr as it is after a kubeconfig was issued at issuedAt.
func issued(cr *v1alpha1.ShootKubeconfig, issuedAt time.Time) *v1alpha1.ShootKubeconfig {
	accessor{}.SetIssued(cr, shootkubeconfig.Issued{
		Target:    shootkubeconfig.Target{ShootName: "my-cluster", ProjectID: "default-project", ExpirationSeconds: 3600},
		ExpiresAt: issuedAt.Add(time.Hour),
	})
	return cr
}

func TestObserve(t *testing.T) {
	cases := map[string]struct {
		cr           *v1alpha1.ShootKubeconfig
		secret       *corev1.Secret
		at           time.Time
		want         managed.ExternalObservation
		wantReady    corev1.ConditionStatus
		wantReason   v2.ConditionReason
		wantErrMatch string
	}{
		"NothingIssued": {
			cr:   newKubeconfig(),
			at:   now,
			want: managed.ExternalObservation{ResourceExists: false},
		},
		"Fresh": {
			cr:        issued(newKubeconfig(), now),
			secret:    secret("kc"),
			at:        now.Add(10 * time.Minute),
			want:      managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true},
			wantReady: corev1.ConditionTrue,
		},
		"RenewalDue": {
			cr:        issued(newKubeconfig(), now),
			secret:    secret("kc"),
			at:        now.Add(50 * time.Minute),
			want:      managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: false},
			wantReady: corev1.ConditionTrue,
		},
		"ExpiredAndNotRenewed": {
			cr:         issued(newKubeconfig(), now),
			secret:     secret("kc"),
			at:         now.Add(2 * time.Hour),
			want:       managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: false},
			wantReady:  corev1.ConditionFalse,
			wantReason: shootkubeconfig.ReasonExpired,
		},
		"SecretMissing": {
			cr:        issued(newKubeconfig(), now),
			at:        now.Add(10 * time.Minute),
			want:      managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: false},
			wantReady: corev1.ConditionTrue,
		},
		"SecretWithoutKubeconfig": {
			cr:        issued(newKubeconfig(), now),
			secret:    secret(""),
			at:        now.Add(10 * time.Minute),
			want:      managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: false},
			wantReady: corev1.ConditionTrue,
		},
		"ShootChanged": {
			cr: func() *v1alpha1.ShootKubeconfig {
				cr := issued(newKubeconfig(), now)
				cr.Spec.ForProvider.ShootName = ptr.To("other-cluster")
				return cr
			}(),
			secret:    secret("kc"),
			at:        now.Add(10 * time.Minute),
			want:      managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: false},
			wantReady: corev1.ConditionTrue,
		},
		"ValidityChanged": {
			cr: func() *v1alpha1.ShootKubeconfig {
				cr := issued(newKubeconfig(), now)
				cr.Spec.ForProvider.ExpirationSeconds = ptr.To(int64(7200))
				return cr
			}(),
			secret:    secret("kc"),
			at:        now.Add(10 * time.Minute),
			want:      managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: false},
			wantReady: corev1.ConditionTrue,
		},
		"RenewalWindowChangedOnlyMovesTheRenewal": {
			cr: func() *v1alpha1.ShootKubeconfig {
				cr := issued(newKubeconfig(), now)
				cr.Spec.ForProvider.RenewBeforeExpirySeconds = ptr.To(int64(300))
				return cr
			}(),
			secret:    secret("kc"),
			at:        now.Add(52 * time.Minute),
			want:      managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true},
			wantReady: corev1.ConditionTrue,
		},
		"Deleted": {
			cr: func() *v1alpha1.ShootKubeconfig {
				cr := issued(newKubeconfig(), now)
				meta.SetExternalName(cr, "ignored")
				cr.SetDeletionTimestamp(&metav1.Time{Time: now})
				return cr
			}(),
			at:   now,
			want: managed.ExternalObservation{ResourceExists: false},
		},
		"ShootNotReadyYet": {
			cr: func() *v1alpha1.ShootKubeconfig {
				cr := issued(newKubeconfig(), now)
				cr.Spec.ForProvider.ShootName = nil
				return cr
			}(),
			at:           now,
			wantErrMatch: "the Shoot is not Ready yet",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			objs := []client.Object{}
			if tc.secret != nil {
				objs = append(objs, tc.secret)
			}
			e := shootkubeconfig.NewExternal(newClient(t, objs...), accessor{}, &fakeIssuer{}, "default-project", func() time.Time { return tc.at })
			got, err := e.Observe(context.Background(), tc.cr)
			if tc.wantErrMatch != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErrMatch) {
					t.Fatalf("Observe() error = %v, want it to contain %q", err, tc.wantErrMatch)
				}
				return
			}
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			if got.ResourceExists != tc.want.ResourceExists || got.ResourceUpToDate != tc.want.ResourceUpToDate {
				t.Errorf("Observe() = exists %v, up to date %v; want %v, %v", got.ResourceExists, got.ResourceUpToDate, tc.want.ResourceExists, tc.want.ResourceUpToDate)
			}
			if len(got.ConnectionDetails) != 0 {
				t.Error("Observe() returned connection details; it must leave the published kubeconfig alone")
			}
			if tc.wantReady != "" {
				c := tc.cr.GetCondition(v2.TypeReady)
				if c.Status != tc.wantReady || (tc.wantReason != "" && c.Reason != tc.wantReason) {
					t.Errorf("Ready = %s/%s, want %s/%s", c.Status, c.Reason, tc.wantReady, tc.wantReason)
				}
			}
		})
	}
}

func TestCreateRecordsAndPublishes(t *testing.T) {
	cr := newKubeconfig()
	kube := newClient(t, cr)
	issuer := &fakeIssuer{}
	e := shootkubeconfig.NewExternal(kube, accessor{}, issuer, "default-project", func() time.Time { return now })

	got, err := e.Create(context.Background(), cr)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if string(got.ConnectionDetails[shootkubeconfig.SecretKey]) != "kubeconfig-1" {
		t.Errorf("Create() connection details = %v, want the issued kubeconfig under %q", got.ConnectionDetails, shootkubeconfig.SecretKey)
	}
	want := shootkubeconfig.Target{ShootName: "my-cluster", ProjectID: "default-project", ExpirationSeconds: 3600}
	if len(issuer.calls) != 1 || issuer.calls[0] != want {
		t.Errorf("issued for %v, want once for %v (project from the ProviderConfig)", issuer.calls, want)
	}

	// The reconciler drops status changes made in Create, so Create must
	// have stored them.
	stored := &v1alpha1.ShootKubeconfig{}
	if err := kube.Get(context.Background(), client.ObjectKeyFromObject(cr), stored); err != nil {
		t.Fatal(err)
	}
	if got := ptr.Deref(stored.Status.AtProvider.ExpiresAt, ""); got != "2026-12-02T13:00:00Z" {
		t.Errorf("stored status.atProvider.expiresAt = %q, want the API's expiry", got)
	}
	if got := ptr.Deref(stored.Status.AtProvider.ID, ""); got != "default-project/my-cluster" {
		t.Errorf("stored status.atProvider.id = %q, want <project_id>/<shoot_name>", got)
	}
}

func TestUpdateIssuesForTheNewSpec(t *testing.T) {
	cr := issued(newKubeconfig(), now)
	cr.Spec.ForProvider.ProjectID = ptr.To("p2")
	issuer := &fakeIssuer{}
	e := shootkubeconfig.NewExternal(newClient(t), accessor{}, issuer, "default-project", func() time.Time { return now })

	got, err := e.Update(context.Background(), cr)
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if len(got.ConnectionDetails[shootkubeconfig.SecretKey]) == 0 {
		t.Error("Update() published no kubeconfig")
	}
	if len(issuer.calls) != 1 || issuer.calls[0].ProjectID != "p2" {
		t.Errorf("issued for %v, want once for project p2", issuer.calls)
	}
	if got := ptr.Deref(cr.Status.AtProvider.ProjectID, ""); got != "p2" {
		t.Errorf("status.atProvider.projectId = %q, want p2", got)
	}
}

func TestNoProject(t *testing.T) {
	e := shootkubeconfig.NewExternal(newClient(t), accessor{}, &fakeIssuer{}, "", func() time.Time { return now })
	if _, err := e.Create(context.Background(), newKubeconfig()); err == nil || !strings.Contains(err.Error(), "no project_id") {
		t.Errorf("Create() error = %v, want one about the missing project", err)
	}
}

func TestNextReconcile(t *testing.T) {
	poll := 10 * time.Minute
	cases := map[string]struct {
		cr   *v1alpha1.ShootKubeconfig
		at   time.Time
		want time.Duration
	}{
		"NothingIssued":     {cr: newKubeconfig(), at: now, want: poll},
		"RenewalBeyondPoll": {cr: issued(newKubeconfig(), now), at: now, want: poll},
		"RenewalWithinPoll": {cr: issued(newKubeconfig(), now), at: now.Add(45 * time.Minute), want: 5*time.Minute + time.Second},
		"ExpiryWithinPoll":  {cr: issued(newKubeconfig(), now), at: now.Add(55 * time.Minute), want: 5*time.Minute + time.Second},
		"ExpiredLongAgo":    {cr: issued(newKubeconfig(), now), at: now.Add(3 * time.Hour), want: poll},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			hook := shootkubeconfig.NextReconcile(accessor{}, func() time.Time { return tc.at })
			if got := hook(tc.cr, poll); got != tc.want {
				t.Errorf("NextReconcile() = %s, want %s", got, tc.want)
			}
		})
	}
}
