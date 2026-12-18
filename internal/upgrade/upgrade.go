package upgrade

import (
	"context"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/Masterminds/semver/v3"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	kubeadm "sigs.k8s.io/cluster-api/api/controlplane/kubeadm/v1beta2"
	capi "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capiconditions "sigs.k8s.io/cluster-api/util/conditions"
	cr "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/giantswarm/cluster-standup-teardown/v6/pkg/values"
	"github.com/giantswarm/clustertest/v5/pkg/application"
	"github.com/giantswarm/clustertest/v5/pkg/client"
	"github.com/giantswarm/clustertest/v5/pkg/logger"
	"github.com/giantswarm/clustertest/v5/pkg/wait"

	"github.com/giantswarm/cluster-test-suites/v7/internal/common"
	"github.com/giantswarm/cluster-test-suites/v7/internal/helper"
	"github.com/giantswarm/cluster-test-suites/v7/internal/state"
	"github.com/giantswarm/cluster-test-suites/v7/internal/timeout"

	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck
	. "github.com/onsi/gomega"    //nolint:staticcheck
)

// nodeInfo tracks node identity for reliable roll detection
type nodeInfo struct {
	Name      string
	UID       types.UID
	CreatedAt time.Time
}

const (
	ControlPlaneTypeKubeadm      = "kubeadm"
	ControlPlaneTypeAWSManaged   = "aws-managed"
	ControlPlaneTypeAzureManaged = "azure-managed"
)

// isManagedControlPlane reports whether the given control plane type is a managed
// control plane (e.g. EKS or AKS) where the control-plane nodes are not visible in
// the workload cluster, so control-plane node checks must be skipped.
func isManagedControlPlane(cpType string) bool {
	return cpType == ControlPlaneTypeAWSManaged || cpType == ControlPlaneTypeAzureManaged
}

type TestConfig struct {
	ControlPlaneNodesTimeout     time.Duration
	WorkerNodesTimeout           time.Duration
	ObservabilityBundleInstalled bool
	SecurityBundleInstalled      bool
	ControlPlaneType             string
	// UpgradeValuesFn, if set, is called with the cluster app version the cluster is
	// upgraded to and returns cluster values to merge into the existing ones for the
	// upgrade, e.g. values that only that version knows. An empty string adds nothing.
	UpgradeValuesFn func(clusterAppVersion string) (string, error)
}

func NewTestConfigWithDefaults() *TestConfig {
	return &TestConfig{
		ControlPlaneNodesTimeout:     15 * time.Minute,
		WorkerNodesTimeout:           15 * time.Minute,
		ObservabilityBundleInstalled: true,
		SecurityBundleInstalled:      true,
		ControlPlaneType:             ControlPlaneTypeKubeadm,
	}
}

// controlPlaneUpdateSpec describes which conditions signal an in-progress and a
// completed control plane rolling update for a given provider.
type controlPlaneUpdateSpec struct {
	inProgressCondition string
	inProgressStatus    metav1.ConditionStatus
	inProgressReason    string // empty = match any reason
	completeCondition   string
	completeStatus      metav1.ConditionStatus
	completeReason      string // empty = match any reason
}

func controlPlaneUpdateSpecForType(cpType string) (controlPlaneUpdateSpec, bool) {
	switch cpType {
	case ControlPlaneTypeKubeadm:
		return controlPlaneUpdateSpec{
			inProgressCondition: kubeadm.KubeadmControlPlaneMachinesUpToDateCondition,
			inProgressStatus:    metav1.ConditionFalse,
			inProgressReason:    capi.NotUpToDateReason,
			completeCondition:   kubeadm.KubeadmControlPlaneMachinesUpToDateCondition,
			completeStatus:      metav1.ConditionTrue,
			completeReason:      "",
		}, true
	case ControlPlaneTypeAWSManaged:
		return controlPlaneUpdateSpec{
			inProgressCondition: "EKSControlPlaneUpdating",
			inProgressStatus:    metav1.ConditionTrue,
			inProgressReason:    "",
			completeCondition:   "EKSControlPlaneUpdating",
			completeStatus:      metav1.ConditionFalse,
			completeReason:      "updated",
		}, true
	case ControlPlaneTypeAzureManaged:
		// AKS uses AzureASOManagedControlPlane, which does not currently expose a
		// dedicated "updating" condition we can assert on the way EKS does. We
		// therefore skip the explicit control-plane rolling-update check for AKS.
		// Worker-node rolls during the upgrade are still covered by the node-roll
		// detection logic below.
		return controlPlaneUpdateSpec{}, false
	default:
		return controlPlaneUpdateSpec{}, false
	}
}

// kubernetesMinorVersion returns the "major.minor" part of spec.version of a control plane resource, or an empty string
// if it has no version that can be parsed.
func kubernetesMinorVersion(controlPlane *unstructured.Unstructured) string {
	version, found, err := unstructured.NestedString(controlPlane.Object, "spec", "version")
	if err != nil || !found {
		return ""
	}
	parsed, err := semver.NewVersion(version)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d.%d", parsed.Major(), parsed.Minor())
}

func Run(cfg *TestConfig) {
	Context("upgrade", func() {
		var cluster *application.Cluster
		var wcClient *client.Client
		var preUpgradeControlPlaneResourceGeneration int64
		var preUpgradeKubernetesMinorVersion string
		var initialNodes map[string]nodeInfo
		var initialNodeCount int

		preUpgradeControlPlaneResourceGeneration = 0

		BeforeAll(func() {
			var err error
			cluster = state.GetCluster()

			preUpgradeControlPlane, kcpErr := state.GetFramework().GetControlPlaneResource(state.GetContext(), cluster.Name, cluster.GetNamespace())
			Expect(kcpErr).NotTo(HaveOccurred())
			if preUpgradeControlPlane != nil {
				preUpgradeControlPlaneResourceGeneration = preUpgradeControlPlane.GetGeneration()
				preUpgradeKubernetesMinorVersion = kubernetesMinorVersion(preUpgradeControlPlane)
			}

			wcClient, err = state.GetFramework().WC(cluster.Name)
			Expect(err).NotTo(HaveOccurred())

			nodes := &corev1.NodeList{}
			err = wcClient.List(state.GetContext(), nodes)
			Expect(err).NotTo(HaveOccurred())
			initialNodes = make(map[string]nodeInfo, len(nodes.Items))
			for _, node := range nodes.Items {
				initialNodes[node.Name] = nodeInfo{
					Name:      node.Name,
					UID:       node.UID,
					CreatedAt: node.CreationTimestamp.Time,
				}
			}
			initialNodeCount = len(nodes.Items)
			logger.Log("Node roll detection - Captured %d initial nodes before upgrade", initialNodeCount)
		})

		BeforeEach(func() {
			var err error
			cluster = state.GetCluster()
			wcClient, err = state.GetFramework().WC(cluster.Name)
			Expect(err).NotTo(HaveOccurred())
		})

		It("has all the control-plane nodes running", func() {
			if isManagedControlPlane(cfg.ControlPlaneType) {
				Skip(fmt.Sprintf("Skipping control plane nodes readiness check for managed control plane type %q", cfg.ControlPlaneType))
			}

			replicas, err := state.GetFramework().GetExpectedControlPlaneReplicas(state.GetContext(), state.GetCluster().Name, state.GetCluster().GetNamespace())
			Expect(err).NotTo(HaveOccurred())

			Eventually(
				wait.ConsistentWaitCondition(
					wait.AreNumNodesReady(state.GetContext(), wcClient, int(replicas), &cr.MatchingLabels{"node-role.kubernetes.io/control-plane": ""}),
					12,
					5*time.Second,
				)).
				WithTimeout(cfg.ControlPlaneNodesTimeout).
				WithPolling(wait.DefaultInterval).
				Should(Succeed())
		})

		It("has all the worker nodes running", func() {
			values := &application.ClusterValues{}
			err := state.GetFramework().MC().GetHelmValues(cluster.Name, cluster.GetNamespace(), values)
			Expect(err).NotTo(HaveOccurred())

			Eventually(wait.Consistent(common.CheckWorkerNodesReady(state.GetContext(), wcClient, values), 12, 5*time.Second)).
				WithTimeout(cfg.WorkerNodesTimeout).
				WithPolling(wait.DefaultInterval).
				Should(Succeed())
		})

		It("has Cluster Available condition with Status='True'", func() {
			// Overriding the default timeout, when clusterReadyTimeout is set
			timeout := state.GetTestTimeout(timeout.ClusterReadyTimeout, 15*time.Minute)

			mcClient := state.GetFramework().MC()
			cluster := state.GetCluster()
			Eventually(wait.IsClusterConditionSet(state.GetContext(), mcClient, cluster.Name, cluster.GetNamespace(), capi.AvailableCondition, metav1.ConditionTrue, "")).
				WithTimeout(timeout).
				WithPolling(wait.DefaultInterval).
				Should(BeTrue())
		})

		It("has all machine pools ready and running", func() {
			mcClient := state.GetFramework().MC()
			cluster := state.GetCluster()

			machinePools, err := state.GetFramework().GetMachinePools(state.GetContext(), cluster.Name, cluster.GetNamespace())
			Expect(err).NotTo(HaveOccurred())
			if len(machinePools) == 0 {
				Skip("Machine pools are not found")
			}

			Eventually(wait.Consistent(common.CheckMachinePoolsReadyAndRunning(state.GetContext(), mcClient, cluster.Name, cluster.GetNamespace()), 5, 5*time.Second)).
				WithTimeout(30 * time.Minute).
				WithPolling(wait.DefaultInterval).
				Should(Succeed())
		})

		common.RunApps(&common.TestConfig{
			ObservabilityBundleInstalled: cfg.ObservabilityBundleInstalled,
			SecurityBundleInstalled:      cfg.SecurityBundleInstalled,
		})

		It("has all its Deployments Ready (means all replicas are running)", func() {
			Eventually(
				wait.ConsistentWaitCondition(
					wait.AreAllDeploymentsReady(state.GetContext(), wcClient),
					10,
					time.Second,
				)).
				WithTimeout(15 * time.Minute).
				WithPolling(wait.DefaultInterval).
				Should(Succeed())
		})

		It("has all its StatefulSets Ready (means all replicas are running)", func() {
			Eventually(
				wait.ConsistentWaitCondition(
					wait.AreAllStatefulSetsReady(state.GetContext(), wcClient),
					10,
					time.Second,
				)).
				WithTimeout(15 * time.Minute).
				WithPolling(wait.DefaultInterval).
				Should(Succeed())
		})

		It("has all its DaemonSets Ready (means all daemon pods are running)", func() {
			Eventually(
				wait.ConsistentWaitCondition(
					wait.AreAllDaemonSetsReady(state.GetContext(), wcClient),
					10,
					time.Second,
				)).
				WithTimeout(15 * time.Minute).
				WithPolling(wait.DefaultInterval).
				Should(Succeed())
		})

		It("has all of its Pods in the Running state", func() {
			Eventually(
				wait.ConsistentWaitCondition(
					wait.AreAllPodsInSuccessfulPhase(state.GetContext(), wcClient),
					10,
					time.Second,
				)).
				WithTimeout(15 * time.Minute).
				WithPolling(wait.DefaultInterval).
				Should(Succeed())
		})

		It("should apply new version successfully", func() {
			cluster = cluster.
				// Set app versions to `""` so that it makes use of the overrides set in the `E2E_OVERRIDE_VERSIONS` environment var
				WithAppVersions("").
				// Set release versions to `""` so that it makes use of the overrides set in the `E2E_RELEASE_VERSION` environment var
				WithRelease(application.ReleasePair{Version: "", Commit: ""})
			applyCtx, cancelApplyCtx := context.WithTimeout(state.GetContext(), 20*time.Minute)
			defer cancelApplyCtx()

			builtCluster, err := cluster.Build()
			Expect(err).NotTo(HaveOccurred())

			if cfg.UpgradeValuesFn != nil {
				version := builtCluster.Cluster.App.Spec.Version
				extra, err := cfg.UpgradeValuesFn(version)
				Expect(err).NotTo(HaveOccurred())
				if extra != "" {
					logger.Log("Adding cluster values for the upgrade to cluster app version %s:\n%s", version, extra)
					merged, err := values.Merge(builtCluster.Cluster.ConfigMap.Data["values"], extra)
					Expect(err).NotTo(HaveOccurred())
					builtCluster.Cluster.ConfigMap.Data["values"] = merged
				}
			}

			_, err = state.GetFramework().ApplyBuiltCluster(applyCtx, builtCluster)
			Expect(err).NotTo(HaveOccurred())

			Eventually(
				wait.IsAppVersion(state.GetContext(), state.GetFramework().MC(), builtCluster.Cluster.App.Name, builtCluster.Cluster.App.Namespace, builtCluster.Cluster.App.Spec.Version),
				10*time.Minute, 5*time.Second,
			).Should(BeTrue())

			Eventually(
				wait.IsAppDeployed(state.GetContext(), state.GetFramework().MC(), builtCluster.Cluster.App.Name, builtCluster.Cluster.App.Namespace),
				10*time.Minute, 5*time.Second,
			).Should(BeTrue())
		})

		It("successfully finishes the control plane nodes rolling update if it is needed", func() {
			spec, ok := controlPlaneUpdateSpecForType(cfg.ControlPlaneType)
			if !ok {
				Skip(fmt.Sprintf("No control plane update check defined for control plane type %q", cfg.ControlPlaneType))
			}

			// Check the in-progress condition on the control plane resource. Repeat the check with some waiting time,
			// so controllers have time to react to the upgrade.
			numberOfChecks := 18
			waitBetweenChecks := 10 * time.Second
			controlPlaneUpdateStarted := false
			kubernetesMinorVersionChanged := true

			for i := 0; i < numberOfChecks; i++ {
				controlPlane, err := state.GetFramework().GetControlPlaneResource(state.GetContext(), cluster.Name, cluster.GetNamespace())
				Expect(err).NotTo(HaveOccurred())

				if controlPlane == nil {
					Skip("Control plane resource not found")
				}

				if controlPlane.GetGeneration() == preUpgradeControlPlaneResourceGeneration {
					Skip("Control plane resource generation did not change, skipping rolling update test")
				}
				kubernetesMinorVersionChanged = kubernetesMinorVersion(controlPlane) != preUpgradeKubernetesMinorVersion

				// The generation changed, so a roll is expected. A fast controller can complete the
				// roll before we ever observe the in-progress condition. Treat an already-satisfied
				// complete condition as evidence the roll happened, so we verify completion below
				// instead of falsely skipping.
				if completeCond, completeErr := capiconditions.UnstructuredGet(controlPlane, spec.completeCondition); completeErr == nil && completeCond != nil &&
					completeCond.Status == spec.completeStatus && (spec.completeReason == "" || completeCond.Reason == spec.completeReason) {
					logger.Log("Control plane roll already completed (condition %s Status='%s' Reason='%s') before the in-progress condition was observed", spec.completeCondition, completeCond.Status, completeCond.Reason)
					controlPlaneUpdateStarted = true
					break
				}

				cond, condErr := capiconditions.UnstructuredGet(controlPlane, spec.inProgressCondition)
				if condErr != nil || cond == nil {
					logger.Log("Control plane condition %s is not set, expected Status='%s'", spec.inProgressCondition, spec.inProgressStatus)
				} else if cond.Status == spec.inProgressStatus && (spec.inProgressReason == "" || cond.Reason == spec.inProgressReason) {
					controlPlaneUpdateStarted = true
					break
				} else {
					logger.Log("Control plane condition %s has Status='%s' Reason='%s', expected Status='%s' Reason='%s'", spec.inProgressCondition, cond.Status, cond.Reason, spec.inProgressStatus, spec.inProgressReason)
				}

				time.Sleep(waitBetweenChecks)
			}

			if !controlPlaneUpdateStarted && cfg.ControlPlaneType == ControlPlaneTypeAWSManaged && !kubernetesMinorVersionChanged {
				// EKS only knows minor versions of Kubernetes. A new patch version in spec.version changes the
				// generation of the control plane resource, but there is nothing for EKS to update.
				Skip(fmt.Sprintf("Control plane resource generation changed, but the Kubernetes minor version is still %s and no EKS control plane update started, skipping rolling update test", preUpgradeKubernetesMinorVersion))
			}

			if !controlPlaneUpdateStarted {
				// The generation changed but we never observed the roll starting or completing.
				// Fail loudly rather than skip: a silent skip here would hide a real upgrade that
				// never progressed.
				Fail("Control plane resource generation changed but the rolling update was never observed to start or complete")
			}

			mcClient := state.GetFramework().MC()
			Eventually(
				wait.IsControlPlaneConditionSet(state.GetContext(), mcClient, cluster.Name, cluster.GetNamespace(), spec.completeCondition, spec.completeStatus, spec.completeReason),
				30*time.Minute,
				30*time.Second,
			).Should(BeTrue())
		})

		It("detects if nodes were rolled", func() {
			// Run node roll detection at the very end of the upgrade context, right before cluster deletion.
			// This ensures that old nodes have been fully removed before we check if nodes were rolled.
			// On providers with single CP nodes (like CAPV), old nodes might still be around when
			// KubeadmControlPlane reports as up-to-date, so we need to wait until the very end.
			if os.Getenv("SKIP_NODE_ROLL_DETECTION") == "true" {
				Skip("Node roll detection is disabled for this test suite.")
			}

			// Log initial nodes with UIDs for debugging
			initialNodeNames := make([]string, 0, len(initialNodes))
			for nodeName := range initialNodes {
				initialNodeNames = append(initialNodeNames, nodeName)
			}
			sort.Strings(initialNodeNames)
			logger.Log("Node roll detection - Initial nodes (%d): %v", len(initialNodes), initialNodeNames)
			for _, name := range initialNodeNames {
				info := initialNodes[name]
				logger.Log("  - %s (UID: %s, Created: %s)", name, info.UID, info.CreatedAt.Format(time.RFC3339))
			}

			rolled := false
			var rolledNodes []string
			var replacedNodes []string
			timeout := 15 * time.Minute // node rolls can take a long time in some providers
			startTime := time.Now()

			// Poll for node rolling without failing the test if it doesn't happen (e.g. scale-up)
			for {
				nodes := &corev1.NodeList{}
				if err := wcClient.List(state.GetContext(), nodes); err != nil {
					logger.Log("Failed to list nodes for roll detection: %v", err)
				} else {
					// Build current node map with UIDs
					currentNodes := make(map[string]nodeInfo, len(nodes.Items))
					currentNodeNames := make([]string, 0, len(nodes.Items))
					for _, node := range nodes.Items {
						currentNodes[node.Name] = nodeInfo{
							Name:      node.Name,
							UID:       node.UID,
							CreatedAt: node.CreationTimestamp.Time,
						}
						currentNodeNames = append(currentNodeNames, node.Name)
					}

					rolledNodes = nil
					replacedNodes = nil

					// Check each initial node
					for nodeName, initialInfo := range initialNodes {
						if currentInfo, exists := currentNodes[nodeName]; exists {
							// Node with same name exists - check if it was replaced (different UID)
							if currentInfo.UID != initialInfo.UID {
								replacedNodes = append(replacedNodes, nodeName)
								rolled = true
								logger.Log("Node %s was replaced (UID changed: %s -> %s)", nodeName, initialInfo.UID, currentInfo.UID)
							}
						} else {
							// Node no longer exists - it was rolled away
							rolledNodes = append(rolledNodes, nodeName)
							rolled = true
							logger.Log("Node %s was rolled (not found in current nodes: %v)", nodeName, currentNodeNames)
						}
					}

					// Also check for new nodes that appeared (could indicate scale-up vs roll)
					// If node count increased and no nodes were removed, it's likely a scale-up, not a roll
					if len(nodes.Items) > initialNodeCount && len(rolledNodes) == 0 && len(replacedNodes) == 0 {
						logger.Log("Node count increased from %d to %d without removing existing nodes - likely a scale-up, not a roll",
							initialNodeCount, len(nodes.Items))
					}
				}

				if rolled || time.Since(startTime) >= timeout {
					break
				}
				time.Sleep(10 * time.Second)
			}

			// Final summary
			if rolled {
				logger.Log("Node roll detection result: rolled=true (removed: %v, replaced: %v)", rolledNodes, replacedNodes)
			} else {
				logger.Log("Node roll detection result: rolled=false - all %d initial nodes still present with same UIDs", len(initialNodes))
			}
			helper.RecordNodeRolling(rolled)
		})
	})
}
