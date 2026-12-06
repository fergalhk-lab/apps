package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// ConditionIAMOIDCProviderReady tells if the IAM OIDC provider for the issuer exists.
	ConditionIAMOIDCProviderReady = "IAMOIDCProviderReady"
	// ConditionDNSEndpointReady tells if the DNSEndpoint for the issuer hostname exists.
	ConditionDNSEndpointReady = "DNSEndpointReady"

	// ReasonCreated: the object of the step exists and the controller owns it. Both conditions use it.
	ReasonCreated = "Created"
	// ReasonProviderNotOwned: an ACK OpenIDConnectProvider with the name of the Cluster exists, but the Cluster does not control it.
	ReasonProviderNotOwned = "ProviderNotOwned"
	// ReasonProviderNotReady: the ACK IAM controller did not create the provider yet, or it reports an error.
	ReasonProviderNotReady = "ProviderNotReady"
	// ReasonControlPlaneEndpointNotSet: the CAPI Cluster does not exist, or CAPI did not set spec.controlPlaneEndpoint.host yet.
	ReasonControlPlaneEndpointNotSet = "ControlPlaneEndpointNotSet"
	// ReasonDNSEndpointNotOwned: a DNSEndpoint with the name of the Cluster exists, but the Cluster does not control it.
	ReasonDNSEndpointNotOwned = "DNSEndpointNotOwned"
)

// ClusterSpec is the desired state of a workload cluster's bootstrap steps.
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.oidcIssuerHostname) || (has(self.oidcIssuerHostname) && self.oidcIssuerHostname == oldSelf.oidcIssuerHostname)",message="spec.oidcIssuerHostname cannot be changed or removed once set"
type ClusterSpec struct {
	// ClusterRef refers to the CAPI Cluster in the same namespace.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="spec.clusterRef is immutable"
	ClusterRef ClusterReference `json:"clusterRef"`

	// OIDCIssuerHostname is the hostname of the service-account issuer of the
	// cluster. The issuer URL is https://<hostname>. More than one bootstrap
	// step uses it. For example, the controller creates an IAM OIDC provider for
	// the issuer URL. The controller also creates a DNS record for this hostname.
	// +optional
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^([a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?\.)+[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`
	OIDCIssuerHostname string `json:"oidcIssuerHostname,omitempty"`
}

// ClusterReference refers to a CAPI Cluster in the same namespace.
type ClusterReference struct {
	// APIVersion of the referenced Cluster, for example cluster.x-k8s.io/v1beta1.
	// +kubebuilder:validation:Pattern=`^cluster\.x-k8s\.io/[a-z0-9]+$`
	APIVersion string `json:"apiVersion"`

	// Kind of the referenced object.
	// +kubebuilder:validation:Enum=Cluster
	Kind string `json:"kind"`

	// Name of the referenced Cluster.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

// ClusterStatus is the observed state of a workload cluster's bootstrap steps.
type ClusterStatus struct {
	// ObservedGeneration is the generation that the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions holds one condition for each bootstrap step.
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// AWS holds the AWS state of the cluster.
	// +optional
	AWS *AWSStatus `json:"aws,omitempty"`
}

// AWSStatus holds the AWS state of a cluster.
type AWSStatus struct {
	// OIDCProviderARN is the ARN of the IAM OIDC provider that the ACK IAM controller created for this Cluster.
	// +optional
	OIDCProviderARN string `json:"oidcProviderARN,omitempty"`
}

// Cluster records the bootstrap steps of a CAPI workload cluster.
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=bscluster,categories=capi-bootstrapper
type Cluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ClusterSpec   `json:"spec,omitempty"`
	Status ClusterStatus `json:"status,omitempty"`
}

// ClusterList is a list of Cluster objects.
// +kubebuilder:object:root=true
type ClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Cluster `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Cluster{}, &ClusterList{})
}
