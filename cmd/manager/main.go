package manager

import (
	"flag"
	"fmt"
	"os"
	"time"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/yylt/zcluster/internal/version"
	infracontrollers "github.com/yylt/zcluster/pkg/controllers/infra"
	eosclient "github.com/yylt/zcluster/pkg/eos/client"
	runtimescheme "github.com/yylt/zcluster/pkg/runtime/scheme"
)

// Execute configures and starts the controller-runtime manager.
func Execute() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "manager failed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		metricsAddr          string
		healthAddr           string
		enableLeaderElection bool
		syncPeriod           time.Duration
		kubeconfigPath       string
		eosEndpoint          string
	)

	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to")
	flag.StringVar(&healthAddr, "health-probe-bind-address", ":8081", "The address the health probe endpoint binds to")
	flag.BoolVar(&enableLeaderElection, "leader-elect", true, "Enable leader election for controller manager")
	flag.DurationVar(&syncPeriod, "sync-period", 10*time.Minute, "Resync period for informers")
	flag.StringVar(&kubeconfigPath, "kubeconfig", "", "Path to the kubeconfig to use; defaults to in-cluster config")
	flag.StringVar(&eosEndpoint, "eos-endpoint", "http://eos-api.local", "EOS API endpoint used by the infra controller")

	opts := zap.Options{Development: true}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	scheme := runtimescheme.New()

	mgrOpts := ctrl.Options{
		Scheme:                 scheme,
		Metrics:                server.Options{BindAddress: metricsAddr},
		HealthProbeBindAddress: healthAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "zcluster.eos.manager",
		Cache: cache.Options{
			SyncPeriod: &syncPeriod,
		},
	}

	restConfig, err := clientcfg(kubeconfigPath)
	if err != nil {
		return err
	}

	mgr, err := ctrl.NewManager(restConfig, mgrOpts)
	if err != nil {
		return fmt.Errorf("creating manager: %w", err)
	}

	if err := setupControllers(mgr, eosEndpoint); err != nil {
		return fmt.Errorf("setting up controllers: %w", err)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		return fmt.Errorf("registering health check: %w", err)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		return fmt.Errorf("registering ready check: %w", err)
	}

	ctrl.Log.Info("starting manager", "version", version.Version(), "gitSHA", version.GitCommit())
	return mgr.Start(ctrl.SetupSignalHandler())
}

func setupControllers(mgr ctrl.Manager, eosEndpoint string) error {
	infraClient := eosclient.NewNoop(eosclient.Config{Endpoint: eosEndpoint})
	if err := infracontrollers.SetupWithManager(mgr, infraClient); err != nil {
		return err
	}
	return nil
}

func clientcfg(path string) (*rest.Config, error) {
	if path == "" {
		return ctrl.GetConfigOrDie(), nil
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", path)
	if err != nil {
		return nil, fmt.Errorf("loading kubeconfig %s: %w", path, err)
	}
	return cfg, nil
}
