package v1alpha1

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestEOSMachineSpecDeepCopyIsolation(t *testing.T) {
	original := &EOSMachineSpec{
		Flavor:            "c2.medium",
		Image:             "image-1",
		Metadata:          map[string]string{"role": "cp"},
		CloudConfigSecret: &corev1.LocalObjectReference{Name: "cloud-config"},
		Networks:          []EOSNetworkParam{{NetworkID: "net-a", SubnetID: "sub-a"}},
	}

	clone := original.DeepCopy()
	clone.Flavor = "c2.large"
	clone.Metadata["role"] = "worker"
	clone.Networks[0].NetworkID = "net-b"
	clone.CloudConfigSecret.Name = "different"

	if original.Flavor != "c2.medium" {
		t.Fatalf("expected original flavor to remain unchanged, got %s", original.Flavor)
	}
	if original.Metadata["role"] != "cp" {
		t.Fatalf("metadata mutated on original copy")
	}
	if original.Networks[0].NetworkID != "net-a" {
		t.Fatalf("networks mutated on original copy")
	}
	if original.CloudConfigSecret.Name != "cloud-config" {
		t.Fatalf("cloud config secret mutated on original copy")
	}
}

func TestEOSClusterStatusDeepCopyConditions(t *testing.T) {
	now := metav1.Now()
	original := &EOSClusterStatus{
		Conditions: []metav1.Condition{{
			Type:               "Ready",
			Status:             metav1.ConditionTrue,
			LastTransitionTime: now,
		}},
		FailureDomains: map[string]FailureDomain{"az1": {Available: true}},
	}

	clone := original.DeepCopy()
	clone.Conditions[0].Status = metav1.ConditionFalse
	clone.FailureDomains["az1"] = FailureDomain{Available: false}

	if original.Conditions[0].Status != metav1.ConditionTrue {
		t.Fatalf("conditions should be independent between copies")
	}
	if !original.FailureDomains["az1"].Available {
		t.Fatalf("failure domain should be independent between copies")
	}
}
