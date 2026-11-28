package standard

import (
	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck

	"github.com/giantswarm/cluster-test-suites/v7/internal/common"
)

var _ = Describe("Common tests", func() {
	cfg := common.NewTestConfigWithDefaults()
	// No autoscaling on-prem
	cfg.AutoScalingSupported = false
	// Disabled until https://github.com/giantswarm/roadmap/issues/1037
	cfg.GatewayAPISupported = false
	cfg.IgnoredRestartedPodsLabelFilters = common.LabelFilter{
		// The vsphere-syncer container of the vSphere CSI controller restarts a few
		// times on some clusters since vsphere-csi-driver 3.5.0 and then runs.
		"app": []string{"vsphere-csi-controller"},
	}

	common.Run(cfg)
})
