package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	// GroupVersion is group version used to register these objects.
	GroupVersion = schema.GroupVersion{Group: "eos.zcluster.io", Version: "v1alpha1"}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme.
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	// AddToScheme adds the types to the scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(GroupVersion,
		&EOSCluster{},
		&EOSClusterList{},
		&EOSMachineTemplate{},
		&EOSMachineTemplateList{},
		&EOSMachineDeployment{},
		&EOSMachineDeploymentList{},
	)
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}

// +kubebuilder:object:root=true

// EOSCluster describes the EOS infrastructure backing a cluster.
type EOSCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   EOSClusterSpec   `json:"spec,omitempty"`
	Status EOSClusterStatus `json:"status,omitempty"`
}

// EOSClusterSpec defines heavyweight configuration for EOS resources.
type EOSClusterSpec struct {
	CloudName string `json:"cloudName"`
	Region    string `json:"region,omitempty"`

	Network EOSNetworkSpec `json:"network,omitempty"`

	ControlPlaneEndpoint Endpoint `json:"controlPlaneEndpoint,omitempty"`

	CredentialsRef *corev1.ObjectReference `json:"credentialsRef,omitempty"`
}

// EOSNetworkSpec describes network wiring for EOS.
type EOSNetworkSpec struct {
	NetworkID     string `json:"networkID,omitempty"`
	SubnetID      string `json:"subnetID,omitempty"`
	RouterID      string `json:"routerID,omitempty"`
	SecurityGroup string `json:"securityGroup,omitempty"`
}

// Endpoint is a simple host/port reference.
type Endpoint struct {
	Host string `json:"host"`
	Port int32  `json:"port"`
}

// EOSClusterStatus holds observed state of EOS resources.
type EOSClusterStatus struct {
	Ready          bool                     `json:"ready"`
	Conditions     []metav1.Condition       `json:"conditions,omitempty"`
	FailureDomains map[string]FailureDomain `json:"failureDomains,omitempty"`
}

// FailureDomain describes capacity within an availability zone.
type FailureDomain struct {
	Available    bool `json:"available"`
	ControlPlane bool `json:"controlPlane"`
}

// +kubebuilder:object:root=true

// EOSClusterList contains a list of EOSCluster.
type EOSClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []EOSCluster `json:"items"`
}

// +kubebuilder:object:root=true

// EOSMachineTemplate defines the desired state of EOSMachine for templating.
type EOSMachineTemplate struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec EOSMachineTemplateSpec `json:"spec"`
}

// EOSMachineTemplateSpec describes the template of an EOS machine.
type EOSMachineTemplateSpec struct {
	Template EOSMachineTemplateResource `json:"template"`
}

// EOSMachineTemplateResource wraps machine spec.
type EOSMachineTemplateResource struct {
	Spec EOSMachineSpec `json:"spec"`
}

// EOSMachineSpec describes VM parameters for EOS.
type EOSMachineSpec struct {
	Flavor            string                       `json:"flavor"`
	Image             string                       `json:"image"`
	SSHKeyName        string                       `json:"sshKeyName,omitempty"`
	AvailabilityZone  string                       `json:"availabilityZone,omitempty"`
	CloudConfigSecret *corev1.LocalObjectReference `json:"cloudConfigSecret,omitempty"`
	Networks          []EOSNetworkParam            `json:"networks,omitempty"`
	Metadata          map[string]string            `json:"metadata,omitempty"`
}

// EOSNetworkParam describes a network binding on a NIC.
type EOSNetworkParam struct {
	NetworkID string `json:"networkID"`
	SubnetID  string `json:"subnetID,omitempty"`
	FixedIP   string `json:"fixedIP,omitempty"`
}

// +kubebuilder:object:root=true

// EOSMachineTemplateList lists templates.
type EOSMachineTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []EOSMachineTemplate `json:"items"`
}

// +kubebuilder:object:root=true

// EOSMachineDeployment models machine rollout targeting EOS provider.
type EOSMachineDeployment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   EOSMachineDeploymentSpec   `json:"spec"`
	Status EOSMachineDeploymentStatus `json:"status,omitempty"`
}

// EOSMachineDeploymentSpec describes desired machine pools.
type EOSMachineDeploymentSpec struct {
	Replicas *int32                 `json:"replicas,omitempty"`
	Selector metav1.LabelSelector   `json:"selector"`
	Template EOSMachineTemplateSpec `json:"template"`
}

// EOSMachineDeploymentStatus describes observed pool state.
type EOSMachineDeploymentStatus struct {
	Replicas          int32              `json:"replicas"`
	ReadyReplicas     int32              `json:"readyReplicas"`
	UpdatedReplicas   int32              `json:"updatedReplicas"`
	AvailableReplicas int32              `json:"availableReplicas"`
	Conditions        []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

// EOSMachineDeploymentList lists EOSMachineDeployment.
type EOSMachineDeploymentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []EOSMachineDeployment `json:"items"`
}
