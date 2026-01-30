package v1alpha1

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestControlPlaneJobSpecDeepCopyIsolation(t *testing.T) {
	ttl := int32(60)
	spec := ControlPlaneJobSpec{
		ClusterRef:              corev1.ObjectReference{Name: "cluster-a", Namespace: "tenant-a"},
		PlaybookImage:           "registry/ansible:v1",
		ExecutionMode:           ExecutionModeParallel,
		TargetNodes:             []string{"10.0.0.1"},
		ExtraVars:               map[string]string{"foo": "bar"},
		TTLSecondsAfterFinished: &ttl,
	}

	clone := spec.DeepCopy()
	clone.TargetNodes[0] = "10.0.0.2"
	clone.ExtraVars["foo"] = "baz"
	*clone.TTLSecondsAfterFinished = 30

	if spec.TargetNodes[0] != "10.0.0.1" {
		t.Fatalf("target nodes mutated on original copy")
	}
	if spec.ExtraVars["foo"] != "bar" {
		t.Fatalf("extra vars mutated on original copy")
	}
	if *spec.TTLSecondsAfterFinished != 60 {
		t.Fatalf("ttl mutated on original copy")
	}
}

func TestControlPlaneJobStatusDeepCopyIsolation(t *testing.T) {
	started := metav1.Now()
	jobRef := corev1.ObjectReference{Name: "job-1", Namespace: "tenant-a"}
	status := ControlPlaneJobStatus{
		Phase:      JobPhaseRunning,
		JobRef:     &jobRef,
		Started:    &started,
		Conditions: []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue}},
	}

	clone := status.DeepCopy()
	clone.Phase = JobPhaseFailed
	clone.Conditions[0].Status = metav1.ConditionFalse
	clone.JobRef.Name = "job-2"

	if status.Phase != JobPhaseRunning {
		t.Fatalf("phase mutated on original copy")
	}
	if status.Conditions[0].Status != metav1.ConditionTrue {
		t.Fatalf("conditions mutated on original copy")
	}
	if status.JobRef.Name != "job-1" {
		t.Fatalf("job ref mutated on original copy")
	}
}
