package upgrade

import (
	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck

	"github.com/giantswarm/cluster-test-suites/v7/internal/common"
	"github.com/giantswarm/cluster-test-suites/v7/internal/upgrade"
)

var _ = Describe("Basic upgrade test", Ordered, func() {
	upgrade.Run(upgrade.NewTestConfigWithDefaults())

	// Finally run the common tests after upgrade is completed
	cfg := common.NewTestConfigWithDefaults()
	// No autoscaling on-prem
	cfg.AutoScalingSupported = false
	// Disabled until https://github.com/giantswarm/roadmap/issues/1037
	cfg.GatewayAPISupported = false
	cfg.IgnoredRestartedPodsLabelFilters = common.LabelFilter{
		// The vSphere CSI controller writes its CRDs at every start. While nodes
		// roll, the API server may not reach the Kyverno webhook for that call, the
		// driver exits and its containers restart a few times.
		// See https://github.com/giantswarm/giantswarm/issues/39351.
		"app": []string{"vsphere-csi-controller"},
	}
	common.Run(cfg)
})
