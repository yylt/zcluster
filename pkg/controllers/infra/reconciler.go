package infra

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	eosv1alpha1 "github.com/yylt/zcluster/apis/eos/v1alpha1"
	eosclient "github.com/yylt/zcluster/pkg/eos/client"
)

const (
	finalizerName  = "eos.zcluster.io/finalizer"
	infraCondition = "InfrastructureReady"
	// ClusterLabelKey labels EOSMachineDeployment resources with their owning cluster.
	ClusterLabelKey = "eos.zcluster.io/cluster"
)

// EOSClusterReconciler syncs EOSCluster resources against EOS APIs.
type EOSClusterReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	EOS    eosclient.Interface
}

// SetupWithManager registers the infra controller.
func SetupWithManager(mgr ctrl.Manager, eos eosclient.Interface) error {
	r := &EOSClusterReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
		EOS:    eos,
	}
	return ctrl.NewControllerManagedBy(mgr).
		For(&eosv1alpha1.EOSCluster{}).
		Owns(&eosv1alpha1.EOSMachineDeployment{}).
		Complete(r)
}

// Reconcile implements the controller-runtime reconcile loop.
func (r *EOSClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	cluster := &eosv1alpha1.EOSCluster{}
	if err := r.Get(ctx, req.NamespacedName, cluster); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if !cluster.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, cluster)
	}

	if err := r.ensureFinalizer(ctx, cluster); err != nil {
		return ctrl.Result{}, err
	}

	if err := r.EOS.EnsureCluster(ctx, cluster); err != nil {
		meta.SetStatusCondition(&cluster.Status.Conditions, metav1.Condition{
			Type:               infraCondition,
			Status:             metav1.ConditionFalse,
			Reason:             "EnsureClusterFailed",
			Message:            err.Error(),
			ObservedGeneration: cluster.Generation,
		})
		_ = r.Status().Update(ctx, cluster)
		return ctrl.Result{}, fmt.Errorf("ensuring cluster: %w", err)
	}

	ready, total, err := r.reconcileMachineDeployments(ctx, cluster)
	if err != nil {
		meta.SetStatusCondition(&cluster.Status.Conditions, metav1.Condition{
			Type:               infraCondition,
			Status:             metav1.ConditionFalse,
			Reason:             "EnsureMachineDeploymentFailed",
			Message:            err.Error(),
			ObservedGeneration: cluster.Generation,
		})
		_ = r.Status().Update(ctx, cluster)
		return ctrl.Result{}, err
	}

	cluster.Status.Ready = ready == total && total > 0
	meta.SetStatusCondition(&cluster.Status.Conditions, metav1.Condition{
		Type:               infraCondition,
		Status:             boolToCondition(cluster.Status.Ready),
		Reason:             "Synced",
		Message:            fmt.Sprintf("%d/%d replicas ready", ready, total),
		ObservedGeneration: cluster.Generation,
	})

	if err := r.Status().Update(ctx, cluster); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info("reconciled EOS cluster", "readyReplicas", ready, "totalReplicas", total)
	return ctrl.Result{RequeueAfter: 2 * time.Minute}, nil
}

func (r *EOSClusterReconciler) ensureFinalizer(ctx context.Context, cluster *eosv1alpha1.EOSCluster) error {
	if controllerutil.ContainsFinalizer(cluster, finalizerName) {
		return nil
	}
	controllerutil.AddFinalizer(cluster, finalizerName)
	return r.Update(ctx, cluster)
}

func (r *EOSClusterReconciler) reconcileDelete(ctx context.Context, cluster *eosv1alpha1.EOSCluster) (ctrl.Result, error) {
	var mdList eosv1alpha1.EOSMachineDeploymentList
	if err := r.List(ctx, &mdList, client.InNamespace(cluster.Namespace), client.MatchingLabels{ClusterLabelKey: cluster.Name}); err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}

	for i := range mdList.Items {
		if err := r.EOS.DeleteMachineDeployment(ctx, cluster, &mdList.Items[i]); err != nil {
			return ctrl.Result{}, err
		}
	}

	controllerutil.RemoveFinalizer(cluster, finalizerName)
	if err := r.Update(ctx, cluster); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *EOSClusterReconciler) reconcileMachineDeployments(ctx context.Context, cluster *eosv1alpha1.EOSCluster) (ready int32, total int32, err error) {
	var mdList eosv1alpha1.EOSMachineDeploymentList
	if err := r.List(ctx, &mdList, client.InNamespace(cluster.Namespace), client.MatchingLabels{ClusterLabelKey: cluster.Name}); err != nil {
		return 0, 0, err
	}

	for i := range mdList.Items {
		md := &mdList.Items[i]
		status, err := r.EOS.EnsureMachineDeployment(ctx, cluster, md)
		if err != nil {
			return ready, total, err
		}
		ready += status.ReadyReplicas
		total += status.Replicas
	}

	return ready, total, nil
}

func boolToCondition(ready bool) metav1.ConditionStatus {
	if ready {
		return metav1.ConditionTrue
	}
	return metav1.ConditionFalse
}
