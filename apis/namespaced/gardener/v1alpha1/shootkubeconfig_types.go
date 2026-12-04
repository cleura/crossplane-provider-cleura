package v1alpha1

import (
	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ShootKubeconfig is hand-written, not generated: the Terraform resource
// cleura_gardener_shoot_kubeconfig cannot be run by Upjet, because the Cleura
// API can neither look up nor re-issue an admin kubeconfig. Field names follow
// that Terraform resource, so that a generated kind can replace this one
// without breaking manifests once the API allows it.

// ShootKubeconfigParameters are the settings of the issued kubeconfig.
type ShootKubeconfigParameters struct {
	// Name of the Gardener shoot cluster to issue the admin kubeconfig for.
	// Changing it issues a new kubeconfig.
	// +crossplane:generate:reference:type=Shoot
	// +crossplane:generate:reference:extractor=ShootNameIfReady()
	// +optional
	ShootName *string `json:"shootName,omitempty"`

	// Reference to a Shoot to populate shootName. It resolves once the Shoot
	// is Ready, so a kubeconfig created together with its cluster waits for it.
	// +optional
	ShootNameRef *v2.NamespacedReference `json:"shootNameRef,omitempty"`

	// Selector for a Shoot to populate shootName.
	// +optional
	ShootNameSelector *v2.NamespacedSelector `json:"shootNameSelector,omitempty"`

	// OpenStack project holding the shoot. Defaults to the ProviderConfig's
	// project_id. It must be the project the shoot was created in.
	// Changing it issues a new kubeconfig.
	// +crossplane:generate:reference:type=github.com/cleura/crossplane-provider-cleura/apis/namespaced/openstack/v1alpha1.Project
	// +optional
	ProjectID *string `json:"projectId,omitempty"`

	// Reference to a Project to populate projectId.
	// +optional
	ProjectIDRef *v2.NamespacedReference `json:"projectIdRef,omitempty"`

	// Selector for a Project to populate projectId.
	// +optional
	ProjectIDSelector *v2.NamespacedSelector `json:"projectIdSelector,omitempty"`

	// How long each issued kubeconfig is valid, in seconds. Issued
	// kubeconfigs cannot be revoked, so a short validity limits how long a
	// replaced or leaked one can be used. Changing it issues a new kubeconfig.
	// +kubebuilder:validation:Minimum=600
	// +kubebuilder:default=3600
	// +optional
	ExpirationSeconds *int64 `json:"expirationSeconds,omitempty"`

	// How many seconds before expiry a new kubeconfig is issued. Leave out
	// Update from managementPolicies to never renew: the kubeconfig is then
	// issued once, and the resource becomes not Ready when it expires.
	// +kubebuilder:validation:Minimum=60
	// +kubebuilder:default=600
	// +optional
	RenewBeforeExpirySeconds *int64 `json:"renewBeforeExpirySeconds,omitempty"`
}

// ShootKubeconfigObservation records the kubeconfig that was issued last.
type ShootKubeconfigObservation struct {
	// Identifier of the cluster the kubeconfig belongs to, in the form
	// <project_id>/<shoot_name>.
	ID *string `json:"id,omitempty"`

	// Shoot the kubeconfig was issued for.
	ShootName *string `json:"shootName,omitempty"`

	// Project the kubeconfig was issued for.
	ProjectID *string `json:"projectId,omitempty"`

	// Validity the kubeconfig was issued with, in seconds.
	ExpirationSeconds *int64 `json:"expirationSeconds,omitempty"`

	// When the kubeconfig expires (RFC 3339), as granted by Cleura.
	ExpiresAt *string `json:"expiresAt,omitempty"`
}

// ShootKubeconfigSpec defines the desired state of ShootKubeconfig.
type ShootKubeconfigSpec struct {
	v2.ManagedResourceSpec `json:",inline"`
	ForProvider            ShootKubeconfigParameters `json:"forProvider"`
}

// ShootKubeconfigStatus defines the observed state of ShootKubeconfig.
type ShootKubeconfigStatus struct {
	v2.ManagedResourceStatus `json:",inline"`
	AtProvider               ShootKubeconfigObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion

// ShootKubeconfig issues an admin kubeconfig for a Gardener shoot cluster,
// publishes it under the key "kubeconfig" of the connection Secret, and issues
// a new one before it expires. Cleura cannot revoke an issued kubeconfig: a
// replaced one, and the last one after deletion, stay valid until they expire.
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SHOOT",type="string",JSONPath=".status.atProvider.shootName"
// +kubebuilder:printcolumn:name="EXPIRES-AT",type="string",JSONPath=".status.atProvider.expiresAt"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,cleura}
type ShootKubeconfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	// +kubebuilder:validation:XValidation:rule="has(self.writeConnectionSecretToRef)",message="spec.writeConnectionSecretToRef is required: the kubeconfig is published to that Secret"
	// +kubebuilder:validation:XValidation:rule="has(self.forProvider.shootName) || has(self.forProvider.shootNameRef) || has(self.forProvider.shootNameSelector)",message="spec.forProvider.shootName, shootNameRef or shootNameSelector is required"
	// +kubebuilder:validation:XValidation:rule="!has(self.forProvider.expirationSeconds) || !has(self.forProvider.renewBeforeExpirySeconds) || self.forProvider.renewBeforeExpirySeconds < self.forProvider.expirationSeconds",message="spec.forProvider.renewBeforeExpirySeconds must be less than expirationSeconds"
	Spec   ShootKubeconfigSpec   `json:"spec"`
	Status ShootKubeconfigStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ShootKubeconfigList contains a list of ShootKubeconfigs.
type ShootKubeconfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ShootKubeconfig `json:"items"`
}

// ShootKubeconfig type metadata.
var (
	ShootKubeconfig_Kind             = "ShootKubeconfig"
	ShootKubeconfig_GroupKind        = schema.GroupKind{Group: CRDGroup, Kind: ShootKubeconfig_Kind}.String()
	ShootKubeconfig_KindAPIVersion   = ShootKubeconfig_Kind + "." + CRDGroupVersion.String()
	ShootKubeconfig_GroupVersionKind = CRDGroupVersion.WithKind(ShootKubeconfig_Kind)
)

func init() {
	SchemeBuilder.Register(&ShootKubeconfig{}, &ShootKubeconfigList{})
}
