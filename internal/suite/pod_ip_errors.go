package suite

import (
	"context"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	cr "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/giantswarm/clustertest/v5/pkg/logger"

	"github.com/giantswarm/cluster-test-suites/v7/internal/state"
)

// podIPErrorMessages are the messages of the Cilium CNI when a node has no free pod IP.
var podIPErrorMessages = []string{
	"all CIDR ranges are exhausted",
	"no IPs currently available on the node",
}

// reportPodIPErrors logs how often pods of the workload cluster got no IP at first and adds it
// to the test report. It never fails the suite: the pods usually start after some retries, so
// the other tests don't notice. Kubernetes only keeps events for about an hour, so errors
// from the beginning of a long run can be missing.
func reportPodIPErrors() {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	wcClient, err := state.GetFramework().WC(state.GetCluster().Name)
	if err != nil {
		logger.Log("Failed to get the workload cluster client to count pod IP errors - %v", err)
		return
	}

	events := &corev1.EventList{}
	if err := wcClient.List(ctx, events, cr.MatchingFields{"reason": "FailedCreatePodSandBox"}); err != nil {
		logger.Log("Failed to list events to count pod IP errors - %v", err)
		return
	}

	errorCount, podCount := countPodIPErrors(events.Items)
	logger.Log("Pod IP errors: %d errors on %d pods", errorCount, podCount)
	AddReportEntry("POD_IP_ERRORS", fmt.Sprintf("%d errors on %d pods", errorCount, podCount))
}

// countPodIPErrors returns the number of errors about missing pod IPs in the given events, and
// the number of pods that had them.
func countPodIPErrors(events []corev1.Event) (int, int) {
	errorCount := 0
	pods := map[types.NamespacedName]struct{}{}

	for _, event := range events {
		if !isPodIPError(event.Message) {
			continue
		}

		// Repeated events are merged into one that counts them. Which field has the count
		// depends on the events API that the event was created with.
		count := max(int(event.Count), 1)
		if event.Series != nil {
			count = max(count, int(event.Series.Count))
		}
		errorCount += count
		pods[types.NamespacedName{Namespace: event.InvolvedObject.Namespace, Name: event.InvolvedObject.Name}] = struct{}{}
	}

	return errorCount, len(pods)
}

func isPodIPError(message string) bool {
	for _, m := range podIPErrorMessages {
		if strings.Contains(message, m) {
			return true
		}
	}
	return false
}
