package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// ConditionIAMOIDCProviderReady tells if the IAM OIDC provider for the issuer exists.
	ConditionIAMOIDCProviderReady = "IAMOIDCProviderReady"

	// ReasonCreated: the provider exists and the controller owns it.
	ReasonCreated = "Created"
	// ReasonProviderNotOwned: a provider for the issuer exists, but the controller did not create it for this object.
	ReasonProviderNotOwned = "ProviderNotOwned"
	// ReasonAWSError: an AWS call failed.
	ReasonAWSError = "AWSError"

	// FinalizerIAMOIDCProvider makes sure that the controller deletes the IAM OIDC provider before the object goes away.
	FinalizerIAMOIDCProvider = "cluster-api.fergal.website/iam-oidc-provider"
)

// ClusterSpec is the desired state of a workload cluster's bootstrap steps.
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.aws) || (has(self.aws) && self.aws == oldSelf.aws)",message="spec.aws cannot be changed or removed once set"
type ClusterSpec struct {
	// ClusterRef refers to the CAPI Cluster in the same namespace.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="spec.clusterRef is immutable"
	ClusterRef ClusterReference `json:"clusterRef"`

	// AWS holds the AWS settings of the cluster.
	// +optional
	AWS *AWSSpec `json:"aws,omitempty"`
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

// AWSSpec holds the AWS settings of a cluster.
type AWSSpec struct {
	// OIDCIssuerURL is the service-account issuer URL of the cluster. The controller
	// creates an IAM OIDC provider for this URL. It must use https and must have
	// no query, no fragment and no trailing slash.
	// +kubebuilder:validation:Pattern=`^https://[^/?#]+(/[^?#]*[^/?#])?$`
	// +kubebuilder:validation:MaxLength=255
	OIDCIssuerURL string `json:"oidcIssuerURL"`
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
	// OIDCProviderARN is the ARN of the IAM OIDC provider that the controller owns.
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
