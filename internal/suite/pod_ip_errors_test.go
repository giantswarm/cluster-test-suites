package suite

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func TestCountPodIPErrors(t *testing.T) {
	event := func(pod, message string, count int32, series *corev1.EventSeries) corev1.Event {
		return corev1.Event{
			InvolvedObject: corev1.ObjectReference{Namespace: "default", Name: pod},
			Message:        message,
			Count:          count,
			Series:         series,
		}
	}

	const (
		exhausted = `plugin type="cilium-cni" failed (add): unable to allocate IP via local cilium agent: all CIDR ranges are exhausted`
		noIPs     = `plugin type="cilium-cni" failed (add): no IPs currently available on the node, allocation will be retried once Cilium Operator allocates more IPs`
		other     = `plugin type="cilium-cni" failed (add): unable to connect to Cilium agent`
	)

	testCases := []struct {
		name           string
		events         []corev1.Event
		expectedErrors int
		expectedPods   int
	}{
		{name: "no events"},
		{name: "other sandbox errors", events: []corev1.Event{event("a", other, 3, nil)}},
		{name: "both messages", events: []corev1.Event{event("a", exhausted, 1, nil), event("b", noIPs, 1, nil)}, expectedErrors: 2, expectedPods: 2},
		{name: "repeated event", events: []corev1.Event{event("a", exhausted, 4, nil)}, expectedErrors: 4, expectedPods: 1},
		{name: "several events of one pod", events: []corev1.Event{event("a", exhausted, 1, nil), event("a", noIPs, 2, nil)}, expectedErrors: 3, expectedPods: 1},
		{name: "event without a count", events: []corev1.Event{event("a", exhausted, 0, nil)}, expectedErrors: 1, expectedPods: 1},
		{name: "event series", events: []corev1.Event{event("a", exhausted, 0, &corev1.EventSeries{Count: 5})}, expectedErrors: 5, expectedPods: 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			errorCount, podCount := countPodIPErrors(tc.events)
			if errorCount != tc.expectedErrors || podCount != tc.expectedPods {
				t.Errorf("expected %d errors on %d pods, got %d errors on %d pods", tc.expectedErrors, tc.expectedPods, errorCount, podCount)
			}
		})
	}
}
