package client

import (
	"context"

	eosv1alpha1 "github.com/yylt/zcluster/apis/eos/v1alpha1"
)

// Mock implements Interface for unit tests with injectable behavior.
type Mock struct {
	EnsureClusterFn           func(context.Context, *eosv1alpha1.EOSCluster) error
	EnsureMachineDeploymentFn func(context.Context, *eosv1alpha1.EOSCluster, *eosv1alpha1.EOSMachineDeployment) (MachineDeploymentStatus, error)
	DeleteMachineDeploymentFn func(context.Context, *eosv1alpha1.EOSCluster, *eosv1alpha1.EOSMachineDeployment) error
}

func (m *Mock) EnsureCluster(ctx context.Context, cluster *eosv1alpha1.EOSCluster) error {
	if m.EnsureClusterFn != nil {
		return m.EnsureClusterFn(ctx, cluster)
	}
	return nil
}

func (m *Mock) EnsureMachineDeployment(ctx context.Context, cluster *eosv1alpha1.EOSCluster, md *eosv1alpha1.EOSMachineDeployment) (MachineDeploymentStatus, error) {
	if m.EnsureMachineDeploymentFn != nil {
		return m.EnsureMachineDeploymentFn(ctx, cluster, md)
	}
	return MachineDeploymentStatus{}, nil
}

func (m *Mock) DeleteMachineDeployment(ctx context.Context, cluster *eosv1alpha1.EOSCluster, md *eosv1alpha1.EOSMachineDeployment) error {
	if m.DeleteMachineDeploymentFn != nil {
		return m.DeleteMachineDeploymentFn(ctx, cluster, md)
	}
	return nil
}
