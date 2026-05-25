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

package controller

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	pcmv1alpha1 "go.kl/osmp/app/kdt/tools/pki-operator/api/v1alpha1"
	"go.kl/osmp/app/kdt/tools/pki-operator/internal/pcmclient"
)

var _ = Describe("Tenant Controller", func() {
	ctx := context.Background()

	It("registers a workspace and records observed status", func() {
		workspace := &fakeWorkspaceClient{}
		reconciler := tenantReconciler(workspace)
		name := createTenant(ctx, "tenant-ready", tenantSpec("tenant-ready"))

		reconcileTenant(ctx, reconciler, name)
		reconcileTenant(ctx, reconciler, name)

		tenant := getTenant(ctx, name)
		Expect(tenant.Finalizers).To(ContainElement(pcmv1alpha1.FinalizerTenant))
		Expect(tenant.Status.ObservedGeneration).To(Equal(tenant.Generation))
		Expect(tenant.Status.ObservedTenantID).To(Equal(tenant.Spec.TenantID))
		Expect(tenant.Status.ObservedServerFQDN).To(Equal(tenant.Spec.ServerFQDN))
		Expect(tenant.Status.ObservedServerID).To(Equal(tenant.Spec.ServerID))
		Expect(tenant.Status.ObservedServerPort).To(Equal(tenant.Spec.ServerPort))
		condition := meta.FindStatusCondition(tenant.Status.Conditions, pcmv1alpha1.ConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionTrue))
		Expect(condition.Reason).To(Equal(pcmv1alpha1.ReasonWorkspaceRegistered))
		Expect(workspace.ensureCalls).To(Equal([]pcmclient.Workspace{{
			VirtualRootTenantID: "tenant-ready",
			TenantID:            "tenant-ready",
			ServerID:            "server-tenant-ready",
			ServerFQDN:          "tenant-ready.example.com",
			ServerPort:          443,
		}}))
	})

	It("updates the workspace when mutable server fields change", func() {
		workspace := &fakeWorkspaceClient{}
		reconciler := tenantReconciler(workspace)
		name := createTenant(ctx, "tenant-update", tenantSpec("tenant-update"))

		reconcileTenant(ctx, reconciler, name)
		reconcileTenant(ctx, reconciler, name)

		tenant := getTenant(ctx, name)
		tenant.Spec.ServerFQDN = "updated.example.com"
		Expect(k8sClient.Update(ctx, tenant)).To(Succeed())

		reconcileTenant(ctx, reconciler, name)
		tenant = getTenant(ctx, name)
		Expect(tenant.Status.ObservedGeneration).To(Equal(tenant.Generation))
		Expect(tenant.Status.ObservedServerFQDN).To(Equal("updated.example.com"))
		Expect(workspace.ensureCalls).To(HaveLen(2))
		Expect(workspace.ensureCalls[1].ServerFQDN).To(Equal("updated.example.com"))
	})

	It("reports retryable PCM errors without losing the finalizer", func() {
		workspace := &fakeWorkspaceClient{ensureErr: &pcmclient.WorkspaceError{
			Reason:    pcmclient.ErrorReasonUnavailable,
			Message:   "timeout contacting pcm",
			Retryable: true,
		}}
		reconciler := tenantReconciler(workspace)
		name := createTenant(ctx, "tenant-pcm-down", tenantSpec("tenant-pcm-down"))

		reconcileTenant(ctx, reconciler, name)
		result, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: name})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.RequeueAfter).NotTo(BeZero())

		tenant := getTenant(ctx, name)
		Expect(tenant.Finalizers).To(ContainElement(pcmv1alpha1.FinalizerTenant))
		condition := meta.FindStatusCondition(tenant.Status.Conditions, pcmv1alpha1.ConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(condition.Reason).To(Equal(pcmv1alpha1.ReasonPCMUnavailable))
		Expect(condition.Message).To(ContainSubstring("timeout"))
	})

	It("reports PCM authorization errors without retrying", func() {
		workspace := &fakeWorkspaceClient{ensureErr: &pcmclient.WorkspaceError{
			Reason:     pcmclient.ErrorReasonAuth,
			StatusCode: 403,
			Message:    "forbidden",
			Retryable:  false,
		}}
		reconciler := tenantReconciler(workspace)
		name := createTenant(ctx, "tenant-auth", tenantSpec("tenant-auth"))

		reconcileTenant(ctx, reconciler, name)
		result, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: name})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.RequeueAfter).To(BeZero())

		condition := meta.FindStatusCondition(getTenant(ctx, name).Status.Conditions, pcmv1alpha1.ConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(condition.Reason).To(Equal(pcmv1alpha1.ReasonPCMAuthError))
	})

	It("keeps the finalizer while PKI resources still reference the tenant", func() {
		workspace := &fakeWorkspaceClient{}
		reconciler := tenantReconciler(workspace)
		name := createTenant(ctx, "tenant-with-pki", tenantSpec("tenant-with-pki"))

		reconcileTenant(ctx, reconciler, name)
		reconcileTenant(ctx, reconciler, name)
		createPKI(ctx, "tenant-with-pki-child", "tenant-with-pki")
		Expect(k8sClient.Delete(ctx, getTenant(ctx, name))).To(Succeed())

		result, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: name})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.RequeueAfter).NotTo(BeZero())

		tenant := getTenant(ctx, name)
		Expect(tenant.Finalizers).To(ContainElement(pcmv1alpha1.FinalizerTenant))
		condition := meta.FindStatusCondition(tenant.Status.Conditions, pcmv1alpha1.ConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Reason).To(Equal(pcmv1alpha1.ReasonTenantHasChildren))
		Expect(workspace.deleteCalls).To(BeEmpty())
	})

	It("deletes the workspace and removes the finalizer when no PKI remains", func() {
		workspace := &fakeWorkspaceClient{}
		reconciler := tenantReconciler(workspace)
		name := createTenant(ctx, "tenant-delete", tenantSpec("tenant-delete"))

		reconcileTenant(ctx, reconciler, name)
		reconcileTenant(ctx, reconciler, name)
		Expect(k8sClient.Delete(ctx, getTenant(ctx, name))).To(Succeed())
		reconcileTenant(ctx, reconciler, name)

		Eventually(func(g Gomega) {
			tenant := &pcmv1alpha1.Tenant{}
			err := k8sClient.Get(ctx, name, tenant)
			g.Expect(errors.IsNotFound(err)).To(BeTrue())
		}).Should(Succeed())
		Expect(workspace.deleteCalls).To(Equal([]string{"tenant-delete"}))
	})

	It("marks duplicate tenantIDs in the same namespace as invalid", func() {
		workspace := &fakeWorkspaceClient{}
		reconciler := tenantReconciler(workspace)
		first := createTenant(ctx, "tenant-duplicate-a", tenantSpec("tenant-duplicate"))

		reconcileTenant(ctx, reconciler, first)
		reconcileTenant(ctx, reconciler, first)
		second := createTenant(ctx, "tenant-duplicate-b", tenantSpec("tenant-duplicate"))
		reconcileTenant(ctx, reconciler, second)
		reconcileTenant(ctx, reconciler, second)

		condition := meta.FindStatusCondition(getTenant(ctx, second).Status.Conditions, pcmv1alpha1.ConditionReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(condition.Reason).To(Equal(pcmv1alpha1.ReasonTenantDuplicate))
		Expect(workspace.ensureCalls).To(HaveLen(1))
	})

	It("lets CRD validation reject mismatched tenant ids", func() {
		tenant := &pcmv1alpha1.Tenant{
			ObjectMeta: metav1.ObjectMeta{Name: "tenant-id-mismatch", Namespace: "default"},
			Spec:       tenantSpec("tenant-id-mismatch"),
		}
		tenant.Spec.VirtualRootTenantID = "different"
		err := k8sClient.Create(ctx, tenant)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("virtualRootTenantId must match tenantId"))
	})

	It("lets CRD validation reject virtualRootTenantId changes", func() {
		name := createTenant(ctx, "tenant-immutable", tenantSpec("tenant-immutable"))
		tenant := getTenant(ctx, name)
		tenant.Spec.VirtualRootTenantID = "different"
		err := k8sClient.Update(ctx, tenant)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("virtualRootTenantId"))
	})

	It("lets CRD validation reject invalid server ports", func() {
		tenant := &pcmv1alpha1.Tenant{
			ObjectMeta: metav1.ObjectMeta{Name: "tenant-invalid-port", Namespace: "default"},
			Spec:       tenantSpec("tenant-invalid-port"),
		}
		tenant.Spec.ServerPort = 70000
		err := k8sClient.Create(ctx, tenant)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("serverPort"))
	})
})

func tenantReconciler(workspace pcmclient.WorkspaceClient) *TenantReconciler {
	return &TenantReconciler{
		Client:    k8sClient,
		Scheme:    k8sClient.Scheme(),
		Workspace: workspace,
	}
}

func tenantSpec(id string) pcmv1alpha1.TenantSpec {
	return pcmv1alpha1.TenantSpec{
		VirtualRootTenantID: id,
		TenantID:            id,
		ServerFQDN:          fmt.Sprintf("%s.example.com", id),
		ServerID:            fmt.Sprintf("server-%s", id),
		ServerPort:          443,
	}
}

func createTenant(ctx context.Context, name string, spec pcmv1alpha1.TenantSpec) types.NamespacedName {
	namespacedName := types.NamespacedName{Name: name, Namespace: "default"}
	tenant := &pcmv1alpha1.Tenant{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       spec,
	}
	Expect(k8sClient.Create(ctx, tenant)).To(Succeed())
	DeferCleanup(cleanupObject, tenant)
	return namespacedName
}

func createPKI(ctx context.Context, name, tenantID string) {
	pki := &pcmv1alpha1.PKI{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       pcmv1alpha1.PKISpec{TenantID: tenantID},
	}
	Expect(k8sClient.Create(ctx, pki)).To(Succeed())
	DeferCleanup(cleanupObject, pki)
}

func getTenant(ctx context.Context, name types.NamespacedName) *pcmv1alpha1.Tenant {
	tenant := &pcmv1alpha1.Tenant{}
	Expect(k8sClient.Get(ctx, name, tenant)).To(Succeed())
	return tenant
}

func reconcileTenant(ctx context.Context, reconciler *TenantReconciler, name types.NamespacedName) {
	_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: name})
	Expect(err).NotTo(HaveOccurred())
}

func cleanupObject(obj client.Object) {
	ctx := context.Background()
	current := obj.DeepCopyObject().(client.Object)
	err := k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), current)
	if errors.IsNotFound(err) {
		return
	}
	Expect(err).NotTo(HaveOccurred())
	current.SetFinalizers(nil)
	Expect(k8sClient.Update(ctx, current)).To(Succeed())
	_ = k8sClient.Delete(ctx, current)
}

type fakeWorkspaceClient struct {
	ensureCalls []pcmclient.Workspace
	deleteCalls []string
	ensureErr   error
	deleteErr   error
}

func (f *fakeWorkspaceClient) EnsureWorkspace(_ context.Context, workspace pcmclient.Workspace) error {
	f.ensureCalls = append(f.ensureCalls, workspace)
	return f.ensureErr
}

func (f *fakeWorkspaceClient) DeleteWorkspace(_ context.Context, virtualRootTenantID string) error {
	f.deleteCalls = append(f.deleteCalls, virtualRootTenantID)
	return f.deleteErr
}
