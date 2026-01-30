package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	// GroupVersion is the API group + version for controlplane types.
	GroupVersion = schema.GroupVersion{Group: "controlplane.zcluster.io", Version: "v1alpha1"}
	// SchemeBuilder registers ControlPlane APIs into schemes.
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	// AddToScheme adds the controlplane types to a scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(GroupVersion,
		&ControlPlaneJob{},
		&ControlPlaneJobList{},
	)
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}

// +kubebuilder:object:root=true

// ControlPlaneJob orchestrates Kubernetes Job execution to install clusters.
type ControlPlaneJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ControlPlaneJobSpec   `json:"spec"`
	Status ControlPlaneJobStatus `json:"status,omitempty"`
}

// ControlPlaneJobSpec describes logic for triggering Jobs.
type ControlPlaneJobSpec struct {
	ClusterRef              corev1.ObjectReference `json:"clusterRef"`
	PlaybookImage           string                 `json:"playbookImage"`
	ExecutionMode           ExecutionMode          `json:"executionMode,omitempty"`
	InventoryConfig         string                 `json:"inventoryConfig,omitempty"`
	SSHSecret               string                 `json:"sshSecret,omitempty"`
	TargetNodes             []string               `json:"targetNodes,omitempty"`
	ExtraVars               map[string]string      `json:"extraVars,omitempty"`
	TTLSecondsAfterFinished *int32                 `json:"ttlSecondsAfterFinished,omitempty"`
}

// ExecutionMode selects serial/parallel/hybrid behaviors.
type ExecutionMode string

const (
	ExecutionModeSerial   ExecutionMode = "serial"
	ExecutionModeParallel ExecutionMode = "parallel"
	ExecutionModeHybrid   ExecutionMode = "hybrid"
)

// ControlPlaneJobStatus tracks execution progress.
type ControlPlaneJobStatus struct {
	Phase      JobPhase                `json:"phase,omitempty"`
	JobRef     *corev1.ObjectReference `json:"jobRef,omitempty"`
	Started    *metav1.Time            `json:"startTime,omitempty"`
	Finished   *metav1.Time            `json:"completionTime,omitempty"`
	Conditions []metav1.Condition      `json:"conditions,omitempty"`
}

// JobPhase enumerates progress.
type JobPhase string

const (
	JobPhasePending   JobPhase = "Pending"
	JobPhaseRunning   JobPhase = "Running"
	JobPhaseSucceeded JobPhase = "Succeeded"
	JobPhaseFailed    JobPhase = "Failed"
)

// +kubebuilder:object:root=true

// ControlPlaneJobList lists ControlPlaneJob.
type ControlPlaneJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ControlPlaneJob `json:"items"`
}
