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

// TenantSpec defines the desired state of Tenant
//
// # Register Agent Server instance associated with tenant
// +kubebuilder:validation:XValidation:rule="self.virtualRootTenantId == self.tenantId",message="virtualRootTenantId must match tenantId"
type TenantSpec struct {
	// virtualRootTenantId is used as the PCM workspace path parameter.
	// It currently mirrors tenantId because PCM requires the same identity in
	// both the path and request body.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="virtualRootTenantId is immutable"
	VirtualRootTenantID string `json:"virtualRootTenantId"`

	// tenantId is sent in the PCM workspace request body.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="tenantId is immutable"
	TenantID string `json:"tenantId"`

	// +kubebuilder:validation:MinLength=1
	ServerFQDN string `json:"serverFqdn"`

	// +kubebuilder:validation:MinLength=1
	ServerID string `json:"serverId"`

	// +optional
	// +kubebuilder:default=443
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	ServerPort int32 `json:"serverPort,omitempty"`
}

// TenantStatus defines the observed state of Tenant.
type TenantStatus struct {
	// observedGeneration is the most recent generation reconciled by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Observed fields mirror the values accepted by PCM during the last successful reconcile.
	ObservedTenantID   string `json:"observedTenantId"`
	ObservedServerFQDN string `json:"observedServerFqdn"`
	ObservedServerID   string `json:"observedServerId"`
	ObservedServerPort int32  `json:"observedServerPort"`
	ObservedServerAdd  int32  `json:"observedServerAddr"`

	// conditions represent the current state of the Tenant resource.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="TenantID",type=string,JSONPath=`.spec.tenantId`
// +kubebuilder:printcolumn:name="FQDN",type=string,JSONPath=`.spec.serverFqdn`
// +kubebuilder:printcolumn:name="Port",type=integer,JSONPath=`.spec.serverPort`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Tenant is the Schema for the tenants API
type Tenant struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of Tenant
	// +required
	Spec TenantSpec `json:"spec"`

	// status defines the observed state of Tenant
	// +optional
	Status TenantStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// TenantList contains a list of Tenant
type TenantList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Tenant `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Tenant{}, &TenantList{})
}
