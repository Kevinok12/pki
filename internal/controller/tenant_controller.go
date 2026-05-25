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
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/go-logr/logr"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	pcmv1alpha1 "go.kl/osmp/app/kdt/tools/pki-operator/api/v1alpha1"
	"go.kl/osmp/app/kdt/tools/pki-operator/internal/pcmclient"
)

const tenantRetryCountAnnotation = "pcm.osmp.my-project.com/tenant-retry-count"

// TenantReconciler reconciles a Tenant object
type TenantReconciler struct {
	client.Client
	Scheme    *runtime.Scheme
	Workspace pcmclient.WorkspaceClient
}

// +kubebuilder:rbac:groups=pcm.osmp.my-project.com,resources=tenants,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=pcm.osmp.my-project.com,resources=tenants/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=pcm.osmp.my-project.com,resources=tenants/finalizers,verbs=update

// Reconcile observes Tenant resources and records their reconciliation status.
func (r *TenantReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	start := time.Now()

	tenant := &pcmv1alpha1.Tenant{}
	if err := r.Get(ctx, req.NamespacedName, tenant); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}
	log = log.WithValues("name", tenant.Name, "namespace", tenant.Namespace, "tenantID", tenant.Spec.TenantID)
	log.Info("Starting Tenant reconciliation")
	defer func() {
		log.Info("Finished Tenant reconciliation", "duration", time.Since(start).String())
	}()

	if tenant.ObjectMeta.DeletionTimestamp.IsZero() {
		if controllerutil.AddFinalizer(tenant, pcmv1alpha1.FinalizerTenant) {
			log.Info("Added Tenant finalizer")
			return ctrl.Result{}, r.Update(ctx, tenant)
		}
		return r.reconcileActive(ctx, tenant, log)
	}

	return r.reconcileDelete(ctx, tenant, log)
}

func (r *TenantReconciler) reconcileActive(ctx context.Context, tenant *pcmv1alpha1.Tenant, log logr.Logger) (ctrl.Result, error) {
	if err := validateTenantSpec(tenant.Spec); err != nil {
		log.Info("Tenant spec is invalid", "reason", pcmv1alpha1.ReasonTenantInvalid, "error", err.Error())
		return r.markTenantNotReady(ctx, tenant, pcmv1alpha1.ReasonTenantInvalid, err.Error(), false)
	}
	duplicates, err := r.duplicateTenants(ctx, tenant)
	if err != nil {
		return ctrl.Result{}, err
	}
	if len(duplicates) > 0 {
		msg := fmt.Sprintf("tenantId %q is already used by Tenant %q in namespace %q", tenant.Spec.TenantID, duplicates[0].Name, tenant.Namespace)
		log.Info("Tenant has duplicate tenantID", "duplicate", duplicates[0].Name)
		return r.markTenantNotReady(ctx, tenant, pcmv1alpha1.ReasonTenantDuplicate, msg, false)
	}

	workspace := pcmclient.Workspace{
		VirtualRootTenantID: tenant.Spec.VirtualRootTenantID,
		TenantID:            tenant.Spec.TenantID,
		ServerID:            tenant.Spec.ServerID,
		ServerFQDN:          tenant.Spec.ServerFQDN,
		ServerPort:          tenant.Spec.ServerPort,
	}
	log.Info("Ensuring PCM workspace", "virtualRootTenantID", tenant.Spec.VirtualRootTenantID, "serverFQDN", tenant.Spec.ServerFQDN, "serverPort", tenant.Spec.ServerPort)
	if err := r.workspaceClient().EnsureWorkspace(ctx, workspace); err != nil {
		return r.handleWorkspaceError(ctx, tenant, log, err)
	}

	log.Info("Registered PCM workspace", "virtualRootTenantID", tenant.Spec.VirtualRootTenantID)
	tenant.Status.ObservedGeneration = tenant.Generation
	tenant.Status.ObservedTenantID = tenant.Spec.TenantID
	tenant.Status.ObservedServerFQDN = tenant.Spec.ServerFQDN
	tenant.Status.ObservedServerID = tenant.Spec.ServerID
	tenant.Status.ObservedServerPort = tenant.Spec.ServerPort
	meta.SetStatusCondition(&tenant.Status.Conditions, metav1.Condition{
		Type:               pcmv1alpha1.ConditionReady,
		Status:             metav1.ConditionTrue,
		Reason:             pcmv1alpha1.ReasonWorkspaceRegistered,
		Message:            "Workspace registered",
		ObservedGeneration: tenant.Generation,
	})
	if err := r.Status().Update(ctx, tenant); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.clearTenantRetryCount(ctx, tenant); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *TenantReconciler) reconcileDelete(ctx context.Context, tenant *pcmv1alpha1.Tenant, log logr.Logger) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(tenant, pcmv1alpha1.FinalizerTenant) {
		return ctrl.Result{}, nil
	}

	children, err := r.childPKIs(ctx, tenant)
	if err != nil {
		return ctrl.Result{}, err
	}
	if len(children) > 0 {
		msg := fmt.Sprintf("Cannot delete Tenant while %d PKI resource(s) reference tenantID %q", len(children), tenant.Spec.TenantID)
		log.Info("Blocked Tenant deletion because child PKI resources still exist", "childPKICount", len(children))
		return r.markTenantNotReady(ctx, tenant, pcmv1alpha1.ReasonTenantHasChildren, msg, true)
	}

	log.Info("Deleting PCM workspace", "virtualRootTenantID", tenant.Spec.VirtualRootTenantID)
	if err := r.workspaceClient().DeleteWorkspace(ctx, tenant.Spec.VirtualRootTenantID); err != nil {
		return r.handleWorkspaceError(ctx, tenant, log, err)
	}

	log.Info("Deleted PCM workspace", "virtualRootTenantID", tenant.Spec.VirtualRootTenantID)
	controllerutil.RemoveFinalizer(tenant, pcmv1alpha1.FinalizerTenant)
	return ctrl.Result{}, r.Update(ctx, tenant)
}

func (r *TenantReconciler) childPKIs(ctx context.Context, tenant *pcmv1alpha1.Tenant) ([]pcmv1alpha1.PKI, error) {
	list := &pcmv1alpha1.PKIList{}
	if err := r.List(ctx, list, client.InNamespace(tenant.Namespace)); err != nil {
		return nil, err
	}
	children := make([]pcmv1alpha1.PKI, 0)
	for _, pki := range list.Items {
		if pki.Spec.TenantID == tenant.Spec.TenantID && pki.ObjectMeta.DeletionTimestamp.IsZero() {
			children = append(children, pki)
		}
	}
	return children, nil
}

func (r *TenantReconciler) duplicateTenants(ctx context.Context, tenant *pcmv1alpha1.Tenant) ([]pcmv1alpha1.Tenant, error) {
	list := &pcmv1alpha1.TenantList{}
	if err := r.List(ctx, list, client.InNamespace(tenant.Namespace)); err != nil {
		return nil, err
	}
	duplicates := make([]pcmv1alpha1.Tenant, 0)
	for _, item := range list.Items {
		if item.Name == tenant.Name {
			continue
		}
		if item.Spec.TenantID == tenant.Spec.TenantID && item.ObjectMeta.DeletionTimestamp.IsZero() {
			duplicates = append(duplicates, item)
		}
	}
	return duplicates, nil
}

func (r *TenantReconciler) handleWorkspaceError(ctx context.Context, tenant *pcmv1alpha1.Tenant, log logr.Logger, err error) (ctrl.Result, error) {
	var workspaceErr *pcmclient.WorkspaceError
	if errors.As(err, &workspaceErr) {
		reason := string(workspaceErr.Reason)
		if workspaceErr.Reason == pcmclient.ErrorReasonAuth {
			reason = pcmv1alpha1.ReasonPCMAuthError
		}
		if workspaceErr.Reason == pcmclient.ErrorReasonUnavailable {
			reason = pcmv1alpha1.ReasonPCMUnavailable
		}
		log.Info("PCM workspace operation failed", "reason", reason, "statusCode", workspaceErr.StatusCode, "retryable", workspaceErr.Retryable, "error", workspaceErr.Error())
		return r.markTenantNotReady(ctx, tenant, reason, workspaceErr.Error(), workspaceErr.Retryable)
	}
	log.Info("PCM workspace operation failed", "reason", pcmv1alpha1.ReasonPCMUnavailable, "retryable", true, "error", err.Error())
	return r.markTenantNotReady(ctx, tenant, pcmv1alpha1.ReasonPCMUnavailable, err.Error(), true)
}

func (r *TenantReconciler) markTenantNotReady(ctx context.Context, tenant *pcmv1alpha1.Tenant, reason, message string, retry bool) (ctrl.Result, error) {
	tenant.Status.ObservedGeneration = tenant.Generation
	meta.SetStatusCondition(&tenant.Status.Conditions, metav1.Condition{
		Type:               pcmv1alpha1.ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: tenant.Generation,
	})
	if err := r.Status().Update(ctx, tenant); err != nil {
		return ctrl.Result{}, err
	}
	if retry {
		backoff := nextTenantBackoff(tenant)
		if err := r.Update(ctx, tenant); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: backoff}, nil
	}
	return ctrl.Result{}, nil
}

func (r *TenantReconciler) clearTenantRetryCount(ctx context.Context, tenant *pcmv1alpha1.Tenant) error {
	if tenant.Annotations == nil {
		return nil
	}
	if _, ok := tenant.Annotations[tenantRetryCountAnnotation]; !ok {
		return nil
	}
	delete(tenant.Annotations, tenantRetryCountAnnotation)
	return r.Update(ctx, tenant)
}

func (r *TenantReconciler) workspaceClient() pcmclient.WorkspaceClient {
	if r.Workspace != nil {
		return r.Workspace
	}
	return pcmclient.NewWorkspaceHTTPClient("")
}

func validateTenantSpec(spec pcmv1alpha1.TenantSpec) error {
	switch {
	case spec.VirtualRootTenantID == "":
		return errors.New("virtualRootTenantId is required")
	case spec.TenantID == "":
		return errors.New("tenantId is required")
	case spec.VirtualRootTenantID != spec.TenantID:
		return errors.New("virtualRootTenantId must match tenantId")
	case spec.ServerFQDN == "":
		return errors.New("serverFqdn is required")
	case spec.ServerID == "":
		return errors.New("serverId is required")
	case spec.ServerPort < 1 || spec.ServerPort > 65535:
		return fmt.Errorf("serverPort must be between 1 and 65535")
	default:
		return nil
	}
}

func nextTenantBackoff(tenant *pcmv1alpha1.Tenant) time.Duration {
	count, _ := strconv.Atoi(tenant.Annotations[tenantRetryCountAnnotation])
	if count < 0 {
		count = 0
	}
	if tenant.Annotations == nil {
		tenant.Annotations = map[string]string{}
	}
	tenant.Annotations[tenantRetryCountAnnotation] = strconv.Itoa(count + 1)

	backoff := 5 * time.Second * time.Duration(math.Pow(2, float64(count)))
	if backoff > 5*time.Minute {
		return 5 * time.Minute
	}
	return backoff
}

// SetupWithManager sets up the controller with the Manager.
func (r *TenantReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&pcmv1alpha1.Tenant{}).
		Named("tenant").
		Complete(r)
}
