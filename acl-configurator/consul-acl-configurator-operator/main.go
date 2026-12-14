// Copyright 2024-2025 NetCracker Technology Corporation
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Netcracker/consul-acl-configurator/consul-acl-configurator-operator/util"
	"k8s.io/apimachinery/pkg/fields"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	qubershiporgv1 "github.com/Netcracker/consul-acl-configurator/consul-acl-configurator-operator/api/v1"
	"github.com/Netcracker/consul-acl-configurator/consul-acl-configurator-operator/controllers"
	//+kubebuilder:scaffold:imports
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	utilruntime.Must(qubershiporgv1.AddToScheme(scheme))
	//+kubebuilder:scaffold:scheme
}

func main() {
	var metricsAddr string
	var enableLeaderElection bool
	var probeAddr string
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	ownNamespace := os.Getenv("NAMESPACE")
	if ownNamespace == "" {
		setupLog.Error(fmt.Errorf("the NAMESPACE environment variable must be set"), "unable to get the current namespace")
		os.Exit(1)
	}
	watchNamespaces, err := getWatchNamespace()
	if err != nil {
		setupLog.Error(err, "unable to get list of watched namespaces")
		os.Exit(1)
	}

	mgrOptions := ctrl.Options{
		Scheme: scheme,
		Metrics: metricsserver.Options{
			BindAddress: metricsAddr,
		},
		WebhookServer: webhook.NewServer(webhook.Options{
			Port: 9443,
		}),
		HealthProbeBindAddress:  probeAddr,
		LeaderElection:          enableLeaderElection,
		LeaderElectionID:        fmt.Sprintf("consulacls.%s.netcracker.com", ownNamespace),
		LeaderElectionNamespace: ownNamespace,
		// Release the lease on shutdown so that the new pod of a rolling update takes over
		// without waiting for the lease to expire. The process exits right after the manager stops.
		LeaderElectionReleaseOnCancel: true,
	}

	strictNamespaceValidation, err := getStrictNamespaceValidation()
	if err != nil {
		setupLog.Error(err, "unable to read STRICT_NAMESPACE_VALIDATION")
		os.Exit(1)
	}

	configureMgrNamespaces(&mgrOptions, watchNamespaces, ownNamespace, strictNamespaceValidation)

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), mgrOptions)
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	if err = (&controllers.ConsulACLReconciler{
		Client:           mgr.GetClient(),
		Scheme:           mgr.GetScheme(),
		ResourceVersions: map[string]string{},
		OwnNamespace:     ownNamespace,

		StrictNamespaceValidation: strictNamespaceValidation,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "ConsulACL")
		os.Exit(1)
	}

	if err = (&controllers.ConsulKVReconciler{
		Client:       mgr.GetClient(),
		Scheme:       mgr.GetScheme(),
		OwnNamespace: ownNamespace,

		StrictNamespaceValidation: strictNamespaceValidation,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "ConsulKV")
		os.Exit(1)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	// The auth method is written only by the leader, like the reconcilers: a runnable that does not
	// implement LeaderElectionRunnable is started after the lease is acquired.
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		controllers.EnsureApplicationsAuthMethodWithRetry(ctx)
		return nil
	})); err != nil {
		setupLog.Error(err, "unable to add the auth method runnable")
		os.Exit(1)
	}
	// The auth method of the platform IdP is managed only when it is configured (IDP_AUTH_METHOD_NAME),
	// it is a separate runnable, so that an unavailable IdP does not delay the method of the applications.
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		controllers.EnsureIdpAuthMethodsWithRetry(ctx)
		return nil
	})); err != nil {
		setupLog.Error(err, "unable to add the IdP auth method runnable")
		os.Exit(1)
	}

	ctx := ctrl.SetupSignalHandler()
	setupLog.Info("starting ConsulACL manager")
	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "problem running ConsulACL manager")
		os.Exit(1)
	}
}

// getWatchNamespace returns the Namespace the operator should be watching for changes
func getWatchNamespace() (string, error) {
	// WatchNamespaceEnvVar is the constant for env variable WATCH_NAMESPACE
	// which specifies the Namespace to watch.
	// If the value is "*", the operator runs with cluster-wide scope.
	var watchNamespaceEnvVar = "WATCH_NAMESPACE"

	ns, found := os.LookupEnv(watchNamespaceEnvVar)
	if !found {
		return "", fmt.Errorf("%s must be set", watchNamespaceEnvVar)
	}
	return ns, nil
}

// getStrictNamespaceValidation reads STRICT_NAMESPACE_VALIDATION. The default is false.
func getStrictNamespaceValidation() (bool, error) {
	value, found := os.LookupEnv("STRICT_NAMESPACE_VALIDATION")
	if !found || strings.TrimSpace(value) == "" {
		return false, nil
	}
	return strconv.ParseBool(strings.TrimSpace(value))
}

func configureMgrNamespaces(mgrOptions *ctrl.Options, namespace string, ownNamespace string, strict bool) {
	if strings.TrimSpace(namespace) == "*" {
		// Cluster-wide watch: configure per-namespace cache filters for ConsulACL and
		// ConsulKV so each operator only caches its own CRs. Requires the
		// spec.operatorNamespace field of both kinds to be declared as
		// CRD selectableFields (k8s >= 1.30).
		//
		// - ownNamespace: no field selector — the operator processes CRs here by default
		//   (operatorNamespace typically absent for same-namespace deployments).
		// - AllNamespaces: field selector so CRs from other namespaces are only cached when
		//   operatorNamespace explicitly targets this operator.
		//
		// Without this, every operator would hold the full cluster's CR set in memory.
		//
		// In non-strict mode the operator also owns CRs without operatorNamespace in any
		// namespace. A field selector can not express "equal or empty", so the filter is
		// skipped and the owner predicate of the controllers selects the CRs instead.
		if !strict {
			return
		}
		mgrOptions.Cache.ByObject = map[client.Object]cache.ByObject{
			&qubershiporgv1.ConsulACL{}: {
				Namespaces: map[string]cache.Config{
					ownNamespace: {},
					cache.AllNamespaces: {
						FieldSelector: fields.SelectorFromSet(fields.Set{
							"spec.operatorNamespace": ownNamespace,
						}),
					},
				},
			},
			&qubershiporgv1.ConsulKV{}: {
				Namespaces: map[string]cache.Config{
					ownNamespace: {},
					cache.AllNamespaces: {
						FieldSelector: fields.SelectorFromSet(fields.Set{
							"spec.operatorNamespace": ownNamespace,
						}),
					},
				},
			},
		}
		return
	}

	namespaces := strings.Split(namespace, ",")
	if !util.Contains(ownNamespace, namespaces) {
		namespaces = append(namespaces, ownNamespace)
	}
	nsMap := make(map[string]cache.Config, len(namespaces))
	for _, ns := range namespaces {
		ns = strings.TrimSpace(ns)
		if ns == "" {
			continue
		}
		nsMap[ns] = cache.Config{}
	}
	if len(nsMap) == 0 {
		return
	}
	mgrOptions.Cache.DefaultNamespaces = nsMap
}
