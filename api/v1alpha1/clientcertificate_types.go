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

// ClientCertificateSpec defines the desired state of ClientCertificate
//
// Creates a client private key and certificate used to authenticate agents during mTLS handshake.
// For onprem and feature parity, many agents for a given tenant use the same client identity (so agents group).
// For CloudXDR and future onprem, this client identity is used for bootstrap individual agent certificates.
// The API is idempotent, if some key material already exists, it is not overwritten.
//
// FIXME: Rename to AgentsClientIdentitySpec
type ClientCertificateSpec struct {
	// tenantID identifies the upstream tenant whose PKI issues this certificate.
	// Immutable after creation.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="tenantID is immutable"
	TenantID string `json:"tenantID"`

	// rotationToken: bump this string to force a manual reissue. The reconciler
	// reissues whenever spec.rotationToken != status.observedRotationToken.
	// +optional
	RotationToken string `json:"rotationToken,omitempty"`
}

// ClientCertificateStatus defines the observed state of ClientCertificate.
type ClientCertificateStatus struct {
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

	// conditions represent the current state of the ClientCertificate resource.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="TenantID",type=string,JSONPath=`.spec.tenantID`
// +kubebuilder:printcolumn:name="RotationToken",type=string,JSONPath=`.spec.rotationToken`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ClientCertificate is the Schema for the clientcertificates API
type ClientCertificate struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ClientCertificate
	// +required
	Spec ClientCertificateSpec `json:"spec"`

	// status defines the observed state of ClientCertificate
	// +optional
	Status ClientCertificateStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ClientCertificateList contains a list of ClientCertificate
type ClientCertificateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ClientCertificate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ClientCertificate{}, &ClientCertificateList{})
}
