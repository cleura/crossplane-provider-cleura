// Package shootkubeconfig issues admin kubeconfigs for Gardener shoot
// clusters and keeps a fresh one in the connection Secret of a ShootKubeconfig.
//
// The kind is hand-written: the Cleura API can issue an admin kubeconfig but
// can neither look one up, re-issue nor revoke it, so the Terraform resource
// cleura_gardener_shoot_kubeconfig cannot be run by Upjet. The state of the
// last issued kubeconfig therefore lives in the resource's status and Secret.
// See W5 in .agent/workarounds.md for the API changes that would retire it.
//
// The cluster-scoped and namespaced controllers share this package; each
// provides an Accessor for its API types.
package shootkubeconfig

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// SecretKey is the connection Secret key holding the kubeconfig. It is the
// key provider-kubernetes and provider-helm read by default.
const SecretKey = "kubeconfig"

// ReasonExpired is the Ready condition reason once the kubeconfig has expired
// and was not renewed, because Update is left out of the managementPolicies.
const ReasonExpired xpv2.ConditionReason = "Expired"

// Target is what a kubeconfig is issued for. A change to any field needs a new
// kubeconfig.
type Target struct {
	ShootName         string
	ProjectID         string
	ExpirationSeconds int64
}

// Spec is the desired state read from a resource.
type Spec struct {
	// Target has an empty ProjectID when the resource leaves it to the
	// ProviderConfig.
	Target
	RenewBefore time.Duration
}

// Issued records the last kubeconfig issued for a resource.
type Issued struct {
	Target
	ExpiresAt time.Time
}

// Accessor reads and writes the scope-specific API types.
type Accessor interface {
	// Spec returns the desired state.
	Spec(mg resource.Managed) (Spec, error)
	// Issued returns the last issued kubeconfig, or nil if none is recorded.
	Issued(mg resource.Managed) (*Issued, error)
	// SetIssued records an issued kubeconfig in the status.
	SetIssued(mg resource.Managed, i Issued)
	// SecretRef returns the connection Secret, or nil if none is set.
	SecretRef(mg resource.Managed) *types.NamespacedName
}

// Issuer issues admin kubeconfigs.
type Issuer interface {
	Issue(ctx context.Context, t Target) (kubeconfig []byte, expiresAt time.Time, err error)
}

type external struct {
	kube           client.Client
	acc            Accessor
	issuer         Issuer
	defaultProject string
	now            func() time.Time
}

// NewExternal returns the client that reconciles one resource. Connect builds
// it from the ProviderConfig; tests pass their own Issuer and clock.
func NewExternal(kube client.Client, acc Accessor, issuer Issuer, defaultProject string, now func() time.Time) managed.ExternalClient {
	return &external{kube: kube, acc: acc, issuer: issuer, defaultProject: defaultProject, now: now}
}

// target returns the desired target with the ProviderConfig's project filled in.
func (e *external) target(mg resource.Managed) (Spec, error) {
	s, err := e.acc.Spec(mg)
	if err != nil {
		return Spec{}, err
	}
	if s.ShootName == "" {
		return Spec{}, errors.New("spec.forProvider.shootName is not set; if it comes from shootNameRef or shootNameSelector, the Shoot is not Ready yet")
	}
	if s.ProjectID == "" {
		s.ProjectID = e.defaultProject
	}
	if s.ProjectID == "" {
		return Spec{}, errors.New("spec.forProvider.projectId is not set, and the ProviderConfig has no project_id")
	}
	return s, nil
}

func (e *external) Observe(ctx context.Context, mg resource.Managed) (managed.ExternalObservation, error) {
	if meta.WasDeleted(mg) {
		// Nothing can be revoked: deleting only removes the Secret, through
		// its owner reference.
		return managed.ExternalObservation{ResourceExists: false}, nil
	}
	issued, err := e.acc.Issued(mg)
	if err != nil {
		return managed.ExternalObservation{}, err
	}
	if issued == nil {
		return managed.ExternalObservation{ResourceExists: false}, nil
	}
	want, err := e.target(mg)
	if err != nil {
		return managed.ExternalObservation{}, err
	}
	published, err := e.published(ctx, mg)
	if err != nil {
		return managed.ExternalObservation{}, err
	}

	now := e.now()
	if now.Before(issued.ExpiresAt) {
		mg.SetConditions(xpv2.Available())
	} else {
		mg.SetConditions(expired(issued.ExpiresAt))
	}
	upToDate := published &&
		issued.Target == want.Target &&
		now.Before(issued.ExpiresAt.Add(-want.RenewBefore))
	return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: upToDate}, nil
}

// published reports whether the connection Secret holds a kubeconfig.
func (e *external) published(ctx context.Context, mg resource.Managed) (bool, error) {
	ref := e.acc.SecretRef(mg)
	if ref == nil {
		return false, errors.New("spec.writeConnectionSecretToRef is not set")
	}
	s := &corev1.Secret{}
	if err := e.kube.Get(ctx, *ref, s); err != nil {
		if kerrors.IsNotFound(err) {
			return false, nil
		}
		return false, errors.Wrap(err, "cannot get the connection Secret")
	}
	return len(s.Data[SecretKey]) > 0, nil
}

// Create issues the first kubeconfig. Leaving Update out of the
// managementPolicies stops at this one.
func (e *external) Create(ctx context.Context, mg resource.Managed) (managed.ExternalCreation, error) {
	conn, err := e.issue(ctx, mg)
	if err != nil {
		return managed.ExternalCreation{}, err
	}
	// The reconciler writes annotations after Create and thereby drops status
	// changes made here, so the issued kubeconfig is recorded now. If this
	// fails, the kubeconfig is not published and the next reconcile issues
	// another one.
	if err := e.kube.Status().Update(ctx, mg); err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "cannot record the issued kubeconfig in the status")
	}
	return managed.ExternalCreation{ConnectionDetails: conn}, nil
}

// Update issues a new kubeconfig: when renewal is due, the Secret lost it, or
// the shoot, project or validity changed. The reconciler records the status.
func (e *external) Update(ctx context.Context, mg resource.Managed) (managed.ExternalUpdate, error) {
	conn, err := e.issue(ctx, mg)
	if err != nil {
		return managed.ExternalUpdate{}, err
	}
	return managed.ExternalUpdate{ConnectionDetails: conn}, nil
}

func (e *external) issue(ctx context.Context, mg resource.Managed) (managed.ConnectionDetails, error) {
	want, err := e.target(mg)
	if err != nil {
		return nil, err
	}
	kubeconfig, expiresAt, err := e.issuer.Issue(ctx, want.Target)
	if err != nil {
		return nil, err
	}
	e.acc.SetIssued(mg, Issued{Target: want.Target, ExpiresAt: expiresAt})
	mg.SetConditions(xpv2.Available())
	return managed.ConnectionDetails{SecretKey: kubeconfig}, nil
}

// Delete does nothing: Cleura cannot revoke an issued kubeconfig, so the last
// one stays valid until it expires. The Secret is garbage-collected.
func (e *external) Delete(context.Context, resource.Managed) (managed.ExternalDelete, error) {
	return managed.ExternalDelete{}, nil
}

func (e *external) Disconnect(context.Context) error { return nil }

func expired(at time.Time) xpv2.Condition {
	return xpv2.Condition{
		Type:               xpv2.TypeReady,
		Status:             corev1.ConditionFalse,
		LastTransitionTime: metav1.Now(),
		Reason:             ReasonExpired,
		Message: fmt.Sprintf("The kubeconfig expired at %s and was not renewed, because Update is not in "+
			"spec.managementPolicies. Add Update to renew it, or recreate this resource.", at.UTC().Format(time.RFC3339)),
	}
}

// NextReconcile returns when an up-to-date resource needs looking at again:
// at its renewal time, or at expiry when it is not renewed, but never later
// than the poll interval.
func NextReconcile(acc Accessor, now func() time.Time) func(mg resource.Managed, pollInterval time.Duration) time.Duration {
	return func(mg resource.Managed, pollInterval time.Duration) time.Duration {
		issued, err := acc.Issued(mg)
		if err != nil || issued == nil {
			return pollInterval
		}
		s, err := acc.Spec(mg)
		if err != nil {
			return pollInterval
		}
		t := now()
		next := pollInterval
		for _, at := range []time.Time{issued.ExpiresAt.Add(-s.RenewBefore), issued.ExpiresAt} {
			// A second late, so the deadline has passed when it runs.
			if d := at.Sub(t) + time.Second; d > time.Second && d < next {
				next = d
			}
		}
		return next
	}
}

// issueErrorDetail explains an API error. A 404 most often means the project
// does not hold the shoot, which the API cannot tell apart from a missing
// cluster.
func issueErrorDetail(status int, t Target, body string) error {
	body = strings.TrimSpace(body)
	if status == 404 {
		return errors.Errorf("cannot issue a kubeconfig: no shoot named %q in project %s; check the shoot name, "+
			"and that projectId is the project the shoot was created in (API: %s)", t.ShootName, t.ProjectID, body)
	}
	return errors.Errorf("cannot issue a kubeconfig for shoot %q in project %s: API status %d: %s", t.ShootName, t.ProjectID, status, body)
}
