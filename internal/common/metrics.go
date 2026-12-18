package common

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/giantswarm/clustertest/v5/pkg/client"
	"github.com/giantswarm/clustertest/v5/pkg/logger"
	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck
	. "github.com/onsi/gomega"    //nolint:staticcheck
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	client2 "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/giantswarm/cluster-test-suites/v7/internal/helper"
	"github.com/giantswarm/cluster-test-suites/v7/internal/state"
	"github.com/giantswarm/cluster-test-suites/v7/internal/timeout"
)

const mimirUrl = "mimir-gateway.mimir.svc:80/prometheus"

func runMetrics(cfg *TestConfig) {
	Context("metrics", func() {
		var mcClient *client.Client
		var metrics []string
		var testPodName string
		var testPodNamespace string

		BeforeEach(func() {
			if !cfg.ObservabilityBundleInstalled {
				Skip("Observability bundle is not installed in this cluster configuration")
			}

			helper.SetResponsibleTeam(helper.TeamAtlas)

			mcClient = state.GetFramework().MC()

			// List of metrics that must be present.
			metrics = []string{
				// Kubelet
				"kube_node_status_condition",
				"kube_node_spec_unschedulable",
				"kube_node_created",

				// Coredns
				"coredns_dns_request_duration_seconds_count",
				"coredns_dns_request_duration_seconds_bucket",

				// Net exporter
				"network_latency_seconds_sum",

				// Cilium Agent metrics
				"cilium_version",
			}

			if cfg.ControlPlaneMetricsSupported {
				metrics = append(metrics, []string{
					// API server metrics in prometheus-rules
					"apiserver_flowcontrol_dispatched_requests_total",
					"apiserver_flowcontrol_nominal_limit_seats",
					"apiserver_request_duration_seconds_bucket",
					"apiserver_admission_webhook_request_total",
					"apiserver_admission_webhook_admission_duration_seconds_sum",
					"apiserver_admission_webhook_admission_duration_seconds_count",
					"apiserver_request_total",
					"apiserver_audit_event_total",

					// Controller manager
					"workqueue_queue_duration_seconds_count",
					"workqueue_queue_duration_seconds_bucket",

					// Scheduler
					"scheduler_scheduling_attempt_duration_seconds_count",
					"scheduler_scheduling_attempt_duration_seconds_bucket",

					// ETCD
					"etcd_request_duration_seconds_count",
					"etcd_request_duration_seconds_bucket",
				}...)
			}
		})

		It("creates test pod", func() {
			if !cfg.ObservabilityBundleInstalled {
				Skip("Observability bundle is not installed in this cluster configuration")
			}

			// Run a pod with alpine in the default namespace of the MC.
			testPodName = fmt.Sprintf("%s-metrics-test", state.GetCluster().Name)
			testPodNamespace = "default"

			err := runTestPod(mcClient, testPodName, testPodNamespace)
			Expect(err).NotTo(HaveOccurred())

			Expect(err).NotTo(HaveOccurred())
		})

		// FlakeAttempts: querying Mimir depends on the full observability
		// pipeline (scrape → ingest → query) and an ExecInPod round-trip, both
		// inherently eventually-consistent.
		It("ensure key metrics are available on mimir", FlakeAttempts(3), func() {
			if !cfg.ObservabilityBundleInstalled {
				Skip("Observability bundle is not installed in this cluster configuration")
			}

			metricsTimeout := state.GetTestTimeout(timeout.MimirMetrics, 10*time.Minute)
			for _, metric := range metrics {
				Eventually(checkMetricPresent(mcClient, metric, testPodName, testPodNamespace)).
					WithTimeout(metricsTimeout).
					WithPolling(10 * time.Second).
					Should(Succeed())
			}
		})

		It("has no network policy drops in kube-system", func() {
			if !cfg.ObservabilityBundleInstalled {
				Skip("Observability bundle is not installed in this cluster configuration")
			}

			helper.SetResponsibleTeam(helper.TeamCabbage)

			clusterID := state.GetCluster().Name
			present, err := queryMimir(mcClient, fmt.Sprintf("count(hubble_policy_verdicts_total{cluster_id=%q})", clusterID), testPodName, testPodNamespace)
			Expect(err).NotTo(HaveOccurred())
			podContext := false
			if len(present) == 0 {
				// The Azure-managed Cilium of AKS with Advanced Container Networking Services has no policy metric,
				// and its drop metric labels the pods as "namespace/pod".
				present, err = queryMimir(mcClient, fmt.Sprintf("count(hubble_flows_processed_total{cluster_id=%q})", clusterID), testPodName, testPodNamespace)
				Expect(err).NotTo(HaveOccurred())
				if len(present) == 0 {
					Skip("Hubble flow metrics are not collected on this cluster")
				}
				podContext = true
			}

			// Keep checking for longer than the query window, so a one-off burst of drops ages out.
			Eventually(checkNoPolicyDrops(mcClient, "kube-system", podContext, testPodName, testPodNamespace)).
				WithTimeout(policyDropsWindow + time.Minute).
				WithPolling(30 * time.Second).
				Should(Succeed())
		})

		It("clean up test pod", func() {
			if !cfg.ObservabilityBundleInstalled {
				Skip("Observability bundle is not installed in this cluster configuration")
			}

			err := cleanupTestPod(mcClient, testPodName, testPodNamespace)
			Expect(err).NotTo(HaveOccurred())
		})
	})
}

func checkMetricPresent(mcClient *client.Client, metric string, testPodName string, testPodNamespace string) func() error {
	return func() error {
		query := fmt.Sprintf("absent(%[1]s{cluster_id=\"%[2]s\"}) or label_replace(vector(0), \"cluster_id\", \"%[2]s\", \"\", \"\")", metric, state.GetCluster().Name)

		samples, err := queryMimir(mcClient, query, testPodName, testPodNamespace)
		if err != nil {
			return err
		}
		if len(samples) != 1 {
			return fmt.Errorf("unexpected count of results when running query %q (wanted 1, got %d)", query, len(samples))
		}

		// Second field of the sample is the value: [1681718763.145,"1"] => "1"
		str, ok := samples[0].Value[1].(string)
		if !ok {
			return fmt.Errorf("cannot cast result value to string when running query %q", query)
		}
		if str != "0" {
			return fmt.Errorf("unexpected value for query %q (wanted '0', got %q)", query, str)
		}

		logger.Log("Metric %q was found", metric)
		return nil
	}
}

type mimirSample struct {
	Metric map[string]string
	Value  []any
}

// queryMimir runs an instant query from the test pod and returns the samples of the vector result.
func queryMimir(mcClient *client.Client, query string, testPodName string, testPodNamespace string) ([]mimirSample, error) {
	cmd := []string{"wget", "-O-", "-Y", "off", "--header", "X-Scope-OrgID: anonymous|giantswarm", fmt.Sprintf("%[1]s/api/v1/query?query=%[2]s", mimirUrl, url.QueryEscape(query))}
	stdout, stderr, err := mcClient.ExecInPod(context.Background(), testPodName, testPodNamespace, "test", cmd)
	if err != nil {
		return nil, fmt.Errorf("can't exec command in pod %s: %s (stderr: %q)", testPodName, err, stderr)
	}

	response := struct {
		Status string
		Data   struct {
			ResultType string
			Result     []mimirSample
		}
	}{}
	err = json.Unmarshal([]byte(stdout), &response)
	if err != nil {
		return nil, fmt.Errorf("can't parse mimir query output: %s (output: %q)", err, stdout)
	}
	if response.Status != "success" {
		return nil, fmt.Errorf("unexpected response status %q when running query %q (output: %q)", response.Status, query, stdout)
	}
	if response.Data.ResultType != "vector" {
		return nil, fmt.Errorf("unexpected response type %q when running query %q (wanted vector, output: %q)", response.Data.ResultType, query, stdout)
	}

	return response.Data.Result, nil
}

// policyDropsWindow is how far back checkNoPolicyDrops looks for drops.
const policyDropsWindow = 5 * time.Minute

// checkNoPolicyDrops fails when Hubble saw TCP or UDP packets to or from the namespace denied by a network policy
// within policyDropsWindow. ICMP is ignored: stray ICMP errors from other nodes get denied when pods restart.
// With podContext, the drop metric has no namespace labels and names the pods as "namespace/pod" instead.
func checkNoPolicyDrops(mcClient *client.Client, namespace string, podContext bool, testPodName string, testPodNamespace string) func() error {
	return func() error {
		selector := fmt.Sprintf(`cluster_id=%q, reason=~"POLICY_DENIED|POLICY_DENY", protocol=~"TCP|UDP"`, state.GetCluster().Name)
		labels := "source_namespace, source, destination_namespace, destination, traffic_direction, protocol, reason"
		sourceMatcher := fmt.Sprintf("source_namespace=%q", namespace)
		destinationMatcher := fmt.Sprintf("destination_namespace=%q", namespace)
		if podContext {
			labels = "source, destination, protocol, reason"
			sourceMatcher = fmt.Sprintf("source=~%q", namespace+"/.+")
			destinationMatcher = fmt.Sprintf("destination=~%q", namespace+"/.+")
		}
		query := fmt.Sprintf(
			`sum by (%[1]s) (increase(hubble_drop_total{%[2]s, %[3]s}[%[5]s])) > 0 or sum by (%[1]s) (increase(hubble_drop_total{%[2]s, %[4]s}[%[5]s])) > 0`,
			labels, selector, sourceMatcher, destinationMatcher, fmt.Sprintf("%.0fs", policyDropsWindow.Seconds()),
		)

		samples, err := queryMimir(mcClient, query, testPodName, testPodNamespace)
		if err != nil {
			return err
		}
		if len(samples) == 0 {
			logger.Log("No network policy drops in namespace %q", namespace)
			return nil
		}

		var drops []string
		for _, sample := range samples {
			m := sample.Metric
			if podContext {
				drops = append(drops, fmt.Sprintf("%s %s -> %s (%s)", m["protocol"], m["source"], m["destination"], m["reason"]))
				continue
			}
			drops = append(drops, fmt.Sprintf("%s %s %s/%s -> %s/%s (%s)", m["traffic_direction"], m["protocol"], m["source_namespace"], m["source"], m["destination_namespace"], m["destination"], m["reason"]))
		}
		return fmt.Errorf("network policies dropped traffic in namespace %q in the last %s: %s", namespace, policyDropsWindow, strings.Join(drops, "; "))
	}
}

func runTestPod(mcClient *client.Client, podName string, ns string) error {
	t := true
	f := false
	userAndGroup := int64(35)

	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: ns,
		},
		Spec: corev1.PodSpec{
			SecurityContext: &corev1.PodSecurityContext{
				RunAsUser:    &userAndGroup,
				RunAsGroup:   &userAndGroup,
				RunAsNonRoot: &t,
				SeccompProfile: &corev1.SeccompProfile{
					Type: "RuntimeDefault",
				},
			},
			Containers: []corev1.Container{
				{
					Name:  "test",
					Image: "gsoci.azurecr.io/giantswarm/alpine:latest",
					Args:  []string{"sleep", "99999999"},
					SecurityContext: &corev1.SecurityContext{
						Capabilities: &corev1.Capabilities{
							Drop: []corev1.Capability{
								"ALL",
							},
						},
						AllowPrivilegeEscalation: &f,
					},
				},
			},
		},
	}
	// Check if pods exists already.
	create := false
	existing := corev1.Pod{}
	err := mcClient.Get(context.Background(), client2.ObjectKey{Namespace: ns, Name: podName}, &existing)
	if errors.IsNotFound(err) {
		create = true
	} else if err != nil {
		return fmt.Errorf("error ensuring test pod is deleted %s: %s", podName, err)
	}

	if !create {
		// Check if pod is running.
		if existing.Status.Phase != corev1.PodRunning {
			// Pod unhealthy, delete and recreate it.
			err := cleanupTestPod(mcClient, podName, ns)
			if err != nil {
				return err
			}

			create = true
		}
	}

	if create {
		// Create the pod.
		err = mcClient.Create(context.Background(), &pod)
		if err != nil {
			return fmt.Errorf("can't create test pod %s: %s", podName, err)
		}
	}

	// Wait for pod to be running.
	Eventually(func() (bool, error) {
		err = mcClient.Get(context.Background(), client2.ObjectKey{Namespace: ns, Name: podName}, &existing)
		if err != nil {
			return false, fmt.Errorf("error ensuring test pod is running %s: %s", podName, err)
		}

		if existing.Status.Phase == corev1.PodRunning {
			return true, nil
		}

		return false, fmt.Errorf("waiting for pod %s to be running", podName)
	}).
		WithTimeout(5 * time.Minute).
		WithPolling(5 * time.Second).
		Should(BeTrue())

	return nil
}

func cleanupTestPod(mcClient *client.Client, podName string, ns string) error {
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: ns,
		},
	}

	// Pod unhealthy, delete and recreate it.
	err := mcClient.Delete(context.Background(), &pod)
	if errors.IsNotFound(err) {
		// Fallthrough (in case the pod was deleting already).
	} else if err != nil {
		return fmt.Errorf("error deleting test pod %s: %s", podName, err)
	}

	// Wait for pod to be deleted.
	Eventually(func() (bool, error) {
		err = mcClient.Get(context.Background(), client2.ObjectKey{Namespace: ns, Name: podName}, &pod)
		if errors.IsNotFound(err) {
			return true, nil
		} else if err != nil {
			return false, fmt.Errorf("error ensuring test pod %s is deleted: %s", podName, err)
		}

		return false, fmt.Errorf("waiting for pod %s to be deleted", podName)
	}).
		WithTimeout(5 * time.Minute).
		WithPolling(5 * time.Second).
		Should(BeTrue())

	return nil
}
