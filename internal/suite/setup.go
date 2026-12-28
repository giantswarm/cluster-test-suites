package suite

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck
	. "github.com/onsi/gomega"    //nolint:staticcheck
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	cb "github.com/giantswarm/cluster-standup-teardown/v6/pkg/clusterbuilder"
	"github.com/giantswarm/cluster-standup-teardown/v6/pkg/standup"
	"github.com/giantswarm/cluster-standup-teardown/v6/pkg/values"
	"github.com/giantswarm/clustertest/v5"
	"github.com/giantswarm/clustertest/v5/pkg/application"
	"github.com/giantswarm/clustertest/v5/pkg/client"
	"github.com/giantswarm/clustertest/v5/pkg/env"
	"github.com/giantswarm/clustertest/v5/pkg/logger"
	"github.com/giantswarm/clustertest/v5/pkg/utils"
	"github.com/giantswarm/clustertest/v5/pkg/wait"
	corev1 "k8s.io/api/core/v1"
	apierror "k8s.io/apimachinery/pkg/api/errors"
	capi "sigs.k8s.io/cluster-api/api/core/v1beta2"
	cr "sigs.k8s.io/controller-runtime/pkg/client"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/giantswarm/cluster-test-suites/v7/internal/state"
)

// Options controls optional Setup behavior.
type Options struct {
	// ExtraClusterValuesFn, if set, returns an additional YAML values string to merge
	// on top of ./test_data/cluster_values.yaml. Returning "" skips the overlay. Used
	// by suites that need to apply overrides conditionally (e.g. release-version-gated
	// schema fields).
	ExtraClusterValuesFn func() (string, error)

	// SuiteSlug, if set, is appended to crust-gather snapshot tags so snapshots from
	// different providers and test configurations are easy to identify in the registry.
	// Use WithSuiteIdentifier to set this. When empty the tag has no suite suffix.
	SuiteSlug string

	// TeardownTimeout bounds the AfterSuite cleanup (PV cleanup plus cluster deletion).
	// Defaults to DefaultTeardownTimeout when unset. Providers whose clusters take longer
	// to delete (e.g. AKS) can raise it with WithTeardownTimeout.
	TeardownTimeout time.Duration

	// SkipBeforeStandupFn, if set, is called with the cluster about to be created. A
	// non-empty reason skips the whole suite before any cluster is built. It isn't
	// called for an existing cluster (E2E_WC_NAME). Use WithSkipBeforeStandup to set
	// this.
	SkipBeforeStandupFn func(cluster *application.Cluster) (reason string, err error)
}

// Option mutates Options.
type Option func(*Options)

// WithExtraClusterValues registers a callback that may return extra cluster-values YAML
// to merge on top of ./test_data/cluster_values.yaml.
func WithExtraClusterValues(fn func() (string, error)) Option {
	return func(o *Options) { o.ExtraClusterValuesFn = fn }
}

// WithSkipBeforeStandup registers a check that can skip the whole suite before the test
// cluster is created, e.g. when the release under test doesn't ship what the suite tests.
// It isn't called for an existing cluster (E2E_WC_NAME).
// An error is logged and the suite runs, so a failing lookup never hides a test.
func WithSkipBeforeStandup(fn func(cluster *application.Cluster) (reason string, err error)) Option {
	return func(o *Options) { o.SkipBeforeStandupFn = fn }
}

// WithTeardownTimeout overrides how long the AfterSuite cleanup is allowed to take.
func WithTeardownTimeout(d time.Duration) Option {
	return func(o *Options) { o.TeardownTimeout = d }
}

const (
	CrustGatherRegistry   = "crustgatherci.azurecr.io"
	CrustGatherRepository = "snapshots"

	// DefaultTeardownTimeout is how long the AfterSuite cleanup may take unless a suite
	// overrides it with WithTeardownTimeout.
	DefaultTeardownTimeout = 1 * time.Hour
)

// hasFailures tracks whether any test spec has failed during the suite run.
// Set by ReportAfterEach, checked in AfterSuite to trigger crust-gather collection.
var hasFailures bool

// beforeSuiteFailed tracks whether BeforeSuite failed (e.g. cluster standup or app install
// timed out). ReportAfterEach only fires for specs, so BeforeSuite failures would otherwise
// be invisible to the hasFailures check. Set by the BeforeSuite defer alongside the existing
// debug-logging path.
var beforeSuiteFailed bool

// Setup handles the creation of the BeforeSuite and AfterSuite handlers. This covers the creations and cleanup of the test cluster.
// `clusterReadyFns` can be provided if the cluster requires custom checks for cluster-ready status. If not provided the cluster will
// be checked for at least a single control plane node being marked as ready.
func Setup(isUpgrade bool, clusterBuilder cb.ClusterBuilder, clusterReadyFns ...func(client *client.Client)) {
	SetupWithOptions(isUpgrade, clusterBuilder, nil, clusterReadyFns...)
}

// detectSuiteSlug derives a provider/suite slug from the path of the running test
// binary. The Tekton pipeline invokes each suite as e.g.
// /app/providers/capa/standard/capa.test, so the path already encodes the two
// directory levels we need. Returns "capa-standard" for that input, or "" if the
// executable path doesn't contain a recognisable providers/ segment — in which case
// no suite suffix is added to the snapshot tag.
func detectSuiteSlug() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	const marker = "providers/"
	idx := strings.Index(exe, marker)
	if idx < 0 {
		return ""
	}
	// Strip the binary filename, keeping only the provider/suite path segments.
	// e.g. "capa/standard/capa.test" → "capa/standard"
	path := exe[idx+len(marker):]
	if i := strings.LastIndex(path, "/"); i >= 0 {
		path = path[:i]
	}
	path = strings.Trim(path, "/")
	if path == "" {
		return ""
	}
	return strings.ToLower(strings.ReplaceAll(path, "/", "-"))
}

// SetupWithOptions is like Setup but accepts functional options.
func SetupWithOptions(isUpgrade bool, clusterBuilder cb.ClusterBuilder, opts []Option, clusterReadyFns ...func(client *client.Client)) {
	o := &Options{}
	for _, opt := range opts {
		opt(o)
	}
	if o.SuiteSlug == "" {
		o.SuiteSlug = detectSuiteSlug()
	}
	if o.TeardownTimeout == 0 {
		o.TeardownTimeout = DefaultTeardownTimeout
	}
	ReportAfterEach(func(report SpecReport) {
		if report.Failed() {
			hasFailures = true
		}
	})

	BeforeSuite(func() {
		logger.LogWriter = GinkgoWriter
		state.SetContext(context.Background())

		if isUpgrade {
			overrideVersions := strings.TrimSpace(os.Getenv(env.OverrideVersions))
			if overrideVersions == "" {
				// We're not using override versions, so we must be using release versions.
				// We call GetUpgradeReleasesToTest to resolve the 'from' and 'to' versions.
				// This function also handles the "previous_major" magic value.
				provider, err := getProviderFromBuilder(clusterBuilder)
				if err != nil {
					Fail(fmt.Sprintf("failed to get provider from cluster builder: %s", err))
				}
				from, to, err := utils.GetUpgradeReleasesToTest(provider)
				if err != nil {
					Skip(fmt.Sprintf("failed to get upgrade releases to test: %s", err))
					return
				}

				if to == "" {
					// If there's no target release 'to', we can't run an upgrade test.
					// This is the expected case for PRs to this repo which don't have release context.
					Skip("Skipping upgrade test as no release version was provided")
					return
				}

				// Check if we were looking for a previous major release but got an empty 'from' version.
				// This happens when we're drafting the first release of a new major version.
				if from == "" {
					preUpgrade := os.Getenv(env.ReleasePreUpgradeVersion)
					if preUpgrade == "previous_major" || preUpgrade == "first_previous_major" {
						Skip("Skipping upgrade test as this is the first release of a new major version")
					} else {
						Skip("Skipping standard upgrade test as no previous release was found in this major version")
					}
					return
				}

				// Set the concrete, resolved versions back into the environment, so that they can be
				// picked up by the cluster-standup-teardown library.
				os.Setenv(env.ReleasePreUpgradeVersion, from)
				os.Setenv(env.ReleaseVersion, to)
			}
		}

		framework, err := clustertest.New(clusterBuilder.KubeContext())
		Expect(err).NotTo(HaveOccurred())
		state.SetFramework(framework)

		cluster, built := loadOrBuildCluster(framework, clusterBuilder, o)

		// Only for a cluster about to be built: an existing cluster (E2E_WC_NAME) runs
		// whatever release it was created with, which GetRelease can't tell. Before
		// state.SetCluster, so AfterSuite has nothing to clean up after a skip.
		if built && o.SkipBeforeStandupFn != nil {
			reason, err := o.SkipBeforeStandupFn(cluster)
			if err != nil {
				logger.Log("Could not check whether to skip the suite before standup, running it: %s", err)
			} else if reason != "" {
				Skip(reason)
			}
		}
		state.SetCluster(cluster)

		// We'll use this to track if the BeforeSuite failed and if we should do extra debug logging
		setupComplete := false
		defer (func() {
			if !setupComplete {
				beforeSuiteFailed = true
				// If we fail to standup the cluster, let's grab the status of the cluster App to see if there's an error
				ctx := context.Background()
				ctx, cancel := context.WithTimeout(ctx, 1*time.Minute)
				defer cancel()

				cluster := state.GetCluster()

				logger.Log("Attempting to get debug info for Cluster App")

				clusterApp, err := framework.GetApp(ctx, cluster.ClusterApp.InstallName, cluster.ClusterApp.GetNamespace())
				if err != nil {
					logger.Log("Failed to get Cluster App: %v", err)
					return
				}

				logger.Log(
					"Cluster App status: AppVersion='%s', Version='%s', ReleaseStatus='%s', ReleaseReason='%s', LastDeployed='%v'",
					clusterApp.Status.AppVersion,
					clusterApp.Status.Version,
					clusterApp.Status.Release.Status,
					clusterApp.Status.Release.Reason,
					clusterApp.Status.Release.LastDeployed,
				)

				logger.Log("Getting events for the Cluster App")
				events, err := framework.MC().GetEventsForResource(ctx, clusterApp)
				if err != nil {
					logger.Log("Failed to get events for App: %v", err)
				} else {
					if len(events.Items) == 0 {
						logger.Log("No events found for Cluster App")
					}
					for _, event := range events.Items {
						logger.Log("Event: Reason='%s', Message='%s', Last Occurred='%v'", event.Reason, event.Message, event.LastTimestamp)
					}
				}

				if clusterApp.Status.Release.Status == "deployed" {
					logger.Log("Getting Cluster CR for the Cluster App")
					cl := &capi.Cluster{
						ObjectMeta: v1.ObjectMeta{
							Name:      cluster.Name,
							Namespace: cluster.GetNamespace(),
						},
					}

					err = framework.MC().Get(ctx, cr.ObjectKeyFromObject(cl), cl)
					if err != nil {
						logger.Log("Failed to get Cluster CR: %v", err)
					} else {
						failureReason := ""
						failureMessage := ""
						if cl.Status.Deprecated != nil && cl.Status.Deprecated.V1Beta1 != nil {
							failureReason = string(ptr.Deref(cl.Status.Deprecated.V1Beta1.FailureReason, ""))
							failureMessage = ptr.Deref(cl.Status.Deprecated.V1Beta1.FailureMessage, "")
						}
						logger.Log(
							"Cluster status: Phase='%s', FailureReason='%s', FailureMessage='%s'",
							cl.Status.Phase,
							failureReason,
							failureMessage,
						)

						for _, condition := range cl.Status.Conditions {
							logger.Log("Cluster condition with type '%s' and status '%s' - Message='%s', Reason='%s', Last Occurred='%v'", condition.Type, condition.Status, condition.Message, condition.Reason, condition.LastTransitionTime)
						}

					}
				}
			}
		})()

		cluster, err = standup.New(framework, isUpgrade, clusterReadyFns...).Standup(cluster)
		Expect(err).NotTo(HaveOccurred())
		state.SetCluster(cluster)

		// Make sure this comes last
		setupComplete = true
	})

	AfterSuite(func() {
		// Only run cleanup if framework and cluster were actually initialized
		// This prevents panics when BeforeSuite skips for any reason (PRs, first major releases, etc.)
		if state.GetFramework() == nil || state.GetCluster() == nil {
			logger.Log("Skipping cleanup as cluster/framework were not initialized")
			return
		}

		reportPodIPErrors()

		// Only collect crust-gather snapshots when there is a failure — either a spec
		// failed or BeforeSuite failed (e.g. cluster standup or app install timed out).
		// Snapshots are large and expensive to push, so we skip them on green runs.
		if hasFailures || beforeSuiteFailed {
			collectCrustGatherSnapshots(o.SuiteSlug)
		}

		// Ensure we reset the context timeout to make sure we allow plenty of time to clean up
		ctx := state.GetContext()
		ctx, _ = context.WithTimeout(ctx, o.TeardownTimeout) //nolint:govet
		state.SetContext(ctx)

		err := cleanupPVs(ctx)
		if err != nil {
			logger.Log("Failed to cleanup PVs before delete - %v", err)
		}

		Expect(state.GetFramework().DeleteCluster(state.GetContext(), state.GetCluster())).To(Succeed())
	})
}

// loadOrBuildCluster mirrors cb.LoadOrBuildCluster but allows appending an extra YAML
// overlay (via Options.ExtraClusterValuesFn) to the cluster values. Used by suites that
// need to apply overrides conditionally — e.g. release-version-gated nodepool fields
// that only exist in newer schemas. The bool reports whether the cluster is being built
// (false for an existing cluster loaded through E2E_WC_NAME).
func loadOrBuildCluster(framework *clustertest.Framework, clusterBuilder cb.ClusterBuilder, o *Options) (*application.Cluster, bool) {
	cluster, err := framework.LoadCluster()
	Expect(err).NotTo(HaveOccurred())
	if cluster != nil {
		logger.Log("Using existing cluster %s/%s", cluster.Name, cluster.GetNamespace())
		return cluster, false
	}

	clusterValues := values.MustLoadValuesFile("./test_data/cluster_values.yaml")
	overrides := []string{clusterValues}
	if o != nil && o.ExtraClusterValuesFn != nil {
		extra, err := o.ExtraClusterValuesFn()
		Expect(err).NotTo(HaveOccurred())
		if extra != "" {
			overrides = append(overrides, extra)
		}
	}

	cluster = clusterBuilder.NewClusterApp("", "", overrides)
	cluster = cb.ApplyAppOverridesFromEnv(cluster)

	// The form of the security-bundle's `dependsOn` depends on its version, which is only
	// known from the release of the cluster built above, so build the cluster again with it.
	if enablesTrivyOperator(clusterValues) {
		dependsOn := trivyOperatorDependsOnMap
		version, err := securityBundleVersion(cluster)
		if err == nil {
			dependsOn, err = trivyOperatorDependsOnValues(version)
		}
		if err != nil {
			logger.Log("Could not tell which form of dependsOn the security-bundle takes, using the map: %s", err)
			dependsOn = trivyOperatorDependsOnMap
		}
		cluster = clusterBuilder.NewClusterApp("", "", append(overrides, dependsOn))
		cluster = cb.ApplyAppOverridesFromEnv(cluster)
	}

	// Cluster Test Suites intentionally test against the latest provider cluster chart to
	// surface chart issues as early as possible. clustertest only keeps the release's pinned
	// cluster app version when no version is explicitly requested, so we opt into "latest" here.
	//
	// We must not do this when the cluster app version is pinned via E2E_OVERRIDE_VERSIONS
	// (e.g. when testing a provider cluster chart PR), otherwise the version under test would be
	// replaced by the latest released version.
	if !clusterAppOverriddenFromEnv(cluster.ClusterApp.AppName) {
		cluster = cluster.WithAppVersions("latest")
	}

	return cluster, true
}

// clusterAppOverriddenFromEnv reports whether the given cluster app (e.g. "cluster-aws") has an
// explicit version override set via the E2E_OVERRIDE_VERSIONS environment variable.
func clusterAppOverriddenFromEnv(clusterAppName string) bool {
	for _, pair := range strings.Split(os.Getenv(env.OverrideVersions), ",") {
		name := strings.TrimSpace(strings.SplitN(pair, "=", 2)[0])
		if strings.EqualFold(name, clusterAppName) {
			return true
		}
	}
	return false
}

func getProviderFromBuilder(clusterBuilder cb.ClusterBuilder) (string, error) {
	t := reflect.TypeOf(clusterBuilder)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	return getProviderFromBuilderLogic(t.PkgPath(), t.Name())
}

func getProviderFromBuilderLogic(pkgPath, structName string) (string, error) {
	// The full type name includes the package path, e.g., "github.com/giantswarm/cluster-test-suites/providers/capa.StandardBuilder"
	// We want to extract the provider part, which is the directory name after "providers/".
	parts := strings.Split(pkgPath, "/")
	if len(parts) > 2 && parts[len(parts)-2] == "providers" {
		provider := parts[len(parts)-1]

		// The EKS test suite uses the CAPA provider builders, but is considered the "eks" provider.
		// We can detect this by checking for the unique builder struct name and that it comes from the capa provider.
		if structName == "ManagedClusterBuilder" && provider == "capa" {
			return "eks", nil
		}

		// The AKS test suite uses the CAPZ managed cluster builder, but is considered the "aks" provider.
		// We can detect this by checking for the unique builder struct name and that it comes from the capz provider.
		if structName == "ManagedClusterBuilder" && provider == "capz" {
			return "aks", nil
		}

		// The CAPZ test suite has a different provider name.
		if provider == "capz" {
			return "azure", nil
		}
		// The CAPV test suite has a different provider name.
		if provider == "capv" {
			return "vsphere", nil
		}
		// The CAPVCD test suite has a different provider name.
		if provider == "capvcd" {
			return "cloud-director", nil
		}
		// The CAPMOX test suite has a different provider name.
		if provider == "capmox" {
			return "proxmox", nil
		}
		return provider, nil
	}

	return "", fmt.Errorf("could not determine provider from package path: %s", pkgPath)
}

// collectCrustGatherSnapshots collects cluster state from both the workload cluster
// and the management cluster using crust-gather, and pushes the snapshots to an OCI registry.
// This is best-effort: failures are logged but do not block cluster cleanup.
func collectCrustGatherSnapshots(suiteSlug string) {
	if _, err := exec.LookPath("crust-gather"); err != nil {
		logger.Log("crust-gather binary not found, skipping snapshot collection")
		return
	}

	cluster := state.GetCluster()
	clusterName := cluster.Name
	clusterNamespace := cluster.GetNamespace()
	username := os.Getenv("CRUST_GATHER_REGISTRY_USERNAME")
	password := os.Getenv("CRUST_GATHER_REGISTRY_PASSWORD")

	// Build the tag suffix: "<clusterName>[-<suiteSlug>]-{wc,mc}".
	// suiteSlug is set via WithSuiteIdentifier; empty means no suite suffix (backwards-compatible).
	tagPrefix := clusterName
	if suiteSlug != "" {
		tagPrefix = clusterName + "-" + suiteSlug
	}

	// wcResult and mcResult stay "failed" if writeCAPIKubeconfig fails below and
	// runCrustGather is never called for that side.
	wcResult, mcResult := "failed", "failed"

	// Collect workload cluster snapshot (full cluster).
	// Read the CAPI kubeconfig secret directly (not Teleport) to avoid proxy/auth
	// issues that crust-gather can't handle.
	// Each cluster gets its own context for the kubeconfig read, since the MC client
	// may be rate-limited after the test suite and a shared context could starve the second read.
	wcReference := fmt.Sprintf("%s/%s:%s-wc", CrustGatherRegistry, CrustGatherRepository, tagPrefix)
	wcCtx, wcCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer wcCancel()
	if wcKubeconfigPath, wcPrivate, err := writeCAPIKubeconfig(wcCtx, clusterName, clusterNamespace); err != nil {
		logger.Log("crust-gather: failed to get WC kubeconfig: %v", err)
	} else {
		defer os.Remove(wcKubeconfigPath)
		applyCrustGatherPolicyException(wcCtx, clusterName)
		wcResult = runCrustGather("WC", wcKubeconfigPath, wcReference, username, password, !wcPrivate,
			"--debug-pod-image", crustGatherDebugPodImage,
			"--exclude-kind", "Lease",
			"--exclude-kind", "EndpointSlice",
			"--exclude-kind", "ControllerRevision")
	}

	// Collect management cluster snapshot (scoped to the test cluster's namespace).
	// The MC manages itself, so its CAPI kubeconfig secret is available on the MC too.
	// GetClusterName() may return the Teleport context name (e.g., "teleport.giantswarm.io-grizzly"),
	// so we strip the prefix to get the actual cluster name for the CAPI secret lookup.
	mcName := state.GetFramework().MC().GetClusterName()
	mcName = strings.TrimPrefix(mcName, "teleport.giantswarm.io-")
	mcReference := fmt.Sprintf("%s/%s:%s-mc", CrustGatherRegistry, CrustGatherRepository, tagPrefix)
	mcCtx, mcCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer mcCancel()
	if mcKubeconfigPath, mcPrivate, err := writeCAPIKubeconfig(mcCtx, mcName, "org-giantswarm"); err != nil {
		logger.Log("crust-gather: failed to get MC kubeconfig: %v", err)
	} else {
		defer os.Remove(mcKubeconfigPath)
		// For the MC, we exclude Node resources because --include-namespace doesn't
		// filter out cluster-scoped resources. Without this, crust-gather would try
		// to create debug pods on the MC (blocked by Kyverno), and we don't want to
		// maintain a permanent PolicyException on the long-lived MC.
		mcResult = runCrustGather("MC", mcKubeconfigPath, mcReference, username, password, !mcPrivate,
			"--include-namespace", clusterNamespace,
			"--exclude-kind", "Node")
	}

	logger.Log("crust-gather: SUMMARY wc=%s mc=%s", wcResult, mcResult)
}

// writeCAPIKubeconfig reads the CAPI kubeconfig secret for the given cluster from the MC
// and writes it to a temp file. Returns the file path, whether the API server endpoint is
// private, and any error. Caller is responsible for cleanup.
func writeCAPIKubeconfig(ctx context.Context, clusterName, namespace string) (string, bool, error) {
	var secret corev1.Secret
	err := state.GetFramework().MC().Get(ctx, cr.ObjectKeyFromObject(&corev1.Secret{
		ObjectMeta: v1.ObjectMeta{
			Name:      fmt.Sprintf("%s-kubeconfig", clusterName),
			Namespace: namespace,
		},
	}), &secret)
	if err != nil {
		return "", false, fmt.Errorf("failed to get CAPI kubeconfig secret: %w", err)
	}

	kubeconfig := secret.Data["value"]
	if len(kubeconfig) == 0 {
		return "", false, fmt.Errorf("CAPI kubeconfig secret %s/%s-kubeconfig has empty 'value' key", namespace, clusterName)
	}

	f, err := os.CreateTemp("", fmt.Sprintf("crust-gather-%s-kubeconfig-*", clusterName))
	if err != nil {
		return "", false, fmt.Errorf("failed to create temp file: %w", err)
	}

	if _, err := f.Write(kubeconfig); err != nil {
		os.Remove(f.Name())
		return "", false, fmt.Errorf("failed to write kubeconfig: %w", err)
	}
	f.Close()

	return f.Name(), hasPrivateEndpoint(kubeconfig), nil
}

// applyCrustGatherPolicyException creates a Kyverno PolicyException on the workload cluster
// so that crust-gather's privileged debug pods (used for node log collection) are allowed
// despite the cluster's pod security policies. This is best-effort: if Kyverno isn't
// installed or the apply fails, we log and continue. Without the exception, debug pod
// creation fails but the rest of the resource collection still works.
func applyCrustGatherPolicyException(ctx context.Context, wcClusterName string) {
	wcClient, err := state.GetFramework().WC(wcClusterName)
	if err != nil {
		logger.Log("crust-gather: failed to get WC client for policy exception: %v", err)
		return
	}

	policyException := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "kyverno.io/v2",
			"kind":       "PolicyException",
			"metadata": map[string]interface{}{
				"name":      "crust-gather-debug-pods",
				"namespace": "policy-exceptions",
			},
			"spec": map[string]interface{}{
				"exceptions": []interface{}{
					map[string]interface{}{"policyName": "disallow-capabilities-strict", "ruleNames": []interface{}{"require-drop-all"}},
					map[string]interface{}{"policyName": "disallow-host-namespaces", "ruleNames": []interface{}{"host-namespaces"}},
					map[string]interface{}{"policyName": "disallow-host-path", "ruleNames": []interface{}{"host-path"}},
					map[string]interface{}{"policyName": "disallow-privilege-escalation", "ruleNames": []interface{}{"privilege-escalation"}},
					map[string]interface{}{"policyName": "require-run-as-nonroot", "ruleNames": []interface{}{"run-as-non-root"}},
					map[string]interface{}{"policyName": "restrict-seccomp-strict", "ruleNames": []interface{}{"check-seccomp-strict"}},
					map[string]interface{}{"policyName": "restrict-volume-types", "ruleNames": []interface{}{"restricted-volumes"}},
				},
				"match": map[string]interface{}{
					"any": []interface{}{
						map[string]interface{}{
							"resources": map[string]interface{}{
								"kinds":      []interface{}{"Pod"},
								"namespaces": []interface{}{"default"},
							},
						},
					},
				},
			},
		},
	}
	policyException.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "kyverno.io",
		Version: "v2",
		Kind:    "PolicyException",
	})

	if err := wcClient.Create(ctx, policyException); err != nil && !apierror.IsAlreadyExists(err) {
		logger.Log("crust-gather: failed to create Kyverno PolicyException (debug pod collection may be blocked): %v", err)
		return
	}
	logger.Log("crust-gather: applied Kyverno PolicyException for debug pods on WC")
}

// crustGatherDebugPodImage is the image of the pods that collect the node logs. By default
// crust-gather uses busybox from Docker Hub, which clusters in China can't pull reliably.
const crustGatherDebugPodImage = "gsoci.azurecr.io/giantswarm/busybox:1.38.0"

// crustGatherFullAttempts bounds the full-fidelity retry cascade in runCrustGather.
// crust-gather's own retry policy for individual resource fetches is unbounded, only the
// outer --duration stops a stuck fetch. When --duration fires, crust-gather pushes what it
// collected so far and exits with an error, so another attempt may still get everything.
const crustGatherFullAttempts = 3

// runCrustGather executes crust-gather collect and pushes the snapshot to the OCI registry,
// retrying up to crustGatherFullAttempts times. If no full-fidelity attempt pushed anything, it
// makes one last attempt without pod logs so a persistently unreachable node yields a
// resource/events archive instead of nothing. That attempt is skipped when a partial archive was
// pushed, because it would replace the pod logs in it. Errors are logged but do not cause the
// test suite to fail.
// Returns "ok" (full archive), "partial" (archive cut short by the deadline), "degraded" (archive
// without pod logs), or "failed" (no archive).
func runCrustGather(label, kubeconfig, reference, username, password string, stripProxy bool, extraArgs ...string) string {
	logger.Log("crust-gather: collecting %s snapshot -> %s", label, reference)

	var lastErr error
	partialPushed := false
	for attempt := 1; attempt <= crustGatherFullAttempts; attempt++ {
		logger.Log("crust-gather: %s attempt %d/%d", label, attempt, crustGatherFullAttempts)
		partial, err := attemptCrustGather(label, attempt, kubeconfig, reference, username, password, stripProxy, extraArgs)
		if err != nil {
			lastErr = err
			partialPushed = partialPushed || partial
			logger.Log("crust-gather: %s attempt %d/%d failed: %v", label, attempt, crustGatherFullAttempts, err)
			continue
		}
		logger.Log("crust-gather: %s snapshot pushed to %s (attempt %d/%d)", label, reference, attempt, crustGatherFullAttempts)
		return "ok"
	}

	if partialPushed {
		logger.Log("crust-gather: %s all %d attempts hit an error (%v), keeping the partial snapshot pushed to %s", label, crustGatherFullAttempts, lastErr, reference)
		return "partial"
	}

	logger.Log("crust-gather: %s all %d attempts failed (%v), retrying once without pod logs", label, crustGatherFullAttempts, lastErr)
	fallbackArgs := append(append([]string{}, extraArgs...), "--skip-logs-collection")
	if _, err := attemptCrustGather(label, crustGatherFullAttempts+1, kubeconfig, reference, username, password, stripProxy, fallbackArgs); err != nil {
		logger.Log("crust-gather: %s logs-skip fallback also failed, giving up: %v", label, err)
		return "failed"
	}
	logger.Log("crust-gather: %s snapshot pushed to %s (no pod logs)", label, reference)
	return "degraded"
}

// attemptCrustGather runs a single crust-gather collect invocation in its own working
// directory. attemptNum is used only to keep each attempt's tmpDir unique. When it returns an
// error, the bool reports whether crust-gather pushed a partial archive nevertheless.
func attemptCrustGather(label string, attemptNum int, kubeconfig, reference, username, password string, stripProxy bool, extraArgs []string) (bool, error) {
	// The command timeout must be larger than the collection duration (5m)
	// to allow time for the OCI push after collection finishes.
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()

	// crust-gather writes collected resources to a local directory before pushing to OCI.
	// We set cmd.Dir to a unique tmpdir so crust-gather has a writable working directory
	// (the container's /app cwd is read-only) and it is cleaned up after the run.
	// We do not pass -f: crust-gather serve does not support that flag, so layers must
	// use the default "crust-gather/" prefix for serve --reference to read them.
	tmpDir, err := os.MkdirTemp("", fmt.Sprintf("crust-gather-%s-%d-", strings.ToLower(label), attemptNum))
	if err != nil {
		return false, fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	args := []string{
		"collect",
		"--kubeconfig", kubeconfig,
		"--reference", reference,
		"--duration", "5m",
		// Reduce noise: crust-gather's default INFO level emits thousands of
		// "Pushing layer" messages that drown the test logs. We still surface
		// genuine warnings and errors via WARN.
		"--verbosity", "WARN",
		// Limit concurrent OCI layer uploads to avoid hitting the ACR Basic tier
		// rate limit. 16 is half the default (32), balancing push speed against
		// rate limit risk.
		"--buffer-size", "16",
	}

	if username != "" && password != "" {
		args = append(args, "--username", username, "--password", password)
	}

	args = append(args, extraArgs...)

	cmd := exec.CommandContext(ctx, "crust-gather", args...)
	cmd.Dir = tmpDir
	var output bytes.Buffer
	cmd.Stdout = io.MultiWriter(GinkgoWriter, &output)
	cmd.Stderr = cmd.Stdout
	// For public endpoints, strip proxy env vars: a proxy in the environment triggers
	// the disabled kube/http-proxy feature gate in crust-gather. For private endpoints
	// the proxy is needed to route traffic through the VPN to the cluster API server.
	if stripProxy {
		cmd.Env = removeProxyEnv(os.Environ())
	}

	if err := cmd.Run(); err != nil {
		// A run that was killed may not have finished the push.
		return ctx.Err() == nil && pushedPartialArchive(output.String()), err
	}
	return false, nil
}

// pushedPartialArchive reports whether the output of a failed crust-gather run shows that it
// hit its --duration deadline and pushed what it had collected until then.
func pushedPartialArchive(output string) bool {
	return strings.Contains(output, "Deadline reached") && !strings.Contains(output, "Failed to write the archive")
}

// endpointLookupTimeout bounds each DNS lookup made by the hasPrivateEndpoint function.
// The check runs on the teardown path, so a slow resolver must not stall snapshot collection.
const endpointLookupTimeout = 2 * time.Second

// hostResolver resolves a hostname to its addresses. The hasPrivateEndpointWithResolver
// function takes one so tests do not depend on live DNS.
type hostResolver func(ctx context.Context, host string) ([]net.IP, error)

// privateDomainSuffixes lists domains that serve public names for private addresses. The
// hasPrivateEndpointWithResolver function reads them only when a lookup fails, so a deleted
// workload cluster that no longer resolves still keeps the proxy.
var privateDomainSuffixes = []string{
	"azuretest.gigantic.io",
}

// lookupHostAddresses is the hostResolver used outside tests.
func lookupHostAddresses(ctx context.Context, host string) ([]net.IP, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		ips = append(ips, addr.IP)
	}
	return ips, nil
}

// hasPrivateEndpoint reports whether the kubeconfig's API server sits on a private
// (non-routable) address. A private cluster needs the VPN proxy kept in the subprocess
// environment.
func hasPrivateEndpoint(kubeconfigData []byte) bool {
	return hasPrivateEndpointWithResolver(kubeconfigData, lookupHostAddresses)
}

// hasPrivateEndpointWithResolver is the hasPrivateEndpoint function with an injectable
// resolver. A hostname that matches no naming rule is resolved, because an Azure endpoint
// such as "apiserver.<cluster>.azuretest.gigantic.io" is a public name for an RFC1918
// address. What the resolver answers wins, and the privateDomainSuffixes slice is read
// only when it answers nothing.
func hasPrivateEndpointWithResolver(kubeconfigData []byte, resolve hostResolver) bool {
	cfg, err := clientcmd.Load(kubeconfigData)
	if err != nil {
		return false
	}

	// Names that the rules below do not settle are resolved in a second pass. A kubeconfig
	// with several cluster entries counts as private when any one entry is private.
	var unsettled []string
	for _, cluster := range cfg.Clusters {
		u, err := url.Parse(cluster.Server)
		if err != nil {
			continue
		}
		host := u.Hostname()
		if host == "" {
			continue
		}
		// A literal address is already the answer, so it is never looked up.
		if ip := net.ParseIP(host); ip != nil {
			if ip.IsPrivate() {
				return true
			}
			continue
		}
		if hasPrivateHostname(host) {
			return true
		}
		unsettled = append(unsettled, host)
	}

	for _, host := range unsettled {
		private, resolved := resolvesToPrivateAddress(host, resolve)
		if private {
			return true
		}
		if !resolved && hasPrivateDomainSuffix(host) {
			return true
		}
	}

	return false
}

// hasPrivateHostname reports whether the host follows a naming convention reserved for
// private endpoints, such as an AWS internal load balancer.
func hasPrivateHostname(host string) bool {
	lower := strings.ToLower(host)
	return strings.HasPrefix(lower, "internal-") ||
		strings.HasSuffix(lower, ".internal") ||
		strings.HasSuffix(lower, ".local")
}

// hasPrivateDomainSuffix reports whether the host sits inside a domain listed in the
// privateDomainSuffixes slice.
func hasPrivateDomainSuffix(host string) bool {
	lower := strings.ToLower(host)
	for _, suffix := range privateDomainSuffixes {
		if lower == suffix || strings.HasSuffix(lower, "."+suffix) {
			return true
		}
	}
	return false
}

// resolvesToPrivateAddress reports whether the host resolves to at least one RFC1918
// address, and whether the lookup answered at all. One private address is enough, because
// the dialer may pick it and only the proxy can reach it.
func resolvesToPrivateAddress(host string, resolve hostResolver) (private, resolved bool) {
	ctx, cancel := context.WithTimeout(context.Background(), endpointLookupTimeout)
	defer cancel()

	ips, err := resolve(ctx, host)
	if err != nil {
		logger.Log("crust-gather: could not resolve API endpoint %s, falling back to its domain: %v", host, err)
		return false, false
	}
	for _, ip := range ips {
		if ip.IsPrivate() {
			return true, true
		}
	}
	return false, true
}

func removeProxyEnv(env []string) []string {
	proxyKeys := map[string]bool{
		"HTTP_PROXY": true, "http_proxy": true,
		"HTTPS_PROXY": true, "https_proxy": true,
		"NO_PROXY": true, "no_proxy": true,
	}
	result := make([]string, 0, len(env))
	for _, e := range env {
		key := strings.SplitN(e, "=", 2)[0]
		if !proxyKeys[key] {
			result = append(result, e)
		}
	}
	return result
}

func cleanupPVs(ctx context.Context) error {
	logger.Log("Ensuring all PVs are cleaned up before deleting cluster")
	wcClient, err := state.GetFramework().WC(state.GetCluster().Name)
	if err != nil {
		logger.Log("Failed to get WC client, skipping PV cleanup - %v", err)
		return err
	}

	pvs := &corev1.PersistentVolumeList{}
	err = wcClient.List(ctx, pvs, &cr.ListOptions{})
	if err != nil {
		logger.Log("Failed to list all PVs - %v", err)
		return err
	}
	logger.Log("Attempting to clean up %d PVs", len(pvs.Items))

	for _, pv := range pvs.Items {
		logger.Log("Deleting PV '%s'...", pv.Name)
		logger.Log("%v", pv)
		err := wcClient.Delete(state.GetContext(), &pv, &cr.DeleteOptions{})
		if err != nil && !apierror.IsNotFound(err) {
			logger.Log("Failed to delete PV '%s' - %v", pv.Name, err)
		}

		err = wait.For(
			wait.IsResourceDeleted(ctx, wcClient, &pv),
			wait.WithContext(ctx),
			wait.WithTimeout(5*time.Minute),
			wait.WithInterval(wait.DefaultInterval),
		)
		if err != nil {
			logger.Log("Failed to delete PV '%s' - %v", pv.Name, err)
		}
	}

	return nil
}

//Temorary line to create a fake PR for testing which will be thrown away
