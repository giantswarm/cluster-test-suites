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
		// The Cloud Director CSI controller logs in to Cloud Director at start and exits
		// if it can't. While the cluster comes up, cluster DNS isn't serving yet, so it
		// restarts a few times before it runs. Its pod outlives upgrades, so the upgrade
		// suite sees those restarts too.
		// See https://github.com/giantswarm/giantswarm/issues/39351.
		"app": []string{"csi-vcd-controllerplugin"},
	}
	common.Run(cfg)
})
