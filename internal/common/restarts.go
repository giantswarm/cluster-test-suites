package common

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/labels"
	cr "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/giantswarm/clustertest/v5/pkg/client"
	"github.com/giantswarm/clustertest/v5/pkg/logger"
)

const (
	// maxUncheckedRestarts is the number of restarts a container may have without
	// having to show that it stopped restarting.
	maxUncheckedRestarts int32 = 2

	// maxSettledRestarts is the number of restarts above which a container fails
	// even if it runs right now. A container that crashes every few minutes passes
	// the settle time between two crashes, but keeps adding restarts. Restarts from
	// a cluster coming up or its nodes rolling stay well below this.
	maxSettledRestarts int32 = 10

	// restartSettleTime is how long a container with more restarts must have been
	// running since its last start. It equals the longest back-off of the kubelet
	// (5 minutes), so a container that still crash loops is waiting or has started
	// more recently than this.
	restartSettleTime = 5 * time.Minute
)

// restartProblem returns why a container counts as still restarting, or an empty
// string if it doesn't. A container may restart while the cluster comes up or its
// nodes roll, e.g. when the API server is unreachable for a moment. That is fine
// as long as it stopped: with more than maxRestarts restarts it has to be running
// for at least settleTime since its last start, or to have completed successfully.
// With more than maxSettled restarts it fails in any case.
func restartProblem(status corev1.ContainerStatus, now time.Time, maxRestarts, maxSettled int32, settleTime time.Duration) string {
	if status.RestartCount <= maxRestarts {
		return ""
	}
	if status.RestartCount > maxSettled {
		return fmt.Sprintf("%d restarts (max allowed: %d)", status.RestartCount, maxSettled)
	}

	switch {
	case status.State.Running != nil:
		runningFor := now.Sub(status.State.Running.StartedAt.Time)
		if runningFor >= settleTime {
			return ""
		}
		return fmt.Sprintf("%d restarts, running for %s since the last one (needs %s)", status.RestartCount, runningFor.Round(time.Second), settleTime)
	case status.State.Terminated != nil:
		if status.State.Terminated.ExitCode == 0 {
			return ""
		}
		return fmt.Sprintf("%d restarts, terminated with exit code %d (%s)", status.RestartCount, status.State.Terminated.ExitCode, status.State.Terminated.Reason)
	case status.State.Waiting != nil:
		return fmt.Sprintf("%d restarts, waiting (%s)", status.RestartCount, status.State.Waiting.Reason)
	}
	return fmt.Sprintf("%d restarts, state unknown", status.RestartCount)
}

// noPodsRestarting returns a wait condition that fails while a container of any
// pod still restarts, see restartProblem. `filterLabels` is a list of label
// selectors to filter the pods to check.
func noPodsRestarting(ctx context.Context, kubeClient *client.Client, filterLabels []string) func() (bool, error) {
	return func() (bool, error) {
		podListOptions := []cr.ListOption{}
		for _, filter := range filterLabels {
			parsedLabel, err := labels.Parse(filter)
			if err != nil {
				logger.Log("Failed to parse label '%s', skipping...", filter)
				continue
			}
			podListOptions = append(podListOptions, &cr.ListOptions{LabelSelector: parsedLabel})
		}

		podList := &corev1.PodList{}
		if err := kubeClient.List(ctx, podList, podListOptions...); err != nil {
			return false, err
		}

		now := time.Now()
		restarted := 0
		for _, pod := range podList.Items {
			for _, container := range pod.Status.ContainerStatuses {
				if container.RestartCount > maxUncheckedRestarts {
					restarted++
				}
				if problem := restartProblem(container, now, maxUncheckedRestarts, maxSettledRestarts, restartSettleTime); problem != "" {
					logger.Log("pod %s/%s has container %s with %s", pod.Namespace, pod.Name, container.Name, problem)
					return false, fmt.Errorf("pod %s/%s has container %s with %s", pod.Namespace, pod.Name, container.Name, problem)
				}
			}
		}

		logger.Log("No container of the %d pods is still restarting (%d with more than %d restarts have settled)", len(podList.Items), restarted, maxUncheckedRestarts)
		return true, nil
	}
}
