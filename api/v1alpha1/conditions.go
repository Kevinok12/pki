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

const (
	ConditionReady    = "Ready"
	ConditionComplete = "Complete"
	ConditionError    = "Error"
)

const (
	FinalizerTenant            = "pcm.osmp.my-project.com/tenant-cleanup"
	FinalizerPKI               = "pcm.osmp.my-project.com/pki-cleanup"
	FinalizerClientCertificate = "pcm.osmp.my-project.com/clientcertificate-cleanup"
	FinalizerServerCertificate = "pcm.osmp.my-project.com/servercertificate-cleanup"
)

const (
	ReasonWorkspaceRegistered = "WorkspaceRegistered"
	ReasonPCMUnavailable      = "PCMUnavailable"
	ReasonPCMAuthError        = "PCMAuthError"
	ReasonTenantHasChildren   = "TenantHasChildren"
	ReasonTenantInvalid       = "TenantInvalid"
	ReasonTenantDuplicate     = "TenantDuplicate"
)
