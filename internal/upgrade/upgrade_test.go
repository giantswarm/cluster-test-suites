package upgrade

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestKubernetesMinorVersion(t *testing.T) {
	testCases := []struct {
		name     string
		spec     map[string]any
		expected string
	}{
		{name: "patch version with prefix", spec: map[string]any{"version": "v1.37.4"}, expected: "1.37"},
		{name: "minor version only", spec: map[string]any{"version": "1.37"}, expected: "1.37"},
		{name: "no version", spec: map[string]any{}, expected: ""},
		{name: "not a version", spec: map[string]any{"version": "latest"}, expected: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			controlPlane := &unstructured.Unstructured{Object: map[string]any{"spec": tc.spec}}
			if got := kubernetesMinorVersion(controlPlane); got != tc.expected {
				t.Errorf("expected %q, got %q", tc.expected, got)
			}
		})
	}
}
