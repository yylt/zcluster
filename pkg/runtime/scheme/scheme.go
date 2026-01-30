package scheme

import (
	"sync"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	kubescheme "k8s.io/client-go/kubernetes/scheme"

	controlplanev1alpha1 "github.com/yylt/zcluster/apis/controlplane/v1alpha1"
	eosv1alpha1 "github.com/yylt/zcluster/apis/eos/v1alpha1"
)

var (
	once   sync.Once
	shared *runtime.Scheme
)

// New returns a lazily initialized runtime.Scheme shared by the manager.
func New() *runtime.Scheme {
	once.Do(func() {
		sch := runtime.NewScheme()
		mustAdd(kubescheme.AddToScheme, sch)
		mustAdd(eosv1alpha1.AddToScheme, sch)
		mustAdd(controlplanev1alpha1.AddToScheme, sch)
		shared = sch
	})
	return shared
}

type addToSchemeFunc func(*runtime.Scheme) error

func mustAdd(fn addToSchemeFunc, scheme *runtime.Scheme) {
	utilruntime.Must(fn(scheme))
}
