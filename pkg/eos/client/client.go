package client

import (
	"context"
	"fmt"
	"time"

	eosv1alpha1 "github.com/yylt/zcluster/apis/eos/v1alpha1"
)

// Interface abstracts EOS API operations used by the infra controller.
type Interface interface {
	EnsureCluster(ctx context.Context, cluster *eosv1alpha1.EOSCluster) error
	EnsureMachineDeployment(ctx context.Context, cluster *eosv1alpha1.EOSCluster, md *eosv1alpha1.EOSMachineDeployment) (MachineDeploymentStatus, error)
	DeleteMachineDeployment(ctx context.Context, cluster *eosv1alpha1.EOSCluster, md *eosv1alpha1.EOSMachineDeployment) error
}

// MachineDeploymentStatus summarizes EOS reported replica counts.
type MachineDeploymentStatus struct {
	Replicas        int32
	ReadyReplicas   int32
	UpdatedReplicas int32
}

// Config captures EOS endpoint configuration.
type Config struct {
	Endpoint string
}

// NewNoop creates a no-op EOS client for development tests where
// EOS endpoints are not accessible.
func NewNoop(cfg Config) Interface {
	return &noopClient{endpoint: cfg.Endpoint}
}

type noopClient struct {
	endpoint string
}

func (n *noopClient) EnsureCluster(ctx context.Context, cluster *eosv1alpha1.EOSCluster) error {
	// Simulate API latency to mimic EOS/OpenStack semantics.
	return n.errIfMissingEndpoint()
}

func (n *noopClient) EnsureMachineDeployment(ctx context.Context, cluster *eosv1alpha1.EOSCluster, md *eosv1alpha1.EOSMachineDeployment) (MachineDeploymentStatus, error) {
	if err := n.errIfMissingEndpoint(); err != nil {
		return MachineDeploymentStatus{}, err
	}
	replicas := int32(1)
	if md.Spec.Replicas != nil {
		replicas = *md.Spec.Replicas
	}
	// mimic ready state immediately for integration tests.
	return MachineDeploymentStatus{
		Replicas:        replicas,
		ReadyReplicas:   replicas,
		UpdatedReplicas: replicas,
	}, nil
}

func (n *noopClient) DeleteMachineDeployment(ctx context.Context, cluster *eosv1alpha1.EOSCluster, md *eosv1alpha1.EOSMachineDeployment) error {
	return n.errIfMissingEndpoint()
}

func (n *noopClient) errIfMissingEndpoint() error {
	if n.endpoint == "" {
		return fmt.Errorf("eos endpoint not configured")
	}
	// The noop client doesn't actually reach EOS but waits briefly to avoid busy loops.
	time.Sleep(5 * time.Millisecond)
	return nil
}
