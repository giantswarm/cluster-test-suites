package common

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestRestartProblem(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	running := func(since time.Duration) corev1.ContainerState {
		return corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(now.Add(-since))}}
	}

	tests := []struct {
		name        string
		status      corev1.ContainerStatus
		wantProblem bool
	}{
		{
			name:   "never restarted",
			status: corev1.ContainerStatus{RestartCount: 0, State: running(10 * time.Second)},
		},
		{
			name:   "few restarts need no settling",
			status: corev1.ContainerStatus{RestartCount: 2, State: running(10 * time.Second)},
		},
		{
			name: "few restarts, crash looping",
			status: corev1.ContainerStatus{RestartCount: 2, State: corev1.ContainerState{
				Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"},
			}},
		},
		{
			name:        "many restarts, just restarted",
			status:      corev1.ContainerStatus{RestartCount: 4, State: running(2 * time.Minute)},
			wantProblem: true,
		},
		{
			name:   "many restarts, settled",
			status: corev1.ContainerStatus{RestartCount: 7, State: running(5 * time.Minute)},
		},
		{
			name:   "at the limit of restarts, settled",
			status: corev1.ContainerStatus{RestartCount: 10, State: running(6 * time.Minute)},
		},
		{
			name:        "too many restarts, although running for long",
			status:      corev1.ContainerStatus{RestartCount: 11, State: running(26 * time.Minute)},
			wantProblem: true,
		},
		{
			name: "many restarts, in back-off",
			status: corev1.ContainerStatus{RestartCount: 4, State: corev1.ContainerState{
				Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"},
			}},
			wantProblem: true,
		},
		{
			name: "many restarts, failed",
			status: corev1.ContainerStatus{RestartCount: 4, State: corev1.ContainerState{
				Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error"},
			}},
			wantProblem: true,
		},
		{
			name: "many restarts, completed",
			status: corev1.ContainerStatus{RestartCount: 4, State: corev1.ContainerState{
				Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, Reason: "Completed"},
			}},
		},
		{
			name:        "many restarts, no state",
			status:      corev1.ContainerStatus{RestartCount: 4},
			wantProblem: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			problem := restartProblem(tc.status, now, maxUncheckedRestarts, maxSettledRestarts, restartSettleTime)
			if (problem != "") != tc.wantProblem {
				t.Errorf("got problem %q, want a problem: %t", problem, tc.wantProblem)
			}
		})
	}
}
