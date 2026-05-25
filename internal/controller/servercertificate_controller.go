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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	pcmv1alpha1 "go.kl/osmp/app/kdt/tools/pki-operator/api/v1alpha1"
)

// ServerCertificateReconciler reconciles a ServerCertificate object
type ServerCertificateReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=pcm.osmp.my-project.com,resources=servercertificates,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=pcm.osmp.my-project.com,resources=servercertificates/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=pcm.osmp.my-project.com,resources=servercertificates/finalizers,verbs=update

// Reconcile observes ServerCertificate resources and records their reconciliation status.
func (r *ServerCertificateReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	cert := &pcmv1alpha1.ServerCertificate{}
	if err := r.Get(ctx, req.NamespacedName, cert); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if !cert.ObjectMeta.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}

	log.Info("Reconciled ServerCertificate", "name", cert.Name, "namespace", cert.Namespace, "tenantID", cert.Spec.TenantID)
	cert.Status.ObservedGeneration = cert.Generation
	cert.Status.ObservedRotationToken = cert.Spec.RotationToken
	meta.SetStatusCondition(&cert.Status.Conditions, metav1.Condition{
		Type:               pcmv1alpha1.ConditionReady,
		Status:             metav1.ConditionTrue,
		Reason:             "Reconciled",
		Message:            "ServerCertificate resource has been observed",
		ObservedGeneration: cert.Generation,
	})
	if err := r.Status().Update(ctx, cert); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ServerCertificateReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&pcmv1alpha1.ServerCertificate{}).
		Named("servercertificate").
		Complete(r)
}
