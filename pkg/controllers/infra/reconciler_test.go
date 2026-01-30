package infra

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	eosv1alpha1 "github.com/yylt/zcluster/apis/eos/v1alpha1"
	eosclient "github.com/yylt/zcluster/pkg/eos/client"
)

func TestReconcileMarksClusterReady(t *testing.T) {
	scheme := runtime.NewScheme()
	utilruntime.Must(eosv1alpha1.AddToScheme(scheme))

	cluster := &eosv1alpha1.EOSCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "tenant", Namespace: "default"},
	}
	replicas := int32(1)
	md := &eosv1alpha1.EOSMachineDeployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tenant-md",
			Namespace: "default",
			Labels:    map[string]string{ClusterLabelKey: "tenant"},
		},
		Spec: eosv1alpha1.EOSMachineDeploymentSpec{
			Replicas: &replicas,
			Selector: metav1.LabelSelector{MatchLabels: map[string]string{"pool": "worker"}},
			Template: eosv1alpha1.EOSMachineTemplateSpec{},
		},
	}
	utilruntime.Must(controllerutil.SetControllerReference(cluster, md, scheme))

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cluster, md).Build()

	mock := &eosclient.Mock{
		EnsureMachineDeploymentFn: func(ctx context.Context, c *eosv1alpha1.EOSCluster, m *eosv1alpha1.EOSMachineDeployment) (eosclient.MachineDeploymentStatus, error) {
			return eosclient.MachineDeploymentStatus{Replicas: replicas, ReadyReplicas: replicas, UpdatedReplicas: replicas}, nil
		},
	}

	r := &EOSClusterReconciler{Client: fakeClient, Scheme: scheme, EOS: mock}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: cluster.Name, Namespace: cluster.Namespace}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("reconcile returned error: %v", err)
	}

	updatedCluster := &eosv1alpha1.EOSCluster{}
	if err := fakeClient.Get(context.Background(), types.NamespacedName{Name: cluster.Name, Namespace: cluster.Namespace}, updatedCluster); err != nil {
		t.Fatalf("get cluster: %v", err)
	}
	if !updatedCluster.Status.Ready {
		t.Fatalf("expected cluster to be ready")
	}
	if !controllerutil.ContainsFinalizer(updatedCluster, finalizerName) {
		t.Fatalf("expected finalizer to be added")
	}
}

func TestReconcileDeleteRemovesFinalizer(t *testing.T) {
	scheme := runtime.NewScheme()
	utilruntime.Must(eosv1alpha1.AddToScheme(scheme))

	now := metav1.NewTime(time.Now())
	cluster := &eosv1alpha1.EOSCluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "tenant",
			Namespace:         "default",
			Finalizers:        []string{finalizerName},
			DeletionTimestamp: &now,
		},
	}
	md := &eosv1alpha1.EOSMachineDeployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tenant-md",
			Namespace: "default",
			Labels:    map[string]string{ClusterLabelKey: "tenant"},
		},
	}
	utilruntime.Must(controllerutil.SetControllerReference(cluster, md, scheme))

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cluster, md).Build()

	deleted := false
	mock := &eosclient.Mock{
		DeleteMachineDeploymentFn: func(ctx context.Context, c *eosv1alpha1.EOSCluster, m *eosv1alpha1.EOSMachineDeployment) error {
			deleted = true
			return nil
		},
	}

	r := &EOSClusterReconciler{Client: fakeClient, Scheme: scheme, EOS: mock}
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Name: cluster.Name, Namespace: cluster.Namespace}}); err != nil {
		t.Fatalf("reconcile delete returned error: %v", err)
	}

	if !deleted {
		t.Fatalf("expected delete callback to execute")
	}

	updated := &eosv1alpha1.EOSCluster{}
	if err := fakeClient.Get(context.Background(), types.NamespacedName{Name: cluster.Name, Namespace: cluster.Namespace}, updated); err == nil {
		if controllerutil.ContainsFinalizer(updated, finalizerName) {
			t.Fatalf("expected finalizer removed")
		}
	}
}
