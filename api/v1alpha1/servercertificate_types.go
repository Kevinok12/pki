/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ServerCertificateSpec defines the desired state of ServerCertificate
//
// Creates server identities for a given tenant. Root tenant can be used for onprem installation.
// Server identities includes the server private key and x509 certificate, and the certificate trust chain
// (for further versions of KES agent supporting trust chains for Cloud XDR).
// The API is idempotent, if some key material for tenant is already created, it is not overwritten.
// Currently only agent server identities are supported.
//
// FIXME: Rename to ServerIdentitySpec
type ServerCertificateSpec struct {
	// tenantID identifies the upstream tenant whose PKI issues this certificate.
	// Immutable after creation.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="tenantID is immutable"
	TenantID string `json:"tenantID"`

	// +kubebuilder:validation:MinLength=1
	ServerFQDN string `json:"serverFqdn"`

	// Only "AgentServer" is supported and used by default.
	// +optional
	// +kubebuilder:default=AgentServer
	// +kubebuilder:validation:Enum=AgentServer
	ServerKind string `json:"serverKind,omitempty"`

	// Optional Agent Server id, used for consistency with Telemetry Server API
	// +optional
	ServerID string `json:"serverId"`

	// +optional
	SubjectAltNames []string `json:"subjectAltNames"`

	// rotationToken: bump this string to force a manual reissue. The reconciler
	// reissues whenever spec.rotationToken != status.observedRotationToken.
	// +optional
	RotationToken string `json:"rotationToken,omitempty"`
}

// ServerCertificateStatus defines the observed state of ServerCertificate.
type ServerCertificateStatus struct {
	// observedGeneration is the most recent generation reconciled by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// lastRotationTime is when the operator last issued a fresh certificate.
	// +optional
	LastRotationTime *metav1.Time `json:"lastRotationTime,omitempty"`

	// observedRotationToken records the spec.rotationToken value that produced
	// the currently-issued certificate.
	// +optional
	ObservedRotationToken string `json:"observedRotationToken,omitempty"`

	// conditions represent the current state of the ServerCertificate resource.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="TenantID",type=string,JSONPath=`.spec.tenantID`
// +kubebuilder:printcolumn:name="FQDN",type=string,JSONPath=`.spec.serverFqdn`
// +kubebuilder:printcolumn:name="Kind",type=string,JSONPath=`.spec.serverKind`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ServerCertificate is the Schema for the servercertificates API
type ServerCertificate struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ServerCertificate
	// +required
	Spec ServerCertificateSpec `json:"spec"`

	// status defines the observed state of ServerCertificate
	// +optional
	Status ServerCertificateStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ServerCertificateList contains a list of ServerCertificate
type ServerCertificateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ServerCertificate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ServerCertificate{}, &ServerCertificateList{})
}
