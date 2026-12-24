package common

import (
	"fmt"
	"time"

	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	"github.com/giantswarm/clustertest/v5/pkg/client"
	"github.com/giantswarm/clustertest/v5/pkg/helmrelease"
	"github.com/giantswarm/clustertest/v5/pkg/logger"
	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck
	. "github.com/onsi/gomega"    //nolint:staticcheck
	v1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	cr "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/giantswarm/cluster-test-suites/v7/internal/helper"
	"github.com/giantswarm/cluster-test-suites/v7/internal/state"
)

func runScale(autoScalingSupported bool) {
	Context("scale", func() {
		var (
			helmRelease  *helmv2.HelmRelease
			ociRepoName  string
			wcClient     *client.Client
			replicaCount int
		)

		BeforeEach(func() {
			if !autoScalingSupported {
				Skip("autoscaling is not supported")
			}

			helper.SetResponsibleTeam(helper.TeamTenet)

			var err error

			ctx := state.GetContext()

			// Building the WC client can transiently fail; retry so a blip
			// doesn't fail the spec.
			Eventually(func() error {
				wcClient, err = state.GetFramework().WC(state.GetCluster().Name)
				return err
			}).
				WithTimeout(1 * time.Minute).
				WithPolling(5 * time.Second).
				Should(Succeed())

			org := state.GetCluster().Organization
			clusterName := state.GetCluster().Name
			namespace := org.GetNamespace()

			// Get the current number of worker nodes and set the replicas to one more to force scale up.
			// The List call can transiently fail against a busy MC; retry it.
			nodes := corev1.NodeList{}
			Eventually(func() error {
				return wcClient.List(ctx, &nodes, client.DoesNotHaveLabels{"node-role.kubernetes.io/control-plane"})
			}).
				WithTimeout(1 * time.Minute).
				WithPolling(5 * time.Second).
				Should(Succeed())

			replicaCount = len(nodes.Items) + 1

			// Not shared with the hello world gateway test: that test deletes its OCIRepository just before
			// this one starts, and creating a source that is still terminating succeeds without creating it.
			ociRepoName = fmt.Sprintf("%s-scale-hello-world-chart", clusterName)
			err = helmrelease.EnsureOCIRepository(ctx, state.GetFramework().MC(), ociRepoName, namespace, "hello-world")
			Expect(err).To(BeNil())

			hrBuilder, err := helmrelease.New(
				fmt.Sprintf("%s-scale-hello-world", clusterName),
				"hello-world",
			).
				WithNamespace(namespace).
				WithReleaseName("scale-hello-world").
				WithTargetNamespace("giantswarm").
				WithOCIRepoName(ociRepoName).
				WithClusterName(clusterName).
				WithValuesFile("./test_data/scale_helloworld_values.yaml", &helmrelease.TemplateValues{
					ClusterName: clusterName,
					ExtraValues: map[string]string{
						"ReplicaCount": fmt.Sprintf("%d", replicaCount),
					},
				})
			Expect(err).To(BeNil())
			helmRelease, err = hrBuilder.Build()
			Expect(err).To(BeNil())

			err = state.GetFramework().MC().Create(ctx, helmRelease)
			Expect(err).To(BeNil())

			Eventually(helmrelease.IsHelmReleaseReady(ctx, state.GetFramework().MC(), helmRelease.GetName(), helmRelease.GetNamespace())).
				WithTimeout(5 * time.Minute).
				WithPolling(5 * time.Second).
				Should(BeTrue())
		})

		It("scales node by creating anti-affinity pods", func() {
			if !autoScalingSupported {
				Skip("autoscaling is not supported")
			}

			ctx := state.GetContext()

			expectedReplicas := fmt.Sprintf("%d", replicaCount)
			Eventually(func() (bool, error) {
				deploymentName := "scale-hello-world"
				helloDeployment := &v1.Deployment{}

				err := wcClient.Get(ctx,
					cr.ObjectKey{
						Name:      deploymentName,
						Namespace: "giantswarm",
					},
					helloDeployment,
				)
				if err != nil {
					return false, err
				}

				replicas := fmt.Sprint(helloDeployment.Status.ReadyReplicas)
				logger.Log("Checking for increased replicas. Expected: %s, Actual: %s", expectedReplicas, replicas)
				if replicas == expectedReplicas {
					return true, nil
				}

				// Logging out information about pod conditions
				pods := corev1.PodList{}
				err = wcClient.List(ctx, &pods, cr.MatchingLabels{"app.kubernetes.io/instance": deploymentName})
				if err != nil {
					return false, err
				}
				podConditionMessages := []string{}
				for _, pod := range pods.Items {
					if pod.Status.Phase != corev1.PodRunning {
						for _, condition := range pod.Status.Conditions {
							if condition.Status != corev1.ConditionTrue && condition.Message != "" {
								podConditionMessages = append(podConditionMessages, fmt.Sprintf("%s='%s'", pod.ObjectMeta.Name, condition.Message))
							}
						}
					}
				}
				logger.Log("Condition messages from non-running deployment pods: %v", podConditionMessages)

				// Logging out information about node status
				nodes := corev1.NodeList{}
				err = wcClient.List(ctx, &nodes, client.DoesNotHaveLabels{"node-role.kubernetes.io/control-plane"})
				if err != nil {
					return false, err
				}
				logger.Log("There are currently '%d' worker nodes", len(nodes.Items))
				for _, node := range nodes.Items {
					logger.Log("Worker node status: NodeName='%s', Taints='%s'", node.ObjectMeta.Name, node.Spec.Taints)
				}

				return false, nil
			}).
				WithTimeout(15 * time.Minute).
				WithPolling(10 * time.Second).
				Should(BeTrue())
		})

		AfterEach(func() {
			if !autoScalingSupported {
				Skip("autoscaling is not supported")
			}

			ctx := state.GetContext()
			err := state.GetFramework().MC().Delete(ctx, helmRelease)
			Expect(err).ShouldNot(HaveOccurred())

			err = helmrelease.DeleteOCIRepository(ctx, state.GetFramework().MC(), ociRepoName, helmRelease.GetNamespace())
			Expect(err).ShouldNot(HaveOccurred())
		})
	})
}
