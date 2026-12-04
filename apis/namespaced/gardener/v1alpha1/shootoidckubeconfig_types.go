package v1alpha1

import (
	v2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ShootOIDCKubeconfig is hand-written, not generated: in the Terraform
// provider it is the data source cleura_gardener_shoot_oidc_kubeconfig, and
// Upjet generates only resources. Field names follow that data source.

// ShootOIDCKubeconfigParameters select the cluster, issuer and audience.
type ShootOIDCKubeconfigParameters struct {
	// Name of the Gardener shoot cluster. The cluster must use an
	// authentication configuration.
	// +crossplane:generate:reference:type=Shoot
	// +crossplane:generate:reference:extractor=ShootNameIfReady()
	// +optional
	ShootName *string `json:"shootName,omitempty"`

	// Reference to a Shoot to populate shootName. It resolves once the Shoot
	// is Ready.
	// +optional
	ShootNameRef *v2.NamespacedReference `json:"shootNameRef,omitempty"`

	// Selector for a Shoot to populate shootName.
	// +optional
	ShootNameSelector *v2.NamespacedSelector `json:"shootNameSelector,omitempty"`

	// OpenStack project holding the shoot. Defaults to the ProviderConfig's
	// project_id.
	// +crossplane:generate:reference:type=github.com/cleura/crossplane-provider-cleura/apis/namespaced/openstack/v1alpha1.Project
	// +optional
	ProjectID *string `json:"projectId,omitempty"`

	// Reference to a Project to populate projectId.
	// +optional
	ProjectIDRef *v2.NamespacedReference `json:"projectIdRef,omitempty"`

	// Selector for a Project to populate projectId.
	// +optional
	ProjectIDSelector *v2.NamespacedSelector `json:"projectIdSelector,omitempty"`

	// Alias of the issuer to sign in through: a key of the authentication
	// configuration's issuers.
	// +kubebuilder:validation:MinLength=1
	IssuerAlias string `json:"issuerAlias"`

	// One of the issuer's audiences, used as the OIDC client ID.
	// +kubebuilder:validation:MinLength=1
	Audience string `json:"audience"`

	// The authentication configuration the cluster must use. Normally left
	// out: the cluster's own is used. Set it, or reference the
	// AuthenticationConfiguration, to wait until that configuration is Ready,
	// and to fail when the cluster uses another one.
	// +crossplane:generate:reference:type=AuthenticationConfiguration
	// +crossplane:generate:reference:extractor=NameIfReady()
	// +optional
	AuthenticationConfigurationName *string `json:"authenticationConfigurationName,omitempty"`

	// Reference to an AuthenticationConfiguration to populate
	// authenticationConfigurationName. It resolves once the configuration is
	// Ready.
	// +optional
	AuthenticationConfigurationNameRef *v2.NamespacedReference `json:"authenticationConfigurationNameRef,omitempty"`

	// Selector for an AuthenticationConfiguration to populate
	// authenticationConfigurationName.
	// +optional
	AuthenticationConfigurationNameSelector *v2.NamespacedSelector `json:"authenticationConfigurationNameSelector,omitempty"`
}

// ShootOIDCKubeconfigObservation is the kubeconfig as last fetched.
type ShootOIDCKubeconfigObservation struct {
	// Identifier, in the form <project_id>/<shoot_name>/<issuer_alias>/<audience>.
	ID *string `json:"id,omitempty"`

	// Project the cluster is in.
	ProjectID *string `json:"projectId,omitempty"`

	// The authentication configuration the cluster uses.
	AuthenticationConfigurationName *string `json:"authenticationConfigurationName,omitempty"`

	// URL of the issuer the kubeconfig signs in through.
	IssuerURL *string `json:"issuerUrl,omitempty"`

	// The kubeconfig, as YAML. It holds no credentials: it signs in through
	// the issuer with kubelogin.
	Kubeconfig *string `json:"kubeconfig,omitempty"`
}

// ShootOIDCKubeconfigSpec defines the desired state of ShootOIDCKubeconfig.
type ShootOIDCKubeconfigSpec struct {
	v2.ManagedResourceSpec `json:",inline"`
	ForProvider            ShootOIDCKubeconfigParameters `json:"forProvider"`
}

// ShootOIDCKubeconfigStatus defines the observed state of ShootOIDCKubeconfig.
type ShootOIDCKubeconfigStatus struct {
	v2.ManagedResourceStatus `json:",inline"`
	AtProvider               ShootOIDCKubeconfigObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:storageversion

// ShootOIDCKubeconfig fetches the kubeconfig that signs in to a Gardener
// cluster through an OIDC issuer of its authentication configuration, and
// keeps it current in status.atProvider.kubeconfig and, if
// writeConnectionSecretToRef is set, under the key "kubeconfig" of that
// Secret. It holds no credentials; people sign in with kubelogin.
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SHOOT",type="string",JSONPath=".spec.forProvider.shootName"
// +kubebuilder:printcolumn:name="ISSUER",type="string",JSONPath=".spec.forProvider.issuerAlias"
// +kubebuilder:printcolumn:name="AUDIENCE",type="string",JSONPath=".spec.forProvider.audience"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,cleura}
type ShootOIDCKubeconfig struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	// +kubebuilder:validation:XValidation:rule="has(self.forProvider.shootName) || has(self.forProvider.shootNameRef) || has(self.forProvider.shootNameSelector)",message="spec.forProvider.shootName, shootNameRef or shootNameSelector is required"
	Spec   ShootOIDCKubeconfigSpec   `json:"spec"`
	Status ShootOIDCKubeconfigStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ShootOIDCKubeconfigList contains a list of ShootOIDCKubeconfigs.
type ShootOIDCKubeconfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ShootOIDCKubeconfig `json:"items"`
}

// ShootOIDCKubeconfig type metadata.
var (
	ShootOIDCKubeconfig_Kind             = "ShootOIDCKubeconfig"
	ShootOIDCKubeconfig_GroupKind        = schema.GroupKind{Group: CRDGroup, Kind: ShootOIDCKubeconfig_Kind}.String()
	ShootOIDCKubeconfig_KindAPIVersion   = ShootOIDCKubeconfig_Kind + "." + CRDGroupVersion.String()
	ShootOIDCKubeconfig_GroupVersionKind = CRDGroupVersion.WithKind(ShootOIDCKubeconfig_Kind)
)

func init() {
	SchemeBuilder.Register(&ShootOIDCKubeconfig{}, &ShootOIDCKubeconfigList{})
}
